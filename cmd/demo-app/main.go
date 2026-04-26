package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

// Product represents a product in the catalog
type Product struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
	Stock int     `json:"stock"`
}

// Order represents a customer order
type Order struct {
	ID        string    `json:"id"`
	ProductID string    `json:"product_id"`
	Quantity  int       `json:"quantity"`
	Amount    float64   `json:"amount"`
	Timestamp time.Time `json:"timestamp"`
}

// Metrics tracks real-time performance
type Metrics struct {
	TotalRequests   uint64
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
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// HTTP routes
	http.HandleFunc("/", homeHandler)
	http.HandleFunc("/api/products", productsHandler)
	http.HandleFunc("/api/orders", ordersHandler)
	http.HandleFunc("/api/metrics", metricsHandler)

	// Background RPS calculator
	go calculateRPS()

	log.Printf("Demo app starting on port %s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

func homeHandler(w http.ResponseWriter, r *http.Request) {
	atomic.AddUint64(&metrics.TotalRequests, 1)
	podName := os.Getenv("HOSTNAME")
	if podName == "" {
		podName = "unknown"
	}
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

	// Simulate processing delay
	time.Sleep(time.Duration(rand.Intn(20)) * time.Millisecond)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(products)

	elapsed := uint64(time.Since(start).Microseconds())
	updateAvgResponseTime(elapsed)
}

func ordersHandler(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	atomic.AddUint64(&metrics.TotalRequests, 1)

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var order Order
	if err := json.NewDecoder(r.Body).Decode(&order); err != nil {
		atomic.AddUint64(&metrics.ErrorCount, 1)
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// Find product and deduct stock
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

	// Simulate order processing
	time.Sleep(time.Duration(rand.Intn(50)) * time.Millisecond)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(order)

	elapsed := uint64(time.Since(start).Microseconds())
	updateAvgResponseTime(elapsed)
}

func metricsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	resp := map[string]interface{}{
		"total_requests":    atomic.LoadUint64(&metrics.TotalRequests),
		"active_orders":     atomic.LoadUint64(&metrics.ActiveOrders),
		"error_count":       atomic.LoadUint64(&metrics.ErrorCount),
		"avg_response_time": atomic.LoadUint64(&metrics.AvgResponseTime),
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
	current := atomic.LoadUint64(&metrics.AvgResponseTime)
	total := atomic.LoadUint64(&metrics.TotalRequests)
	if total == 0 {
		atomic.StoreUint64(&metrics.AvgResponseTime, newTime)
		return
	}
	newAvg := (current*(total-1) + newTime) / total
	atomic.StoreUint64(&metrics.AvgResponseTime, newAvg)
}
