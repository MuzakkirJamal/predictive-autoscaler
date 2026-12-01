package predictor

import (
	"math"
	"sort"
)

// ARIMAPredictor estimates an ARIMA(p,d,q) model with conditional sum of
// squares. The configured baseline is ARIMA(1,0,1).
type ARIMAPredictor struct {
	p int
	d int
	q int
}

func NewARIMAPredictor(p, d, q int) *ARIMAPredictor {
	if p < 0 {
		p = 0
	}
	if p > 5 {
		p = 5
	}
	if d < 0 {
		d = 0
	}
	if d > 2 {
		d = 2
	}
	if q < 0 {
		q = 0
	}
	if q > 5 {
		q = 5
	}
	return &ARIMAPredictor{p: p, d: d, q: q}
}

func (a *ARIMAPredictor) Name() string { return "arima" }

func (a *ARIMAPredictor) PredictNext(history []float64) float64 {
	if len(history) == 0 {
		return 0
	}
	if len(history) < max(a.p, a.q)+3 {
		return ClampForecast(history[len(history)-1])
	}

	differenced := make([][]float64, a.d+1)
	differenced[0] = append([]float64(nil), history...)
	for order := 1; order <= a.d; order++ {
		differenced[order] = difference(differenced[order-1], 1)
		if len(differenced[order]) == 0 {
			return ClampForecast(history[len(history)-1])
		}
	}
	series := differenced[a.d]
	parameters, residuals := estimateARMA(series, a.p, a.q)

	forecast := parameters[0]
	for lag := 1; lag <= a.p && lag < len(series); lag++ {
		forecast += parameters[lag] * series[len(series)-lag]
	}
	maStart := 1 + a.p
	for lag := 1; lag <= a.q && lag <= len(residuals); lag++ {
		forecast += parameters[maStart+lag-1] * residuals[len(residuals)-lag]
	}

	for order := a.d - 1; order >= 0; order-- {
		forecast += differenced[order][len(differenced[order])-1]
	}
	return ClampForecast(forecast)
}

// estimateARMA fits the intercept, AR coefficients, and MA coefficients by
// minimizing conditional innovation sum of squares with Nelder-Mead.
func estimateARMA(series []float64, p, q int) ([]float64, []float64) {
	dimension := 1 + p + q
	mean := 0.0
	for _, value := range series {
		mean += value
	}
	mean /= float64(len(series))

	centeredVariance := 0.0
	for _, value := range series {
		delta := value - mean
		centeredVariance += delta * delta
	}
	scale := math.Sqrt(centeredVariance / float64(len(series)))
	if scale < 1e-6 {
		scale = 1
	}

	initial := make([]float64, dimension)
	initial[0] = mean * 0.5
	if p > 0 {
		initial[1] = 0.5
	}
	simplex := make([][]float64, dimension+1)
	simplex[0] = append([]float64(nil), initial...)
	for i := 0; i < dimension; i++ {
		vertex := append([]float64(nil), initial...)
		if i == 0 {
			vertex[i] += scale * 0.1
		} else {
			vertex[i] += 0.1
		}
		simplex[i+1] = vertex
	}

	objective := func(parameters []float64) float64 {
		return armaSumSquares(series, p, q, parameters)
	}
	parameters := constrainARMAParameters(nelderMead(simplex, objective, 400))
	_, residuals := armaResiduals(series, p, q, parameters)
	return parameters, residuals
}

func armaSumSquares(series []float64, p, q int, parameters []float64) float64 {
	sum := 0.0
	_, residuals := armaResiduals(series, p, q, constrainARMAParameters(parameters))
	for i := max(p, q); i < len(residuals); i++ {
		sum += residuals[i] * residuals[i]
	}
	return sum
}

func constrainARMAParameters(parameters []float64) []float64 {
	out := append([]float64(nil), parameters...)
	for i := 1; i < len(out); i++ {
		if out[i] < -0.98 {
			out[i] = -0.98
		}
		if out[i] > 0.98 {
			out[i] = 0.98
		}
	}
	return out
}

func armaResiduals(series []float64, p, q int, parameters []float64) ([]float64, []float64) {
	residuals := make([]float64, len(series))
	predictions := make([]float64, len(series))
	maStart := 1 + p
	for i := range series {
		prediction := parameters[0]
		for lag := 1; lag <= p && lag <= i; lag++ {
			prediction += parameters[lag] * series[i-lag]
		}
		for lag := 1; lag <= q && lag <= i; lag++ {
			prediction += parameters[maStart+lag-1] * residuals[i-lag]
		}
		predictions[i] = prediction
		residuals[i] = series[i] - prediction
	}
	return predictions, residuals
}

func nelderMead(simplex [][]float64, objective func([]float64) float64, iterations int) []float64 {
	dimension := len(simplex) - 1
	values := make([]float64, len(simplex))
	for i := range simplex {
		values[i] = objective(simplex[i])
	}
	for iteration := 0; iteration < iterations; iteration++ {
		order := make([]int, len(simplex))
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(i, j int) bool { return values[order[i]] < values[order[j]] })
		simplex = reorderPoints(simplex, order)
		values = reorderValues(values, order)
		if values[len(values)-1]-values[0] < 1e-10*(1+math.Abs(values[0])) {
			break
		}

		centroid := make([]float64, dimension)
		for _, point := range simplex[:dimension] {
			for j := range centroid {
				centroid[j] += point[j] / float64(dimension)
			}
		}
		worst := simplex[dimension]
		reflected := affinePoint(centroid, worst, 1)
		reflectedValue := objective(reflected)
		switch {
		case reflectedValue < values[0]:
			expanded := affinePoint(centroid, worst, 2)
			expandedValue := objective(expanded)
			if expandedValue < reflectedValue {
				simplex[dimension], values[dimension] = expanded, expandedValue
			} else {
				simplex[dimension], values[dimension] = reflected, reflectedValue
			}
		case reflectedValue < values[dimension-1]:
			simplex[dimension], values[dimension] = reflected, reflectedValue
		default:
			contracted := affinePoint(centroid, worst, -0.5)
			contractedValue := objective(contracted)
			if contractedValue < values[dimension] {
				simplex[dimension], values[dimension] = contracted, contractedValue
			} else {
				best := simplex[0]
				for i := 1; i < len(simplex); i++ {
					for j := range simplex[i] {
						simplex[i][j] = best[j] + 0.5*(simplex[i][j]-best[j])
					}
					values[i] = objective(simplex[i])
				}
			}
		}
	}
	best := 0
	for i := 1; i < len(values); i++ {
		if values[i] < values[best] {
			best = i
		}
	}
	return append([]float64(nil), simplex[best]...)
}

func affinePoint(centroid, worst []float64, factor float64) []float64 {
	point := make([]float64, len(centroid))
	for i := range point {
		point[i] = centroid[i] + factor*(centroid[i]-worst[i])
	}
	return point
}

func reorderPoints(points [][]float64, order []int) [][]float64 {
	out := make([][]float64, len(points))
	for i, index := range order {
		out[i] = points[index]
	}
	return out
}

func reorderValues(values []float64, order []int) []float64 {
	out := make([]float64, len(values))
	for i, index := range order {
		out[i] = values[index]
	}
	return out
}

func difference(series []float64, order int) []float64 {
	result := append([]float64(nil), series...)
	for step := 0; step < order; step++ {
		if len(result) < 2 {
			return nil
		}
		next := make([]float64, len(result)-1)
		for i := 1; i < len(result); i++ {
			next[i-1] = result[i] - result[i-1]
		}
		result = next
	}
	return result
}
