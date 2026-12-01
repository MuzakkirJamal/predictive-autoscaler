package config

import (
	"math"
	"os"
	"strconv"
	"time"
)

const (
	minimumInt32 = -1 << 31
	maximumInt32 = 1<<31 - 1
)

// Scaler holds runtime configuration for the scaler service.
type Scaler struct {
	CollectionInterval          time.Duration
	ScalingInterval             time.Duration
	TargetRPS                   float64
	MinReplicas                 int32
	MaxReplicas                 int32
	PredictorMode               string
	WindowSize                  int
	PredictionHorizon           int
	HybridMode                  bool
	HybridFeedbackWeight        float64
	DeploymentName              string
	Namespace                   string
	HistorySize                 int
	ScaleCooldown               time.Duration
	CostPerReplicaHour          float64
	WattsPerReplica             float64
	ExperimentLogPath           string
	ExperimentRunID             string
	WorkloadTrace               string
	TraceSeed                   string
	LoadGeneratorLogPath        string
	ExperimentWarmupSec         int
	InitialReplicas             int32
	WorkloadStepDurationSec     int
	LoadGeneratorConcurrency    int
	LoadGeneratorQueueSize      int
	LoadGeneratorRequestTimeout time.Duration
}

func LoadScaler() Scaler {
	cfg := Scaler{
		CollectionInterval: envDuration(
			"COLLECTION_INTERVAL",
			5*time.Second,
		),

		ScalingInterval: envDuration(
			"SCALING_INTERVAL",
			10*time.Second,
		),

		// This represents the estimated sustainable RPS capacity
		// of one replica under the experiment's target operating
		// condition. It must be calibrated experimentally.
		TargetRPS: envFloat(
			"TARGET_RPS_PER_REPLICA",
			10.0,
		),

		MinReplicas: envInt32("MIN_REPLICAS", 1),

		MaxReplicas: envInt32("MAX_REPLICAS", 0),

		PredictorMode: envString(
			"PREDICTOR_MODE",
			"adaptive_window",
		),

		WindowSize: envInt(
			"WINDOW_SIZE",
			5,
		),

		PredictionHorizon: envInt(
			"PREDICTION_HORIZON",
			2,
		),

		HybridMode: envBool(
			"HYBRID_MODE",
			false,
		),

		HybridFeedbackWeight: envFloat(
			"HYBRID_FEEDBACK_WEIGHT",
			0.3,
		),

		DeploymentName: envString(
			"DEPLOYMENT_NAME",
			"demo-app",
		),

		Namespace: envString(
			"NAMESPACE",
			"default",
		),

		HistorySize: envInt(
			"HISTORY_SIZE",
			60,
		),

		ScaleCooldown: envDuration(
			"SCALE_COOLDOWN",
			30*time.Second,
		),

		CostPerReplicaHour: envFloat(
			"COST_PER_REPLICA_HOUR",
			0.05,
		),

		WattsPerReplica: envFloat(
			"WATTS_PER_REPLICA",
			5.0,
		),

		ExperimentLogPath: envString(
			"EXPERIMENT_LOG_PATH",
			"/var/lib/predictive-autoscaler/experiment.jsonl",
		),

		ExperimentRunID: envString(
			"EXPERIMENT_RUN_ID",
			"",
		),

		WorkloadTrace: envString(
			"WORKLOAD_TRACE",
			"unspecified",
		),

		TraceSeed: envString(
			"TRACE_SEED",
			"",
		),

		LoadGeneratorLogPath: envString(
			"LOADGEN_LOG_PATH",
			"",
		),

		ExperimentWarmupSec: envInt(
			"EXPERIMENT_WARMUP_SECONDS",
			0,
		),

		InitialReplicas: envInt32("INITIAL_REPLICAS", 2),

		WorkloadStepDurationSec: envInt("INTERVAL_SEC", 5),

		LoadGeneratorConcurrency: envInt("CONCURRENCY", 32),

		LoadGeneratorQueueSize: envInt("REQUEST_QUEUE_SIZE", 64),

		LoadGeneratorRequestTimeout: envDuration("REQUEST_TIMEOUT", 10*time.Second),
	}

	return normalize(cfg)
}

