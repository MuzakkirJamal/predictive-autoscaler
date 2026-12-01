package scaler

import (
	"math"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

const maxKubernetesReplicas int32 = 1<<31 - 1

type DecisionEngine struct {
	targetRPS            float64
	minReplicas          int32
	maxReplicas          int32
	hybridMode           bool
	hybridFeedbackWeight float64
}

var DefaultHybridFeedbackWeights = []float64{0, 0.1, 0.3, 0.5, 0.7, 1.0}

// EffectiveHybridRPS blends a forecast with the current measurement according to
// the configured feedback coefficient λ. The resulting expression is:
//
//	R_eff = (1 - λ) * R_predicted + λ * R_current
func EffectiveHybridRPS(predictedRPS, currentRPS, feedbackWeight float64) float64 {
	if math.IsNaN(predictedRPS) || math.IsInf(predictedRPS, -1) || predictedRPS < 0 {
		predictedRPS = 0
	}
	if math.IsNaN(currentRPS) || math.IsInf(currentRPS, -1) || currentRPS < 0 {
		currentRPS = 0
	}
	if math.IsNaN(feedbackWeight) || math.IsInf(feedbackWeight, 0) {
		feedbackWeight = 0.3
	} else if feedbackWeight < 0 {
		feedbackWeight = 0
	}
	if feedbackWeight > 1 {
		feedbackWeight = 1
	}
	return (1-feedbackWeight)*predictedRPS + feedbackWeight*currentRPS
}

func NewDecisionEngine(targetRPS float64, min, max int32) *DecisionEngine {
	if math.IsNaN(targetRPS) || math.IsInf(targetRPS, 0) || targetRPS <= 0 {
		targetRPS = 1.0
	}

	if min < 1 {
		min = 1
	}

	if max <= 0 {
		max = maxKubernetesReplicas
	} else if max < min {
		max = min
	}

	return &DecisionEngine{
		targetRPS:   targetRPS,
		minReplicas: min,
		maxReplicas: max,
	}
}

func NewHybridDecisionEngine(
	targetRPS float64,
	min, max int32,
	feedbackWeight float64,
) *DecisionEngine {
	if math.IsNaN(targetRPS) || math.IsInf(targetRPS, 0) || targetRPS <= 0 {
		targetRPS = 1.0
	}

	if min < 1 {
		min = 1
	}

	if max <= 0 {
		max = maxKubernetesReplicas
	} else if max < min {
		max = min
	}

	// Feedback weight must remain in [0,1].
	// 0.0 = purely predictive
	// 1.0 = purely reactive
	if math.IsNaN(feedbackWeight) || math.IsInf(feedbackWeight, 0) {
		feedbackWeight = 0.3
	} else if feedbackWeight < 0 {
		feedbackWeight = 0
	}
	if feedbackWeight > 1 {
		feedbackWeight = 1
	}

	return &DecisionEngine{
		targetRPS:            targetRPS,
		minReplicas:          min,
		maxReplicas:          max,
		hybridMode:           true,
		hybridFeedbackWeight: feedbackWeight,
	}
}

// CalculateDesiredReplicasWithRPS converts a workload value into a
// bounded replica target.
func (d *DecisionEngine) CalculateDesiredReplicasWithRPS(
	currentReplicas int32,
	rps float64,
) int32 {
	_ = currentReplicas

	// A negative workload prediction is physically meaningless.
	if math.IsNaN(rps) || math.IsInf(rps, -1) || rps < 0 {
		rps = 0
	}
	if math.IsInf(rps, 1) {
		return d.maxReplicas
	}

	// For zero workload, move toward the configured minimum.
	if rps == 0 {
		return d.minReplicas
	}

	// Use ceiling rather than truncation so the calculated capacity
	// does not undershoot the required workload.
	replicas := math.Ceil(rps / d.targetRPS)
	if replicas >= float64(d.maxReplicas) {
		return d.maxReplicas
	}
	if replicas <= float64(d.minReplicas) {
		return d.minReplicas
	}
	desired := int32(replicas)

	return d.clamp(desired)
}

// CalculateHybridReplicas combines predictive forecasting with
// reactive feedback correction.
//
// The hybrid law is implemented as a tunable convex blend between the forecast
// and the current measurement:
//
//	effectiveRPS = (1 - λ) * predictedRPS + λ * currentRPS
//
// where λ is the hybridFeedbackWeight. This gives λ = 0 for a pure predictive
// controller (Adaptive Window), λ = 1 for a purely reactive current-measurement
// baseline, and the default configuration uses λ = 0.3.
func (d *DecisionEngine) CalculateHybridReplicas(
	currentReplicas int32,
	currentRPS,
	predictedRPS float64,
) int32 {
	if !d.hybridMode {
		return d.CalculateDesiredReplicasWithRPS(
			currentReplicas,
			predictedRPS,
		)
	}

	// Physical constraint.
	if currentRPS < 0 {
		currentRPS = 0
	}

	if predictedRPS < 0 {
		predictedRPS = 0
	}

	effectiveRPS :=
		EffectiveHybridRPS(
			predictedRPS,
			currentRPS,
			d.hybridFeedbackWeight,
		)

	if effectiveRPS < 0 {
		effectiveRPS = 0
	}

	return d.CalculateDesiredReplicasWithRPS(
		currentReplicas,
		effectiveRPS,
	)
}

func (d *DecisionEngine) CalculateDesiredReplicas(
	currentReplicas int32,
	metrics []models.MetricPoint,
) int32 {
	if len(metrics) == 0 {
		return currentReplicas
	}

	return d.CalculateDesiredReplicasWithRPS(
		currentReplicas,
		metrics[len(metrics)-1].RPS,
	)
}

func (d *DecisionEngine) clamp(desired int32) int32 {
	if desired < d.minReplicas {
		desired = d.minReplicas
	}

	if desired > d.maxReplicas {
		desired = d.maxReplicas
	}

	return desired
}
