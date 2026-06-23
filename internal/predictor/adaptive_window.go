package predictor

// AdaptiveWindowPredictor dynamically adjusts the regression window based on
// workload volatility. High volatility yields a shorter window (more reactive);
// low volatility yields a longer window (more stable). This is the primary
// novelty of the predictive autoscaler.
type AdaptiveWindowPredictor struct {
	minWindow  int
	maxWindow  int
	minAlpha   float64
	maxAlpha   float64
	step       float64
	volWindow  int
}

func NewAdaptiveWindowPredictor(minWindow, maxWindow int, minAlpha, maxAlpha, step float64) *AdaptiveWindowPredictor {
	if minWindow < 2 {
		minWindow = 2
	}
	if maxWindow < minWindow {
		maxWindow = minWindow
	}
	return &AdaptiveWindowPredictor{
		minWindow: minWindow,
		maxWindow: maxWindow,
		minAlpha:  minAlpha,
		maxAlpha:  maxAlpha,
		step:      step,
		volWindow: maxWindow,
	}
}

func (a *AdaptiveWindowPredictor) Name() string { return "adaptive_window" }

func (a *AdaptiveWindowPredictor) PredictNext(history []float64) float64 {
	if len(history) == 0 {
		return 0
	}
	if len(history) < 3 {
		return history[len(history)-1]
	}

	window := a.selectWindow(history)
	start := len(history) - window
	if start < 0 {
		start = 0
	}
	segment := history[start:]

	alpha := a.bestAlpha(segment)
	return smoothingForecast(segment, alpha)
}

// CurrentWindow returns the window size that would be selected for the given history.
func (a *AdaptiveWindowPredictor) CurrentWindow(history []float64) int {
	return a.selectWindow(history)
}

func (a *AdaptiveWindowPredictor) selectWindow(history []float64) int {
	vol := Volatility(history, a.volWindow)

	// Map volatility (CV) to window: high vol -> minWindow, low vol -> maxWindow.
	// Typical RPS CV ranges from ~0.05 (stable) to ~1.0+ (bursty).
	const highVolThreshold = 0.5
	const lowVolThreshold = 0.1

	if vol >= highVolThreshold {
		return a.minWindow
	}
	if vol <= lowVolThreshold {
		return a.maxWindow
	}
	ratio := (highVolThreshold - vol) / (highVolThreshold - lowVolThreshold)
	window := a.minWindow + int(ratio*float64(a.maxWindow-a.minWindow))
	if window < a.minWindow {
		window = a.minWindow
	}
	if window > a.maxWindow {
		window = a.maxWindow
	}
	return window
}

func (a *AdaptiveWindowPredictor) bestAlpha(history []float64) float64 {
	bestAlpha := a.minAlpha
	bestMAPE := 1e18
	for alpha := a.minAlpha; alpha <= a.maxAlpha+1e-9; alpha += a.step {
		err := oneStepMAPE(history, alpha)
		if err < bestMAPE {
			bestMAPE = err
			bestAlpha = alpha
		}
	}
	return bestAlpha
}
