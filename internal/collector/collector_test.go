package collector

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestPodReadyRequiresReadyCondition(t *testing.T) {
	for _, test := range []struct {
		name      string
		condition corev1.ConditionStatus
		want      bool
	}{
		{name: "ready", condition: corev1.ConditionTrue, want: true},
		{name: "not ready", condition: corev1.ConditionFalse, want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			pod := corev1.Pod{Status: corev1.PodStatus{
				Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: test.condition}},
			}}
			if got := podReady(pod); got != test.want {
				t.Fatalf("podReady() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestPodReadyAtReturnsReadyTransitionTime(t *testing.T) {
	transition := metav1.NewTime(time.Date(2026, time.October, 18, 10, 0, 0, 0, time.UTC))
	pod := corev1.Pod{Status: corev1.PodStatus{
		Conditions: []corev1.PodCondition{{
			Type: corev1.PodReady, Status: corev1.ConditionTrue, LastTransitionTime: transition,
		}},
	}}
	got, ready := podReadyAt(pod)
	if !ready || !got.Equal(transition.Time) {
		t.Fatalf("podReadyAt() = (%v, %t), want (%v, true)", got, ready, transition.Time)
	}
}

func TestPodMetricsDecodesDashboardJSON(t *testing.T) {
	payload := []byte(`{"current_rps":220,"avg_response_time":12,"p95_response_time":6000,"p99_response_time":11000,"error_count":3,"total_requests":18550,"success_count":18547}`)
	var metrics podMetrics
	if err := json.Unmarshal(payload, &metrics); err != nil {
		t.Fatalf("decode dashboard metrics: %v", err)
	}
	if metrics.CurrentRPS != 220 || metrics.AvgResponseTime != 12 ||
		metrics.P95ResponseTime != 6000 || metrics.P99ResponseTime != 11000 ||
		metrics.ErrorCount != 3 || metrics.TotalRequests != 18550 || metrics.SuccessCount != 18547 {
		t.Fatalf("decoded dashboard metrics = %+v; fields were not populated from JSON", metrics)
	}

	start := time.Date(2026, time.October, 16, 10, 0, 0, 0, time.UTC)
	point, _, valid := aggregatePodMetrics(
		[]podObservation{{name: "app-a", metrics: metrics}},
		1,
		map[string]podCounters{
			"app-a": {requests: 18500, success: 18500, at: start},
		},
		start.Add(5*time.Second),
	)
	if valid != 1 || point.RPS != 10 {
		t.Fatalf("decoded counter delta produced valid=%d, RPS=%v; want valid=1 and RPS=10", valid, point.RPS)
	}
}

func TestAggregatePodMetricsUsesCounterDeltas(t *testing.T) {
	start := time.Date(2026, time.October, 16, 10, 0, 0, 0, time.UTC)
	now := start.Add(5 * time.Second)
	previous := map[string]podCounters{
		"app-a": {requests: 100, success: 90, errors: 10, at: start},
	}
	observations := []podObservation{{
		name: "app-a",
		metrics: podMetrics{
			TotalRequests: 120, SuccessCount: 108, ErrorCount: 12,
			P95ResponseTime: 2000, P99ResponseTime: 5000,
		},
	}}

	point, next, valid := aggregatePodMetrics(observations, 2, previous, now)
	if point.RPS != 4 {
		t.Fatalf("observed RPS = %v, want 4", point.RPS)
	}
	if point.Throughput != 3.6 {
		t.Fatalf("successful throughput = %v, want 3.6", point.Throughput)
	}
	if point.ErrorRate != 0.4 {
		t.Fatalf("error rate = %v, want 0.4 errors/s", point.ErrorRate)
	}
	if point.SuccessRate != 90 || point.ErrorPercent != 10 {
		t.Fatalf("interval success/error rates = %.2f%%/%.2f%%, want 90%%/10%%", point.SuccessRate, point.ErrorPercent)
	}
	if point.IntervalRequests != 20 || point.IntervalSuccesses != 18 || point.IntervalErrors != 2 {
		t.Fatalf("interval counter deltas incorrect: %+v", point)
	}
	if point.LatencyP95 != 2 || point.LatencyP99 != 5 {
		t.Fatalf("latency conversion incorrect: p95=%v p99=%v ms", point.LatencyP95, point.LatencyP99)
	}
	if point.WindowComplete || point.MissingPods != 1 || valid != 1 {
		t.Fatalf("partial window should be flagged incomplete: point=%+v valid=%d", point, valid)
	}
	if next["app-a"].requests != 120 {
		t.Fatalf("pod counter baseline not advanced: %+v", next["app-a"])
	}
}

func TestCounterDeltasRejectPodCounterReset(t *testing.T) {
	delta, valid := counterDeltas(
		podCounters{requests: 100, success: 90, errors: 10},
		podCounters{requests: 5, success: 4, errors: 1},
	)
	if valid {
		t.Fatalf("counter reset should not be treated as an interval delta: %+v", delta)
	}
}

func TestResetHistorySeedsFirstWorkloadRate(t *testing.T) {
	collector := &Collector{
		history:     []float64{0, 0, 12, 18},
		historySize: 4,
		historyIdx:  0,
		historyFull: true,
	}
	collector.ResetHistory(22)
	got := collector.GetHistory()
	if len(got) != 1 || got[0] != 22 {
		t.Fatalf("GetHistory() after reset = %v, want [22]", got)
	}
}

func TestAggregatePodMetricsLabelsNewPodBaselineAsRateInvalid(t *testing.T) {
	now := time.Now()
	firstPoint, baseline, valid := aggregatePodMetrics(
		[]podObservation{{
			name:    "new-app",
			metrics: podMetrics{TotalRequests: 10, SuccessCount: 10},
		}},
		1,
		nil,
		now,
	)
	if valid != 0 || firstPoint.WindowComplete || firstPoint.MissingPods != 0 {
		t.Fatalf("new ready pod should be responding but lack a valid rate baseline: point=%+v valid=%d", firstPoint, valid)
	}
	if firstPoint.RateInvalidPods != 1 || len(firstPoint.RateInvalidPodNames) != 1 || firstPoint.RateInvalidPodNames[0] != "new-app" {
		t.Fatalf("new pod baseline name not recorded: %+v", firstPoint)
	}
	if got := firstPoint.PodSamples[0].RateInvalidReason; got != "baseline_missing" {
		t.Fatalf("new pod baseline reason = %q, want baseline_missing", got)
	}

	secondPoint, _, valid := aggregatePodMetrics(
		[]podObservation{{
			name:    "new-app",
			metrics: podMetrics{TotalRequests: 25, SuccessCount: 24, ErrorCount: 1},
		}},
		1,
		baseline,
		now.Add(5*time.Second),
	)
	if valid != 1 || !secondPoint.WindowComplete || secondPoint.RPS != 3 {
		t.Fatalf("pod rate should become valid after a second sample: point=%+v valid=%d", secondPoint, valid)
	}
	if secondPoint.PodSamples[0].RateInvalidReason != "" || !secondPoint.PodSamples[0].RateValid {
		t.Fatalf("valid pod rate retained invalid-baseline state: %+v", secondPoint.PodSamples[0])
	}
}

func TestAggregatePodMetricsUsesPreReadyBaselineFromReadyTransition(t *testing.T) {
	scrapedAt := time.Date(2026, time.October, 18, 10, 0, 0, 0, time.UTC)
	readyAt := scrapedAt.Add(4 * time.Second)
	now := scrapedAt.Add(9 * time.Second)
	point, next, valid := aggregatePodMetrics(
		[]podObservation{{
			name:    "new-app",
			metrics: podMetrics{TotalRequests: 150, SuccessCount: 145, ErrorCount: 5},
			readyAt: readyAt,
		}},
		1,
		map[string]podCounters{
			"new-app": {
				requests: 100,
				success:  100,
				at:       scrapedAt,
				preReady: true,
			},
		},
		now,
	)
	if valid != 1 || !point.WindowComplete || math.Abs(point.RPS-50.0/9.0) > 1e-9 {
		t.Fatalf("pre-ready baseline should yield a valid post-readiness rate: point=%+v valid=%d", point, valid)
	}
	if point.PodSamples[0].IntervalRequests != 50 || point.PodSamples[0].IntervalSuccesses != 45 {
		t.Fatalf("post-readiness counter deltas = %+v, want 50 requests and 45 successes", point.PodSamples[0])
	}
	if !point.PodSamples[0].PreReadyBaseline {
		t.Fatalf("pod sample should record use of a pre-ready baseline: %+v", point.PodSamples[0])
	}
	if !point.PodSamples[0].RateBaselineTimestamp.Equal(scrapedAt) {
		t.Fatalf("rate baseline timestamp = %v, want actual pre-ready scrape time %v", point.PodSamples[0].RateBaselineTimestamp, scrapedAt)
	}
	if want := 50.0 / now.Sub(scrapedAt).Seconds(); math.Abs(point.RPS-want) > 1e-9 {
		t.Fatalf("rate = %v, want %v using the actual scrape interval", point.RPS, want)
	}
	if next["new-app"].preReady {
		t.Fatalf("ready sample should replace the pre-ready baseline: %+v", next["new-app"])
	}
}

func TestCollectMetricsPreservesPreReadyBaselineUntilPodBecomesReady(t *testing.T) {
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "new-app", Namespace: "default"},
		Status: corev1.PodStatus{
			PodIP: "10.0.0.2",
			Phase: corev1.PodRunning,
			Conditions: []corev1.PodCondition{{
				Type: corev1.PodReady, Status: corev1.ConditionFalse,
			}},
		},
	}
	collector := newCollector(nil, 5*time.Second, 10, "default", "app=demo-app")
	collector.listPods = func(context.Context) (*corev1.PodList, error) {
		return &corev1.PodList{Items: []corev1.Pod{pod}}, nil
	}
	metrics := podMetrics{TotalRequests: 100, SuccessCount: 100}
	failScrape := false
	collector.fetchMetrics = func(context.Context, corev1.Pod) (podMetrics, error) {
		if failScrape {
			return podMetrics{}, errors.New("metrics endpoint unavailable")
		}
		return metrics, nil
	}

	if err := collector.collectUnreadyPodBaselines(context.Background()); err != nil {
		t.Fatalf("prime counters for Running unready pod: %v", err)
	}
	baseline, ok := collector.podCounters[pod.Name]
	if !ok || !baseline.preReady || baseline.requests != 100 {
		t.Fatalf("pre-ready baseline was not retained: %+v, exists=%t", baseline, ok)
	}
	firstBaselineTime := baseline.at

	failScrape = true
	if err := collector.collectMetrics(context.Background()); err == nil {
		t.Fatal("collection with no Ready pods should report unavailable measurements")
	}
	baseline, ok = collector.podCounters[pod.Name]
	if !ok || !baseline.preReady || !baseline.at.Equal(firstBaselineTime) {
		t.Fatalf("failed follow-up scrape should preserve the original pre-ready baseline: %+v, exists=%t", baseline, ok)
	}

	readyAt := metav1.NewTime(time.Now())
	if !firstBaselineTime.Before(readyAt.Time) {
		t.Fatalf("ready transition must be after baseline time: baseline=%v ready=%v", firstBaselineTime, readyAt.Time)
	}
	pod.Status.Conditions[0].Status = corev1.ConditionTrue
	pod.Status.Conditions[0].LastTransitionTime = readyAt
	failScrape = false
	metrics = podMetrics{TotalRequests: 150, SuccessCount: 148, ErrorCount: 2}
	if err := collector.collectMetrics(context.Background()); err != nil {
		t.Fatalf("collect metrics after pod becomes Ready: %v", err)
	}

	point := collector.GetLatestMetrics()[0]
	if !point.WindowComplete || point.RateInvalidPods != 0 {
		t.Fatalf("pre-ready baseline should produce a complete first Ready window: %+v", point)
	}
	if len(point.PodSamples) != 1 || !point.PodSamples[0].PreReadyBaseline {
		t.Fatalf("first Ready sample should identify the pre-ready baseline: %+v", point.PodSamples)
	}
	if point.PodSamples[0].IntervalRequests != 50 || point.PodSamples[0].IntervalSuccesses != 48 {
		t.Fatalf("first Ready counter deltas = %+v; want 50 requests, 48 successes", point.PodSamples[0])
	}
	if !point.PodSamples[0].RateBaselineTimestamp.Equal(firstBaselineTime) {
		t.Fatalf("first Ready sample baseline timestamp = %v, want original pre-ready scrape time %v", point.PodSamples[0].RateBaselineTimestamp, firstBaselineTime)
	}
	if len(point.PreReadyBaselineUses) != 1 ||
		point.PreReadyBaselineUses[0].PodName != pod.Name ||
		!point.PreReadyBaselineUses[0].BaselineTimestamp.Equal(firstBaselineTime) ||
		!point.PreReadyBaselineUses[0].ReadyTimestamp.Equal(readyAt.Time) {
		t.Fatalf("pre-ready baseline provenance was not retained: %+v", point.PreReadyBaselineUses)
	}
	if collector.podCounters[pod.Name].preReady {
		t.Fatalf("pre-ready state should be cleared after a successful Ready sample")
	}

	metrics = podMetrics{TotalRequests: 175, SuccessCount: 173, ErrorCount: 2}
	if err := collector.collectMetrics(context.Background()); err != nil {
		t.Fatalf("collect subsequent Ready metrics: %v", err)
	}
	point = collector.GetLatestMetrics()[0]
	if len(point.PreReadyBaselineUses) != 1 ||
		point.PreReadyBaselineUses[0].PodName != pod.Name ||
		!point.PreReadyBaselineUses[0].BaselineTimestamp.Equal(firstBaselineTime) {
		t.Fatalf("subsequent point should retain pre-ready baseline provenance: %+v", point.PreReadyBaselineUses)
	}
}

