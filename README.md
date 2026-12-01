# Predictive Autoscaler

A Kubernetes-native autoscaling demo project that predicts workload (RPS) and scales a target deployment proactively.  
This project includes:

- A Go-based scaler service
- A demo e-commerce app that exposes live metrics
- A React dashboard for visualization, prediction analytics, and scale events

## Key Features

- Predictive autoscaling based on traffic history
- Adaptive exponential smoothing predictor (auto-tunes alpha on recent history)
- Real-time dashboard with:
  - Current vs Predicted RPS chart
  - Scale signal and replica recommendation
  - Prediction error and trend insights
  - Accuracy table (MAE, RMSE, MAPE, Bias)
  - Recent scale events timeline
- Kubernetes manifests for deployment, service account, and RBAC

## Project Structure

```text
cmd/
  demo-app/       # Traffic-generating sample app + /api/metrics
  scaler/         # Predictive scaler service
internal/
  collector/      # Pod metrics collection
  predictor/      # Forecasting logic
  scaler/         # Scaling decision + Kubernetes executor
k8s/manifests/    # Deployments, services, RBAC
web/dashboard/    # React dashboard UI
```

## Tech Stack

- Go 1.21+
- Kubernetes (tested with Minikube + Docker driver)
- React (Create React App + Recharts)
- Docker / Minikube image build pipeline

## Quick Start (Minikube)

### 1) Start cluster

```powershell
minikube start --driver=docker
kubectl config use-context minikube
```

### 2) Build images into Minikube

```powershell
minikube image build -t demo-app:latest -f .\Dockerfile.demo-app .
minikube image build -t scaler:latest -f .\Dockerfile.scaler .
minikube image build -t trace-workload:latest -f .\Dockerfile.trace-workload .
Push-Location .\web\dashboard
npm run build
minikube image build -t dashboard:latest -f .\Dockerfile .
Pop-Location
```

Build the dashboard from its own directory: its Dockerfile copies the local
`build` directory, and passing `.\web\dashboard` as a context from the
repository root can fail with Minikube's Windows path conversion.

### 3) Deploy manifests

```powershell
kubectl apply -f .\k8s\manifests\scaler-serviceaccount.yaml
kubectl apply -f .\k8s\manifests\scaler-role.yaml
kubectl apply -f .\k8s\manifests\scaler-rolebinding.yaml
kubectl apply -f .\k8s\manifests\demo-app-deployment.yaml
kubectl apply -f .\k8s\manifests\demo-app-service.yaml
kubectl apply -f .\k8s\manifests\scaler-deployment.yaml
kubectl apply -f .\scaler-service.yaml
kubectl apply -f .\web\dashboard\dashboard-deployment.yaml
kubectl rollout restart deployment/demo-app deployment/predictive-scaler deployment/dashboard
kubectl rollout status deployment/demo-app
kubectl rollout status deployment/predictive-scaler
kubectl rollout status deployment/dashboard
```

### 4) Port-forward for local access

```powershell
kubectl port-forward -n default deployment/dashboard 3000:80
kubectl port-forward -n default svc/predictive-scaler 8081:8081
```

