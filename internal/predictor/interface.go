package predictor

// Predictor forecasts the next workload value from historical observations.
type Predictor interface {
	Name() string
	PredictNext(history []float64) float64
}

// HorizonPredictor supports multi-step-ahead forecasting.
type HorizonPredictor interface {
	Predictor
	PredictHorizon(history []float64, steps int) float64
}
