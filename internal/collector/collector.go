package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

type podCounters struct {
	requests uint64
	success  uint64
	errors   uint64
	at       time.Time
	preReady bool
}

type podMetrics struct {
	CurrentRPS      uint64 `json:"current_rps"`
	AvgResponseTime uint64 `json:"avg_response_time"`
	P95ResponseTime uint64 `json:"p95_response_time"`
	P99ResponseTime uint64 `json:"p99_response_time"`
	ErrorCount      uint64 `json:"error_count"`
	TotalRequests   uint64 `json:"total_requests"`
	SuccessCount    uint64 `json:"success_count"`
}

type Collector struct {
	k8sClient            *kubernetes.Clientset
	interval             time.Duration
	namespace            string
	labelSelector        string
	metricStore          []models.MetricPoint
	httpClient           *http.Client
	history              []float64
	historySize          int
	historyIdx           int
	historyFull          bool
	podCounters          map[string]podCounters
	preReadyBaselineUses map[string]models.PreReadyBaselineUse
	counterMu            sync.Mutex
	podDiagnostics       map[string]string
	listPods             func(context.Context) (*corev1.PodList, error)
	fetchMetrics         func(context.Context, corev1.Pod) (podMetrics, error)
	lastCollectAt        time.Time
	mu                   sync.RWMutex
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
	if interval <= 0 {
		interval = 5 * time.Second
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
	return newCollector(clientset, interval, historySize, namespace, labelSelector), nil
}

func newCollector(clientset *kubernetes.Clientset, interval time.Duration, historySize int, namespace, labelSelector string) *Collector {
	collector := &Collector{
		k8sClient:            clientset,
		interval:             interval,
		namespace:            namespace,
		labelSelector:        labelSelector,
		metricStore:          make([]models.MetricPoint, 0),
		httpClient:           &http.Client{Timeout: 5 * time.Second},
		history:              make([]float64, historySize),
		historySize:          historySize,
		podCounters:          make(map[string]podCounters),
		preReadyBaselineUses: make(map[string]models.PreReadyBaselineUse),
		podDiagnostics:       make(map[string]string),
	}
	collector.listPods = func(ctx context.Context) (*corev1.PodList, error) {
		return clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: labelSelector})
	}
	collector.fetchMetrics = collector.fetchPodMetrics
	return collector
}

func (c *Collector) Start(ctx context.Context) {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	go c.primeUnreadyPodCounters(ctx)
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

func (c *Collector) primeUnreadyPodCounters(ctx context.Context) {
	interval := min(c.interval, time.Second)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if err := c.collectUnreadyPodBaselines(ctx); err != nil {
				log.Printf("Error priming unready pod counters: %v", err)
			}
		case <-ctx.Done():
			return
		}
	}
}

func (c *Collector) collectUnreadyPodBaselines(ctx context.Context) error {
	pods, err := c.listPods(ctx)
	if err != nil {
		return fmt.Errorf("failed to list pods for pre-ready baselines: %w", err)
	}
	for _, pod := range pods.Items {
		if pod.DeletionTimestamp != nil || podReady(pod) || pod.Status.Phase != corev1.PodRunning {
			continue
		}
		if pod.Status.PodIP == "" {
			c.logPodDiagnostic(pod.Name, "running unready pod has no IP; pre-ready scrape skipped")
			continue
		}
		c.counterMu.Lock()
		_, hasBaseline := c.podCounters[pod.Name]
		c.counterMu.Unlock()
		if hasBaseline {
			continue
		}
		metrics, err := c.fetchMetrics(ctx, pod)
		if err != nil {
			c.logPodDiagnostic(pod.Name, fmt.Sprintf("running unready pre-ready scrape failed; pod_ip=%s error=%v", pod.Status.PodIP, err))
			continue
		}
		baseline := podCounters{
			requests: metrics.TotalRequests,
			success:  metrics.SuccessCount,
			errors:   metrics.ErrorCount,
			at:       time.Now(),
			preReady: true,
		}
		c.counterMu.Lock()
		if _, exists := c.podCounters[pod.Name]; !exists {
			c.podCounters[pod.Name] = baseline
			c.logPodDiagnostic(pod.Name, fmt.Sprintf("running unready pre-ready scrape succeeded; pod_ip=%s baseline_at=%s", pod.Status.PodIP, baseline.at))
		}
		c.counterMu.Unlock()
	}
	return nil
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

func (c *Collector) ResetHistory(seed float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.history)
	c.history[0] = seed
	c.historyIdx = 1
	c.historyFull = false
}

