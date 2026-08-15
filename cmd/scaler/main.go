package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/internal/collector"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/config"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/experiment"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/predictor"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/scaler"
	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

func main() {
	cfg := config.LoadScaler()

	coll, err := collector.NewCollector(
		cfg.CollectionInterval,
		cfg.HistorySize,
		cfg.Namespace,
		"app=demo-app",
	)
	if err != nil {
		log.Fatalf(
			"Failed to create collector: %v",
			err,
		)
	}

	exec, err := scaler.NewScalingExecutor(
		cfg.DeploymentName,
		cfg.Namespace,
		cfg.MinReplicas,
		cfg.MaxReplicas,
	)
	if err != nil {
		log.Printf(
			"Warning: scaling executor not available: %v",
			err,
		)
		exec = nil
	} else {
		exec.SetCooldown(cfg.ScaleCooldown)
	}

	var decisionEngine *scaler.DecisionEngine

	if cfg.HybridMode {
		decisionEngine =
			scaler.NewHybridDecisionEngine(
				cfg.TargetRPS,
				cfg.MinReplicas,
				cfg.MaxReplicas,
				cfg.HybridFeedbackWeight,
			)

		log.Printf(
			"Hybrid predictive-reactive controller enabled (feedback weight=%.2f)",
			cfg.HybridFeedbackWeight,
		)
	} else {
		decisionEngine =
			scaler.NewDecisionEngine(
				cfg.TargetRPS,
				cfg.MinReplicas,
				cfg.MaxReplicas,
			)
	}

	predictorEngine :=
		predictor.NewFromConfig(
			cfg.PredictorMode,
			cfg.WindowSize,
		)

	recorder :=
		experiment.NewRecorder(
			cfg.ExperimentLogPath,
			cfg.CostPerReplicaHour,
			cfg.PredictorMode,
		)

	log.Printf(
		"Scaler config: predictor=%s window=%d horizon=%ds interval=%v target_rps_per_replica=%.1f min_replicas=%d max_replicas=%d hybrid=%t feedback_weight=%.2f",
		cfg.PredictorMode,
		cfg.WindowSize,
		cfg.PredictionHorizon,
		cfg.ScalingInterval,
		cfg.TargetRPS,
		cfg.MinReplicas,
		cfg.MaxReplicas,
		cfg.HybridMode,
		cfg.HybridFeedbackWeight,
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	sigChan := make(
		chan os.Signal,
		1,
	)

	signal.Notify(
		sigChan,
		os.Interrupt,
	)

	go func() {
		<-sigChan
		log.Println("Shutting down...")
		cancel()
	}()

	go coll.Start(ctx)

	go func() {
		http.HandleFunc(
			"/api/status",
			func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set(
					"Access-Control-Allow-Origin",
					"*",
				)

				w.Header().Set(
					"Access-Control-Allow-Methods",
					"GET, OPTIONS",
				)

				w.Header().Set(
					"Access-Control-Allow-Headers",
					"Content-Type",
				)

				if r.Method == http.MethodOptions {
					w.WriteHeader(
						http.StatusNoContent,
					)
					return
				}

				metrics :=
					coll.GetLatestMetrics()

				history :=
					coll.GetHistory()

				currentRPS := 0.0

				var m models.MetricPoint

				if len(metrics) > 0 {
					m = metrics[0]
					currentRPS = m.RPS
				}

				predictedRPS :=
					predictor.PredictHorizon(
						predictorEngine,
						history,
						cfg.PredictionHorizon,
					)

				var currentReplicas int32

				if exec != nil {
					currentReplicas, _ =
						exec.GetCurrentReplicas(
							r.Context(),
						)
				}

				activeKey :=
					predictor.ActiveControllerKey(
						cfg.PredictorMode,
						cfg.HybridMode,
					)

				controllerComparison :=
					predictor.CompareControllers(
						history,
						5,
						activeKey,
					)

				forecastMetrics :=
					predictor.CompareAll(
						history,
						5,
					)

				expMetrics :=
					recorder.ExperimentMetrics(
						cfg.WattsPerReplica,
					)

				cost :=
					recorder.CostSummary()

				resp := map[string]interface{}{
					"current_rps":           currentRPS,
					"predicted_rps":         predictedRPS,
					"replicas":              currentReplicas,
					"history":               history,
					"predictor_mode":        cfg.PredictorMode,
					"hybrid_mode":           cfg.HybridMode,
					"active_controller":     experiment.ControllerDisplayName(cfg.PredictorMode, cfg.HybridMode),
					"active_controller_key": activeKey,
					"prediction_horizon":    cfg.PredictionHorizon,
					"window_size":           cfg.WindowSize,
					"throughput":            m.Throughput,
					"success_rate":          m.SuccessRate,
					"error_percent":         m.ErrorPercent,
					"latency_p95":           m.LatencyP95,
					"latency_p99":           m.LatencyP99,
					"forecast_metrics":      forecastMetrics,
					"controller_comparison": controllerComparison,
					"experiment_metrics":    expMetrics,
					"novelty":               experiment.NoveltyStatement(),
					"cost_summary":          cost,
					"scale_events":          recorder.RecentScaleEvents(20),
					"scale_event_count":     recorder.ScaleEventCount(),
				}

				w.Header().Set(
					"Content-Type",
					"application/json",
				)

				_ = json.NewEncoder(w).Encode(resp)
			},
		)

		log.Println("API server listening on :8081")

		if err := http.ListenAndServe(
			":8081",
			nil,
		); err != nil {
			log.Printf(
				"API server error: %v",
				err,
			)
		}
	}()

	ticker :=
		time.NewTicker(cfg.ScalingInterval)

	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			metrics :=
				coll.GetLatestMetrics()

			if len(metrics) == 0 {
				continue
			}

			m := metrics[0]

			history :=
				coll.GetHistory()

			predictedRPS :=
				predictor.PredictHorizon(
					predictorEngine,
					history,
					cfg.PredictionHorizon,
				)

			predictedRPS =
				predictor.ClampForecast(
					predictedRPS,
				)

			currentRPS := m.RPS

			if currentRPS < 0 {
				currentRPS = 0
			}

			log.Printf(
				"RPS=%.1f predicted=%.1f p95=%.1fms throughput=%.1f success=%.1f%% errors=%.2f%%",
				currentRPS,
				predictedRPS,
				m.LatencyP95,
				m.Throughput,
				m.SuccessRate,
				m.ErrorPercent,
			)

			snap :=
				models.ExperimentSnapshot{
					Timestamp:         time.Now(),
					CurrentRPS:        currentRPS,
					PredictedRPS:      predictedRPS,
					LatencyP95:        m.LatencyP95,
					LatencyP99:        m.LatencyP99,
					Throughput:        m.Throughput,
					SuccessRate:       m.SuccessRate,
					ErrorPercent:      m.ErrorPercent,
					PredictorMode:     cfg.PredictorMode,
					PredictionHorizon: cfg.PredictionHorizon,
					WindowSize:        cfg.WindowSize,
					HybridMode:        cfg.HybridMode,
				}

			if exec != nil {
				currentReplicas, err :=
					exec.GetCurrentReplicas(ctx)

				if err != nil {
					log.Printf(
						"Failed to get replicas: %v",
						err,
					)
					continue
				}

				snap.Replicas =
					currentReplicas

				var desired int32

				if cfg.HybridMode {
					desired =
						decisionEngine.CalculateHybridReplicas(
							currentReplicas,
							currentRPS,
							predictedRPS,
						)
				} else {
					desired =
						decisionEngine.CalculateDesiredReplicasWithRPS(
							currentReplicas,
							predictedRPS,
						)
				}

				log.Printf(
					"Scaling decision: current=%d desired=%d current_rps=%.1f predicted_rps=%.1f",
					currentReplicas,
					desired,
					currentRPS,
					predictedRPS,
				)

				if desired != currentReplicas {
					scaled, err :=
						exec.ScaleTo(
							ctx,
							desired,
						)

					if err != nil {
						log.Printf(
							"Scaling failed: %v",
							err,
						)
					} else if scaled {
						log.Printf(
							"Scale executed: %d -> %d",
							currentReplicas,
							desired,
						)

						recorder.RecordScaleEvent(
							models.ScaleEvent{
								Timestamp:    time.Now(),
								FromReplicas: currentReplicas,
								ToReplicas:   desired,
								Reason: fmt.Sprintf(
									"predictor=%s horizon=%d",
									cfg.PredictorMode,
									cfg.PredictionHorizon,
								),
								PredictedRPS: predictedRPS,
								CurrentRPS:   currentRPS,
							},
						)
					} else {
						log.Printf(
							"Scale suppressed or unnecessary: %d -> %d",
							currentReplicas,
							desired,
						)
					}
				}
			}

			recorder.RecordSnapshot(snap)

		case <-ctx.Done():
			cost :=
				recorder.CostSummary()

			log.Printf(
				"Final cost summary: method=%s replica_hours=%.2f cost=$%.4f scale_events=%d",
				cost.Method,
				cost.ReplicaHours,
				cost.EstimatedCostUSD,
				cost.ScaleEvents,
			)

			return
		}
	}
}
