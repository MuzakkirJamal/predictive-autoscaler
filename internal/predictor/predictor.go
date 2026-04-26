package predictor

import "math"

type SimplePredictor struct {
	windowSize int
}

func NewSimplePredictor(windowSize int) *SimplePredictor {
	return &SimplePredictor{windowSize: windowSize}
}

func (p *SimplePredictor) PredictNext(history []float64) float64 {
	if len(history) == 0 {
		return 0
	}
	start := len(history) - p.windowSize
	if start < 0 {
		start = 0
	}
	sum := 0.0
	for i := start; i < len(history); i++ {
		sum += history[i]
	}
	return sum / float64(len(history)-start)
}

type ExponentialSmoothingPredictor struct {
	alpha float64
}

func NewExponentialSmoothingPredictor(alpha float64) *ExponentialSmoothingPredictor {
	return &ExponentialSmoothingPredictor{alpha: alpha}
}

func (p *ExponentialSmoothingPredictor) PredictNext(history []float64) float64 {
	if len(history) == 0 {
		return 0
	}
	prediction := history[0]
	for i := 1; i < len(history); i++ {
		prediction = p.alpha*history[i] + (1-p.alpha)*prediction
	}
	return prediction
}

type AdaptiveExponentialPredictor struct {
	minAlpha float64
	maxAlpha float64
	step     float64
	window   int
}

func NewAdaptiveExponentialPredictor(minAlpha, maxAlpha, step float64, window int) *AdaptiveExponentialPredictor {
	if minAlpha <= 0 {
		minAlpha = 0.1
	}
	if maxAlpha > 1 {
		maxAlpha = 1
	}
	if minAlpha > maxAlpha {
		minAlpha, maxAlpha = maxAlpha, minAlpha
	}
	if step <= 0 {
		step = 0.05
	}
	if window < 8 {
		window = 8
	}
	return &AdaptiveExponentialPredictor{
		minAlpha: minAlpha,
		maxAlpha: maxAlpha,
		step:     step,
		window:   window,
	}
}

func (p *AdaptiveExponentialPredictor) PredictNext(history []float64) float64 {
	if len(history) == 0 {
		return 0
	}
	if len(history) < 3 {
		return history[len(history)-1]
	}
	start := 0
	if len(history) > p.window {
		start = len(history) - p.window
	}
	segment := history[start:]
	alpha := p.bestAlpha(segment)
	return smoothingForecast(segment, alpha)
}

func (p *AdaptiveExponentialPredictor) bestAlpha(history []float64) float64 {
	bestAlpha := p.minAlpha
	bestMAPE := math.MaxFloat64
	for alpha := p.minAlpha; alpha <= p.maxAlpha+1e-9; alpha += p.step {
		err := oneStepMAPE(history, alpha)
		if err < bestMAPE {
			bestMAPE = err
			bestAlpha = alpha
		}
	}
	return bestAlpha
}

func smoothingForecast(history []float64, alpha float64) float64 {
	prediction := history[0]
	for i := 1; i < len(history); i++ {
		prediction = alpha*history[i] + (1-alpha)*prediction
	}
	return prediction
}

func oneStepMAPE(history []float64, alpha float64) float64 {
	if len(history) < 3 {
		return 0
	}
	pred := history[0]
	total := 0.0
	count := 0
	for i := 1; i < len(history); i++ {
		actual := history[i]
		if actual >= 1 {
			total += math.Abs(actual-pred) / actual
			count++
		}
		pred = alpha*actual + (1-alpha)*pred
	}
	if count == 0 {
		return 0
	}
	return total / float64(count)
}
