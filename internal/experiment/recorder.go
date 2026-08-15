package experiment

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

// Recorder persists experiment snapshots and scale events
// for reproducibility and analysis.
type Recorder struct {
	logPath      string
	scaleEvents  []models.ScaleEvent
	snapshots    []models.ExperimentSnapshot
	replicaHours float64
	lastTick     time.Time
	lastReplicas int32
	costPerHour  float64
	method       string
	mu           sync.Mutex
}

func NewRecorder(
	logPath string,
	costPerHour float64,
	method string,
) *Recorder {
	if costPerHour < 0 {
		costPerHour = 0
	}

	return &Recorder{
		logPath:     logPath,
		costPerHour: costPerHour,
		method:      method,
		scaleEvents: make([]models.ScaleEvent, 0),
		snapshots:   make([]models.ExperimentSnapshot, 0),
	}
}

func (r *Recorder) RecordSnapshot(
	snap models.ExperimentSnapshot,
) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.snapshots = append(
		r.snapshots,
		snap,
	)

	r.accumulateReplicaHours(
		snap.Timestamp,
		snap.Replicas,
	)

	r.writeJSONL(snap)
}

func (r *Recorder) RecordScaleEvent(
	event models.ScaleEvent,
) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// A scale event must represent an actual change.
	if event.FromReplicas == event.ToReplicas {
		return
	}

	r.scaleEvents = append(
		r.scaleEvents,
		event,
	)

	r.writeJSONL(event)
}

func (r *Recorder) accumulateReplicaHours(
	timestamp time.Time,
	replicas int32,
) {
	if timestamp.IsZero() {
		timestamp = time.Now()
	}

	// First snapshot establishes the accounting baseline.
	if r.lastTick.IsZero() {
		r.lastTick = timestamp
		r.lastReplicas = replicas
		return
	}

	elapsed := timestamp.
		Sub(r.lastTick).
		Hours()

	if elapsed > 0 &&
		r.lastReplicas > 0 {

		r.replicaHours +=
			float64(r.lastReplicas) * elapsed
	}

	r.lastTick = timestamp
	r.lastReplicas = replicas
}

func (r *Recorder) ScaleEventCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.scaleEvents)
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

func (r *Recorder) RecentScaleEvents(
	n int,
) []models.ScaleEvent {
	r.mu.Lock()
	defer r.mu.Unlock()

	if n <= 0 {
		return []models.ScaleEvent{}
	}

	if n > len(r.scaleEvents) {
		n = len(r.scaleEvents)
	}

	start := len(r.scaleEvents) - n

	out := make(
		[]models.ScaleEvent,
		n,
	)

	copy(
		out,
		r.scaleEvents[start:],
	)

	return out
}

func (r *Recorder) AllSnapshots() []models.ExperimentSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make(
		[]models.ExperimentSnapshot,
		len(r.snapshots),
	)

	copy(
		out,
		r.snapshots,
	)

	return out
}

func (r *Recorder) AllScaleEvents() []models.ScaleEvent {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make(
		[]models.ScaleEvent,
		len(r.scaleEvents),
	)

	copy(
		out,
		r.scaleEvents,
	)

	return out
}

func (r *Recorder) ExperimentMetrics(
	wattsPerReplica float64,
) models.ExperimentMetrics {
	r.mu.Lock()
	defer r.mu.Unlock()

	return ComputeMetrics(
		r.snapshots,
		r.scaleEvents,
		r.replicaHours,
		r.costPerHour,
		wattsPerReplica,
	)
}

func (r *Recorder) writeJSONL(v interface{}) {
	if r.logPath == "" {
		return
	}

	f, err := os.OpenFile(
		r.logPath,
		os.O_APPEND|os.O_CREATE|os.O_WRONLY,
		0644,
	)
	if err != nil {
		return
	}
	defer f.Close()

	data, err := json.Marshal(v)
	if err != nil {
		return
	}

	_, _ = f.Write(data)
	_, _ = f.Write([]byte("\n"))
}

// HorizonStudyResult captures metrics for a prediction
// horizon experiment.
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