Open dashboard: [http://127.0.0.1:3000](http://127.0.0.1:3000)

### 5) Generate load

```powershell
kubectl run loadgen --image=alpine/curl -it --rm --restart=Never -- sh -c 'while true; do i=0; while [ $i -lt 300 ]; do curl -s http://demo-app-service.default.svc.cluster.local:8080/ >/dev/null; i=$((i+1)); done; sleep 0.05; done'
```

## API Endpoints

- Scaler status: `GET /api/status` (port 8081)
- Demo app metrics: `GET /api/metrics` (port 8080)



### Recommended Demo Terminals

Terminal A (dashboard):

```powershell
kubectl port-forward -n default deployment/dashboard 3000:80
```

Terminal B (scaler API):

```powershell
kubectl port-forward -n default svc/predictive-scaler 8081:8081
```

Terminal C (scaler logs):

```powershell
kubectl logs -n default -l app=scaler -f
```

Terminal D (replica watch):

```powershell
kubectl get deploy demo-app -n default -w
```

Terminal E (load generator):

```powershell
kubectl run loadgen --image=alpine/curl -it --rm --restart=Never -- sh -c 'while true; do i=0; while [ $i -lt 300 ]; do curl -s http://demo-app-service.default.svc.cluster.local:8080/ >/dev/null; i=$((i+1)); done; sleep 0.05; done'
```


### Screenshots 

- Dashboard under low load
  <img width="1718" height="978" alt="Screenshot 2026-04-26 201157" src="https://github.com/user-attachments/assets/c3b33c32-5c48-4cc9-988e-ba3fa0f38940" />

- Dashboard under high load
  <img width="1641" height="970" alt="Screenshot 2026-04-26 201354" src="https://github.com/user-attachments/assets/2f092106-c5b0-4e95-97c9-1dd9f6f0ccb1" />
  <img width="1611" height="972" alt="Screenshot 2026-04-26 201455" src="https://github.com/user-attachments/assets/c82309f2-339e-4a9f-a90b-ef7cc91764d7" />

- Terminal output showing replica change events
  <img width="1239" height="927" alt="Screenshot 2026-04-26 202312" src="https://github.com/user-attachments/assets/ec80338d-1a02-4fc1-bff3-81883f7e169e" />
  <img width="880" height="323" alt="Screenshot 2026-04-26 202218" src="https://github.com/user-attachments/assets/26de3a1c-bb60-4787-9c4a-fca5543ecd94" />

- Accuracy Table
  <img width="1512" height="263" alt="Screenshot 2026-04-26 201545" src="https://github.com/user-attachments/assets/0eb74875-d975-4aa8-980e-c09cdb83f5a5" />

## Technical methodology and controller settings

The system is evaluated empirically; the implementation does not establish a
formal PD-equivalent stability guarantee. Controller equations, predictor
settings, measurement semantics, limitations of the current recorder, and a
matched-run protocol are documented in
[docs/EXPERIMENTAL_METHODS.md](./docs/EXPERIMENTAL_METHODS.md).

### Matched Hybrid feedback sweep

The scaler records each run to a unique JSONL file and sidecar manifest under
`/var/lib/predictive-autoscaler`. The Kubernetes manifests mount that location
from the `predictive-autoscaler-experiment-data` PVC. The trace generator writes
separate client-side JSONL records there, including scheduled/offered,
dispatched, completed, successful, failed, timed-out, HTTP status, and latency
counts.

After building the images and applying the manifests, run this from PowerShell
to execute the seven-policy matched campaign with three repetitions (this starts
real cluster workloads):

```powershell
$outputDirectory = Join-Path ".\experiment-results" ("matched-synthetic-" + (Get-Date -Format "yyyyMMdd-HHmmss"))
.\scripts\run-matched-experiments.ps1 -TraceType synthetic -StepDurationSeconds 5 -WarmupSeconds 60 -FeedbackWeights @(-1, 0, 0.1, 0.3, 0.5, 0.7, 1.0) -Repetitions 3 -OutputDirectory $outputDirectory
```

The seven policies are the custom last-value reactive baseline (`-1`),
Adaptive Window (`0`), and Adaptive Hybrid at weights `0.1`, `0.3`, `0.5`,
`0.7`, and `1.0`. The script randomizes each repetition using a recorded seed,
uses the same trace,
resource settings, replica limits, and capacity mapping for each weight, resets
the application replicas, and gathers logs plus environment metadata into
the new `$outputDirectory`. The runner refuses to use an existing output
directory unless `-Resume` is explicitly supplied with a validated `-SkipRuns`
prefix. `-WarmupSeconds` is a startup stabilization delay
before the measured trace, not a warm-up traffic phase. Set `-Repetitions 3`
to run three independently ordered sweeps using sequential reproducible order
seeds. Each run's gate is based on complete windows relative to the expected
measurement snapshot count; summaries separately report scale-up and
scale-down transition completeness, missing-pod scrapes, invalid rate
baselines, and desired/actual/ready replicas. Ineligible runs are preserved
with rejection reasons while the remaining runs continue. The default
synthetic trace lasts roughly 500 seconds of offered-load
phases per weight, plus startup stabilization and request-drain time. Inspect
the `run_id`, monotonic measurement elapsed times, wall timestamps, and
load-generator durations across local metadata, scaler manifests, scaler
records, and load-generator records before analyzing. After load completes,
the runner waits for scale actions and readiness to settle (up to 120 seconds
by default); adjust `-SettleTimeoutSeconds` only when the testbed's startup
behavior justifies it. A timed-out or unobservable settlement is recorded and
is not comparison-eligible. The sweep does not
calibrate per-replica capacity or establish that the client sustained every
requested load phase.

To resume an interrupted sweep, pass `-Resume`, the same explicit
`-OutputDirectory`, and `-SkipRuns` with the number of completed per-run
summaries. The runner validates the per-run integrity sidecar, artifact hashes,
summary and metadata linkage, and the prefix of the same randomized policy
order. Runs produced before the integrity sidecar was introduced cannot be
resumed by this validation path. By default, an existing output directory is
rejected; resume also refuses directories with an existing
`campaign-summary.json`, which is never overwritten.

## Notes

- Default scaler decision target is 10 RPS per replica with a minimum of 1 and no configured maximum. The Kubernetes API uses signed 32-bit replica counts, and actual scheduling remains bounded by cluster resources.
- Default forecast horizon is 2 samples; with 5-second collection and 10-second scaling intervals this corresponds to a nominal 10-second lead.
- Dashboard recommendations reflect these limits.
- The 10 RPS-per-replica value is a nominal configuration and must be calibrated against the application and resource configuration before interpreting results.
- No canonical experiment dataset or matched repeated controller comparison is currently included in the repository. Demo screenshots are illustrative and should not be treated as validated experimental results.

## License

MIT License (see `LICENSE`).
