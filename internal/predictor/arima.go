package predictor

import "math"

// ARIMAPredictor implements a simplified ARIMA(p,d,q) model using Yule-Walker
// coefficient estimation for the autoregressive component and a moving-average
// correction for the residual term.
type ARIMAPredictor struct {
	p int // autoregressive order
	d int // differencing order
	q int // moving-average order
}

func NewARIMAPredictor(p, d, q int) *ARIMAPredictor {
	if p < 1 {
		p = 1
	}
	if d < 0 {
		d = 0
	}
	if q < 0 {
		q = 0
	}
	return &ARIMAPredictor{p: p, d: d, q: q}
}

func (a *ARIMAPredictor) Name() string { return "arima" }

func (a *ARIMAPredictor) PredictNext(history []float64) float64 {
	if len(history) == 0 {
		return 0
	}
	if len(history) < 3 {
		return history[len(history)-1]
	}

	diffed := difference(history, a.d)
	if len(diffed) < a.p+1 {
		return history[len(history)-1]
	}

	coeffs := estimateARCoeffs(diffed, a.p)
	pred := 0.0
	for i := 0; i < a.p; i++ {
		pred += coeffs[i] * diffed[len(diffed)-1-i]
	}

	if a.q > 0 && len(diffed) > a.q {
		residuals := computeResiduals(diffed, coeffs)
		maCoeff := 0.3
		for j := 0; j < a.q && j < len(residuals); j++ {
			pred += maCoeff * residuals[len(residuals)-1-j]
		}
	}

	for i := 0; i < a.d; i++ {
		pred += history[len(history)-1-i]
	}
	if pred < 0 {
		pred = 0
	}
	return pred
}

func difference(series []float64, d int) []float64 {
	if d == 0 {
		out := make([]float64, len(series))
		copy(out, series)
		return out
	}
	result := series
	for step := 0; step < d; step++ {
		next := make([]float64, len(result)-1)
		for i := 1; i < len(result); i++ {
			next[i-1] = result[i] - result[i-1]
		}
		result = next
	}
	return result
}

func estimateARCoeffs(series []float64, p int) []float64 {
	n := len(series)
	if n <= p {
		return make([]float64, p)
	}

	var acv []float64
	for lag := 0; lag <= p; lag++ {
		var sum float64
		for i := lag; i < n; i++ {
			sum += series[i] * series[i-lag]
		}
		acv = append(acv, sum/float64(n-lag))
	}

	if acv[0] == 0 {
		return make([]float64, p)
	}

	// Solve Yule-Walker for AR(1) or use Levinson for higher order.
	if p == 1 {
		return []float64{acv[1] / acv[0]}
	}

	// Levinson-Durbin recursion for general p.
	coeffs := make([]float64, p)
	phi := make([]float64, p)
	var sigma float64 = acv[0]

	for k := 1; k <= p; k++ {
		var sum float64
		for j := 1; j < k; j++ {
			sum += phi[j-1] * acv[k-j]
		}
		phi[k-1] = (acv[k] - sum) / sigma
		newPhi := make([]float64, k)
		newPhi[k-1] = phi[k-1]
		for j := 1; j < k; j++ {
			newPhi[j-1] = phi[j-1] - phi[k-1]*phi[k-1-j]
		}
		phi = newPhi
		sigma *= 1 - phi[k-1]*phi[k-1]
	}
	copy(coeffs, phi)
	return coeffs
}

func computeResiduals(series []float64, coeffs []float64) []float64 {
	p := len(coeffs)
	residuals := make([]float64, 0, len(series)-p)
	for i := p; i < len(series); i++ {
		pred := 0.0
		for j := 0; j < p; j++ {
			pred += coeffs[j] * series[i-1-j]
		}
		residuals = append(residuals, series[i] - pred)
	}
	return residuals
}

// Volatility returns the coefficient of variation for the last window samples.
func Volatility(history []float64, window int) float64 {
	if len(history) == 0 {
		return 0
	}
	start := len(history) - window
	if start < 0 {
		start = 0
	}
	segment := history[start:]
	n := float64(len(segment))
	if n < 2 {
		return 0
	}
	var sum, sumSq float64
	for _, v := range segment {
		sum += v
		sumSq += v * v
	}
	mean := sum / n
	if mean < 1e-9 {
		return 0
	}
	variance := sumSq/n - mean*mean
	if variance < 0 {
		variance = 0
	}
	return math.Sqrt(variance) / mean
}
