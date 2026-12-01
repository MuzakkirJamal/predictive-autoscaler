package predictor

// LinearRegressionPredictor fits a least-squares line over the last window samples.
type LinearRegressionPredictor struct {
	window int
}

func NewLinearRegressionPredictor(window int) *LinearRegressionPredictor {
	if window < 2 {
		window = 2
	}
	return &LinearRegressionPredictor{window: window}
}

func (p *LinearRegressionPredictor) Name() string { return "linear_regression" }

func (p *LinearRegressionPredictor) PredictNext(history []float64) float64 {
	if len(history) == 0 {
		return 0
	}
	if len(history) < 2 {
		return history[len(history)-1]
	}
	start := len(history) - p.window
	if start < 0 {
		start = 0
	}
	segment := history[start:]
	n := len(segment)
	if n < 2 {
		return segment[n-1]
	}

	var sumX, sumY, sumXY, sumX2 float64
	for i, y := range segment {
		x := float64(i)
		sumX += x
		sumY += y
		sumXY += x * y
		sumX2 += x * x
	}
	denom := float64(n)*sumX2 - sumX*sumX
	if denom == 0 {
		return segment[n-1]
	}
	slope := (float64(n)*sumXY - sumX*sumY) / denom
	intercept := (sumY - slope*sumX) / float64(n)
	return ClampForecast(intercept + slope*float64(n))
}
