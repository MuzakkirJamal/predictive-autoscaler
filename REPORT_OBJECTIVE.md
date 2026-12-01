# Project Objective

The objective of this project is to design and implement a Kubernetes-native predictive autoscaling system that forecasts incoming application traffic and proactively adjusts pod replicas to maintain performance, improve resource utilization, and reduce response latency under dynamic workloads.

## Specific Objectives

1. Build a Go-based scaler service that collects real-time workload metrics from a target application.
2. Forecast the near-future request rate (RPS) from recent traffic history and separate the forecast target from the current observed load used in feedback correction.
3. Convert predictions into explainable scaling decisions (scale up, hold, or scale down) within safe replica limits and compare the adaptive window policy against current-measurement and hybrid baselines under the same capacity mapping.
4. Integrate the scaler with Kubernetes using RBAC-enabled manifests for secure and automated execution.
5. Provide a dashboard that visualizes current vs predicted load, scaling recommendations, model accuracy, and recent scale events for transparency and evaluation.
6. Demonstrate proactive autoscaling behavior in a reproducible demo environment using Minikube and synthetic traffic generation.
7. Keep the controller interpretation empirical: the project evaluates Hybrid control as a practical control law with a tunable feedback weight, rather than claiming a formal PD-equivalent stability proof without the corresponding discrete-time model validation.
