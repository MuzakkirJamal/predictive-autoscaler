package experiment

import (
	"math"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

const defaultWattsPerReplica = 5.0

// ComputeMetrics derives paper experiment metrics from recorded snapshots and scale events.
func ComputeMetrics(snapshots []models.ExperimentSnapshot, events []models.ScaleEvent, replicaHours, costPerHour, wattsPerReplica float64) models.ExperimentMetrics {
	if len(snapshots) == 0 {
		return models.ExperimentMetrics{}
	}
	if wattsPerReplica <= 0 {
		wattsPerReplica = defaultWattsPerReplica
	}

	var p99Sum, p99Max, p99Current float64
	for i, s := range snapshots {
		p99Sum += s.LatencyP99
		if s.LatencyP99 > p99Max {
			p99Max = s.LatencyP99
		}
		if i == len(snapshots)-1 {
			p99Current = s.LatencyP99
		}
	}

	duration := snapshots[len(snapshots)-1].Timestamp.Sub(snapshots[0].Timestamp).Seconds()
	if duration < 0 {
		duration = 0
	}

	energyKWh := replicaHours * wattsPerReplica / 1000.0

	return models.ExperimentMetrics{
		P99LatencyAvg:     p99Sum / float64(len(snapshots)),
		P99LatencyMax:     p99Max,
		P99LatencyCurrent: p99Current,
		EnergyKWh:         energyKWh,
		EstimatedCostUSD:  replicaHours * costPerHour,
		ScaleOscillations: countOscillations(events),
		RecoveryTimeSec:   computeRecoveryTime(snapshots),
		ScaleEvents:       len(events),
		DurationSec:       duration,
		SampleCount:       len(snapshots),
		ReplicaHours:      replicaHours,
	}
}

func countOscillations(events []models.ScaleEvent) int {
	if len(events) < 2 {
		return 0
	}
	oscillations := 0
	for i := 1; i < len(events); i++ {
		prevDir := events[i-1].ToReplicas - events[i-1].FromReplicas
		currDir := events[i].ToReplicas - events[i].FromReplicas
		if prevDir != 0 && currDir != 0 && prevDir != currDir {
			oscillations++
		}
	}
	return oscillations
}

func computeRecoveryTime(snapshots []models.ExperimentSnapshot) float64 {
	if len(snapshots) < 5 {
		return 0
	}

	baselineN := len(snapshots) / 5
	if baselineN < 3 {
		baselineN = 3
	}
	var baselineSum float64
	for i := 0; i < baselineN; i++ {
		baselineSum += snapshots[i].LatencyP99
	}
	baseline := baselineSum / float64(baselineN)
	if baseline <= 0 {
		return 0
	}

	spikeThreshold := baseline * 1.5
	recoveryThreshold := baseline * 1.1

	var spikeStart time.Time
	var totalRecovery float64
	var recoveryCount int

	for _, s := range snapshots {
		if s.LatencyP99 >= spikeThreshold {
			if spikeStart.IsZero() {
				spikeStart = s.Timestamp
			}
			continue
		}
		if !spikeStart.IsZero() && s.LatencyP99 <= recoveryThreshold {
			totalRecovery += s.Timestamp.Sub(spikeStart).Seconds()
			recoveryCount++
			spikeStart = time.Time{}
		}
	}

	if recoveryCount == 0 {
		return 0
	}
	return totalRecovery / float64(recoveryCount)
}

// NoveltyStatement returns the research novelty definition for the dashboard.
func NoveltyStatement() models.NoveltyInfo {
	return models.NoveltyInfo{
		Title: "Adaptive Hybrid Multi-Objective Predictive Autoscaling for Cloud-Native Systems",
		Components: []string{
			"Adaptive Window Forecasting",
			"Hybrid Predictive-Reactive Controller",
			"Latency-Cost-Energy Optimization",
		},
		Objectives: []string{
			"P99 latency",
			"Energy consumption",
			"Cloud cost",
			"Scaling oscillations",
			"Recovery time",
		},
		Controllers: []string{
			"HPA (Reactive)",
			"ARIMA",
			"Holt-Winters",
			"Adaptive Window",
			"Adaptive Hybrid Controller",
		},
	}
}

// ControllerDisplayName maps runtime config to paper controller label.
func ControllerDisplayName(predictorMode string, hybridMode bool) string {
	if hybridMode {
		return "Adaptive Hybrid Controller"
	}
	switch predictorMode {
	case "reactive", "hpa":
		return "HPA (Reactive)"
	case "arima":
		return "ARIMA"
	case "holt_winters", "hw":
		return "Holt-Winters"
	case "adaptive_window", "adaptive":
		return "Adaptive Window"
	default:
		return predictorMode
	}
}

// RoundMetric rounds a float for API responses.
func RoundMetric(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}
