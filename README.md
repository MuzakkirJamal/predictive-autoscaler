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

## Notes

- Default scaler decision target is 10 RPS per replica with limits 1..10.
- Dashboard recommendations reflect these limits.
- Prediction error around single-digit to low-teen percentages is expected under bursty traffic.

## License

MIT License (see `LICENSE`).
