package experiment

import (
	"bufio"
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

func TestRecorderPersistsManifestAndTypedRecords(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "run.jsonl")
	recorder, err := NewRecorder(basePath, 0.05, models.ExperimentRunManifest{
		Controller:    "Adaptive Hybrid",
		TraceName:     "synthetic",
		Configuration: map[string]string{"lambda": "0.3"},
	})
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	if recorder.RunID() == "" {
		t.Fatal("run ID is empty")
	}
	logPath := recorder.LogPath()

	start := time.Now().UTC()
	if err := recorder.RecordScaleAction(models.ScaleEvent{
		Timestamp: start, Outcome: "cooldown_suppressed", DesiredReplicas: 3,
		FromReplicas: 2, ToReplicas: 3,
	}); err != nil {
		t.Fatalf("RecordScaleAction() error = %v", err)
	}
	if err := recorder.RecordScaleAction(models.ScaleEvent{
		Timestamp: start.Add(time.Second), Outcome: "accepted",
		DesiredReplicas: 3, FromReplicas: 2, ToReplicas: 3,
	}); err != nil {
		t.Fatalf("RecordScaleAction() accepted error = %v", err)
	}
	if got := recorder.ScaleEventCount(); got != 0 {
		t.Fatalf("API-accepted but unobserved scale must not count as executed: %d", got)
	}
	if err := recorder.RecordSnapshot(models.ExperimentSnapshot{
		Timestamp: start.Add(2 * time.Second), Replicas: 3, ReadyReplicas: 3,
		PreReadyBaselineUses: []models.PreReadyBaselineUse{{
			PodName:           "new-app",
			BaselineTimestamp: start,
			ReadyTimestamp:    start.Add(time.Second),
		}},
	}); err != nil {
		t.Fatalf("RecordSnapshot() error = %v", err)
	}
	if err := recorder.Close("completed"); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	manifestData, err := os.ReadFile(logPath + ".manifest.json")
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest models.ExperimentRunManifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if manifest.RunID != recorder.RunID() || manifest.Status != "completed" || manifest.EndTime.IsZero() {
		t.Fatalf("manifest lifecycle fields not recorded: %+v", manifest)
	}
	if manifest.Artifacts["records"] != logPath {
		t.Fatalf("manifest record artifact = %q, want %q", manifest.Artifacts["records"], logPath)
	}

	file, err := os.Open(logPath)
	if err != nil {
		t.Fatalf("open records: %v", err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	var recordTypes []string
	for scanner.Scan() {
		var record models.ExperimentRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatalf("decode record: %v", err)
		}
		if record.RunID != recorder.RunID() || record.SchemaVersion != 1 {
			t.Fatalf("record identity/version incorrect: %+v", record)
		}
		recordTypes = append(recordTypes, record.RecordType)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan records: %v", err)
	}
	file, err = os.Open(logPath)
	if err != nil {
		t.Fatalf("reopen records: %v", err)
	}
	scanner = bufio.NewScanner(file)
	var snapshot models.ExperimentSnapshot
	for scanner.Scan() {
		var record models.ExperimentRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatalf("decode record for baseline provenance: %v", err)
		}
		if record.RecordType == "snapshot" {
			if err := json.Unmarshal(record.Payload, &snapshot); err != nil {
				t.Fatalf("decode snapshot payload: %v", err)
			}
			break
		}
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close records: %v", err)
	}
	if len(snapshot.PreReadyBaselineUses) != 1 ||
		snapshot.PreReadyBaselineUses[0].PodName != "new-app" ||
		!snapshot.PreReadyBaselineUses[0].BaselineTimestamp.Equal(start) ||
		!snapshot.PreReadyBaselineUses[0].ReadyTimestamp.Equal(start.Add(time.Second)) {
		t.Fatalf("snapshot lost pre-ready baseline provenance: %+v", snapshot.PreReadyBaselineUses)
	}
	want := []string{"scale_action", "scale_action", "snapshot", "scale_execution", "scale_readiness", "run_end"}
	if len(recordTypes) != len(want) {
		t.Fatalf("record types = %v, want %v", recordTypes, want)
	}
	for i := range want {
		if recordTypes[i] != want[i] {
			t.Fatalf("record types = %v, want %v", recordTypes, want)
		}
	}
	if got := recorder.ScaleEventCount(); got != 1 {
		t.Fatalf("executed scale event count = %d, want 1", got)
	}
	if got := recorder.ScaleActionCounts()["cooldown_suppressed"]; got != 1 {
		t.Fatalf("suppressed action count = %d, want 1", got)
	}
	event := recorder.AllScaleEvents()[0]
	if event.ReadyAt.IsZero() || event.ReadinessTimeSec <= 0 {
		t.Fatalf("scale readiness was not reconciled: %+v", event)
	}
}

