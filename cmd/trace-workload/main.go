package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/internal/workload"
)

type stepResult struct {
	SchemaVersion    int               `json:"schema_version"`
	RunID            string            `json:"run_id"`
	Trace            string            `json:"trace"`
	TraceVersion     string            `json:"trace_version"`
	TraceHash        string            `json:"trace_hash"`
	Step             int               `json:"step"`
	TargetURL        string            `json:"target_url"`
	TargetRPS        float64           `json:"target_rps"`
	DurationSec      float64           `json:"duration_sec"`
	WallDurationSec  float64           `json:"wall_duration_sec"`
	OfferedRPS       float64           `json:"offered_rps"`
	DispatchedRPS    float64           `json:"dispatched_rps"`
	CompletedRPS     float64           `json:"completed_rps"`
	SuccessfulRPS    float64           `json:"successful_throughput_rps"`
	Concurrency      int               `json:"concurrency"`
	QueueCapacity    int               `json:"queue_capacity"`
	RequestTimeoutMs int               `json:"request_timeout_ms"`
	StartTime        time.Time         `json:"start_time"`
	EndTime          time.Time         `json:"end_time"`
	Offered          uint64            `json:"offered"`
	Dispatched       uint64            `json:"dispatched"`
	QueueRejected    uint64            `json:"queue_rejected"`
	Completed        uint64            `json:"completed"`
	Succeeded        uint64            `json:"succeeded"`
	Failed           uint64            `json:"failed"`
	TimedOut         uint64            `json:"timed_out"`
	HTTPStatus       map[string]uint64 `json:"http_status_counts"`
	LatencyP50Ms     float64           `json:"latency_p50_ms"`
	LatencyP95Ms     float64           `json:"latency_p95_ms"`
	LatencyP99Ms     float64           `json:"latency_p99_ms"`
}

type resultWriter interface {
	Write(stepResult) error
}

type jsonlWriter struct {
	mu sync.Mutex
	f  *os.File
}

func (w *jsonlWriter) Write(result stepResult) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	if err := json.NewEncoder(w.f).Encode(result); err != nil {
		return fmt.Errorf("write load-generator JSONL record: %w", err)
	}
	if err := w.f.Sync(); err != nil {
		return fmt.Errorf("sync load-generator JSONL record: %w", err)
	}
	return nil
}

type stepCounters struct {
	offered       atomic.Uint64
	dispatched    atomic.Uint64
	queueRejected atomic.Uint64
	completed     atomic.Uint64
	succeeded     atomic.Uint64
	failed        atomic.Uint64
	timedOut      atomic.Uint64
	mu            sync.Mutex
	status        map[string]uint64
	latencies     []time.Duration
}

