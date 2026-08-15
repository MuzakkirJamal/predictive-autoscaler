package experiment

import (
	"math"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

const defaultWattsPerReplica = 5.0

// ComputeMetrics derives paper experiment metrics from recorded
// snapshots and actual Kubernetes scale events.
func ComputeMetrics(
	snapshots []models.ExperimentSnapshot,
	events []models.ScaleEvent,
	replicaHours,
	costPerHour,
	wattsPerReplica float64,
) models.ExperimentMetrics {
	if len(snapshots) == 0 {
		return models.ExperimentMetrics{}
	}

	if wattsPerReplica <= 0 {
		wattsPerReplica = defaultWattsPerReplica
	}

	if costPerHour < 0 {
		costPerHour = 0
	}

	var p99Sum float64
	var p99Max float64
	var p99Current float64

	for i, s := range snapshots {
		p99Sum += s.LatencyP99

		if s.LatencyP99 > p99Max {
			p99Max = s.LatencyP99
		}

		if i == len(snapshots)-1 {
			p99Current = s.LatencyP99
		}
	}

	duration := snapshots[len(snapshots)-1].
		Timestamp.
		Sub(snapshots[0].Timestamp).
		Seconds()

	if duration < 0 {
		duration = 0
	}

	energyKWh :=
		replicaHours *
			wattsPerReplica /
			1000.0

	return models.ExperimentMetrics{
		P99LatencyAvg:     p99Sum / float64(len(snapshots)),
		P99LatencyMax:     p99Max,
		P99LatencyCurrent: p99Current,
		EnergyKWh:         energyKWh,
		EstimatedCostUSD:  replicaHours * costPerHour,
		ScaleOscillations: countOscillations(events),
		RecoveryTimeSec:   computeRecoveryTime(snapshots, events),
		ScaleEvents:       len(events),
		DurationSec:       duration,
		SampleCount:       len(snapshots),
		ReplicaHours:      replicaHours,
	}
}

func countOscillations(
	events []models.ScaleEvent,
) int {
	if len(events) < 2 {
		return 0
	}

	oscillations := 0

	for i := 1; i < len(events); i++ {
		prevDir :=
			events[i-1].ToReplicas -
				events[i-1].FromReplicas

		currDir :=
			events[i].ToReplicas -
				events[i].FromReplicas

		if prevDir != 0 &&
			currDir != 0 &&
			prevDir != currDir {

			oscillations++
		}
	}

	return oscillations
}

// computeRecoveryTime estimates how long it takes the system
// to recover from latency degradation following an actual
// scaling event.
//
// For each real scale event, a local pre-event latency baseline
// is computed from up to three preceding snapshots. Recovery
// requires latency to return to <=110% of that local baseline
// after having exceeded 150%.
func computeRecoveryTime(
	snapshots []models.ExperimentSnapshot,
	events []models.ScaleEvent,
) float64 {
	if len(snapshots) < 4 ||
		len(events) == 0 {
		return 0
	}

	var totalRecovery float64
	var recoveryCount int

	for _, event := range events {
		eventTime := event.Timestamp

		if eventTime.IsZero() {
			continue
		}

		// Find the first snapshot at or after the scale event.
		startIndex := -1

		for i, snapshot := range snapshots {
			if !snapshot.Timestamp.Before(eventTime) {
				startIndex = i
				break
			}
		}

		if startIndex < 0 {
			continue
		}

		// Build a local baseline from up to three snapshots
		// immediately before the scale event.
		baselineStart := startIndex - 3
		if baselineStart < 0 {
			baselineStart = 0
		}

		if baselineStart >= startIndex {
			continue
		}

		var baselineSum float64
		baselineCount := 0

		for i := baselineStart; i < startIndex; i++ {
			value := snapshots[i].LatencyP99

			if value > 0 {
				baselineSum += value
				baselineCount++
			}
		}

		if baselineCount == 0 {
			continue
		}

		baseline :=
			baselineSum /
				float64(baselineCount)

		if baseline <= 0 {
			continue
		}

		spikeThreshold := baseline * 1.5
		recoveryThreshold := baseline * 1.1

		spikeTime := time.Time{}

		for i := startIndex; i < len(snapshots); i++ {
			snapshot := snapshots[i]

			if snapshot.LatencyP99 >= spikeThreshold {
				if spikeTime.IsZero() {
					spikeTime = snapshot.Timestamp
				}
				continue
			}

			if !spikeTime.IsZero() &&
				snapshot.LatencyP99 <= recoveryThreshold {

				recovery :=
					snapshot.Timestamp.
						Sub(spikeTime).
						Seconds()

				if recovery >= 0 {
					totalRecovery += recovery
					recoveryCount++
				}

				break
			}
		}
	}

	if recoveryCount == 0 {
		return 0
	}

	return totalRecovery /
		float64(recoveryCount)
}

// NoveltyStatement returns the research novelty definition
// for the dashboard.
//
// The primary contribution is the hybrid predictive-reactive
// control strategy. Adaptive Window forecasting is the
// forecasting component used by the proposed controller.
func NoveltyStatement() models.NoveltyInfo {
	return models.NoveltyInfo{
		Title: "Adaptive Hybrid Predictive-Reactive Autoscaling for Cloud-Native Systems",

		Components: []string{
			"Adaptive Window Forecasting",
			"Hybrid Predictive-Reactive Controller",
			"Latency, Energy, Cost, and Stability Evaluation",
		},

		Objectives: []string{
			"P99 latency",
			"Energy consumption",
			"Cloud cost",
			"Scaling stability",
			"Recovery time",
		},

		Controllers: []string{
			"Reactive Baseline",
			"ARIMA",
			"Holt-Winters",
			"Adaptive Window",
			"Adaptive Hybrid Controller",
		},
	}
}

// ControllerDisplayName maps runtime configuration
// to paper/controller labels.
func ControllerDisplayName(
	predictorMode string,
	hybridMode bool,
) string {
	if hybridMode {
		return "Adaptive Hybrid Controller"
	}

	switch predictorMode {
	case "reactive", "hpa":
		return "Reactive Baseline"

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
func RoundMetric(
	v float64,
	places int,
) float64 {
	p := math.Pow(
		10,
		float64(places),
	)

	return math.Round(v*p) / p
}
