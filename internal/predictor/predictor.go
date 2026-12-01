package predictor

import (
	"fmt"
	"math"
	"strings"
)

type SimplePredictor struct {
	windowSize int
}

func NewSimplePredictor(windowSize int) *SimplePredictor {
	if windowSize < 1 {
		windowSize = 1
	}

	return &SimplePredictor{
		windowSize: windowSize,
	}
}

func (p *SimplePredictor) Name() string {
	return "moving_average"
}

func (p *SimplePredictor) PredictNext(
	history []float64,
) float64 {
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

	prediction := sum / float64(len(history)-start)

	return ClampForecast(prediction)
}

type ExponentialSmoothingPredictor struct {
	alpha float64
}

func NewExponentialSmoothingPredictor(
	alpha float64,
) *ExponentialSmoothingPredictor {
	if alpha <= 0 {
		alpha = 0.1
	}

	if alpha > 1 {
		alpha = 1
	}

	return &ExponentialSmoothingPredictor{
		alpha: alpha,
	}
}

func (p *ExponentialSmoothingPredictor) Name() string {
	return "exponential_smoothing"
}

func (p *ExponentialSmoothingPredictor) PredictNext(
	history []float64,
) float64 {
	if len(history) == 0 {
		return 0
	}

	prediction := history[0]

	for i := 1; i < len(history); i++ {
		prediction =
			p.alpha*history[i] +
				(1-p.alpha)*prediction
	}

	return ClampForecast(prediction)
}

type AdaptiveExponentialPredictor struct {
	minAlpha float64
	maxAlpha float64
	step     float64
	window   int
}

func NewAdaptiveExponentialPredictor(
	minAlpha,
	maxAlpha,
	step float64,
	window int,
) *AdaptiveExponentialPredictor {
	if minAlpha <= 0 {
		minAlpha = 0.1
	}

	if maxAlpha > 1 {
		maxAlpha = 1
	}

	if minAlpha > maxAlpha {
		minAlpha, maxAlpha =
			maxAlpha, minAlpha
	}

	if step <= 0 {
		step = 0.05
	}

	if window < 3 {
		window = 3
	}

	return &AdaptiveExponentialPredictor{
		minAlpha: minAlpha,
		maxAlpha: maxAlpha,
		step:     step,
		window:   window,
	}
}

func (p *AdaptiveExponentialPredictor) Name() string {
	return "adaptive_exponential"
}

func (p *AdaptiveExponentialPredictor) PredictNext(
	history []float64,
) float64 {
	if len(history) == 0 {
		return 0
	}

	if len(history) < 3 {
		return ClampForecast(
			history[len(history)-1],
		)
	}

	start := 0

	if len(history) > p.window {
		start = len(history) - p.window
	}

	segment := history[start:]

	alpha := p.bestAlpha(segment)

	return ClampForecast(
		smoothingForecast(segment, alpha),
	)
}

func (p *AdaptiveExponentialPredictor) bestAlpha(
	history []float64,
) float64 {
	bestAlpha := p.minAlpha
	bestMAPE := math.MaxFloat64

	for alpha := p.minAlpha; alpha <= p.maxAlpha+1e-9; alpha += p.step {

		err := oneStepMAPE(
			history,
			alpha,
		)

		if err < bestMAPE {
			bestMAPE = err
			bestAlpha = alpha
		}
	}

	return bestAlpha
}

func smoothingForecast(
	history []float64,
	alpha float64,
) float64 {
	if len(history) == 0 {
		return 0
	}

	prediction := history[0]

	for i := 1; i < len(history); i++ {
		prediction =
			alpha*history[i] +
				(1-alpha)*prediction
	}

	return ClampForecast(prediction)
}

func oneStepMAPE(
	history []float64,
	alpha float64,
) float64 {
	if len(history) < 3 {
		return 0
	}

	pred := history[0]
	total := 0.0
	count := 0

	for i := 1; i < len(history); i++ {
		actual := history[i]

		// MAPE is undefined at zero actual demand.
		if actual > 0 {
			total += math.Abs(actual-pred) / actual
			count++
		}

		pred =
			alpha*actual +
				(1-alpha)*pred

		pred = ClampForecast(pred)
	}

	if count == 0 {
		return 0
	}

	return total / float64(count)
}

// PredictHorizon forecasts the value at history length + steps
// using iterative one-step prediction.
func PredictHorizon(
	p Predictor,
	history []float64,
	steps int,
) float64 {
	if len(history) == 0 {
		return 0
	}

	if steps <= 0 {
		return ClampForecast(
			p.PredictNext(history),
		)
	}

	extended := make(
		[]float64,
		len(history),
	)

	copy(extended, history)

	for i := 0; i < steps; i++ {
		next := ClampForecast(
			p.PredictNext(extended),
		)

		extended = append(
			extended,
			next,
		)
	}

	return ClampForecast(
		extended[len(extended)-1],
	)
}

// ClampForecast enforces the physical constraint that
// workload demand cannot be negative.
func ClampForecast(value float64) float64 {
	if math.IsNaN(value) ||
		math.IsInf(value, 0) ||
		value < 0 {
		return 0
	}

	return value
}

// NewFromConfig creates a predictor from a mode string
// and window size.
func NewFromConfig(
	mode string,
	window int,
) Predictor {
	mode = strings.ToLower(
		strings.TrimSpace(mode),
	)

	switch mode {
	case "moving_average", "ma":
		return NewSimplePredictor(window)

	case "linear_regression", "linear":
		return NewLinearRegressionPredictor(window)

	case "arima":
		return NewARIMAPredictor(1, 0, 1)

	case "holt_winters", "holt_linear", "hw":
		return NewHoltWintersPredictor(
			0.3,
			0.1,
			0.1,
			0,
		)

	case "adaptive_window", "adaptive":
		return NewAdaptiveWindowPredictor(
			3,
			10,
			0.15,
			0.8,
			0.05,
		)

	case "exponential_smoothing", "es":
		return NewExponentialSmoothingPredictor(0.3)

	case "reactive", "hpa":
		return &ReactivePredictor{}

	default:
		return NewAdaptiveExponentialPredictor(
			0.15,
			0.8,
			0.05,
			window,
		)
	}
}

// ReactivePredictor returns the last observed value.
// It serves as the reactive baseline.
type ReactivePredictor struct{}

func (r *ReactivePredictor) Name() string {
	return "reactive"
}

func (r *ReactivePredictor) PredictNext(
	history []float64,
) float64 {
	if len(history) == 0 {
		return 0
	}

	return ClampForecast(
		history[len(history)-1],
	)
}

// WindowAblationPredictors returns predictors for
// window-size ablation.
func WindowAblationPredictors() map[int]Predictor {
	sizes := []int{
		3,
		5,
		7,
		10,
	}

	out := make(
		map[int]Predictor,
		len(sizes),
	)

	for _, m := range sizes {
		out[m] =
			NewAdaptiveExponentialPredictor(
				0.15,
				0.8,
				0.05,
				m,
			)
	}

	return out
}

func FormatComparisonTable(
	results map[string]ForecastMetrics,
) string {
	var b strings.Builder

	b.WriteString(
		fmt.Sprintf(
			"%-25s %12s %12s %12s\n",
			"Model",
			"MAE",
			"RMSE",
			"R²",
		),
	)

	b.WriteString(strings.Repeat("-", 65))
	b.WriteString("\n")

	for name, m := range results {
		b.WriteString(
			fmt.Sprintf(
				"%-25s %12.4f %12.4f %12.4f\n",
				name,
				m.MAE,
				m.RMSE,
				m.R2,
			),
		)
	}

	return b.String()
}
