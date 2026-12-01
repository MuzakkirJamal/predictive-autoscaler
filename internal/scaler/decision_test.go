package scaler

import (
	"math"
	"testing"
)

func TestEffectiveHybridRPS(t *testing.T) {
	predicted := 100.0
	current := 120.0

	if got := EffectiveHybridRPS(predicted, current, 0); got != predicted {
		t.Fatalf("λ=0 should equal forecast: got %.2f, want %.2f", got, predicted)
	}

	if got := EffectiveHybridRPS(predicted, current, 1); got != current {
		t.Fatalf("λ=1 should equal current measurement: got %.2f, want %.2f", got, current)
	}

	if got := EffectiveHybridRPS(predicted, current, 0.3); got != 106.0 {
		t.Fatalf("λ=0.3 should blend forecast and current measurement: got %.2f, want %.2f", got, 106.0)
	}
}

func TestDefaultHybridFeedbackWeights(t *testing.T) {
	weights := DefaultHybridFeedbackWeights
	if len(weights) != 6 {
		t.Fatalf("expected 6 sensitivity weights, got %d", len(weights))
	}
	if weights[0] != 0 || weights[1] != 0.1 || weights[2] != 0.3 || weights[3] != 0.5 || weights[4] != 0.7 || weights[5] != 1.0 {
		t.Fatalf("unexpected sensitivity weights: %#v", weights)
	}
}

func TestDecisionEngineDoesNotApplyTenReplicaCeiling(t *testing.T) {
	engine := NewDecisionEngine(10, 1, 0)
	if got := engine.CalculateDesiredReplicasWithRPS(1, 125); got != 13 {
		t.Fatalf("unbounded decision for 125 RPS = %d replicas, want 13", got)
	}
	if got := engine.CalculateDesiredReplicasWithRPS(1, 1000); got != 100 {
		t.Fatalf("unbounded decision for 1000 RPS = %d replicas, want 100", got)
	}
}

func TestDecisionEngineSaturatesAtKubernetesReplicaIntegerLimit(t *testing.T) {
	engine := NewDecisionEngine(0.000001, 1, 0)
	if got := engine.CalculateDesiredReplicasWithRPS(1, 1e300); got != maxKubernetesReplicas {
		t.Fatalf("extreme workload = %d replicas, want safe int32 ceiling %d", got, maxKubernetesReplicas)
	}
}

func TestDecisionEngineHandlesNonFiniteInputs(t *testing.T) {
	engine := NewDecisionEngine(10, 1, 0)
	if got := engine.CalculateDesiredReplicasWithRPS(1, math.NaN()); got != 1 {
		t.Fatalf("NaN workload = %d replicas, want minimum 1", got)
	}
	if got := engine.CalculateDesiredReplicasWithRPS(1, math.Inf(1)); got != maxKubernetesReplicas {
		t.Fatalf("positive infinite workload = %d replicas, want int32 maximum", got)
	}
	if got := NewDecisionEngine(math.NaN(), 1, 0).targetRPS; got != 1 {
		t.Fatalf("NaN target capacity = %v, want safe default 1", got)
	}
}