func TestRecorderAccumulatesReplicaHoursByTrapezoidalIntegration(t *testing.T) {
	tests := []struct {
		name      string
		snapshots []struct {
			elapsedMS int64
			replicas  int32
			complete  bool
		}
		want float64
	}{
		{
			name: "constant replicas",
			snapshots: []struct {
				elapsedMS int64
				replicas  int32
				complete  bool
			}{
				{elapsedMS: 0, replicas: 3, complete: true},
				{elapsedMS: 7_200_000, replicas: 3, complete: true},
			},
			want: 6,
		},
		{
			name: "replica-count transition",
			snapshots: []struct {
				elapsedMS int64
				replicas  int32
				complete  bool
			}{
				{elapsedMS: 0, replicas: 2, complete: true},
				{elapsedMS: 3_600_000, replicas: 4, complete: true},
			},
			want: 3,
		},
		{
			name: "irregular intervals",
			snapshots: []struct {
				elapsedMS int64
				replicas  int32
				complete  bool
			}{
				{elapsedMS: 0, replicas: 2, complete: true},
				{elapsedMS: 1_800_000, replicas: 4, complete: true},
				{elapsedMS: 7_200_000, replicas: 3, complete: true},
			},
			want: 6.75,
		},
		{
			name: "no extrapolation beyond first and last snapshots",
			snapshots: []struct {
				elapsedMS int64
				replicas  int32
				complete  bool
			}{
				{elapsedMS: 3_600_000, replicas: 2, complete: true},
				{elapsedMS: 10_800_000, replicas: 4, complete: true},
			},
			want: 6,
		},
		{
			name: "incomplete snapshots do not update the integration point",
			snapshots: []struct {
				elapsedMS int64
				replicas  int32
				complete  bool
			}{
				{elapsedMS: 0, replicas: 2, complete: true},
				{elapsedMS: 1_800_000, replicas: 100, complete: false},
				{elapsedMS: 3_600_000, replicas: 4, complete: true},
			},
			want: 3,
		},
		{
			name: "one complete snapshot",
			snapshots: []struct {
				elapsedMS int64
				replicas  int32
				complete  bool
			}{
				{elapsedMS: 3_600_000, replicas: 3, complete: true},
			},
			want: 0,
		},
		{
			name: "non-increasing interval adds zero and current snapshot becomes next point",
			snapshots: []struct {
				elapsedMS int64
				replicas  int32
				complete  bool
			}{
				{elapsedMS: 0, replicas: 2, complete: true},
				{elapsedMS: 3_600_000, replicas: 4, complete: true},
				{elapsedMS: 1_800_000, replicas: 8, complete: true},
				{elapsedMS: 5_400_000, replicas: 2, complete: true},
			},
			want: 8,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := &Recorder{}
			for i, snapshot := range test.snapshots {
				recorder.accumulateReplicaHours(snapshot.elapsedMS, models.ExperimentSnapshot{
					Replicas:       snapshot.replicas,
					WindowComplete: snapshot.complete,
				})
				if test.name == "incomplete snapshots do not update the integration point" && i == 1 {
					if recorder.lastSnapshotElapsedMS != 0 || recorder.lastCompleteReplicas != 2 {
						t.Errorf(
							"incomplete snapshot changed integration point: elapsed_ms=%d replicas=%d, want elapsed_ms=0 replicas=2",
							recorder.lastSnapshotElapsedMS,
							recorder.lastCompleteReplicas,
						)
					}
				}
				if test.name == "non-increasing interval adds zero and current snapshot becomes next point" && i == 2 {
					if recorder.replicaHours != 3 {
						t.Errorf("replicaHours after non-increasing interval = %v, want 3", recorder.replicaHours)
					}
					if recorder.lastSnapshotElapsedMS != 1_800_000 || recorder.lastCompleteReplicas != 8 {
						t.Errorf(
							"non-increasing snapshot was not saved as next integration point: elapsed_ms=%d replicas=%d, want elapsed_ms=1800000 replicas=8",
							recorder.lastSnapshotElapsedMS,
							recorder.lastCompleteReplicas,
						)
					}
				}
			}
			if got := recorder.replicaHours; got != test.want {
				t.Errorf("replicaHours = %v, want %v", got, test.want)
			}
		})
	}
}

