package experiment

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

// Recorder persists versioned experiment records and a sidecar run manifest.
type Recorder struct {
	logPath               string
	manifestPath          string
	runID                 string
	manifest              models.ExperimentRunManifest
	clockStart            time.Time
	measurementStarted    bool
	scaleEvents           []models.ScaleEvent
	scaleActions          []models.ScaleEvent
	snapshots             []models.ExperimentSnapshot
	replicaHours          float64
	lastSnapshotElapsedMS int64
	lastCompleteReplicas  int32
	hasCompleteSnapshot   bool
	costPerHour           float64
	method                string
	recordErr             error
	closed                bool
	mu                    sync.Mutex
}

func NewRecorder(
	logPath string,
	costPerHour float64,
	manifest models.ExperimentRunManifest,
) (*Recorder, error) {
	if logPath == "" {
		return nil, errors.New("experiment log path must not be empty")
	}
	if costPerHour < 0 {
		costPerHour = 0
	}
	if manifest.RunID == "" {
		runID, err := newRunID()
		if err != nil {
			return nil, fmt.Errorf("generate experiment run ID: %w", err)
		}
		manifest.RunID = runID
	}
	if !validRunID(manifest.RunID) {
		return nil, errors.New("experiment run ID may contain only ASCII letters, digits, hyphens, and underscores")
	}
	ext := filepath.Ext(logPath)
	base := logPath[:len(logPath)-len(ext)]
	logPath = base + "." + manifest.RunID + ext
	if manifest.StartTime.IsZero() {
		manifest.StartTime = time.Now().UTC()
	}
	if manifest.SchemaVersion == 0 {
		manifest.SchemaVersion = 1
	}
	if manifest.Status == "" {
		manifest.Status = "running"
	}
	if manifest.Configuration == nil {
		manifest.Configuration = map[string]string{}
	}
	if manifest.Environment == nil {
		manifest.Environment = map[string]string{}
	}
	if manifest.Artifacts == nil {
		manifest.Artifacts = map[string]string{}
	}
	manifest.Artifacts["records"] = logPath
	manifestPath := logPath + ".manifest.json"

	r := &Recorder{
		logPath:      logPath,
		manifestPath: manifestPath,
		runID:        manifest.RunID,
		manifest:     manifest,
		clockStart:   time.Now(),
		costPerHour:  costPerHour,
		method:       manifest.Controller,
		scaleEvents:  make([]models.ScaleEvent, 0),
		scaleActions: make([]models.ScaleEvent, 0),
		snapshots:    make([]models.ExperimentSnapshot, 0),
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0750); err != nil {
		return nil, fmt.Errorf("create experiment log directory: %w", err)
	}
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0640)
	if err != nil {
		return nil, fmt.Errorf("create unique experiment log: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("close new experiment log: %w", err)
	}
	if err := r.writeManifest(); err != nil {
		_ = os.Remove(logPath)
		return nil, fmt.Errorf("create experiment manifest: %w", err)
	}
	return r, nil
}

func validRunID(runID string) bool {
	if len(runID) == 0 || len(runID) > 128 {
		return false
	}
	for _, char := range runID {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '-' || char == '_' {
			continue
		}
		return false
	}
	return true
}

func newRunID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(b)
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}

func (r *Recorder) RunID() string {
	return r.runID
}

func (r *Recorder) LogPath() string {
	return r.logPath
}

func (r *Recorder) RecordSnapshot(snap models.ExperimentSnapshot) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if snap.Timestamp.IsZero() {
		snap.Timestamp = time.Now().UTC()
	}
	elapsedMS := time.Since(r.clockStart).Milliseconds()
	if err := r.writeRecordWithElapsed("snapshot", snap, snap.Timestamp, elapsedMS); err != nil {
		return err
	}
	r.snapshots = append(r.snapshots, snap)
	r.accumulateReplicaHours(elapsedMS, snap)
	if err := r.reconcileReadiness(snap); err != nil {
		r.recordErr = errors.Join(r.recordErr, err)
		return err
	}
	return nil
}

func (r *Recorder) RecordMeasurementStart(timestamp time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if timestamp.IsZero() {
		timestamp = time.Now().UTC()
	}
	if r.measurementStarted {
		return errors.New("measurement start has already been recorded")
	}
	if err := r.writeRecord("measurement_start", map[string]interface{}{
		"timestamp": timestamp,
	}, timestamp); err != nil {
		return err
	}
	r.measurementStarted = true
	return nil
}

// RecordScaleAction persists any requested scale action, including suppression,
// API failure, no-op, and accepted Deployment updates.
func (r *Recorder) RecordScaleAction(event models.ScaleEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	if event.Outcome == "executed" && event.ExecutedAt.IsZero() {
		event.ExecutedAt = event.Timestamp
	}
	if event.ActionID == "" {
		actionID, err := newRunID()
		if err != nil {
			return fmt.Errorf("generate scale action ID: %w", err)
		}
		event.ActionID = actionID
	}
	if event.Outcome == "" {
		return errors.New("scale action outcome must not be empty")
	}
	if event.Outcome == "executed" && event.FromReplicas == event.ToReplicas {
		return errors.New("executed scale action must change the replica count")
	}
	if err := r.writeRecord("scale_action", event, event.Timestamp); err != nil {
		return err
	}
	r.scaleActions = append(r.scaleActions, event)
	if event.Outcome == "executed" {
		r.scaleEvents = append(r.scaleEvents, event)
	}
	return nil
}

