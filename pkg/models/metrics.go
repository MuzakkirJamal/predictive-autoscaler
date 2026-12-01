package models

import (
	"encoding/json"
	"time"
)

type MetricPoint struct {
	Timestamp   time.Time `json:"timestamp"`
	PodName     string    `json:"pod_name"`
	CPUUsage    float64   `json:"cpu_usage"`
	MemoryUsage float64   `json:"memory_usage"`
	// RPS is the aggregate request rate observed from per-pod counter deltas.
	RPS float64 `json:"rps"`
	// Throughput is the successful response rate observed from per-pod counter deltas.
	Throughput           float64               `json:"throughput"`
	SuccessRate          float64               `json:"success_rate"`
	ErrorPercent         float64               `json:"error_percent"`
	ErrorRate            float64               `json:"error_rate"`
	LatencyP95           float64               `json:"latency_p95"`
	LatencyP99           float64               `json:"latency_p99"`
	TotalRequests        uint64                `json:"total_requests"`
	IntervalSec          float64               `json:"interval_sec"`
	RespondingPods       int                   `json:"responding_pods"`
	MissingPods          int                   `json:"missing_pods"`
	RateInvalidPods      int                   `json:"rate_invalid_pods"`
	WindowComplete       bool                  `json:"window_complete"`
	IntervalRequests     uint64                `json:"interval_requests"`
	IntervalSuccesses    uint64                `json:"interval_successes"`
	IntervalErrors       uint64                `json:"interval_errors"`
	PodSamples           []PodMetricSample     `json:"pod_samples,omitempty"`
	PreReadyBaselineUses []PreReadyBaselineUse `json:"pre_ready_baseline_uses,omitempty"`
	MissingPodNames      []string              `json:"missing_pod_names,omitempty"`
	RateInvalidPodNames  []string              `json:"rate_invalid_pod_names,omitempty"`
}

type PodMetricSample struct {
	PodName               string    `json:"pod_name"`
	TotalRequests         uint64    `json:"total_requests"`
	TotalSuccesses        uint64    `json:"total_successes"`
	TotalErrors           uint64    `json:"total_errors"`
	IntervalRequests      uint64    `json:"interval_requests"`
	IntervalSuccesses     uint64    `json:"interval_successes"`
	IntervalErrors        uint64    `json:"interval_errors"`
	ObservedRPS           float64   `json:"observed_rps"`
	SuccessfulRPS         float64   `json:"successful_throughput_rps"`
	LatencyP95            float64   `json:"latency_p95_ms"`
	LatencyP99            float64   `json:"latency_p99_ms"`
	RateValid             bool      `json:"rate_valid"`
	PreReadyBaseline      bool      `json:"pre_ready_baseline,omitempty"`
	RateBaselineTimestamp time.Time `json:"rate_baseline_timestamp,omitempty"`
	RateInvalidReason     string    `json:"rate_invalid_reason,omitempty"`
}

type PreReadyBaselineUse struct {
	PodName           string    `json:"pod_name"`
	BaselineTimestamp time.Time `json:"baseline_timestamp"`
	ReadyTimestamp    time.Time `json:"ready_timestamp"`
}

type MetricBatch struct {
	StartTime time.Time     `json:"start_time"`
	EndTime   time.Time     `json:"end_time"`
	Points    []MetricPoint `json:"points"`
}

type ScaleEvent struct {
	Timestamp        time.Time `json:"timestamp"`
	ActionID         string    `json:"action_id,omitempty"`
	Outcome          string    `json:"outcome"`
	Error            string    `json:"error,omitempty"`
	DesiredReplicas  int32     `json:"desired_replicas"`
	FromReplicas     int32     `json:"from_replicas"`
	ToReplicas       int32     `json:"to_replicas"`
	ReadyReplicas    int32     `json:"ready_replicas,omitempty"`
	ExecutedAt       time.Time `json:"executed_at,omitempty"`
	ReadyAt          time.Time `json:"ready_at,omitempty"`
	ReadinessTimeSec float64   `json:"readiness_time_sec,omitempty"`
	Reason           string    `json:"reason"`
	PredictedRPS     float64   `json:"predicted_rps"`
	CurrentRPS       float64   `json:"current_rps"`
}

type PodReadiness struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	Ready     bool      `json:"ready"`
	ReadyAt   time.Time `json:"ready_at,omitempty"`
}