func TestRecorderUsesSnapshotEnvelopeElapsedTimeForReplicaHours(t *testing.T) {
	recorder, err := NewRecorder(filepath.Join(t.TempDir(), "elapsed.jsonl"), 0, models.ExperimentRunManifest{})
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	for i, replicas := range []int32{2, 4} {
		if i > 0 {
			time.Sleep(10 * time.Millisecond)
		}
		if err := recorder.RecordSnapshot(models.ExperimentSnapshot{
			Replicas:       replicas,
			WindowComplete: true,
		}); err != nil {
			t.Fatalf("RecordSnapshot() error = %v", err)
		}
	}

	data, err := os.ReadFile(recorder.LogPath())
	if err != nil {
		t.Fatalf("read records: %v", err)
	}
	var elapsedValues []int64
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte{'\n'}) {
		var record models.ExperimentRecord
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatalf("decode record: %v", err)
		}
		if record.RecordType == "snapshot" {
			elapsedValues = append(elapsedValues, record.ElapsedMS)
		}
	}
	if len(elapsedValues) != 2 || elapsedValues[1] <= elapsedValues[0] {
		t.Fatalf("snapshot elapsed_ms values = %v, want two increasing values", elapsedValues)
	}
	want := 3 * float64(elapsedValues[1]-elapsedValues[0]) / 3_600_000
	if got := recorder.replicaHours; math.Abs(got-want) > 1e-12 {
		t.Errorf("replicaHours = %v, want %v from snapshot elapsed_ms %v", got, want, elapsedValues)
	}
	if recorder.lastSnapshotElapsedMS != elapsedValues[1] {
		t.Errorf("last accumulated elapsed_ms = %d, want final envelope value %d", recorder.lastSnapshotElapsedMS, elapsedValues[1])
	}
}

func TestRecorderSurfacesWriteErrors(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := NewRecorder(filepath.Join(blocker, "run.jsonl"), 0, models.ExperimentRunManifest{}); err == nil {
		t.Fatal("NewRecorder() expected an error when the log directory is not writable")
	}
}

func TestRecorderPersistsMeasurementStart(t *testing.T) {
	recorder, err := NewRecorder(filepath.Join(t.TempDir(), "phase.jsonl"), 0, models.ExperimentRunManifest{})
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	start := time.Date(2026, time.October, 17, 12, 0, 0, 0, time.UTC)
	if err := recorder.RecordMeasurementStart(start); err != nil {
		t.Fatalf("RecordMeasurementStart() error = %v", err)
	}
	if err := recorder.Close("completed"); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	data, err := os.ReadFile(recorder.LogPath())
	if err != nil {
		t.Fatalf("read records: %v", err)
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte{'\n'})
	if len(lines) != 3 {
		t.Fatalf("record count = %d, want measurement_start, measurement_end, run_end", len(lines))
	}
	var startRecord, endRecord models.ExperimentRecord
	if err := json.Unmarshal(lines[0], &startRecord); err != nil {
		t.Fatalf("decode measurement-start record: %v", err)
	}
	if err := json.Unmarshal(lines[1], &endRecord); err != nil {
		t.Fatalf("decode measurement-end record: %v", err)
	}
	var payload struct {
		Timestamp time.Time `json:"timestamp"`
	}
	if err := json.Unmarshal(startRecord.Payload, &payload); err != nil {
		t.Fatalf("decode measurement-start payload: %v", err)
	}
	if startRecord.RecordType != "measurement_start" || !startRecord.Timestamp.Equal(start) || !payload.Timestamp.Equal(start) {
		t.Fatalf("measurement-start record = %+v payload=%+v", startRecord, payload)
	}
	if endRecord.RecordType != "measurement_end" || endRecord.ElapsedMS < startRecord.ElapsedMS {
		t.Fatalf("measurement end record does not follow the start on the monotonic clock: start=%+v end=%+v", startRecord, endRecord)
	}
	if endRecord.ElapsedMS <= 0 {
		t.Fatalf("measurement end record has invalid elapsed time: %+v", endRecord)
	}
}

