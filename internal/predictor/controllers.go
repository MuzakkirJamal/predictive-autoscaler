package predictor

import "github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"

// ControllerPredictors returns the forecast models used by the comparison.
func ControllerPredictors() map[string]Predictor {
	return map[string]Predictor{
		"reactive":        &ReactivePredictor{},
		"arima":           NewARIMAPredictor(1, 0, 1),
		"holt_linear":     NewHoltWintersPredictor(0.3, 0.1, 0.1, 0),
		"adaptive_window": NewAdaptiveWindowPredictor(3, 10, 0.15, 0.8, 0.05),
	}
}

// CompareControllers compares forecast models at the runtime horizon. The
// hybrid row shares the Adaptive Window forecaster; it is not a scaling-outcome test.
func CompareControllers(history []float64, minTrain, horizon int, activeKey string) []models.ControllerComparisonRow {
	predictors := ControllerPredictors()
	// Adaptive hybrid uses adaptive window forecasting with hybrid scaling.
	predictors["adaptive_hybrid"] = NewAdaptiveWindowPredictor(3, 10, 0.15, 0.8, 0.05)

	labels := map[string]string{
		"reactive":        "Custom Reactive Baseline (last value)",
		"arima":           "ARIMA",
		"holt_linear":     "Holt Linear (non-seasonal)",
		"adaptive_window": "Adaptive Window",
		"adaptive_hybrid": "Adaptive Hybrid (shared Adaptive Window forecast)",
	}

	order := []string{"reactive", "arima", "holt_linear", "adaptive_window", "adaptive_hybrid"}
	rows := make([]models.ControllerComparisonRow, 0, len(order))

	for _, key := range order {
		p := predictors[key]
		metrics := EvaluateHorizon(p, history, minTrain, horizon)
		predicted := PredictHorizon(p, history, horizon)
		rows = append(rows, models.ControllerComparisonRow{
			Method:         labels[key],
			Key:            key,
			PredictedRPS:   predicted,
			MAE:            metrics.MAE,
			RMSE:           metrics.RMSE,
			R2:             metrics.R2,
			R2Defined:      metrics.R2Defined,
			SampleCount:    metrics.SampleCount,
			HorizonSamples: metrics.HorizonSample,
			Active:         key == activeKey,
		})
	}
	return rows
}

// ActiveControllerKey resolves the active controller key from runtime config.
func ActiveControllerKey(predictorMode string, hybridMode bool) string {
	if hybridMode {
		return "adaptive_hybrid"
	}
	switch predictorMode {
	case "reactive", "hpa":
		return "reactive"
	case "arima":
		return "arima"
	case "holt_winters", "hw":
		return "holt_linear"
	case "adaptive_window", "adaptive":
		return "adaptive_window"
	default:
		return "adaptive_window"
	}
}
