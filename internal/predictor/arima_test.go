package predictor

import (
	"math"
	"testing"
)

func TestARIMAZeroOrderForecastsSeriesMean(t *testing.T) {
	predictor := NewARIMAPredictor(0, 0, 0)
	got := predictor.PredictNext([]float64{1, 2, 3, 4, 5, 6})
	if math.Abs(got-3.5) > 0.05 {
		t.Fatalf("ARIMA(0,0,0) forecast = %.4f, want series mean 3.5", got)
	}
}

func TestARIMADifferencingReconstructsLinearTrend(t *testing.T) {
	history := make([]float64, 20)
	for i := range history {
		history[i] = 5 + 2*float64(i)
	}
	got := NewARIMAPredictor(1, 1, 0).PredictNext(history)
	if math.Abs(got-45) > 0.5 {
		t.Fatalf("ARIMA(1,1,0) forecast = %.4f, want approximately 45", got)
	}
}

func TestARIMAPredictorHandlesConstantSeries(t *testing.T) {
	history := make([]float64, 30)
	for i := range history {
		history[i] = 12
	}
	got := NewARIMAPredictor(1, 0, 1).PredictNext(history)
	if math.IsNaN(got) || math.IsInf(got, 0) || math.Abs(got-12) > 0.1 {
		t.Fatalf("ARIMA(1,0,1) constant-series forecast = %v, want approximately 12", got)
	}
}
