package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/MuzakkirJamal/predictive-autoscaler/internal/predictor"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/workload"
)

func main() {
	mode := "all"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}

	switch mode {
	case "baselines":
		runBaselineComparison()
	case "ablation":
		runWindowAblation()
	case "horizon":
		runHorizonStudy()
	case "trace":
		runTraceComparison()
	default:
		runBaselineComparison()
		runWindowAblation()
		runHorizonStudy()
		runTraceComparison()
	}
}

func runBaselineComparison() {
	fmt.Println("=== Forecasting Baseline Comparison (Synthetic Burst) ===")
	history := workload.SyntheticBurstPattern()
	results := predictor.CompareAll(history, 5)
	fmt.Print(predictor.FormatComparisonTable(results))
	fmt.Println()
}

func runWindowAblation() {
	fmt.Println("=== Window Size Ablation Study ===")
	history := workload.SyntheticBurstPattern()
	fmt.Printf("%-12s %12s %12s %12s\n", "Window (m)", "MAE", "RMSE", "R²")
	fmt.Println(strings.Repeat("-", 50))

	for m, p := range predictor.WindowAblationPredictors() {
		metrics := predictor.Evaluate(p, history, 5)
		fmt.Printf("%-12d %12.4f %12.4f %12.4f\n", m, metrics.MAE, metrics.RMSE, metrics.R2)
	}
	fmt.Println()
}

func runHorizonStudy() {
	fmt.Println("=== Prediction Horizon Study ===")
	history := workload.GoogleTracePattern()
	p := predictor.NewAdaptiveWindowPredictor(3, 10, 0.15, 0.8, 0.05)
	horizons := []int{1, 2, 5, 10}

	fmt.Printf("%-10s %12s %12s\n", "Horizon", "MAE", "RMSE")
	fmt.Println(strings.Repeat("-", 36))

	for _, h := range horizons {
		var sumAbs, sumSq float64
		count := 0
		for i := 10; i < len(history)-h; i++ {
			train := history[:i]
			pred := predictor.PredictHorizon(p, train, h)
			actual := history[i+h-1]
			if actual > 0 {
				sumAbs += abs(actual - pred)
				sumSq += (actual - pred) * (actual - pred)
				count++
			}
		}
		if count > 0 {
			mae := sumAbs / float64(count)
			rmse := sqrt(sumSq / float64(count))
			fmt.Printf("%-10d %12.4f %12.4f\n", h, mae, rmse)
		}
	}
	fmt.Println()
}

func runTraceComparison() {
	fmt.Println("=== Trace Workload Comparison ===")
	traces := []struct {
		name string
		data []float64
	}{
		{"google_trace", workload.GoogleTracePattern()},
		{"alibaba_trace", workload.AlibabaTracePattern()},
		{"synthetic_burst", workload.SyntheticBurstPattern()},
	}

	for _, trace := range traces {
		fmt.Printf("\n--- %s ---\n", trace.name)
		results := predictor.CompareAll(trace.data, 5)
		fmt.Print(predictor.FormatComparisonTable(results))
	}

	fmt.Println("\n=== Cost Analysis Simulation (reactive vs adaptive_window) ===")
	simulateCostComparison(workload.GoogleTracePattern())
}

func simulateCostComparison(history []float64) {
	targetRPS := 10.0
	reactive := predictor.NewFromConfig("reactive", 5)
	adaptive := predictor.NewFromConfig("adaptive_window", 5)

	reactiveHours, reactiveOsc := simulateReplicaHours(history, reactive, targetRPS)
	adaptiveHours, adaptiveOsc := simulateReplicaHours(history, adaptive, targetRPS)
	costPerHour := 0.05

	fmt.Printf("%-25s %15s %15s %10s\n", "Method", "Replica Hours", "Est. Cost ($)", "Oscillations")
	fmt.Println(strings.Repeat("-", 70))
	fmt.Printf("%-25s %15.2f %15.4f %10d\n", "reactive", reactiveHours, reactiveHours*costPerHour, reactiveOsc)
	fmt.Printf("%-25s %15.2f %15.4f %10d\n", "adaptive_window", adaptiveHours, adaptiveHours*costPerHour, adaptiveOsc)
}

func simulateReplicaHours(history []float64, p predictor.Predictor, targetRPS float64) (float64, int) {
	replicas := 1.0
	totalHours := 0.0
	oscillations := 0
	prevReplicas := 1.0
	intervalHours := 10.0 / 3600.0 // 10s scaling interval

	for i := 5; i < len(history); i++ {
		train := history[:i]
		pred := p.PredictNext(train)
		desired := pred / targetRPS
		if desired < 1 {
			desired = 1
		}
		if desired > 10 {
			desired = 10
		}
		if desired != prevReplicas {
			oscillations++
		}
		prevReplicas = desired
		replicas = desired
		totalHours += replicas * intervalHours
	}
	return totalHours, oscillations
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func sqrt(x float64) float64 {
	if x <= 0 {
		return 0
	}
	z := x
	for i := 0; i < 10; i++ {
		z = (z + x/z) / 2
	}
	return z
}