func TestRecorderRejectsCompletionWithPendingScaleAction(t *testing.T) {
	recorder, err := NewRecorder(filepath.Join(t.TempDir(), "pending.jsonl"), 0, models.ExperimentRunManifest{})
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	if err := recorder.RecordMeasurementStart(time.Now()); err != nil {
		t.Fatalf("RecordMeasurementStart() error = %v", err)
	}
	if err := recorder.RecordScaleAction(models.ScaleEvent{
		Timestamp: time.Now(), Outcome: "accepted", DesiredReplicas: 3,
		FromReplicas: 2, ToReplicas: 3,
	}); err != nil {
		t.Fatalf("RecordScaleAction() error = %v", err)
	}
	if err := recorder.Close("completed"); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	manifestData, err := os.ReadFile(recorder.LogPath() + ".manifest.json")
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest models.ExperimentRunManifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if manifest.Status != "incomplete" {
		t.Fatalf("manifest status = %q, want incomplete", manifest.Status)
	}
	data, err := os.ReadFile(recorder.LogPath())
	if err != nil {
		t.Fatalf("read records: %v", err)
	}
	var endRecord models.ExperimentRecord
	lines := bytes.Split(bytes.TrimSpace(data), []byte{'\n'})
	if len(lines) != 4 {
		t.Fatalf("record count = %d, want measurement_start, scale_action, measurement_end, run_end", len(lines))
	}
	if err := json.Unmarshal(lines[2], &endRecord); err != nil {
		t.Fatalf("decode measurement-end record: %v", err)
	}
	var endPayload map[string]interface{}
	if err := json.Unmarshal(endRecord.Payload, &endPayload); err != nil {
		t.Fatalf("decode measurement-end payload: %v", err)
	}
	if endPayload["completion_reason"] != "settlement incomplete: pending_scale_actions=1 pending_readiness=0" {
		t.Fatalf("measurement-end completion reason = %v", endPayload["completion_reason"])
	}
}

func TestRecorderPersistsFullDashboardStatusPayload(t *testing.T) {
	recorder, err := NewRecorder(filepath.Join(t.TempDir(), "status.jsonl"), 0, models.ExperimentRunManifest{})
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	status := map[string]interface{}{
		"current_rps":           42.5,
		"history":               []float64{20, 30, 42.5},
		"controller_comparison": []map[string]interface{}{{"method": "ARIMA", "mae": 2.1}},
		"experiment_metrics":    map[string]interface{}{"p99_latency_avg_ms": 17.3},
	}
	if err := recorder.RecordDashboardStatus(status); err != nil {
		t.Fatalf("RecordDashboardStatus() error = %v", err)
	}
	if err := recorder.Close("completed"); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	data, err := os.ReadFile(recorder.LogPath())
	if err != nil {
		t.Fatalf("read status log: %v", err)
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	var found bool
	for scanner.Scan() {
		var record models.ExperimentRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatalf("decode status record: %v", err)
		}
		if record.RecordType != "dashboard_status" {
			continue
		}
		var payload map[string]interface{}
		if err := json.Unmarshal(record.Payload, &payload); err != nil {
			t.Fatalf("decode dashboard payload: %v", err)
		}
		if payload["current_rps"] != 42.5 || payload["history"] == nil || payload["controller_comparison"] == nil || payload["experiment_metrics"] == nil {
			t.Fatalf("dashboard payload was reduced or incomplete: %s", record.Payload)
		}
		found = true
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan status log: %v", err)
	}
	if !found {
		t.Fatal("dashboard status record not found")
	}
}

func TestRecorderRejectsRunIDPathTraversalAndReuse(t *testing.T) {
	basePath := filepath.Join(t.TempDir(), "run.jsonl")
	_, err := NewRecorder(basePath, 0, models.ExperimentRunManifest{RunID: "../outside"})
	if err == nil {
		t.Fatal("NewRecorder() accepted a path-like run ID")
	}

	manifest := models.ExperimentRunManifest{RunID: "repeatable-run"}
	recorder, err := NewRecorder(basePath, 0, manifest)
	if err != nil {
		t.Fatalf("NewRecorder() error = %v", err)
	}
	if err := recorder.Close("completed"); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if _, err := NewRecorder(basePath, 0, manifest); err == nil {
		t.Fatal("NewRecorder() reused an existing run ID and could append duplicate data")
	}
}
