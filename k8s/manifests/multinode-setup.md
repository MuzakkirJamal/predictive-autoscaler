# Multi-node Minikube setup for distributed validation.
#
# Prerequisites:
#   minikube version >= 1.25
#
# Start a 3-node cluster:
#   minikube start --nodes 3 -p predictive-cluster
#
# Or 5 nodes (recommended for paper experiments):
#   minikube start --nodes 5 -p predictive-cluster
#
# Verify nodes:
#   kubectl get nodes
#
# Deploy the stack:
#   eval $(minikube docker-env -p predictive-cluster)
#   docker build -f Dockerfile.demo-app -t demo-app:latest .
#   docker build -f Dockerfile.scaler -t scaler:latest .
#   docker build -f Dockerfile.trace-workload -t trace-workload:latest .
#   kubectl apply -f k8s/manifests/
#   kubectl apply -f scaler-service.yaml
#
# Run Google trace experiment:
#   kubectl apply -f k8s/manifests/trace-workload-job.yaml
#
# Experiment configurations (apply as env overrides on scaler deployment):
#
# Ablation study (window sizes):
#   WINDOW_SIZE=3 | 5 | 7 | 10  with PREDICTOR_MODE=adaptive_exponential
#
# Horizon study:
#   PREDICTION_HORIZON=1 | 2 | 5 | 10 (samples; 2 samples = 10s at 5s collection)
#
# Baseline comparison (run offline):
#   go run ./cmd/experiment baselines
#   go run ./cmd/experiment ablation
#   go run ./cmd/experiment horizon
#   go run ./cmd/experiment trace
#
# Hybrid controller:
#   HYBRID_MODE=true HYBRID_FEEDBACK_WEIGHT=0.3
#
# Matched feedback sensitivity sweep (executes real Kubernetes workloads):
#   .\scripts\run-matched-experiments.ps1 -TraceType synthetic
#
# Reproducibility metadata:
#   Go version:       1.21 (scaler), 1.26 (demo-app Dockerfile)
#   Docker:           multi-stage golang:1.21-alpine / golang:1.26-alpine
#   Sampling interval: 5s (COLLECTION_INTERVAL)
#   Scaling interval:  10s (SCALING_INTERVAL)
#   History buffer:    60 samples (HISTORY_SIZE)
#   Experiment runs:  use cmd/experiment for offline; live runs log to EXPERIMENT_LOG_PATH
#
# These are repository defaults and image tags, not evidence of the environment
# used for any past run. Record the actual node roles, allocatable resources,
# software versions, image digests, run configuration, and raw outputs for each
# trial. See docs/EXPERIMENTAL_METHODS.md for metric definitions and the matched
# experiment protocol.
