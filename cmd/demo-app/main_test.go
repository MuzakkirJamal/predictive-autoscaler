package main

import "testing"

func TestPercentileLatenciesUsesNearestRank(t *testing.T) {
	original := latencySamples
	t.Cleanup(func() { latencySamples = original })
	latencySamples = make([]uint64, 100)
	for i := range latencySamples {
		latencySamples[i] = uint64(i + 1)
	}
	p95, p99 := percentileLatencies()
	if p95 != 95 || p99 != 99 {
		t.Fatalf("nearest-rank percentiles p95=%d p99=%d, want 95 and 99", p95, p99)
	}
}

func TestNearestRankIndexSmallSamples(t *testing.T) {
	if got := nearestRankIndex(1, 0.99); got != 0 {
		t.Fatalf("one-sample percentile index = %d, want 0", got)
	}
	if got := nearestRankIndex(20, 0.95); got != 18 {
		t.Fatalf("20-sample p95 index = %d, want 18", got)
	}
}
