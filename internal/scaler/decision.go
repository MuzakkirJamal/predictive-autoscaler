package scaler

import "github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"

type DecisionEngine struct {
	targetRPS            float64
	minReplicas          int32
	maxReplicas          int32
	hybridMode           bool
	hybridFeedbackWeight float64
}

func NewDecisionEngine(targetRPS float64, min, max int32) *DecisionEngine {
	return &DecisionEngine{
		targetRPS:   targetRPS,
		minReplicas: min,
		maxReplicas: max,
	}
}

func NewHybridDecisionEngine(targetRPS float64, min, max int32, feedbackWeight float64) *DecisionEngine {
	return &DecisionEngine{
		targetRPS:            targetRPS,
		minReplicas:          min,
		maxReplicas:          max,
		hybridMode:           true,
		hybridFeedbackWeight: feedbackWeight,
	}
}

func (d *DecisionEngine) CalculateDesiredReplicasWithRPS(currentReplicas int32, rps float64) int32 {
	if rps <= 0 {
		return currentReplicas
	}
	desired := int32(rps / d.targetRPS)
	if desired < 1 {
		desired = 1
	}
	return d.clamp(desired)
}

// CalculateHybridReplicas combines predictive forecast with reactive feedback correction.
// effectiveRPS = predictedRPS + feedbackWeight * (currentRPS - predictedRPS)
func (d *DecisionEngine) CalculateHybridReplicas(currentReplicas int32, currentRPS, predictedRPS float64) int32 {
	if !d.hybridMode {
		return d.CalculateDesiredReplicasWithRPS(currentReplicas, predictedRPS)
	}
	effectiveRPS := predictedRPS + d.hybridFeedbackWeight*(currentRPS-predictedRPS)
	if effectiveRPS <= 0 {
		return currentReplicas
	}
	desired := int32(effectiveRPS / d.targetRPS)
	if desired < 1 {
		desired = 1
	}
	return d.clamp(desired)
}

func (d *DecisionEngine) CalculateDesiredReplicas(currentReplicas int32, metrics []models.MetricPoint) int32 {
	if len(metrics) == 0 {
		return currentReplicas
	}
	return d.CalculateDesiredReplicasWithRPS(currentReplicas, metrics[len(metrics)-1].RPS)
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
