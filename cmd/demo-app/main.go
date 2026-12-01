package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net/http"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type Product struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
	Stock int     `json:"stock"`
}

type Order struct {
	ID        string    `json:"id"`
	ProductID string    `json:"product_id"`
	Quantity  int       `json:"quantity"`
	Amount    float64   `json:"amount"`
	Timestamp time.Time `json:"timestamp"`
}

type Metrics struct {
	TotalRequests   uint64
	SuccessCount    uint64
	ActiveOrders    uint64
	ErrorCount      uint64
	AvgResponseTime uint64
	CurrentRPS      uint64
}

var (
	products = []Product{
		{ID: "1", Name: "iPhone 15", Price: 999.99, Stock: 1000},
		{ID: "2", Name: "Samsung Galaxy S24", Price: 899.99, Stock: 1000},
		{ID: "3", Name: "Google Pixel 8", Price: 699.99, Stock: 1000},
	}
	orders    = make([]Order, 0)
	metrics   = &Metrics{}
	startTime = time.Now()

	latencyMu       sync.Mutex
	latencySamples  []uint64
	maxLatencyBuf   = 1000
	avgLatencyMu    sync.Mutex
	avgLatencyCount uint64
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	http.HandleFunc("/", homeHandler)
	http.HandleFunc("/api/products", productsHandler)
	http.HandleFunc("/api/orders", ordersHandler)
	http.HandleFunc("/api/metrics", metricsHandler)

	go calculateRPS()

	log.Printf("Demo app starting on port %s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

func homeHandler(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	atomic.AddUint64(&metrics.TotalRequests, 1)
	podName := os.Getenv("HOSTNAME")
	if podName == "" {
		podName = "unknown"
	}
	atomic.AddUint64(&metrics.SuccessCount, 1)
	recordLatency(uint64(time.Since(start).Microseconds()))
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"service": "e-commerce-demo",
		"pod":     podName,
		"status":  "healthy",
	})
}

func productsHandler(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	atomic.AddUint64(&metrics.TotalRequests, 1)
	time.Sleep(time.Duration(rand.Intn(20)) * time.Millisecond)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(products)
	elapsed := uint64(time.Since(start).Microseconds())
	updateAvgResponseTime(elapsed)
	atomic.AddUint64(&metrics.SuccessCount, 1)
	recordLatency(elapsed)
}

func ordersHandler(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	atomic.AddUint64(&metrics.TotalRequests, 1)

	if r.Method != http.MethodPost {
		atomic.AddUint64(&metrics.ErrorCount, 1)
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var order Order
	if err := json.NewDecoder(r.Body).Decode(&order); err != nil {
		atomic.AddUint64(&metrics.ErrorCount, 1)
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	for i, p := range products {
		if p.ID == order.ProductID {
			if p.Stock < order.Quantity {
				atomic.AddUint64(&metrics.ErrorCount, 1)
				http.Error(w, "Insufficient stock", http.StatusBadRequest)
				return
			}
			products[i].Stock -= order.Quantity
			order.Amount = p.Price * float64(order.Quantity)
			break
		}
	}

	order.ID = fmt.Sprintf("ORD-%d", len(orders)+1)
	order.Timestamp = time.Now()
	orders = append(orders, order)
	atomic.AddUint64(&metrics.ActiveOrders, uint64(order.Quantity))
	time.Sleep(time.Duration(rand.Intn(50)) * time.Millisecond)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(order)

	elapsed := uint64(time.Since(start).Microseconds())
	updateAvgResponseTime(elapsed)
	atomic.AddUint64(&metrics.SuccessCount, 1)
	recordLatency(elapsed)
}

func metricsHandler(w http.ResponseWriter, r *http.Request) {
	p95, p99 := percentileLatencies()
	w.Header().Set("Content-Type", "application/json")
	resp := map[string]interface{}{
		"total_requests":    atomic.LoadUint64(&metrics.TotalRequests),
		"success_count":     atomic.LoadUint64(&metrics.SuccessCount),
		"active_orders":     atomic.LoadUint64(&metrics.ActiveOrders),
		"error_count":       atomic.LoadUint64(&metrics.ErrorCount),
		"avg_response_time": atomic.LoadUint64(&metrics.AvgResponseTime),
		"p95_response_time": p95,
		"p99_response_time": p99,
		"current_rps":       atomic.LoadUint64(&metrics.CurrentRPS),
		"uptime_seconds":    time.Since(startTime).Seconds(),
		"pod":               os.Getenv("HOSTNAME"),
	}
	json.NewEncoder(w).Encode(resp)
}

func calculateRPS() {
	ticker := time.NewTicker(1 * time.Second)
	var prevTotal uint64 = 0
	for range ticker.C {
		currentTotal := atomic.LoadUint64(&metrics.TotalRequests)
		rps := currentTotal - prevTotal
		atomic.StoreUint64(&metrics.CurrentRPS, rps)
		prevTotal = currentTotal
	}
}

func updateAvgResponseTime(newTime uint64) {
	avgLatencyMu.Lock()
	defer avgLatencyMu.Unlock()
	avgLatencyCount++
	current := atomic.LoadUint64(&metrics.AvgResponseTime)
	newAvg := uint64(float64(current) + (float64(newTime)-float64(current))/float64(avgLatencyCount))
	atomic.StoreUint64(&metrics.AvgResponseTime, newAvg)
}

func recordLatency(us uint64) {
	latencyMu.Lock()
	defer latencyMu.Unlock()
	latencySamples = append(latencySamples, us)
	if len(latencySamples) > maxLatencyBuf {
		latencySamples = latencySamples[len(latencySamples)-maxLatencyBuf:]
	}
}

func percentileLatencies() (p95, p99 uint64) {
	latencyMu.Lock()
	samples := make([]uint64, len(latencySamples))
	copy(samples, latencySamples)
	latencyMu.Unlock()

	if len(samples) == 0 {
		return 0, 0
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	p95 = samples[nearestRankIndex(len(samples), 0.95)]
	p99Idx := nearestRankIndex(len(samples), 0.99)
	p99 = samples[p99Idx]
	return p95, p99
}

func nearestRankIndex(sampleCount int, percentile float64) int {
	if sampleCount <= 0 {
		return 0
	}
	index := int(math.Ceil(float64(sampleCount)*percentile)) - 1
	if index < 0 {
		return 0
	}
	if index >= sampleCount {
		return sampleCount - 1
	}
	return index
}
