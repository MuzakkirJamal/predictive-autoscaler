package scaler

import (
	"math"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

type DecisionEngine struct {
	targetRPS            float64
	minReplicas          int32
	maxReplicas          int32
	hybridMode           bool
	hybridFeedbackWeight float64
}

func NewDecisionEngine(targetRPS float64, min, max int32) *DecisionEngine {
	if targetRPS <= 0 {
		targetRPS = 1.0
	}

	if min < 1 {
		min = 1
	}

	if max < min {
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
	if targetRPS <= 0 {
		targetRPS = 1.0
	}

	if min < 1 {
		min = 1
	}

	if max < min {
		max = min
	}

	// Feedback weight must remain in [0,1].
	// 0.0 = purely predictive
	// 1.0 = purely reactive
	if feedbackWeight < 0 {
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
	if rps < 0 {
		rps = 0
	}

	// For zero workload, move toward the configured minimum.
	if rps == 0 {
		return d.minReplicas
	}

	// Use ceiling rather than truncation so the calculated capacity
	// does not undershoot the required workload.
	desired := int32(math.Ceil(rps / d.targetRPS))

	return d.clamp(desired)
}

// CalculateHybridReplicas combines predictive forecasting with
// reactive feedback correction.
//
// effectiveRPS = predictedRPS +
//
//	feedbackWeight * (currentRPS - predictedRPS)
//
// Equivalently:
//
// effectiveRPS = (1-w)*predictedRPS + w*currentRPS
//
// With w=0.30:
// effectiveRPS = 0.70*predictedRPS + 0.30*currentRPS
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
		predictedRPS +
			d.hybridFeedbackWeight*(currentRPS-predictedRPS)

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