func main() {
	targetURL := envString("TARGET_URL", "http://demo-app-service.default.svc.cluster.local:8080/")
	traceName := envString("TRACE_TYPE", "google")
	intervalSec := envInt("INTERVAL_SEC", 5)
	concurrency := envInt("CONCURRENCY", 32)
	requestTimeout := envDuration("REQUEST_TIMEOUT", 10*time.Second)
	queueSize := envInt("REQUEST_QUEUE_SIZE", concurrency*2)
	logPath := os.Getenv("LOADGEN_LOG_PATH")
	runID := os.Getenv("EXPERIMENT_RUN_ID")

	if intervalSec < 1 || concurrency < 1 || requestTimeout <= 0 || queueSize < 1 {
		log.Fatal("INTERVAL_SEC, CONCURRENCY, REQUEST_TIMEOUT, and REQUEST_QUEUE_SIZE must be positive")
	}
	if runID == "" {
		var err error
		runID, err = newRunID()
		if err != nil {
			log.Fatalf("generate load-generator run ID: %v", err)
		}
	}

	trace, pattern, ok := getTrace(traceName)
	if !ok {
		log.Fatalf("unsupported TRACE_TYPE %q (expected google, alibaba, or synthetic)", traceName)
	}
	traceHash, err := workload.HashPattern(pattern)
	if err != nil {
		log.Fatalf("hash workload trace: %v", err)
	}
	writer, err := openWriter(logPath)
	if err != nil {
		log.Fatalf("open load-generator log: %v", err)
	}
	if closer, ok := writer.(*jsonlWriter); ok && closer.f != nil {
		defer func() {
			if err := closer.f.Close(); err != nil {
				log.Printf("close load-generator log: %v", err)
			}
		}()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	client := &http.Client{Timeout: requestTimeout}
	log.Printf("loadgen run_id=%s trace=%s trace_version=%s trace_hash=%s target=%s steps=%d step_duration=%ds concurrency=%d timeout=%s",
		runID, trace, workload.TraceDefinitionVersion, traceHash, targetURL, len(pattern), intervalSec, concurrency, requestTimeout)

	for step, targetRPS := range pattern {
		if err := ctx.Err(); err != nil {
			break
		}
		result, err := runStep(ctx, client, writer, runID, trace, workload.TraceDefinitionVersion, traceHash, step, targetURL, targetRPS, time.Duration(intervalSec)*time.Second, concurrency, queueSize)
		if err != nil {
			log.Fatalf("step %d failed: %v", step, err)
		}
		log.Printf("step=%d target_rps=%.2f offered=%d offered_rps=%.2f dispatched=%d dispatched_rps=%.2f completed=%d completed_rps=%.2f success=%d successful_rps=%.2f failed=%d timeout=%d queue_rejected=%d",
			result.Step, result.TargetRPS, result.Offered, result.OfferedRPS,
			result.Dispatched, result.DispatchedRPS, result.Completed, result.CompletedRPS,
			result.Succeeded, result.SuccessfulRPS, result.Failed, result.TimedOut, result.QueueRejected)
	}
	log.Println("Trace workload complete")
}

func runStep(ctx context.Context, client *http.Client, writer resultWriter, runID, trace, traceVersion, traceHash string, step int, targetURL string, targetRPS float64, duration time.Duration, concurrency, queueSize int) (stepResult, error) {
	if targetRPS < 0 || math.IsNaN(targetRPS) || math.IsInf(targetRPS, 0) {
		return stepResult{}, fmt.Errorf("invalid target RPS %.4f", targetRPS)
	}
	if duration <= 0 || concurrency < 1 || queueSize < 1 {
		return stepResult{}, errors.New("duration, concurrency, and queue capacity must be positive")
	}
	start := time.Now()
	result := stepResult{
		SchemaVersion:    1,
		RunID:            runID,
		Trace:            trace,
		TraceVersion:     traceVersion,
		TraceHash:        traceHash,
		Step:             step,
		TargetURL:        targetURL,
		TargetRPS:        targetRPS,
		DurationSec:      duration.Seconds(),
		Concurrency:      concurrency,
		QueueCapacity:    queueSize,
		RequestTimeoutMs: int(client.Timeout / time.Millisecond),
		StartTime:        start.UTC(),
		HTTPStatus:       make(map[string]uint64),
	}
	counters := &stepCounters{status: make(map[string]uint64)}
	requests := make(chan struct{}, queueSize)
	var workers sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for range requests {
				requestStart := time.Now()
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
				if err != nil {
					counters.completed.Add(1)
					counters.failed.Add(1)
					continue
				}
				resp, err := client.Do(req)
				elapsed := time.Since(requestStart)
				if err != nil {
					counters.completed.Add(1)
					if isTimeout(err) {
						counters.timedOut.Add(1)
					} else {
						counters.failed.Add(1)
					}
					counters.addLatency(elapsed)
					continue
				}
				_, copyErr := ioCopyDiscard(resp.Body)
				closeErr := resp.Body.Close()
				counters.completed.Add(1)
				status := strconv.Itoa(resp.StatusCode)
				counters.addStatus(status)
				counters.addLatency(elapsed)
				if copyErr != nil || closeErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
					counters.failed.Add(1)
				} else {
					counters.succeeded.Add(1)
				}
			}
		}()
	}

	if targetRPS > 0 {
		interval := time.Duration(float64(time.Second) / targetRPS)
		if interval <= 0 {
			close(requests)
			workers.Wait()
			return stepResult{}, fmt.Errorf("target RPS %.4f exceeds scheduler resolution", targetRPS)
		}
		deadline := start.Add(duration)
		for next := start; next.Before(deadline); next = next.Add(interval) {
			wait := time.Until(next)
			if wait > 0 {
				timer := time.NewTimer(wait)
				select {
				case <-ctx.Done():
					timer.Stop()
					goto drain
				case <-timer.C:
				}
			}
			counters.offered.Add(1)
			select {
			case requests <- struct{}{}:
				counters.dispatched.Add(1)
			default:
				counters.queueRejected.Add(1)
			}
		}
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Until(start.Add(duration))):
	}

