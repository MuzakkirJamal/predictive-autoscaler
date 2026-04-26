package scaler

import "github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"

type DecisionEngine struct {
	targetRPS   float64
	minReplicas int32
	maxReplicas int32
}

func NewDecisionEngine(targetRPS float64, min, max int32) *DecisionEngine {
	return &DecisionEngine{
		targetRPS:   targetRPS,
		minReplicas: min,
		maxReplicas: max,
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
	if desired < d.minReplicas {
		desired = d.minReplicas
	}
	if desired > d.maxReplicas {
		desired = d.maxReplicas
	}
	return desired
}

func (d *DecisionEngine) CalculateDesiredReplicas(currentReplicas int32, metrics []models.MetricPoint) int32 {
	if len(metrics) == 0 {
		return currentReplicas
	}
	latest := metrics[len(metrics)-1]
	currentRPS := latest.RPS
	if currentRPS <= 0 {
		return currentReplicas
	}
	desired := int32(currentRPS / d.targetRPS)
	if currentRPS > 0 && desired < 1 {
		desired = 1
	}
	if desired < d.minReplicas {
		desired = d.minReplicas
	}
	if desired > d.maxReplicas {
		desired = d.maxReplicas
	}
	return desired
}
