package predictor

import "math"

// HoltWintersPredictor implements triple exponential smoothing (Holt-Winters).
// When seasonLength is 0, it uses Holt's linear trend method.
type HoltWintersPredictor struct {
	alpha  float64
	beta   float64
	gamma  float64
	season int
}

func NewHoltWintersPredictor(alpha, beta, gamma float64, seasonLength int) *HoltWintersPredictor {
	alpha = smoothingParameter(alpha, 0.3)
	beta = smoothingParameter(beta, 0.1)
	gamma = smoothingParameter(gamma, 0.1)
	if seasonLength < 0 {
		seasonLength = 0
	}
	return &HoltWintersPredictor{
		alpha:  alpha,
		beta:   beta,
		gamma:  gamma,
		season: seasonLength,
	}
}

func smoothingParameter(value, fallback float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 1 {
		return fallback
	}
	return value
}

func (h *HoltWintersPredictor) Name() string {
	if h.season <= 0 {
		return "holt_linear"
	}
	return "holt_winters"
}

func (h *HoltWintersPredictor) PredictNext(history []float64) float64 {
	if len(history) == 0 {
		return 0
	}
	if len(history) < 2 {
		return ClampForecast(history[len(history)-1])
	}

	if h.season <= 0 {
		return ClampForecast(h.holtDouble(history))
	}
	return ClampForecast(h.holtWintersTriple(history))
}

func (h *HoltWintersPredictor) holtDouble(history []float64) float64 {
	level := history[0]
	trend := history[1] - history[0]

	for i := 1; i < len(history); i++ {
		prevLevel := level
		level = h.alpha*history[i] + (1-h.alpha)*(level+trend)
		trend = h.beta*(level-prevLevel) + (1-h.beta)*trend
	}
	return level + trend
}

func (h *HoltWintersPredictor) holtWintersTriple(history []float64) float64 {
	m := h.season
	if len(history) < 2*m {
		return h.holtDouble(history)
	}

	var firstMean, secondMean float64
	for i := 0; i < m; i++ {
		firstMean += history[i]
		secondMean += history[m+i]
	}
	firstMean /= float64(m)
	secondMean /= float64(m)
	level := firstMean
	trend := (secondMean - firstMean) / float64(m)
	seasons := make([]float64, m)
	for i := 0; i < m; i++ {
		seasons[i] = history[i] - firstMean
	}

	for i := m; i < len(history); i++ {
		val := history[i]
		si := i % m
		prevLevel := level
		prevSeason := seasons[si]
		level = h.alpha*(val-prevSeason) + (1-h.alpha)*(level+trend)
		trend = h.beta*(level-prevLevel) + (1-h.beta)*trend
		seasons[si] = h.gamma*(val-level) + (1-h.gamma)*prevSeason
	}

	nextSeason := (len(history)) % m
	return level + trend + seasons[nextSeason]
}
