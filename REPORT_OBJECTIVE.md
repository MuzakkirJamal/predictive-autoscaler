# Project Objective

The objective of this project is to design and implement a Kubernetes-native predictive autoscaling system that forecasts incoming application traffic and proactively adjusts pod replicas to maintain performance, improve resource utilization, and reduce response latency under dynamic workloads.

## Specific Objectives

1. Build a Go-based scaler service that collects real-time workload metrics from a target application.
2. Apply adaptive exponential smoothing to predict near-future request rate (RPS) using recent traffic history.
3. Convert predictions into explainable scaling decisions (scale up, hold, or scale down) within safe replica limits.
4. Integrate the scaler with Kubernetes using RBAC-enabled manifests for secure and automated execution.
5. Provide a dashboard that visualizes current vs predicted load, scaling recommendations, model accuracy, and recent scale events for transparency and evaluation.
6. Demonstrate proactive autoscaling behavior in a reproducible demo environment using Minikube and synthetic traffic generation.