// RecordScaleEvent records a successful replica update for existing callers.
func (r *Recorder) RecordScaleEvent(event models.ScaleEvent) error {
	if event.FromReplicas == event.ToReplicas {
		return errors.New("executed scale event must change the replica count")
	}
	event.Outcome = "executed"
	event.ExecutedAt = event.Timestamp
	if event.DesiredReplicas == 0 {
		event.DesiredReplicas = event.ToReplicas
	}
	return r.RecordScaleAction(event)
}

// RecordDashboardStatus persists the complete JSON payload served to a live
// dashboard poll, without reducing it to chart-only fields.
func (r *Recorder) RecordDashboardStatus(status interface{}) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.writeRecord("dashboard_status", status, time.Now().UTC())
}

func (r *Recorder) reconcileReadiness(snap models.ExperimentSnapshot) error {
	for i := range r.scaleActions {
		event := &r.scaleActions[i]
		if event.Outcome != "accepted" || snap.Timestamp.Before(event.Timestamp) {
			continue
		}
		transitioned := event.ToReplicas > event.FromReplicas && snap.Replicas > event.FromReplicas ||
			event.ToReplicas < event.FromReplicas && snap.Replicas < event.FromReplicas
		if !transitioned {
			continue
		}
		event.Outcome = "executed"
		event.ToReplicas = snap.Replicas
		event.ExecutedAt = snap.Timestamp
		r.scaleEvents = append(r.scaleEvents, *event)
		if err := r.writeRecord("scale_execution", *event, snap.Timestamp); err != nil {
			return err
		}
	}
	for i := range r.scaleEvents {
		event := &r.scaleEvents[i]
		if event.ToReplicas <= event.FromReplicas || !event.ReadyAt.IsZero() || snap.Timestamp.Before(event.ExecutedAt) {
			continue
		}
		if snap.ReadyReplicas >= event.DesiredReplicas {
			event.ReadyReplicas = snap.ReadyReplicas
			event.ReadyAt = snap.Timestamp
			event.ReadinessTimeSec = snap.Timestamp.Sub(event.Timestamp).Seconds()
			for j := range r.scaleActions {
				if r.scaleActions[j].ActionID == event.ActionID {
					r.scaleActions[j] = *event
					break
				}
			}
			if err := r.writeRecord("scale_readiness", *event, snap.Timestamp); err != nil {
				return err
			}
		}
	}
	return nil
}

// accumulateReplicaHours uses trapezoidal integration over elapsed_ms between consecutive complete snapshots.
func (r *Recorder) accumulateReplicaHours(elapsedMS int64, snap models.ExperimentSnapshot) {
	if !snap.WindowComplete {
		return
	}
	if r.hasCompleteSnapshot && elapsedMS > r.lastSnapshotElapsedMS {
		intervalHours := float64(elapsedMS-r.lastSnapshotElapsedMS) / 3_600_000
		averageReplicas := (float64(r.lastCompleteReplicas) + float64(snap.Replicas)) / 2
		r.replicaHours += averageReplicas * intervalHours
	}
	r.lastSnapshotElapsedMS = elapsedMS
	r.lastCompleteReplicas = snap.Replicas
	r.hasCompleteSnapshot = true
}

func (r *Recorder) Close(status string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	if status == "" {
		status = "completed"
	}
	if r.recordErr != nil {
		status = "failed"
	}
	pendingActions := 0
	for _, action := range r.scaleActions {
		if action.Outcome == "accepted" {
			pendingActions++
		}
	}
	pendingReadiness := 0
	for _, event := range r.scaleEvents {
		if event.ToReplicas > event.FromReplicas && event.ReadyAt.IsZero() {
			pendingReadiness++
		}
	}
	if status == "completed" && (pendingActions > 0 || pendingReadiness > 0) {
		status = "incomplete"
	}
	r.manifest.EndTime = time.Now().UTC()
	r.manifest.Status = status
	if r.measurementStarted {
		if err := r.writeRecord("measurement_end", map[string]interface{}{
			"timestamp":             r.manifest.EndTime,
			"completion_reason":     completionReason(pendingActions, pendingReadiness),
			"pending_scale_actions": pendingActions,
			"pending_readiness":     pendingReadiness,
		}, r.manifest.EndTime); err != nil {
			return err
		}
	}
	if err := r.writeRecord("run_end", map[string]interface{}{
		"status":                status,
		"end_time":              r.manifest.EndTime,
		"replica_hours":         r.replicaHours,
		"scale_actions":         len(r.scaleActions),
		"executed_scale_events": len(r.scaleEvents),
		"pending_scale_actions": pendingActions,
		"pending_readiness":     pendingReadiness,
		"completion_reason":     completionReason(pendingActions, pendingReadiness),
	}, r.manifest.EndTime); err != nil {
		return err
	}
	if err := r.writeManifest(); err != nil {
		return err
	}
	r.closed = true
	return r.recordErr
}

