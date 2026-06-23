package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

type Collector struct {
	k8sClient   *kubernetes.Clientset
	interval    time.Duration
	namespace   string
	labelSelector string
	metricStore []models.MetricPoint
	httpClient  *http.Client
	history     []float64
	historySize int
	historyIdx  int
	historyFull bool
	mu          sync.RWMutex
}

func NewCollector(interval time.Duration, historySize int, namespace, labelSelector string) (*Collector, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		return nil, err
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	if historySize < 10 {
		historySize = 60
	}
	if namespace == "" {
		namespace = "default"
	}
	if labelSelector == "" {
		labelSelector = "app=demo-app"
	}
	history := make([]float64, historySize)
	return &Collector{
		k8sClient:     clientset,
		interval:      interval,
		namespace:     namespace,
		labelSelector: labelSelector,
		metricStore:   make([]models.MetricPoint, 0),
		httpClient:    &http.Client{Timeout: 5 * time.Second},
		history:       history,
		historySize:   historySize,
		historyIdx:    0,
	}, nil
}

func (c *Collector) Start(ctx context.Context) {
	ticker := time.NewTicker(c.interval)
	log.Printf("Metrics collector started, fetching every %v", c.interval)
	for {
		select {
		case <-ticker.C:
			if err := c.collectMetrics(ctx); err != nil {
				log.Printf("Error collecting metrics: %v", err)
			}
		case <-ctx.Done():
			log.Println("Metrics collector stopped")
			return
		}
	}
}

func (c *Collector) GetHistory() []float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if !c.historyFull && c.historyIdx == 0 {
		return []float64{}
	}

	if !c.historyFull {
		history := make([]float64, c.historyIdx)
		copy(history, c.history[:c.historyIdx])
		return history
	}

	history := make([]float64, c.historySize)
	n := copy(history, c.history[c.historyIdx:])
	copy(history[n:], c.history[:c.historyIdx])
	return history
}

func (c *Collector) collectMetrics(ctx context.Context) error {
	pods, err := c.k8sClient.CoreV1().Pods(c.namespace).List(ctx, metav1.ListOptions{
		LabelSelector: c.labelSelector,
	})
	if err != nil {
		return fmt.Errorf("failed to list pods: %w", err)
	}

	var totalRPS, totalP95, totalP99 float64
	var totalErrors, totalRequests, totalSuccess float64
	var count int

	for _, pod := range pods.Items {
		podIP := pod.Status.PodIP
		if podIP == "" {
			continue
		}
		url := fmt.Sprintf("http://%s:8080/api/metrics", podIP)
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			continue
		}
		resp, err := c.httpClient.Do(req)
		if err != nil {
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			continue
		}
		var raw struct {
			CurrentRPS      uint64  `json:"current_rps"`
			AvgResponseTime uint64  `json:"avg_response_time"`
			P95ResponseTime uint64  `json:"p95_response_time"`
			P99ResponseTime uint64  `json:"p99_response_time"`
			ErrorCount      uint64  `json:"error_count"`
			TotalRequests   uint64  `json:"total_requests"`
			SuccessCount    uint64  `json:"success_count"`
		}
		if err := json.Unmarshal(body, &raw); err != nil {
			continue
		}
		totalRPS += float64(raw.CurrentRPS)
		totalP95 += float64(raw.P95ResponseTime)
		totalP99 += float64(raw.P99ResponseTime)
		totalErrors += float64(raw.ErrorCount)
		totalRequests += float64(raw.TotalRequests)
		totalSuccess += float64(raw.SuccessCount)
		count++
	}

	if count == 0 {
		return fmt.Errorf("no healthy pods found")
	}

	avgP95 := totalP95 / float64(count)
	avgP99 := totalP99 / float64(count)

	var successRate, errorPercent float64
	if totalRequests > 0 {
		successRate = (totalSuccess / totalRequests) * 100
		errorPercent = (totalErrors / totalRequests) * 100
	}

	point := models.MetricPoint{
		Timestamp:     time.Now(),
		PodName:       "aggregate",
		RPS:           totalRPS,
		Throughput:    totalRPS,
		SuccessRate:   successRate,
		ErrorPercent:  errorPercent,
		ErrorRate:     totalErrors / float64(count),
		LatencyP95:    avgP95 / 1000,
		LatencyP99:    avgP99 / 1000,
		TotalRequests: uint64(totalRequests),
	}

	c.mu.Lock()
	c.metricStore = append(c.metricStore, point)
	if len(c.metricStore) > 1000 {
		c.metricStore = c.metricStore[len(c.metricStore)-1000:]
	}

	c.history[c.historyIdx] = totalRPS
	c.historyIdx = (c.historyIdx + 1) % c.historySize
	if c.historyIdx == 0 {
		c.historyFull = true
	}
	c.mu.Unlock()

	log.Printf("Collected RPS=%.2f throughput=%.2f success=%.1f%% errors=%.2f%% p95=%.1fms across %d pods",
		totalRPS, totalRPS, successRate, errorPercent, avgP95/1000, count)
	return nil
}

func (c *Collector) GetLatestMetrics() []models.MetricPoint {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if len(c.metricStore) == 0 {
		return []models.MetricPoint{}
	}
	last := c.metricStore[len(c.metricStore)-1]
	return []models.MetricPoint{last}
}

func (c *Collector) GetAllMetrics() []models.MetricPoint {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]models.MetricPoint, len(c.metricStore))
	copy(out, c.metricStore)
	return out
}

func (c *Collector) Interval() time.Duration {
	return c.interval
}
