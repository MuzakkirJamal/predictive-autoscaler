package predictor

import "math"

// AdaptiveWindowPredictor dynamically adjusts the smoothing window based on
// workload volatility. High volatility yields a shorter window (more reactive);
// low volatility yields a longer window (more stable). This is the primary
// novelty of the predictive autoscaler.
type AdaptiveWindowPredictor struct {
	minWindow int
	maxWindow int
	minAlpha  float64
	maxAlpha  float64
	step      float64
	volWindow int
}

func NewAdaptiveWindowPredictor(minWindow, maxWindow int, minAlpha, maxAlpha, step float64) *AdaptiveWindowPredictor {
	if minWindow < 2 {
		minWindow = 2
	}
	if maxWindow < minWindow {
		maxWindow = minWindow
	}
	if math.IsNaN(minAlpha) || math.IsInf(minAlpha, 0) || minAlpha < 0 || minAlpha > 1 {
		minAlpha = 0.15
	}
	if math.IsNaN(maxAlpha) || math.IsInf(maxAlpha, 0) || maxAlpha < 0 || maxAlpha > 1 {
		maxAlpha = 0.8
	}
	if minAlpha > maxAlpha {
		minAlpha, maxAlpha = maxAlpha, minAlpha
	}
	if math.IsNaN(step) || math.IsInf(step, 0) || step < 0.001 || step > 1 {
		step = 0.05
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
		return ClampForecast(history[len(history)-1])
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
	// The defined rule is:
	//   - CV <= 0.1 => use maxWindow
	//   - CV >= 0.5 => use minWindow
	//   - 0.1 < CV < 0.5 => interpolate linearly:
	//       window = minWindow + ((0.5 - CV) / (0.5 - 0.1)) * (maxWindow - minWindow)
	// This preserves a stable, longer window under low-demand variability and a
	// shorter, more reactive window under bursty traffic.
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

// Volatility returns the population coefficient of variation in the trailing
// window. A nonpositive or near-zero mean is treated as zero-demand stability.
func Volatility(history []float64, window int) float64 {
	if len(history) == 0 {
		return 0
	}
	if window < 1 || window > len(history) {
		window = len(history)
	}
	segment := history[len(history)-window:]
	mean, m2 := 0.0, 0.0
	for i, value := range segment {
		delta := value - mean
		mean += delta / float64(i+1)
		m2 += delta * (value - mean)
	}
	if mean <= 1e-9 {
		return 0
	}
	return math.Sqrt(m2/float64(len(segment))) / mean
}