func (c *Collector) collectMetrics(ctx context.Context) error {
	pods, err := c.listPods(ctx)
	if err != nil {
		return fmt.Errorf("failed to list pods: %w", err)
	}
	now := time.Now()
	values := make([]podObservation, 0, len(pods.Items))
	activePods := make(map[string]struct{}, len(pods.Items))
	missingPodNames := make([]string, 0)
	expectedPods := 0
	for _, pod := range pods.Items {
		if pod.DeletionTimestamp != nil {
			continue
		}
		activePods[pod.Name] = struct{}{}
		readyAt, ready := podReadyAt(pod)
		if ready {
			expectedPods++
		}
		if pod.Status.PodIP == "" {
			if ready {
				missingPodNames = append(missingPodNames, pod.Name)
				c.logPodDiagnostic(pod.Name, fmt.Sprintf("ready pod has no IP; scrape skipped; readiness_at=%s", readyAt))
			} else {
				c.logPodDiagnostic(pod.Name, "unready pod has no IP; pre-ready scrape skipped")
			}
			continue
		}
		value, err := c.fetchMetrics(ctx, pod)
		if err != nil {
			if ready {
				log.Printf("Metrics unavailable for ready pod %s: %v", pod.Name, err)
				missingPodNames = append(missingPodNames, pod.Name)
				c.logPodDiagnostic(pod.Name, fmt.Sprintf("ready scrape failed; pod_ip=%s readiness_at=%s error=%v", pod.Status.PodIP, readyAt, err))
			} else {
				c.logPodDiagnostic(pod.Name, fmt.Sprintf("unready pre-ready scrape failed; pod_ip=%s error=%v", pod.Status.PodIP, err))
			}
			continue
		}
		if ready {
			values = append(values, podObservation{name: pod.Name, metrics: value, readyAt: readyAt})
			c.counterMu.Lock()
			if baseline, ok := c.podCounters[pod.Name]; ok && baseline.preReady {
				c.logPodDiagnostic(pod.Name, fmt.Sprintf("ready scrape succeeded using pre-ready baseline; pod_ip=%s baseline_at=%s readiness_at=%s", pod.Status.PodIP, baseline.at, readyAt))
			} else {
				c.logPodDiagnostic(pod.Name, fmt.Sprintf("ready scrape succeeded without pre-ready baseline; pod_ip=%s readiness_at=%s", pod.Status.PodIP, readyAt))
			}
			c.counterMu.Unlock()
		} else {
			c.counterMu.Lock()
			if _, ok := c.podCounters[pod.Name]; !ok {
				baseline := podCounters{
					requests: value.TotalRequests,
					success:  value.SuccessCount,
					errors:   value.ErrorCount,
					at:       time.Now(),
					preReady: true,
				}
				c.podCounters[pod.Name] = baseline
				c.logPodDiagnostic(pod.Name, fmt.Sprintf("unready pre-ready scrape succeeded; pod_ip=%s baseline_at=%s", pod.Status.PodIP, baseline.at))
			}
			c.counterMu.Unlock()
		}
	}

	c.counterMu.Lock()
	previousCounters := make(map[string]podCounters, len(c.podCounters))
	for name, counters := range c.podCounters {
		previousCounters[name] = counters
	}
	c.counterMu.Unlock()

	point, readyCounters, validRates := aggregatePodMetrics(values, expectedPods, previousCounters, now)
	readyTimes := make(map[string]time.Time, len(values))
	for _, observation := range values {
		readyTimes[observation.name] = observation.readyAt
	}
	for _, sample := range point.PodSamples {
		if !sample.PreReadyBaseline {
			continue
		}
		readyAt, ok := readyTimes[sample.PodName]
		if !ok {
			continue
		}
		c.preReadyBaselineUses[sample.PodName] = models.PreReadyBaselineUse{
			PodName:           sample.PodName,
			BaselineTimestamp: sample.RateBaselineTimestamp,
			ReadyTimestamp:    readyAt,
		}
	}
	for _, use := range c.preReadyBaselineUses {
		point.PreReadyBaselineUses = append(point.PreReadyBaselineUses, use)
	}
	sort.Slice(point.PreReadyBaselineUses, func(i, j int) bool {
		return point.PreReadyBaselineUses[i].PodName < point.PreReadyBaselineUses[j].PodName
	})
	c.counterMu.Lock()
	nextCounters := make(map[string]podCounters, len(c.podCounters))
	for name, counters := range c.podCounters {
		nextCounters[name] = counters
	}
	for podName, baseline := range readyCounters {
		nextCounters[podName] = baseline
	}
	for name := range nextCounters {
		if _, active := activePods[name]; !active {
			delete(nextCounters, name)
			c.clearPodDiagnostic(name)
		}
	}
	c.podCounters = nextCounters
	c.counterMu.Unlock()
	point.PodName = "aggregate"
	point.Timestamp = now
	point.RespondingPods = len(values)
	point.MissingPods = expectedPods - len(values)
	point.MissingPodNames = missingPodNames
	point.RateInvalidPods = len(point.RateInvalidPodNames)
	point.WindowComplete = point.MissingPods == 0 && validRates == expectedPods && expectedPods > 0
	if !c.lastCollectAt.IsZero() {
		point.IntervalSec = now.Sub(c.lastCollectAt).Seconds()
	}
	c.mu.Lock()
	c.lastCollectAt = now
	c.metricStore = append(c.metricStore, point)
	if len(c.metricStore) > 1000 {
		c.metricStore = c.metricStore[len(c.metricStore)-1000:]
	}
	if point.WindowComplete {
		c.history[c.historyIdx] = point.RPS
		c.historyIdx = (c.historyIdx + 1) % c.historySize
		if c.historyIdx == 0 {
			c.historyFull = true
		}
	}
	c.mu.Unlock()
	if len(values) == 0 {
		return fmt.Errorf("no ready pods returned metrics (selected pods: %d)", expectedPods)
	}

	log.Printf("Collected observed_rps=%.2f successful_throughput=%.2f success=%.1f%% errors=%.2f%% p95=%.1fms responding_pods=%d/%d rate_invalid_pods=%d complete=%t missing=%v rate_invalid=%v",
		point.RPS, point.Throughput, point.SuccessRate, point.ErrorPercent, point.LatencyP95,
		point.RespondingPods, expectedPods, point.RateInvalidPods, point.WindowComplete, point.MissingPodNames, point.RateInvalidPodNames)
	return nil
}

