package predictor_test

import (
	"math"
	"testing"

	"github.com/MuzakkirJamal/predictive-autoscaler/internal/predictor"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/workload"
)

func TestMovingAveragePredictor(t *testing.T) {
	p := predictor.NewSimplePredictor(3)
	history := []float64{10, 20, 30, 40, 50}
	got := p.PredictNext(history)
	want := 40.0 // avg of 30,40,50
	if got != want {
		t.Errorf("moving average: got %.2f want %.2f", got, want)
	}
}

func TestLinearRegressionPredictor(t *testing.T) {
	p := predictor.NewLinearRegressionPredictor(5)
	history := []float64{10, 20, 30, 40, 50}
	got := p.PredictNext(history)
	if got < 50 || got > 70 {
		t.Errorf("linear regression: expected upward trend prediction, got %.2f", got)
	}
}

func TestARIMAPredictor(t *testing.T) {
	p := predictor.NewARIMAPredictor(1, 0, 1)
	history := workload.SyntheticBurstPattern()
	got := p.PredictNext(history)
	if got < 0 {
		t.Errorf("arima: negative prediction %.2f", got)
	}
}

func TestHoltWintersPredictor(t *testing.T) {
	p := predictor.NewHoltWintersPredictor(0.3, 0.1, 0.1, 0)
	history := []float64{10, 12, 14, 16, 18, 20, 22, 24, 26, 28}
	got := p.PredictNext(history)
	if got < 28 {
		t.Errorf("holt-winters: expected trend continuation, got %.2f", got)
	}
}

func TestAdditiveHoltWintersHandlesZeroSeasonalObservations(t *testing.T) {
	p := predictor.NewHoltWintersPredictor(0.3, 0.1, 0.1, 2)
	got := p.PredictNext([]float64{0, 10, 0, 10, 0, 10, 0, 10})
	if math.IsNaN(got) || math.IsInf(got, 0) || got < 0 {
		t.Fatalf("seasonal forecast with zero observations = %v, want finite nonnegative value", got)
	}
}

func TestAdaptiveWindowPredictor(t *testing.T) {
	p := predictor.NewAdaptiveWindowPredictor(3, 10, 0.15, 0.8, 0.05)
	stable := []float64{50, 51, 50, 52, 51, 50, 52, 51, 50, 51}
	bursty := []float64{10, 100, 20, 200, 30, 150, 40, 180, 50, 120}

	stableWindow := p.CurrentWindow(stable)
	burstyWindow := p.CurrentWindow(bursty)

	if stableWindow <= burstyWindow {
		t.Errorf("adaptive window: stable (%d) should use larger window than bursty (%d)", stableWindow, burstyWindow)
	}

	if p.CurrentWindow([]float64{50, 50, 50, 50, 50}) != 10 {
		t.Errorf("adaptive window: near-zero CV should choose the longest window")
	}

	if p.CurrentWindow([]float64{10, 100, 20, 200, 30}) != 3 {
		t.Errorf("adaptive window: high CV should choose the shortest window")
	}

	got := p.PredictNext(bursty)
	if got < 0 {
		t.Errorf("adaptive window: negative prediction %.2f", got)
	}
}

func TestReactivePredictor(t *testing.T) {
	p := predictor.NewFromConfig("reactive", 5)
	history := []float64{10, 20, 30}
	got := p.PredictNext(history)
	if got != 30 {
		t.Errorf("reactive: got %.2f want 30", got)
	}
}

func TestCompareAllProducesResults(t *testing.T) {
	history := workload.GoogleTracePattern()
	results := predictor.CompareAll(history, 5)
	if len(results) < 5 {
		t.Errorf("expected at least 5 model results, got %d", len(results))
	}
	for name, m := range results {
		if m.RMSE < 0 {
			t.Errorf("model %s: negative RMSE", name)
		}
	}
}

func TestPredictHorizon(t *testing.T) {
	p := predictor.NewLinearRegressionPredictor(5)
	history := []float64{10, 20, 30, 40, 50}
	h1 := predictor.PredictHorizon(p, history, 1)
	h5 := predictor.PredictHorizon(p, history, 5)
	if h5 <= h1 {
		t.Errorf("horizon 5 (%.2f) should exceed horizon 1 (%.2f) for upward trend", h5, h1)
	}
}

func TestEvaluateHorizonUsesMatchingFutureTarget(t *testing.T) {
	history := []float64{10, 20, 30, 40, 50, 60, 70}
	metrics := predictor.EvaluateHorizon(&predictor.ReactivePredictor{}, history, 2, 2)
	if metrics.HorizonSample != 2 || metrics.SampleCount != 4 {
		t.Fatalf("backtest metadata = %+v, want horizon 2 and four targets", metrics)
	}
	if metrics.MAE != 20 {
		t.Fatalf("two-step last-value MAE = %v, want 20", metrics.MAE)
	}
}

func TestEvaluateHorizonMarksR2UndefinedForConstantTargets(t *testing.T) {
	metrics := predictor.EvaluateHorizon(&predictor.ReactivePredictor{}, []float64{5, 5, 5, 5, 5, 5}, 2, 1)
	if metrics.R2Defined {
		t.Fatalf("R2 should be undefined when targets have zero variance: %+v", metrics)
	}
}

func TestVolatility(t *testing.T) {
	stable := []float64{50, 51, 50, 52, 51}
	bursty := []float64{10, 100, 20, 200, 30}
	stableVol := predictor.Volatility(stable, 5)
	burstyVol := predictor.Volatility(bursty, 5)
	if burstyVol <= stableVol {
		t.Errorf("bursty vol (%.4f) should exceed stable vol (%.4f)", burstyVol, stableVol)
	}

	lowMean := []float64{0.0, 0.0, 0.0, 0.0, 0.0}
	if vol := predictor.Volatility(lowMean, 5); vol != 0 {
		t.Errorf("near-zero mean should yield zero CV, got %.4f", vol)
	}
	if vol := predictor.Volatility([]float64{1e12, 1e12 + 1, 1e12 - 1}, 0); vol <= 0 {
		t.Errorf("stable population variance calculation should retain small relative variation, got %.12g", vol)
	}
}

func TestWindowAblation(t *testing.T) {
	ablation := predictor.WindowAblationPredictors()
	for m, p := range ablation {
		got := p.PredictNext(workload.SyntheticBurstPattern())
		if got < 0 {
			t.Errorf("window %d: negative prediction", m)
		}
	}
}
