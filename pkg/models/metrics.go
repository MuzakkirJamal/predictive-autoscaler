package models

import "time"

type MetricPoint struct {
	Timestamp     time.Time `json:"timestamp"`
	PodName       string    `json:"pod_name"`
	CPUUsage      float64   `json:"cpu_usage"`
	MemoryUsage   float64   `json:"memory_usage"`
	RPS           float64   `json:"rps"`
	Throughput    float64   `json:"throughput"`
	SuccessRate   float64   `json:"success_rate"`
	ErrorPercent  float64   `json:"error_percent"`
	ErrorRate     float64   `json:"error_rate"`
	LatencyP95    float64   `json:"latency_p95"`
	LatencyP99    float64   `json:"latency_p99"`
	TotalRequests uint64    `json:"total_requests"`
}

type MetricBatch struct {
	StartTime time.Time     `json:"start_time"`
	EndTime   time.Time     `json:"end_time"`
	Points    []MetricPoint `json:"points"`
}

type ScaleEvent struct {
	Timestamp    time.Time `json:"timestamp"`
	FromReplicas int32     `json:"from_replicas"`
	ToReplicas   int32     `json:"to_replicas"`
	Reason       string    `json:"reason"`
	PredictedRPS float64   `json:"predicted_rps"`
	CurrentRPS   float64   `json:"current_rps"`
}

type ExperimentSnapshot struct {
	Timestamp         time.Time `json:"timestamp"`
	CurrentRPS        float64   `json:"current_rps"`
	PredictedRPS      float64   `json:"predicted_rps"`
	Replicas          int32     `json:"replicas"`
	LatencyP95        float64   `json:"latency_p95"`
	LatencyP99        float64   `json:"latency_p99"`
	Throughput        float64   `json:"throughput"`
	SuccessRate       float64   `json:"success_rate"`
	ErrorPercent      float64   `json:"error_percent"`
	PredictorMode     string    `json:"predictor_mode"`
	PredictionHorizon int       `json:"prediction_horizon"`
	WindowSize        int       `json:"window_size,omitempty"`
	HybridMode        bool      `json:"hybrid_mode,omitempty"`
}

type CostSummary struct {
	Method           string  `json:"method"`
	ReplicaHours     float64 `json:"replica_hours"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
	ScaleEvents      int     `json:"scale_events"`
}

// ExperimentMetrics aggregates runtime metrics for paper experiments.
type ExperimentMetrics struct {
	P99LatencyAvg     float64 `json:"p99_latency_avg_ms"`
	P99LatencyMax     float64 `json:"p99_latency_max_ms"`
	P99LatencyCurrent float64 `json:"p99_latency_current_ms"`
	EnergyKWh         float64 `json:"energy_kwh"`
	EstimatedCostUSD  float64 `json:"estimated_cost_usd"`
	ScaleOscillations int     `json:"scale_oscillations"`
	RecoveryTimeSec   float64 `json:"recovery_time_sec"`
	ScaleEvents       int     `json:"scale_events"`
	DurationSec       float64 `json:"duration_sec"`
	SampleCount       int     `json:"sample_count"`
	ReplicaHours      float64 `json:"replica_hours"`
}

// ControllerComparisonRow compares forecasting/scaling methods for the paper.
type ControllerComparisonRow struct {
	Method       string  `json:"method"`
	Key          string  `json:"key"`
	PredictedRPS float64 `json:"predicted_rps"`
	MAE          float64 `json:"mae"`
	RMSE         float64 `json:"rmse"`
	R2           float64 `json:"r2"`
	Active       bool    `json:"active"`
}

// NoveltyInfo describes the research contribution shown on the dashboard.
type NoveltyInfo struct {
	Title       string   `json:"title"`
	Components  []string `json:"components"`
	Objectives  []string `json:"objectives"`
	Controllers []string `json:"controllers"`
}
