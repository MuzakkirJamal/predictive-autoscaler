package predictor

import "github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"

// ControllerPredictors returns the five paper comparison controllers.
func ControllerPredictors(window int) map[string]Predictor {
	return map[string]Predictor{
		"hpa":             &ReactivePredictor{},
		"arima":           NewARIMAPredictor(1, 0, 1),
		"holt_winters":    NewHoltWintersPredictor(0.3, 0.1, 0.1, 0),
		"adaptive_window": NewAdaptiveWindowPredictor(3, 10, 0.15, 0.8, 0.05),
	}
}

// CompareControllers evaluates all paper controllers on current history.
func CompareControllers(history []float64, minTrain int, activeKey string) []models.ControllerComparisonRow {
	predictors := ControllerPredictors(5)
	// Adaptive hybrid uses adaptive window forecasting with hybrid scaling.
	predictors["adaptive_hybrid"] = NewAdaptiveWindowPredictor(3, 10, 0.15, 0.8, 0.05)

	labels := map[string]string{
		"hpa":             "HPA (Reactive)",
		"arima":           "ARIMA",
		"holt_winters":    "Holt-Winters",
		"adaptive_window": "Adaptive Window",
		"adaptive_hybrid": "Adaptive Hybrid Controller",
	}

	order := []string{"hpa", "arima", "holt_winters", "adaptive_window", "adaptive_hybrid"}
	rows := make([]models.ControllerComparisonRow, 0, len(order))

	for _, key := range order {
		p := predictors[key]
		metrics := Evaluate(p, history, minTrain)
		predicted := p.PredictNext(history)
		rows = append(rows, models.ControllerComparisonRow{
			Method:       labels[key],
			Key:          key,
			PredictedRPS: predicted,
			MAE:          metrics.MAE,
			RMSE:         metrics.RMSE,
			R2:           metrics.R2,
			Active:       key == activeKey,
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
		return "hpa"
	case "arima":
		return "arima"
	case "holt_winters", "hw":
		return "holt_winters"
	case "adaptive_window", "adaptive":
		return "adaptive_window"
	default:
		return "adaptive_window"
	}
}