func podReady(pod corev1.Pod) bool {
	_, ready := podReadyAt(pod)
	return ready
}

func podReadyAt(pod corev1.Pod) (time.Time, bool) {
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady {
			if condition.Status != corev1.ConditionTrue {
				return time.Time{}, false
			}
			return condition.LastTransitionTime.Time, true
		}
	}
	return time.Time{}, false
}

func (c *Collector) logPodDiagnostic(podName, diagnostic string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.podDiagnostics[podName] == diagnostic {
		return
	}
	c.podDiagnostics[podName] = diagnostic
	log.Printf("Collector pod diagnostic: pod=%s %s", podName, diagnostic)
}

func (c *Collector) clearPodDiagnostic(podName string) {
	c.mu.Lock()
	delete(c.podDiagnostics, podName)
	c.mu.Unlock()
}

func (c *Collector) fetchPodMetrics(ctx context.Context, pod corev1.Pod) (podMetrics, error) {
	url := fmt.Sprintf("http://%s:8080/api/metrics", pod.Status.PodIP)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return podMetrics{}, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return podMetrics{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, resp.Body)
		return podMetrics{}, fmt.Errorf("metrics endpoint returned HTTP %d", resp.StatusCode)
	}
	var raw podMetrics
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return podMetrics{}, fmt.Errorf("decode metrics: %w", err)
	}
	return raw, nil
}

type podObservation struct {
	name    string
	metrics podMetrics
	readyAt time.Time
}

