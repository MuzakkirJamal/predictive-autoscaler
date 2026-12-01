package experiment

import (
	"testing"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

func TestComputeMetricsExcludesIncompleteWindows(t *testing.T) {
	start := time.Now().UTC()
	snapshots := []models.ExperimentSnapshot{
		{Timestamp: start, LatencyP99: 10, WindowComplete: true},
		{Timestamp: start.Add(5 * time.Second), LatencyP99: 1000, WindowComplete: false},
		{Timestamp: start.Add(10 * time.Second), LatencyP99: 30, WindowComplete: true},
	}
	metrics := ComputeMetrics(snapshots, nil, 2, 0.05, 5)
	if metrics.P99LatencyAvg != 20 || metrics.P99LatencyMax != 30 {
		t.Fatalf("P99 metrics included incomplete sample: %+v", metrics)
	}
	if metrics.SampleCount != 2 || metrics.IncompleteSampleCount != 1 {
		t.Fatalf("sample accounting incorrect: %+v", metrics)
	}
	if metrics.DurationSec != 10 {
		t.Fatalf("complete-sample duration = %v, want 10s", metrics.DurationSec)
	}
}

func TestComputeMetricsReportsNoCompleteWindows(t *testing.T) {
	metrics := ComputeMetrics([]models.ExperimentSnapshot{
		{Timestamp: time.Now(), WindowComplete: false},
	}, nil, 1.5, 0.05, 5)
	if metrics.SampleCount != 0 || metrics.IncompleteSampleCount != 1 || metrics.P99LatencyAvg != 0 {
		t.Fatalf("incomplete-only run should not produce performance metrics: %+v", metrics)
	}
	if metrics.EnergyKWh != 0.0075 {
		t.Fatalf("energy estimate = %v, want 0.0075 kWh", metrics.EnergyKWh)
	}
}

func TestComputeMetricsRequiresSustainedLatencyRecovery(t *testing.T) {
	start := time.Now().UTC()
	snapshots := []models.ExperimentSnapshot{
		{Timestamp: start, LatencyP99: 100, WindowComplete: true},
		{Timestamp: start.Add(5 * time.Second), LatencyP99: 100, WindowComplete: true},
		{Timestamp: start.Add(10 * time.Second), LatencyP99: 160, WindowComplete: true},
		{Timestamp: start.Add(15 * time.Second), LatencyP99: 108, WindowComplete: true},
		{Timestamp: start.Add(20 * time.Second), LatencyP99: 105, WindowComplete: true},
	}
	events := []models.ScaleEvent{{
		Timestamp: start.Add(10 * time.Second), FromReplicas: 2, ToReplicas: 3,
		Outcome: "executed",
	}}
	metrics := ComputeMetrics(snapshots, events, 0, 0.05, 5)
	if metrics.RecoveryMeasurementCount != 1 || metrics.RecoveryTimeSec != 5 {
		t.Fatalf("sustained recovery measurement incorrect: %+v", metrics)
	}

	snapshots[4].LatencyP99 = 120
	metrics = ComputeMetrics(snapshots, events, 0, 0.05, 5)
	if metrics.RecoveryMeasurementCount != 0 || metrics.RecoveryTimeSec != 0 {
		t.Fatalf("single in-threshold sample must not count as recovery: %+v", metrics)
	}
}
