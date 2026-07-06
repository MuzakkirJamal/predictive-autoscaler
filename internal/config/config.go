package config

import (
	"os"
	"strconv"
	"time"
)

// Scaler holds runtime configuration for the scaler service.
type Scaler struct {
	CollectionInterval   time.Duration
	ScalingInterval      time.Duration
	TargetRPS            float64
	MinReplicas          int32
	MaxReplicas          int32
	PredictorMode        string
	WindowSize           int
	PredictionHorizon    int
	HybridMode           bool
	HybridFeedbackWeight float64
	DeploymentName       string
	Namespace            string
	HistorySize          int
	ScaleCooldown        time.Duration
	CostPerReplicaHour   float64
	WattsPerReplica      float64
	ExperimentLogPath    string
}

func LoadScaler() Scaler {
	return Scaler{
		CollectionInterval:   envDuration("COLLECTION_INTERVAL", 5*time.Second),
		ScalingInterval:      envDuration("SCALING_INTERVAL", 10*time.Second),
		TargetRPS:            envFloat("TARGET_RPS_PER_REPLICA", 10.0),
		MinReplicas:          int32(envInt("MIN_REPLICAS", 1)),
		MaxReplicas:          int32(envInt("MAX_REPLICAS", 10)),
		PredictorMode:        envString("PREDICTOR_MODE", "adaptive_window"),
		WindowSize:           envInt("WINDOW_SIZE", 5),
		PredictionHorizon:    envInt("PREDICTION_HORIZON", 1),
		HybridMode:           envBool("HYBRID_MODE", false),
		HybridFeedbackWeight: envFloat("HYBRID_FEEDBACK_WEIGHT", 0.3),
		DeploymentName:       envString("DEPLOYMENT_NAME", "demo-app"),
		Namespace:            envString("NAMESPACE", "default"),
		HistorySize:          envInt("HISTORY_SIZE", 60),
		ScaleCooldown:        envDuration("SCALE_COOLDOWN", 30*time.Second),
		CostPerReplicaHour:   envFloat("COST_PER_REPLICA_HOUR", 0.05),
		WattsPerReplica:      envFloat("WATTS_PER_REPLICA", 5.0),
		ExperimentLogPath:    envString("EXPERIMENT_LOG_PATH", "/tmp/experiment.jsonl"),
	}
}

func envString(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func envInt(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return defaultVal
}

func envFloat(key string, defaultVal float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return defaultVal
}

func envBool(key string, defaultVal bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return defaultVal
}

func envDuration(key string, defaultVal time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return defaultVal
}
