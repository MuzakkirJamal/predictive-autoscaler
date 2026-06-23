package predictor

// HoltWintersPredictor implements triple exponential smoothing (Holt-Winters).
// When seasonLength is 0, it reduces to Holt's double exponential method.
type HoltWintersPredictor struct {
	alpha   float64
	beta    float64
	gamma   float64
	season  int
}

func NewHoltWintersPredictor(alpha, beta, gamma float64, seasonLength int) *HoltWintersPredictor {
	return &HoltWintersPredictor{
		alpha:  alpha,
		beta:   beta,
		gamma:  gamma,
		season: seasonLength,
	}
}

func (h *HoltWintersPredictor) Name() string { return "holt_winters" }

func (h *HoltWintersPredictor) PredictNext(history []float64) float64 {
	if len(history) == 0 {
		return 0
	}
	if len(history) < 2 {
		return history[len(history)-1]
	}

	if h.season <= 0 {
		return h.holtDouble(history)
	}
	return h.holtWintersTriple(history)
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

	level := history[0]
	trend := (history[m] - history[0]) / float64(m)
	seasons := make([]float64, m)
	for i := 0; i < m; i++ {
		seasons[i] = 1.0
	}

	for i := 0; i < len(history); i++ {
		val := history[i]
		si := i % m
		prevLevel := level
		level = h.alpha*(val/seasons[si]) + (1-h.alpha)*(level+trend)
		trend = h.beta*(level-prevLevel) + (1-h.beta)*trend
		seasons[si] = h.gamma*(val/level) + (1-h.gamma)*seasons[si]
	}

	nextSeason := (len(history)) % m
	return (level + trend) * seasons[nextSeason]
}
