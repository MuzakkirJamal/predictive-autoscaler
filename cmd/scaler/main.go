package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/internal/collector"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/predictor"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/scaler"
)

func main() {
	// Create collector
	coll, err := collector.NewCollector(5 * time.Second)
	if err != nil {
		log.Fatalf("Failed to create collector: %v", err)
	}

	// Scaling executor
	exec, err := scaler.NewScalingExecutor("demo-app", "default", 1, 10)
	if err != nil {
		log.Printf("Warning: scaling executor not available: %v", err)
		exec = nil
	}

	// Create decision engine and predictor
	decisionEngine := scaler.NewDecisionEngine(10.0, 1, 10)
	// Adaptive alpha reduces error under changing traffic patterns.
	predictorEngine := predictor.NewAdaptiveExponentialPredictor(0.15, 0.8, 0.05, 40)

	ctx, cancel := context.WithCancel(context.Background())
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt)
	go func() {
		<-sigChan
		log.Println("Shutting down...")
		cancel()
	}()

	go coll.Start(ctx)

	// Start API server for dashboard
	go func() {
		http.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
			// Allow local dashboard previews (different localhost port) to call this API.
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}

			metrics := coll.GetLatestMetrics()
			history := coll.GetHistory()
			currentRPS := 0.0
			if len(metrics) > 0 {
				currentRPS = metrics[0].RPS
			}
			predictedRPS := predictorEngine.PredictNext(history)

			var currentReplicas int32 = 0
			if exec != nil {
				currentReplicas, _ = exec.GetCurrentReplicas(r.Context())
			}

			resp := map[string]interface{}{
				"current_rps":   currentRPS,
				"predicted_rps": predictedRPS,
				"replicas":      currentReplicas,
				"history":       history,
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(resp); err != nil {
				log.Printf("Failed to encode status response: %v", err)
			}
		})
		log.Println("API server listening on :8081")
		if err := http.ListenAndServe(":8081", nil); err != nil {
			log.Printf("API server error: %v", err)
		}
	}()

	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			metrics := coll.GetLatestMetrics()
			if len(metrics) == 0 {
				continue
			}
			history := coll.GetHistory()
			predictedRPS := predictorEngine.PredictNext(history)
			currentRPS := metrics[0].RPS
			log.Printf("Current RPS=%.1f, Predicted RPS=%.1f, P99=%.1fms",
				currentRPS, predictedRPS, metrics[0].LatencyP99)

			if exec != nil {
				currentReplicas, err := exec.GetCurrentReplicas(ctx)
				if err != nil {
					log.Printf("Failed to get replicas: %v", err)
					continue
				}
				desired := decisionEngine.CalculateDesiredReplicasWithRPS(currentReplicas, predictedRPS)
				if desired != currentReplicas {
					if err := exec.ScaleTo(ctx, desired); err != nil {
						log.Printf("Scaling failed: %v", err)
					}
				}
			}
		case <-ctx.Done():
			return
		}
	}
}