func normalize(cfg Scaler) Scaler {
	if cfg.CollectionInterval <= 0 {
		cfg.CollectionInterval = 5 * time.Second
	}

	if cfg.ScalingInterval <= 0 {
		cfg.ScalingInterval = 10 * time.Second
	}

	if math.IsNaN(cfg.TargetRPS) || math.IsInf(cfg.TargetRPS, 0) || cfg.TargetRPS <= 0 {
		cfg.TargetRPS = 1.0
	}

	if cfg.MinReplicas < 1 {
		cfg.MinReplicas = 1
	}

	if cfg.MaxReplicas < 0 {
		cfg.MaxReplicas = 0
	}
	if cfg.MaxReplicas > 0 && cfg.MaxReplicas < cfg.MinReplicas {
		cfg.MaxReplicas = cfg.MinReplicas
	}

	if cfg.WindowSize < 2 {
		cfg.WindowSize = 2
	}

	if cfg.PredictionHorizon < 1 {
		cfg.PredictionHorizon = 1
	}

	if cfg.HistorySize < cfg.WindowSize {
		cfg.HistorySize = cfg.WindowSize
	}

	if cfg.ExperimentWarmupSec < 0 {
		cfg.ExperimentWarmupSec = 0
	}
	if cfg.InitialReplicas < 1 {
		cfg.InitialReplicas = cfg.MinReplicas
	}
	if cfg.WorkloadStepDurationSec < 1 {
		cfg.WorkloadStepDurationSec = 5
	}
	if cfg.LoadGeneratorConcurrency < 1 {
		cfg.LoadGeneratorConcurrency = 32
	}
	if cfg.LoadGeneratorQueueSize < 1 {
		cfg.LoadGeneratorQueueSize = cfg.LoadGeneratorConcurrency * 2
	}
	if cfg.LoadGeneratorRequestTimeout <= 0 {
		cfg.LoadGeneratorRequestTimeout = 10 * time.Second
	}

	if math.IsNaN(cfg.HybridFeedbackWeight) || math.IsInf(cfg.HybridFeedbackWeight, 0) {
		cfg.HybridFeedbackWeight = 0.3
	} else if cfg.HybridFeedbackWeight < 0 {
		cfg.HybridFeedbackWeight = 0
	}

	if cfg.HybridFeedbackWeight > 1 {
		cfg.HybridFeedbackWeight = 1
	}

	if cfg.ScaleCooldown < 0 {
		cfg.ScaleCooldown = 0
	}

	if math.IsNaN(cfg.CostPerReplicaHour) || math.IsInf(cfg.CostPerReplicaHour, 0) || cfg.CostPerReplicaHour < 0 {
		cfg.CostPerReplicaHour = 0
	}

	if math.IsNaN(cfg.WattsPerReplica) || math.IsInf(cfg.WattsPerReplica, 0) || cfg.WattsPerReplica < 0 {
		cfg.WattsPerReplica = 0
	}

	return cfg
}

func envString(
	key,
	defaultVal string,
) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return defaultVal
}

func envInt(
	key string,
	defaultVal int,
) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}

	return defaultVal
}

func envInt32(key string, defaultVal int32) int32 {
	if value := os.Getenv(key); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err == nil {
			if parsed > int64(maximumInt32) {
				return maximumInt32
			}
			if parsed < int64(minimumInt32) {
				return minimumInt32
			}
			return int32(parsed)
		}
	}
	return defaultVal
}

func envFloat(
	key string,
	defaultVal float64,
) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f
		}
	}

	return defaultVal
}

func envBool(
	key string,
	defaultVal bool,
) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}

	return defaultVal
}

func envDuration(
	key string,
	defaultVal time.Duration,
) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}

	return defaultVal
}
