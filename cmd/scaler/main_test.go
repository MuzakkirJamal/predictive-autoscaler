package main

import (
	"testing"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

func TestExperimentMeasurementReadyRequiresPrimingAndTraffic(t *testing.T) {
	start := time.Date(2026, time.October, 17, 10, 0, 0, 0, time.UTC)
	afterWarmup := start.Add(20 * time.Second)
	tests := []struct {
		name   string
		now    time.Time
		metric models.MetricPoint
		want   bool
	}{
		{
			name: "before warmup",
			now:  start.Add(10 * time.Second),
			metric: models.MetricPoint{
				WindowComplete: true,
				RPS:            10,
			},
		},
		{
			name: "incomplete window after warmup",
			now:  afterWarmup,
			metric: models.MetricPoint{
				RPS: 10,
			},
		},
		{
			name: "zero traffic after warmup",
			now:  afterWarmup,
			metric: models.MetricPoint{
				WindowComplete: true,
			},
		},
		{
			name: "complete positive traffic after warmup",
			now:  afterWarmup,
			metric: models.MetricPoint{
				WindowComplete: true,
				RPS:            10,
			},
			want: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := experimentMeasurementReady("run-id", 15, start, test.now, test.metric); got != test.want {
				t.Fatalf("experimentMeasurementReady() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestExperimentMeasurementReadyDoesNotGateNonExperimentOrZeroWarmup(t *testing.T) {
	now := time.Now()
	for _, test := range []struct {
		name string
		id   string
		warm int
	}{
		{name: "non-experiment", warm: 30},
		{name: "zero warmup", id: "run-id"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !experimentMeasurementReady(test.id, test.warm, now, now, models.MetricPoint{}) {
				t.Fatal("non-experiment and zero-warmup operation should not be gated")
			}
		})
	}
}