func TestAggregatePodMetricsRejectsPreReadyBaselineAfterReadyTransition(t *testing.T) {
	scrapedAt := time.Date(2026, time.October, 18, 10, 0, 0, 0, time.UTC)
	now := scrapedAt.Add(5 * time.Second)
	point, _, valid := aggregatePodMetrics(
		[]podObservation{{
			name:    "new-app",
			metrics: podMetrics{TotalRequests: 150, SuccessCount: 150},
			readyAt: scrapedAt.Add(-time.Second),
		}},
		1,
		map[string]podCounters{
			"new-app": {requests: 100, success: 100, at: scrapedAt, preReady: true},
		},
		now,
	)
	if valid != 0 || point.WindowComplete {
		t.Fatalf("baseline sampled after Ready must not produce a valid rate: point=%+v valid=%d", point, valid)
	}
	if got := point.PodSamples[0].RateInvalidReason; got != "baseline_timestamp_invalid" {
		t.Fatalf("invalid pre-ready baseline reason = %q, want baseline_timestamp_invalid", got)
	}
}

func TestAggregatePodMetricsRejectsPreReadyBaselineAtReadyTransition(t *testing.T) {
	transitionAt := time.Date(2026, time.October, 18, 10, 0, 0, 0, time.UTC)
	point, _, valid := aggregatePodMetrics(
		[]podObservation{{
			name:    "new-app",
			metrics: podMetrics{TotalRequests: 150, SuccessCount: 150},
			readyAt: transitionAt,
		}},
		1,
		map[string]podCounters{
			"new-app": {requests: 100, success: 100, at: transitionAt, preReady: true},
		},
		transitionAt.Add(time.Second),
	)
	if valid != 0 || point.WindowComplete {
		t.Fatalf("baseline at Ready transition must not produce a valid rate: point=%+v valid=%d", point, valid)
	}
	if got := point.PodSamples[0].RateInvalidReason; got != "baseline_timestamp_invalid" {
		t.Fatalf("equal pre-ready baseline timestamp reason = %q, want baseline_timestamp_invalid", got)
	}
}

func TestAggregatePodMetricsMarksCompleteWindow(t *testing.T) {
	start := time.Now().Add(-time.Second)
	now := time.Now()
	prev := map[string]podCounters{
		"a": {requests: 10, success: 9, errors: 1, at: start},
		"b": {requests: 20, success: 20, errors: 0, at: start},
	}
	observations := []podObservation{
		{name: "a", metrics: podMetrics{TotalRequests: 12, SuccessCount: 10, ErrorCount: 2}},
		{name: "b", metrics: podMetrics{TotalRequests: 23, SuccessCount: 23}},
	}
	point, _, valid := aggregatePodMetrics(observations, 2, prev, now)
	if !point.WindowComplete || point.MissingPods != 0 || valid != 2 {
		t.Fatalf("expected complete window, got point=%+v valid=%d", point, valid)
	}
}
