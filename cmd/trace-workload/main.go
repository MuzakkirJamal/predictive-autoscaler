package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/internal/workload"
)

func main() {
	targetURL := os.Getenv("TARGET_URL")
	if targetURL == "" {
		targetURL = "http://demo-app-service.default.svc.cluster.local:8080/"
	}
	traceType := os.Getenv("TRACE_TYPE")
	if traceType == "" {
		traceType = "google"
	}
	intervalSec := 5
	if v := os.Getenv("INTERVAL_SEC"); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			intervalSec = i
		}
	}

	var pattern []float64
	switch traceType {
	case "alibaba":
		pattern = workload.AlibabaTracePattern()
	case "synthetic":
		pattern = workload.SyntheticBurstPattern()
	default:
		pattern = workload.GoogleTracePattern()
	}

	log.Printf("Trace workload generator: type=%s target=%s pattern_len=%d interval=%ds",
		traceType, targetURL, len(pattern), intervalSec)

	client := &http.Client{Timeout: 10 * time.Second}
	var wg sync.WaitGroup

	for step, targetRPS := range pattern {
		wg.Add(1)
		go func(step int, rps float64) {
			defer wg.Done()
			duration := time.Duration(intervalSec) * time.Second
			deadline := time.Now().Add(duration)
			var sent int

			for time.Now().Before(deadline) {
				batch := int(rps) / 10
				if batch < 1 {
					batch = 1
				}
				for i := 0; i < batch; i++ {
					resp, err := client.Get(targetURL)
					if err == nil {
						resp.Body.Close()
						sent++
					}
				}
				time.Sleep(100 * time.Millisecond)
			}
			log.Printf("Step %d: target_rps=%.1f sent=%d requests", step, rps, sent)
		}(step, targetRPS)

		time.Sleep(time.Duration(intervalSec) * time.Second)
	}

	wg.Wait()
	log.Println("Trace workload complete")
}