func aggregatePodMetrics(observations []podObservation, selectedPods int, previous map[string]podCounters, now time.Time) (models.MetricPoint, map[string]podCounters, int) {
	next := make(map[string]podCounters, len(observations))
	point := models.MetricPoint{}
	var p95Sum, p99Sum float64
	var validRequests, validSuccess, validErrors uint64
	var totalRPS, successRPS, errorRPS float64
	validRates := 0
	rateInvalidPodNames := make([]string, 0)
	for _, observation := range observations {
		m := observation.metrics
		current := podCounters{requests: m.TotalRequests, success: m.SuccessCount, errors: m.ErrorCount, at: now}
		next[observation.name] = current
		p95Sum += float64(m.P95ResponseTime)
		p99Sum += float64(m.P99ResponseTime)
		point.TotalRequests += m.TotalRequests
		podSample := models.PodMetricSample{
			PodName:        observation.name,
			TotalRequests:  m.TotalRequests,
			TotalSuccesses: m.SuccessCount,
			TotalErrors:    m.ErrorCount,
			LatencyP95:     float64(m.P95ResponseTime) / 1000,
			LatencyP99:     float64(m.P99ResponseTime) / 1000,
		}

		before, ok := previous[observation.name]
		podSample.PreReadyBaseline = ok && before.preReady
		if !ok {
			podSample.RateInvalidReason = "baseline_missing"
			rateInvalidPodNames = append(rateInvalidPodNames, observation.name)
			point.PodSamples = append(point.PodSamples, podSample)
			continue
		}
		if before.preReady {
			if observation.readyAt.IsZero() || !before.at.Before(observation.readyAt) || observation.readyAt.After(now) {
				podSample.RateInvalidReason = "baseline_timestamp_invalid"
				rateInvalidPodNames = append(rateInvalidPodNames, observation.name)
				point.PodSamples = append(point.PodSamples, podSample)
				continue
			}
			before.preReady = false
		}
		if !before.at.Before(now) {
			podSample.RateInvalidReason = "baseline_timestamp_invalid"
			rateInvalidPodNames = append(rateInvalidPodNames, observation.name)
			point.PodSamples = append(point.PodSamples, podSample)
			continue
		}
		delta, valid := counterDeltas(before, current)
		if !valid {
			podSample.RateInvalidReason = "counter_reset"
			rateInvalidPodNames = append(rateInvalidPodNames, observation.name)
			point.PodSamples = append(point.PodSamples, podSample)
			continue
		}
		elapsed := now.Sub(before.at).Seconds()
		if elapsed <= 0 {
			podSample.RateInvalidReason = "non_positive_interval"
			rateInvalidPodNames = append(rateInvalidPodNames, observation.name)
			point.PodSamples = append(point.PodSamples, podSample)
			continue
		}
		validRates++
		point.IntervalSec = elapsed
		validRequests += delta.requests
		validSuccess += delta.success
		validErrors += delta.errors
		podSample.IntervalRequests = delta.requests
		podSample.IntervalSuccesses = delta.success
		podSample.IntervalErrors = delta.errors
		podSample.RateBaselineTimestamp = before.at
		podSample.ObservedRPS = float64(delta.requests) / elapsed
		podSample.SuccessfulRPS = float64(delta.success) / elapsed
		podSample.RateValid = true
		totalRPS += podSample.ObservedRPS
		successRPS += podSample.SuccessfulRPS
		errorRPS += float64(delta.errors) / elapsed
		point.PodSamples = append(point.PodSamples, podSample)
	}
	if len(observations) > 0 {
		point.LatencyP95 = p95Sum / float64(len(observations)) / 1000
		point.LatencyP99 = p99Sum / float64(len(observations)) / 1000
	}
	point.RPS = totalRPS
	point.Throughput = successRPS
	point.ErrorRate = errorRPS
	point.IntervalRequests = validRequests
	point.IntervalSuccesses = validSuccess
	point.IntervalErrors = validErrors
	if validRequests > 0 {
		point.SuccessRate = float64(validSuccess) / float64(validRequests) * 100
		point.ErrorPercent = float64(validErrors) / float64(validRequests) * 100
	}
	point.RespondingPods = len(observations)
	point.MissingPods = selectedPods - len(observations)
	point.RateInvalidPods = len(rateInvalidPodNames)
	point.RateInvalidPodNames = rateInvalidPodNames
	point.WindowComplete = selectedPods > 0 && len(observations) == selectedPods && validRates == selectedPods
	return point, next, validRates
}

type counterDelta struct {
	requests uint64
	success  uint64
	errors   uint64
}

func counterDeltas(previous, current podCounters) (counterDelta, bool) {
	if current.requests < previous.requests || current.success < previous.success || current.errors < previous.errors {
		return counterDelta{}, false
	}
	return counterDelta{
		requests: current.requests - previous.requests,
		success:  current.success - previous.success,
		errors:   current.errors - previous.errors,
	}, true
}

func (c *Collector) GetLatestMetrics() []models.MetricPoint {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.metricStore) == 0 {
		return []models.MetricPoint{}
	}
	return []models.MetricPoint{c.metricStore[len(c.metricStore)-1]}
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
