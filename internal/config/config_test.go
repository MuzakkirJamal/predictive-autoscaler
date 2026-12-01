package config

import (
	"math"
	"testing"
)

func TestLoadScalerSafelyParsesReplicaLimitsAndFiniteFloats(t *testing.T) {
	t.Setenv("MAX_REPLICAS", "2147483648")
	t.Setenv("MIN_REPLICAS", "1")
	t.Setenv("TARGET_RPS_PER_REPLICA", "NaN")
	t.Setenv("HYBRID_FEEDBACK_WEIGHT", "+Inf")

	cfg := LoadScaler()
	if cfg.MaxReplicas != maximumInt32 {
		t.Fatalf("oversized max replicas = %d, want %d", cfg.MaxReplicas, maximumInt32)
	}
	if cfg.TargetRPS != 10 {
		t.Fatalf("non-finite target RPS = %v, want default 10", cfg.TargetRPS)
	}
	if cfg.HybridFeedbackWeight != 0.3 {
		t.Fatalf("non-finite hybrid feedback weight = %v, want default 0.3", cfg.HybridFeedbackWeight)
	}

	t.Setenv("MAX_REPLICAS", "not-an-integer")
	t.Setenv("TARGET_RPS_PER_REPLICA", "5")
	t.Setenv("HYBRID_FEEDBACK_WEIGHT", "0.5")
	cfg = LoadScaler()
	if cfg.MaxReplicas != 0 {
		t.Fatalf("invalid max replicas = %d, want unbounded default 0", cfg.MaxReplicas)
	}
	if math.IsNaN(cfg.TargetRPS) || math.IsInf(cfg.TargetRPS, 0) {
		t.Fatalf("target RPS should remain finite, got %v", cfg.TargetRPS)
	}
}
