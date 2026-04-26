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
	metricStore []models.MetricPoint
	httpClient  *http.Client
	history     []float64 // ring buffer of RPS values
	historySize int
	historyIdx  int
	historyFull bool
	mu          sync.RWMutex
}

func NewCollector(interval time.Duration) (*Collector, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		return nil, err
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	historySize := 60 // keep last 60 samples (5 minutes with 5s interval)
	history := make([]float64, historySize)
	return &Collector{
		k8sClient:   clientset,
		interval:    interval,
		metricStore: make([]models.MetricPoint, 0),
		httpClient:  &http.Client{Timeout: 5 * time.Second},
		history:     history,
		historySize: historySize,
		historyIdx:  0,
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

// GetHistory returns the recorded RPS history (non‑zero portion of ring buffer)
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

	// Return full ring buffer in insertion order (oldest first).
	history := make([]float64, c.historySize)
	n := copy(history, c.history[c.historyIdx:])
	copy(history[n:], c.history[:c.historyIdx])
	return history
}

func (c *Collector) collectMetrics(ctx context.Context) error {
	pods, err := c.k8sClient.CoreV1().Pods("default").List(ctx, metav1.ListOptions{
		LabelSelector: "app=demo-app",
	})
	if err != nil {
		return fmt.Errorf("failed to list pods: %w", err)
	}

	var totalRPS float64
	var totalLatency float64
	var totalErrors float64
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
			CurrentRPS      uint64 `json:"current_rps"`
			AvgResponseTime uint64 `json:"avg_response_time"`
			ErrorCount      uint64 `json:"error_count"`
			TotalRequests   uint64 `json:"total_requests"`
		}
		if err := json.Unmarshal(body, &raw); err != nil {
			continue
		}
		totalRPS += float64(raw.CurrentRPS)
		totalLatency += float64(raw.AvgResponseTime)
		totalErrors += float64(raw.ErrorCount)
		count++
	}

	if count == 0 {
		return fmt.Errorf("no healthy pods found")
	}

	avgLatency := totalLatency / float64(count)
	point := models.MetricPoint{
		Timestamp:  time.Now(),
		PodName:    "aggregate",
		RPS:        totalRPS,
		LatencyP99: avgLatency / 1000,              // microseconds to ms
		ErrorRate:  (totalErrors / float64(count)), // simplified
	}
	c.mu.Lock()
	c.metricStore = append(c.metricStore, point)
	if len(c.metricStore) > 1000 {
		c.metricStore = c.metricStore[len(c.metricStore)-1000:]
	}

	// Store totalRPS into ring buffer
	c.history[c.historyIdx] = totalRPS
	c.historyIdx = (c.historyIdx + 1) % c.historySize
	if c.historyIdx == 0 {
		c.historyFull = true
	}
	c.mu.Unlock()

	log.Printf("Collected total RPS=%.2f across %d pods", totalRPS, count)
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