type ExperimentSnapshot struct {
	Timestamp             time.Time             `json:"timestamp"`
	CurrentRPS            float64               `json:"current_rps"`
	PredictedRPS          float64               `json:"predicted_rps"`
	Replicas              int32                 `json:"replicas"`
	DesiredReplicas       int32                 `json:"desired_replicas"`
	ReadyReplicas         int32                 `json:"ready_replicas"`
	PodReadiness          []PodReadiness        `json:"pod_readiness,omitempty"`
	LatencyP95            float64               `json:"latency_p95"`
	LatencyP99            float64               `json:"latency_p99"`
	Throughput            float64               `json:"throughput"`
	SuccessRate           float64               `json:"success_rate"`
	ErrorPercent          float64               `json:"error_percent"`
	PredictorMode         string                `json:"predictor_mode"`
	PredictionHorizon     int                   `json:"prediction_horizon"`
	WindowSize            int                   `json:"window_size,omitempty"`
	HybridMode            bool                  `json:"hybrid_mode,omitempty"`
	HybridFeedbackWeight  float64               `json:"hybrid_feedback_weight,omitempty"`
	EffectiveRPS          float64               `json:"effective_rps"`
	RespondingPods        int                   `json:"responding_pods"`
	MissingPods           int                   `json:"missing_pods"`
	RateInvalidPods       int                   `json:"rate_invalid_pods"`
	CollectionIntervalSec float64               `json:"collection_interval_sec"`
	WindowComplete        bool                  `json:"window_complete"`
	IntervalRequests      uint64                `json:"interval_requests"`
	IntervalSuccesses     uint64                `json:"interval_successes"`
	IntervalErrors        uint64                `json:"interval_errors"`
	PodSamples            []PodMetricSample     `json:"pod_samples,omitempty"`
	PreReadyBaselineUses  []PreReadyBaselineUse `json:"pre_ready_baseline_uses,omitempty"`
	MissingPodNames       []string              `json:"missing_pod_names,omitempty"`
	RateInvalidPodNames   []string              `json:"rate_invalid_pod_names,omitempty"`
}

type ExperimentRunManifest struct {
	SchemaVersion int               `json:"schema_version"`
	RunID         string            `json:"run_id"`
	Controller    string            `json:"controller"`
	TraceName     string            `json:"trace_name"`
	TraceVersion  string            `json:"trace_version,omitempty"`
	TraceHash     string            `json:"trace_hash,omitempty"`
	TraceSeed     string            `json:"trace_seed,omitempty"`
	Configuration map[string]string `json:"configuration"`
	Environment   map[string]string `json:"environment"`
	StartTime     time.Time         `json:"start_time"`
	EndTime       time.Time         `json:"end_time,omitempty"`
	Status        string            `json:"status"`
	Artifacts     map[string]string `json:"artifacts"`
}

type ExperimentRecord struct {
	SchemaVersion int             `json:"schema_version"`
	RunID         string          `json:"run_id"`
	RecordType    string          `json:"record_type"`
	Timestamp     time.Time       `json:"timestamp"`
	ElapsedMS     int64           `json:"elapsed_ms"`
	Payload       json.RawMessage `json:"payload"`
}

type CostSummary struct {
	Method           string  `json:"method"`
	ReplicaHours     float64 `json:"replica_hours"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
	ScaleEvents      int     `json:"scale_events"`
}

// ExperimentMetrics aggregates runtime metrics for paper experiments.
type ExperimentMetrics struct {
	P99LatencyAvg            float64 `json:"p99_latency_avg_ms"`
	P99LatencyMax            float64 `json:"p99_latency_max_ms"`
	P99LatencyCurrent        float64 `json:"p99_latency_current_ms"`
	EnergyKWh                float64 `json:"energy_kwh"`
	EnergyMethod             string  `json:"energy_method"`
	EstimatedCostUSD         float64 `json:"estimated_cost_usd"`
	CostMethod               string  `json:"cost_method"`
	ScaleOscillations        int     `json:"scale_oscillations"`
	RecoveryTimeSec          float64 `json:"recovery_time_sec"`
	ScaleEvents              int     `json:"scale_events"`
	DurationSec              float64 `json:"duration_sec"`
	SampleCount              int     `json:"sample_count"`
	IncompleteSampleCount    int     `json:"incomplete_sample_count"`
	ReplicaHours             float64 `json:"replica_hours"`
	RecoveryMeasurementCount int     `json:"recovery_measurement_count"`
}

// ControllerComparisonRow compares forecasting/scaling methods for the paper.
type ControllerComparisonRow struct {
	Method         string  `json:"method"`
	Key            string  `json:"key"`
	PredictedRPS   float64 `json:"predicted_rps"`
	MAE            float64 `json:"mae"`
	RMSE           float64 `json:"rmse"`
	R2             float64 `json:"r2"`
	R2Defined      bool    `json:"r2_defined"`
	SampleCount    int     `json:"sample_count"`
	HorizonSamples int     `json:"horizon_samples"`
	Active         bool    `json:"active"`
}

// NoveltyInfo describes the research contribution shown on the dashboard.
type NoveltyInfo struct {
	Title       string   `json:"title"`
	Components  []string `json:"components"`
	Objectives  []string `json:"objectives"`
	Controllers []string `json:"controllers"`
}