func (r *Recorder) writeRecord(recordType string, payload interface{}, timestamp time.Time) error {
	return r.writeRecordWithElapsed(recordType, payload, timestamp, time.Since(r.clockStart).Milliseconds())
}

func (r *Recorder) writeRecordWithElapsed(recordType string, payload interface{}, timestamp time.Time, elapsedMS int64) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal %s record: %w", recordType, err)
	}
	record := models.ExperimentRecord{
		SchemaVersion: 1,
		RunID:         r.runID,
		RecordType:    recordType,
		Timestamp:     timestamp.UTC(),
		ElapsedMS:     elapsedMS,
		Payload:       data,
	}
	line, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("marshal experiment record envelope: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(r.logPath), 0750); err != nil {
		return fmt.Errorf("create experiment log directory: %w", err)
	}
	f, err := os.OpenFile(r.logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0640)
	if err != nil {
		return fmt.Errorf("open experiment log: %w", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		_ = f.Close()
		return fmt.Errorf("write experiment log: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close experiment log: %w", err)
	}
	return nil
}

func completionReason(pendingActions, pendingReadiness int) string {
	if pendingActions == 0 && pendingReadiness == 0 {
		return "all scale actions and readiness operations reached a terminal state"
	}
	return fmt.Sprintf(
		"settlement incomplete: pending_scale_actions=%d pending_readiness=%d",
		pendingActions,
		pendingReadiness,
	)
}

func (r *Recorder) writeManifest() error {
	data, err := json.MarshalIndent(r.manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal run manifest: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(r.manifestPath), 0750); err != nil {
		return fmt.Errorf("create manifest directory: %w", err)
	}
	tmpPath := r.manifestPath + ".tmp"
	if err := os.WriteFile(tmpPath, append(data, '\n'), 0640); err != nil {
		return fmt.Errorf("write run manifest: %w", err)
	}
	if err := os.Rename(tmpPath, r.manifestPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("publish run manifest: %w", err)
	}
	return nil
}

func (r *Recorder) ScaleEventCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.scaleEvents)
}

func (r *Recorder) ScaleActionCounts() map[string]int {
	r.mu.Lock()
	defer r.mu.Unlock()
	counts := make(map[string]int)
	for _, action := range r.scaleActions {
		counts[action.Outcome]++
	}
	return counts
}

func (r *Recorder) CostSummary() models.CostSummary {
	r.mu.Lock()
	defer r.mu.Unlock()
	return models.CostSummary{
		Method:           r.method,
		ReplicaHours:     r.replicaHours,
		EstimatedCostUSD: r.replicaHours * r.costPerHour,
		ScaleEvents:      len(r.scaleEvents),
	}
}

func (r *Recorder) RecentScaleEvents(n int) []models.ScaleEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n <= 0 {
		return []models.ScaleEvent{}
	}
	if n > len(r.scaleActions) {
		n = len(r.scaleActions)
	}
	start := len(r.scaleActions) - n
	out := make([]models.ScaleEvent, n)
	copy(out, r.scaleActions[start:])
	return out
}

func (r *Recorder) AllSnapshots() []models.ExperimentSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]models.ExperimentSnapshot, len(r.snapshots))
	copy(out, r.snapshots)
	return out
}

func (r *Recorder) AllScaleEvents() []models.ScaleEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]models.ScaleEvent, len(r.scaleEvents))
	copy(out, r.scaleEvents)
	return out
}

func (r *Recorder) AllScaleActions() []models.ScaleEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]models.ScaleEvent, len(r.scaleActions))
	copy(out, r.scaleActions)
	return out
}

func (r *Recorder) ExperimentMetrics(wattsPerReplica float64) models.ExperimentMetrics {
	r.mu.Lock()
	defer r.mu.Unlock()
	return ComputeMetrics(r.snapshots, r.scaleEvents, r.replicaHours, r.costPerHour, wattsPerReplica)
}

// HorizonStudyResult captures metrics for a prediction horizon experiment.
type HorizonStudyResult struct {
	HorizonSeconds int     `json:"horizon_seconds"`
	P95Latency     float64 `json:"p95_latency_ms"`
	P99Latency     float64 `json:"p99_latency_ms"`
	ScaleEvents    int     `json:"scale_events"`
	MAE            float64 `json:"mae"`
	RMSE           float64 `json:"rmse"`
}

// AblationResult captures window-size ablation metrics.
type AblationResult struct {
	WindowSize   int     `json:"window_size"`
	RMSE         float64 `json:"rmse"`
	MAE          float64 `json:"mae"`
	Oscillations int     `json:"oscillations"`
}
