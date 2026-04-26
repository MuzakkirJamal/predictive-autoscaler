package models

import "time"

type MetricPoint struct {
    Timestamp   time.Time `json:"timestamp"`
    PodName     string    `json:"pod_name"`
    CPUUsage    float64   `json:"cpu_usage"`
    MemoryUsage float64   `json:"memory_usage"`
    RPS         float64   `json:"rps"`
    ErrorRate   float64   `json:"error_rate"`
    LatencyP99  float64   `json:"latency_p99"`
}

type MetricBatch struct {
    StartTime time.Time     `json:"start_time"`
    EndTime   time.Time     `json:"end_time"`
    Points    []MetricPoint `json:"points"`
}
