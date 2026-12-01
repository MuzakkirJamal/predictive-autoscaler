package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestRunStepRecordsClientOutcomes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/error" {
			http.Error(w, "test failure", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	logPath := filepath.Join(t.TempDir(), "load.jsonl")
	writer, err := openWriter(logPath)
	if err != nil {
		t.Fatalf("openWriter() error = %v", err)
	}
	file := writer.(*jsonlWriter).f
	defer file.Close()

	result, err := runStep(context.Background(), &http.Client{Timeout: time.Second}, writer,
		"run-1", "unit", "test-v1", "test-hash", 0, server.URL, 20, 250*time.Millisecond, 4, 8)
	if err != nil {
		t.Fatalf("runStep() error = %v", err)
	}
	if result.TraceVersion != "test-v1" || result.TraceHash != "test-hash" {
		t.Fatalf("trace identity missing from result: %+v", result)
	}
	if result.Offered != 5 || result.Dispatched != 5 || result.Completed != 5 || result.Succeeded != 5 {
		t.Fatalf("unexpected successful request counts: %+v", result)
	}
	if result.HTTPStatus["204"] != 5 || result.LatencyP95Ms <= 0 {
		t.Fatalf("status/latency outcomes missing: %+v", result)
	}

	failed, err := runStep(context.Background(), &http.Client{Timeout: time.Second}, nil,
		"run-1", "unit", "test-v1", "test-hash", 1, server.URL+"/error", 10, 210*time.Millisecond, 2, 4)
	if err != nil {
		t.Fatalf("runStep() error response case: %v", err)
	}
	if failed.Failed != failed.Completed || failed.HTTPStatus["503"] != failed.Completed || failed.TimedOut != 0 {
		t.Fatalf("failed HTTP responses not distinguished: %+v", failed)
	}
}

func TestRunStepRejectsInvalidTargetRate(t *testing.T) {
	_, err := runStep(context.Background(), &http.Client{}, nil, "run", "unit", "test-v1", "test-hash", 0, "http://example.test", -1, time.Second, 1, 1)
	if err == nil {
		t.Fatal("expected invalid target rate error")
	}
}
