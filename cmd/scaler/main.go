package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/internal/collector"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/config"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/experiment"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/predictor"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/scaler"
	"github.com/MuzakkirJamal/predictive-autoscaler/internal/workload"
	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

func maxReplicasDescription(max int32) string {
	if max <= 0 {
		return "unbounded"
	}
	return strconv.FormatInt(int64(max), 10)
}

func experimentMeasurementReady(runID string, warmupSeconds int, scalerStartedAt, now time.Time, metric models.MetricPoint) bool {
	if runID == "" || warmupSeconds <= 0 {
		return true
	}
	return !now.Before(scalerStartedAt.Add(time.Duration(warmupSeconds)*time.Second)) &&
		metric.WindowComplete &&
		metric.RPS > 0
}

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

	traceVersion, traceHash := "", ""
	var tracePattern []float64
	switch cfg.WorkloadTrace {
	case string(workload.GoogleTrace):
		tracePattern = workload.GoogleTracePattern()
	case string(workload.AlibabaTrace):
		tracePattern = workload.AlibabaTracePattern()
	case string(workload.Synthetic):
		tracePattern = workload.SyntheticBurstPattern()
	}
	if tracePattern != nil {
		traceVersion = workload.TraceDefinitionVersion
		traceHash, err = workload.HashPattern(tracePattern)
		if err != nil {
			log.Fatalf("Failed to hash workload trace: %v", err)
		}
	}

	controllerName := experiment.ControllerDisplayName(cfg.PredictorMode, cfg.HybridMode)
	manifest := models.ExperimentRunManifest{
		RunID:        cfg.ExperimentRunID,
		Controller:   controllerName,
		TraceName:    cfg.WorkloadTrace,
		TraceVersion: traceVersion,
		TraceHash:    traceHash,
		TraceSeed:    cfg.TraceSeed,
		Status:       "running",
		Configuration: map[string]string{
			"collection_interval":            cfg.CollectionInterval.String(),
			"scaling_interval":               cfg.ScalingInterval.String(),
			"target_rps_per_replica":         strconv.FormatFloat(cfg.TargetRPS, 'f', -1, 64),
			"min_replicas":                   strconv.FormatInt(int64(cfg.MinReplicas), 10),
			"max_replicas":                   maxReplicasDescription(cfg.MaxReplicas),
			"predictor_mode":                 cfg.PredictorMode,
			"window_size":                    strconv.Itoa(cfg.WindowSize),
			"prediction_horizon_samples":     strconv.Itoa(cfg.PredictionHorizon),
			"hybrid_mode":                    strconv.FormatBool(cfg.HybridMode),
			"hybrid_feedback_weight":         strconv.FormatFloat(cfg.HybridFeedbackWeight, 'f', -1, 64),
			"deployment_name":                cfg.DeploymentName,
			"namespace":                      cfg.Namespace,
			"history_size":                   strconv.Itoa(cfg.HistorySize),
			"scale_cooldown":                 cfg.ScaleCooldown.String(),
			"cost_per_replica_hour_usd":      strconv.FormatFloat(cfg.CostPerReplicaHour, 'f', -1, 64),
			"watts_per_replica_estimate":     strconv.FormatFloat(cfg.WattsPerReplica, 'f', -1, 64),
			"experiment_log_path":            cfg.ExperimentLogPath,
			"load_generator_log_path":        cfg.LoadGeneratorLogPath,
			"warmup_seconds":                 strconv.Itoa(cfg.ExperimentWarmupSec),
			"initial_replicas":               strconv.FormatInt(int64(cfg.InitialReplicas), 10),
			"workload_step_duration_seconds": strconv.Itoa(cfg.WorkloadStepDurationSec),
			"load_generator_concurrency":     strconv.Itoa(cfg.LoadGeneratorConcurrency),
			"load_generator_queue_size":      strconv.Itoa(cfg.LoadGeneratorQueueSize),
			"load_generator_request_timeout": cfg.LoadGeneratorRequestTimeout.String(),
		},
		Environment: map[string]string{
			"go_version":   runtime.Version(),
			"os":           runtime.GOOS,
			"architecture": runtime.GOARCH,
		},
		Artifacts: map[string]string{},
	}
	if exec != nil {
		version, versionErr := exec.KubernetesServerVersion()
		if versionErr != nil {
			manifest.Environment["kubernetes_server_version_error"] = versionErr.Error()
			log.Printf("Failed to read Kubernetes server version for run metadata: %v", versionErr)
		} else {
			manifest.Environment["kubernetes_server_version"] = version
		}
	}
	if cfg.LoadGeneratorLogPath != "" {
		manifest.Artifacts["load_generator_records"] = cfg.LoadGeneratorLogPath
	}
	recorder, err := experiment.NewRecorder(cfg.ExperimentLogPath, cfg.CostPerReplicaHour, manifest)
	if err != nil {
		log.Fatalf("Failed to initialize experiment recorder: %v", err)
	}
	log.Printf("Experiment run started: run_id=%s records=%s manifest=%s", recorder.RunID(), recorder.LogPath(), recorder.LogPath()+".manifest.json")
	defer func() {
		if err := recorder.Close("process_exit"); err != nil {
			log.Printf("Failed to finalize experiment record: %v", err)
		}
	}()

	log.Printf(
		"Scaler config: predictor=%s window=%d horizon_samples=%d collection_interval=%v scaling_interval=%v target_rps_per_replica=%.1f min_replicas=%d max_replicas=%s hybrid=%t feedback_weight=%.2f",
		cfg.PredictorMode,
		cfg.WindowSize,
		cfg.PredictionHorizon,
		cfg.CollectionInterval,
		cfg.ScalingInterval,
		cfg.TargetRPS,
		cfg.MinReplicas,
		maxReplicasDescription(cfg.MaxReplicas),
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

	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Println("Shutting down...")
		cancel()
	}()

	scalerStartedAt := time.Now()
	measurementStarted := cfg.ExperimentRunID == "" || cfg.ExperimentWarmupSec <= 0
	measurementPrimed := false
	if !measurementStarted {
		log.Printf("Experiment collector priming period: warmup=%ds; scaling decisions and experiment snapshots wait for a complete positive-traffic window",
			cfg.ExperimentWarmupSec)
	}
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
					replicas, replicaErr := exec.GetCurrentReplicas(r.Context())
					if replicaErr != nil {
						http.Error(w, "unable to read deployment replicas: "+replicaErr.Error(), http.StatusServiceUnavailable)
						return
					}
					currentReplicas = replicas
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
						cfg.PredictionHorizon,
						activeKey,
					)

				forecastMetrics :=
					predictor.CompareAllHorizon(
						history,
						5,
						cfg.PredictionHorizon,
					)

				expMetrics :=
					recorder.ExperimentMetrics(
						cfg.WattsPerReplica,
					)

				cost :=
					recorder.CostSummary()

				resp := map[string]interface{}{
					"current_rps":                currentRPS,
					"predicted_rps":              predictedRPS,
					"replicas":                   currentReplicas,
					"history":                    history,
					"predictor_mode":             cfg.PredictorMode,
					"hybrid_mode":                cfg.HybridMode,
					"active_controller":          experiment.ControllerDisplayName(cfg.PredictorMode, cfg.HybridMode),
					"active_controller_key":      activeKey,
					"prediction_horizon":         cfg.PredictionHorizon,
					"prediction_horizon_samples": cfg.PredictionHorizon,
					"window_size":                cfg.WindowSize,
					"throughput":                 m.Throughput,
					"success_rate":               m.SuccessRate,
					"error_percent":              m.ErrorPercent,
					"latency_p95":                m.LatencyP95,
					"latency_p99":                m.LatencyP99,
					"observed_window_complete":   m.WindowComplete,
					"responding_pods":            m.RespondingPods,
					"missing_pods":               m.MissingPods,
					"rate_invalid_pods":          m.RateInvalidPods,
					"rate_invalid_pod_names":     m.RateInvalidPodNames,
					"forecast_metrics":           forecastMetrics,
					"controller_comparison":      controllerComparison,
					"experiment_metrics":         expMetrics,
					"novelty":                    experiment.NoveltyStatement(),
					"cost_summary":               cost,
					"scale_events":               recorder.RecentScaleEvents(20),
					"scale_event_count":          recorder.ScaleEventCount(),
					"scale_action_counts":        recorder.ScaleActionCounts(),
					"experiment_run_id":          recorder.RunID(),
					"dashboard_sampled_at":       time.Now().UTC(),
				}

				if err := recorder.RecordDashboardStatus(resp); err != nil {
					log.Printf("Failed to persist live dashboard status: %v", err)
					http.Error(w, "unable to persist dashboard status: "+err.Error(), http.StatusInternalServerError)
					return
				}
				w.Header().Set(
					"Content-Type",
					"application/json",
				)

				if err := json.NewEncoder(w).Encode(resp); err != nil {
					log.Printf("Failed to encode dashboard status: %v", err)
				}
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
	var lastMetricTimestamp time.Time

	for {
		select {
		case <-ticker.C:
			metrics :=
				coll.GetLatestMetrics()

			if len(metrics) == 0 {
				continue
			}

			m := metrics[0]
			if !m.Timestamp.After(lastMetricTimestamp) {
				continue
			}
			lastMetricTimestamp = m.Timestamp

			if !measurementStarted {
				if !experimentMeasurementReady(cfg.ExperimentRunID, cfg.ExperimentWarmupSec, scalerStartedAt, time.Now(), m) {
					continue
				}
				if !measurementPrimed {
					coll.ResetHistory(m.RPS)
					measurementPrimed = true
					log.Printf("Experiment forecast history seeded from first complete positive-traffic window: observed_rps=%.2f",
						m.RPS)
					continue
				}
				measurementStarted = true
				measurementStart := time.Now().UTC()
				if err := recorder.RecordMeasurementStart(measurementStart); err != nil {
					log.Printf("Failed to persist experiment measurement start: %v", err)
					_ = recorder.Close("failed")
					return
				}
				log.Printf("Experiment measurement phase started: observed_rps=%.2f responding_pods=%d",
					m.RPS, m.RespondingPods)
			}

			if !m.WindowComplete {
				log.Printf("Skipping scale decision for incomplete metric window: responding_pods=%d missing_pods=%d rate_invalid_pods=%d", m.RespondingPods, m.MissingPods, m.RateInvalidPods)
			}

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
					Timestamp:             time.Now(),
					CurrentRPS:            currentRPS,
					PredictedRPS:          predictedRPS,
					LatencyP95:            m.LatencyP95,
					LatencyP99:            m.LatencyP99,
					Throughput:            m.Throughput,
					SuccessRate:           m.SuccessRate,
					ErrorPercent:          m.ErrorPercent,
					PredictorMode:         cfg.PredictorMode,
					PredictionHorizon:     cfg.PredictionHorizon,
					WindowSize:            cfg.WindowSize,
					HybridMode:            cfg.HybridMode,
					HybridFeedbackWeight:  cfg.HybridFeedbackWeight,
					EffectiveRPS:          predictedRPS,
					RespondingPods:        m.RespondingPods,
					MissingPods:           m.MissingPods,
					RateInvalidPods:       m.RateInvalidPods,
					CollectionIntervalSec: m.IntervalSec,
					WindowComplete:        m.WindowComplete,
					IntervalRequests:      m.IntervalRequests,
					IntervalSuccesses:     m.IntervalSuccesses,
					IntervalErrors:        m.IntervalErrors,
					PodSamples:            m.PodSamples,
					PreReadyBaselineUses:  m.PreReadyBaselineUses,
					MissingPodNames:       m.MissingPodNames,
					RateInvalidPodNames:   m.RateInvalidPodNames,
				}
			if cfg.HybridMode {
				snap.EffectiveRPS = scaler.EffectiveHybridRPS(predictedRPS, currentRPS, cfg.HybridFeedbackWeight)
			}

			if exec != nil {
				state, err := exec.GetDeploymentState(ctx)
				if err != nil {
					log.Printf("Failed to get deployment state: %v", err)
					if m.WindowComplete {
						desired := decisionEngine.CalculateDesiredReplicasWithRPS(0, snap.EffectiveRPS)
						action := models.ScaleEvent{
							Timestamp: time.Now().UTC(), Outcome: "state_read_failed",
							DesiredReplicas: desired, Reason: err.Error(),
							PredictedRPS: predictedRPS, CurrentRPS: currentRPS,
						}
						if recordErr := recorder.RecordScaleAction(action); recordErr != nil {
							log.Printf("Failed to persist scale action: %v", recordErr)
							_ = recorder.Close("failed")
							return
						}
					}
					if recordErr := recorder.RecordSnapshot(snap); recordErr != nil {
						log.Printf("Failed to persist experiment snapshot: %v", recordErr)
						_ = recorder.Close("failed")
						return
					}
					continue
				}

				currentReplicas := state.ActualReplicas
				if currentReplicas == 0 {
					currentReplicas = state.ReadyReplicas
				}
				snap.Replicas = currentReplicas
				snap.DesiredReplicas = state.DesiredReplicas
				snap.ReadyReplicas = state.ReadyReplicas
				snap.PodReadiness = state.Pods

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
				snap.DesiredReplicas = desired

				log.Printf(
					"Scaling decision: current=%d desired=%d current_rps=%.1f predicted_rps=%.1f",
					currentReplicas,
					desired,
					currentRPS,
					predictedRPS,
				)

				if m.WindowComplete && desired != state.DesiredReplicas {
					result, scaleErr := exec.ScaleToWithResult(ctx, desired)
					event := models.ScaleEvent{
						Timestamp:       time.Now().UTC(),
						Outcome:         result.Outcome,
						DesiredReplicas: desired,
						FromReplicas:    result.From,
						ToReplicas:      result.To,
						ReadyReplicas:   state.ReadyReplicas,
						Reason:          fmt.Sprintf("controller=%s horizon_samples=%d", controllerName, cfg.PredictionHorizon),
						PredictedRPS:    predictedRPS,
						CurrentRPS:      currentRPS,
					}
					if scaleErr != nil {
						event.Outcome = "failed"
						event.Error = scaleErr.Error()
						log.Printf("Scaling failed: %v", scaleErr)
					} else {
						log.Printf("Scale action outcome=%s: %d -> %d (desired=%d)", result.Outcome, result.From, result.To, desired)
					}
					if recordErr := recorder.RecordScaleAction(event); recordErr != nil {
						log.Printf("Failed to persist scale action: %v", recordErr)
						_ = recorder.Close("failed")
						return
					}
				}
			}

			if recordErr := recorder.RecordSnapshot(snap); recordErr != nil {
				log.Printf("Failed to persist experiment snapshot: %v", recordErr)
				_ = recorder.Close("failed")
				return
			}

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
			if err := recorder.Close("completed"); err != nil {
				log.Printf("Failed to finalize experiment record: %v", err)
			}

			return
		}
	}
}