drain:
	close(requests)
	workers.Wait()
	end := time.Now()
	result.EndTime = end.UTC()
	result.WallDurationSec = end.Sub(start).Seconds()
	result.Offered = counters.offered.Load()
	result.Dispatched = counters.dispatched.Load()
	result.QueueRejected = counters.queueRejected.Load()
	result.Completed = counters.completed.Load()
	result.Succeeded = counters.succeeded.Load()
	result.Failed = counters.failed.Load()
	result.TimedOut = counters.timedOut.Load()
	if result.DurationSec > 0 {
		result.OfferedRPS = float64(result.Offered) / result.DurationSec
		result.DispatchedRPS = float64(result.Dispatched) / result.DurationSec
	}
	if result.WallDurationSec > 0 {
		result.CompletedRPS = float64(result.Completed) / result.WallDurationSec
		result.SuccessfulRPS = float64(result.Succeeded) / result.WallDurationSec
	}
	result.HTTPStatus, result.LatencyP50Ms, result.LatencyP95Ms, result.LatencyP99Ms = counters.summary()
	if writer != nil {
		if err := writer.Write(result); err != nil {
			return result, err
		}
	}
	return result, nil
}

func (c *stepCounters) addLatency(latency time.Duration) {
	c.mu.Lock()
	c.latencies = append(c.latencies, latency)
	c.mu.Unlock()
}

func (c *stepCounters) addStatus(status string) {
	c.mu.Lock()
	c.status[status]++
	c.mu.Unlock()
}

func (c *stepCounters) summary() (map[string]uint64, float64, float64, float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	values := append([]time.Duration(nil), c.latencies...)
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	return cloneMap(c.status), percentileMs(values, 0.50), percentileMs(values, 0.95), percentileMs(values, 0.99)
}

func percentileMs(values []time.Duration, percentile float64) float64 {
	if len(values) == 0 {
		return 0
	}
	index := int(math.Ceil(percentile*float64(len(values)))) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(values) {
		index = len(values) - 1
	}
	return float64(values[index]) / float64(time.Millisecond)
}

func cloneMap(values map[string]uint64) map[string]uint64 {
	result := make(map[string]uint64, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

func getTrace(name string) (string, []float64, bool) {
	switch name {
	case "google":
		return name, workload.GoogleTracePattern(), true
	case "alibaba":
		return name, workload.AlibabaTracePattern(), true
	case "synthetic":
		return name, workload.SyntheticBurstPattern(), true
	default:
		return "", nil, false
	}
}

func openWriter(path string) (resultWriter, error) {
	if path == "" {
		return nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0640)
	if err != nil {
		return nil, err
	}
	return &jsonlWriter{f: file}, nil
}

func newRunID() (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return hex.EncodeToString(data), nil
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

var ioCopyDiscard = func(body io.Reader) (int64, error) {
	return io.Copy(io.Discard, body)
}

func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if value := os.Getenv(key); value != "" {
		parsed, err := strconv.Atoi(value)
		if err == nil {
			return parsed
		}
		log.Printf("invalid %s=%q; using %d", key, value, fallback)
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		parsed, err := time.ParseDuration(value)
		if err == nil {
			return parsed
		}
		log.Printf("invalid %s=%q; using %s", key, value, fallback)
	}
	return fallback
}
