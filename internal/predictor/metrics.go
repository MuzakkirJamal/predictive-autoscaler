package predictor

import "math"

// ForecastMetrics holds backtesting accuracy statistics.
type ForecastMetrics struct {
	MAE           float64 `json:"mae"`
	RMSE          float64 `json:"rmse"`
	R2            float64 `json:"r2"`
	R2Defined     bool    `json:"r2_defined"`
	SampleCount   int     `json:"sample_count"`
	HorizonSample int     `json:"horizon_samples"`
}

// Evaluate performs one-step-ahead backtesting on history using the given predictor.
func Evaluate(p Predictor, history []float64, minTrain int) ForecastMetrics {
	return EvaluateHorizon(p, history, minTrain, 1)
}

// EvaluateHorizon evaluates predictions at the requested future horizon using
// only observations available before each target point.
func EvaluateHorizon(p Predictor, history []float64, minTrain, horizon int) ForecastMetrics {
	if horizon < 1 {
		horizon = 1
	}
	result := ForecastMetrics{HorizonSample: horizon}
	if minTrain < 1 || len(history) < minTrain+horizon {
		return result
	}
	var sumAbs, sumSq float64
	predictions := make([]float64, 0, len(history)-minTrain)
	actuals := make([]float64, 0, len(history)-minTrain)

	for i := minTrain; i+horizon <= len(history); i++ {
		train := history[:i]
		pred := PredictHorizon(p, train, horizon)
		actual := history[i+horizon-1]
		predictions = append(predictions, pred)
		actuals = append(actuals, actual)
		sumAbs += math.Abs(actual - pred)
		sumSq += (actual - pred) * (actual - pred)
	}

	n := float64(len(actuals))
	mae := sumAbs / n
	rmse := math.Sqrt(sumSq / n)

	var meanActual float64
	for _, a := range actuals {
		meanActual += a
	}
	meanActual /= n

	var ssTot, ssRes float64
	for i := range actuals {
		ssRes += (actuals[i] - predictions[i]) * (actuals[i] - predictions[i])
		ssTot += (actuals[i] - meanActual) * (actuals[i] - meanActual)
	}
	r2 := 0.0
	r2Defined := ssTot > 0
	if r2Defined {
		r2 = 1 - ssRes/ssTot
	}

	return ForecastMetrics{
		MAE:           mae,
		RMSE:          rmse,
		R2:            r2,
		R2Defined:     r2Defined,
		SampleCount:   len(actuals),
		HorizonSample: horizon,
	}
}

// CompareAll evaluates every registered predictor on the same history.
func CompareAll(history []float64, minTrain int) map[string]ForecastMetrics {
	return CompareAllHorizon(history, minTrain, 1)
}

func CompareAllHorizon(history []float64, minTrain, horizon int) map[string]ForecastMetrics {
	predictors := AllPredictors()
	results := make(map[string]ForecastMetrics, len(predictors))
	for _, p := range predictors {
		results[p.Name()] = EvaluateHorizon(p, history, minTrain, horizon)
	}
	return results
}

// AllPredictors returns the standard set of forecasting models for benchmarking.
func AllPredictors() []Predictor {
	return []Predictor{
		NewSimplePredictor(5),
		NewLinearRegressionPredictor(5),
		NewARIMAPredictor(1, 0, 1),
		NewHoltWintersPredictor(0.3, 0.1, 0.1, 0),
		NewAdaptiveExponentialPredictor(0.15, 0.8, 0.05, 5),
		NewAdaptiveWindowPredictor(3, 10, 0.15, 0.8, 0.05),
	}
}
