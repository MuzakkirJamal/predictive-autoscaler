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
minikube image build -t dashboard:latest -f .\web\dashboard\Dockerfile .\web\dashboard
```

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

## Project Demo (For Presentation)

### Live Demo Flow (2-3 minutes)

1. Show dashboard with low/idle traffic.
2. Start synthetic load and point out:
   - Current RPS rising
   - Predicted RPS tracking ahead/alongside
   - Scale signal and recommended replicas
3. Show autoscaling reaction:
   - Deployment replica count changes in terminal
   - Recent Scale Events table updates
4. Stop load and highlight stabilization:
   - RPS falls
   - Prediction follows
   - Scale-down behavior appears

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

### Viva Talking Points

- "This is predictive autoscaling, not purely reactive threshold-based scaling."
- "We use adaptive exponential smoothing to tune forecast sensitivity as traffic changes."
- "Dashboard reports both operational metrics and model-quality metrics (MAE, RMSE, MAPE, Bias)."
- "Recent scale-event timeline improves explainability of autoscaling decisions."

### Suggested Screenshots for README

- Dashboard under low load
- Dashboard under high load
- Terminal output showing replica change events

## Notes

- Default scaler decision target is 10 RPS per replica with limits 1..10.
- Dashboard recommendations reflect these limits.
- Prediction error around single-digit to low-teen percentages is expected under bursty traffic.

## License

MIT License (see `LICENSE`).
