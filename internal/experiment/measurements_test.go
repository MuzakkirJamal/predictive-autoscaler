package experiment

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

func TestSummarizeMeasurementsIntegratesPowerAndSeparatesCurrencies(t *testing.T) {
	start := time.Date(2026, 10, 17, 10, 0, 0, 0, time.UTC)
	readings := []PowerReading{
		{Timestamp: start, PowerW: 100, Source: "external-meter-1"},
		{Timestamp: start.Add(time.Hour), PowerW: 300, Source: "external-meter-1"},
	}
	items := []BillingLineItem{
		{StartTime: start, EndTime: start.Add(time.Hour), Amount: 1.25, Currency: "usd", Resource: "node-a", Source: "provider-export"},
		{StartTime: start, EndTime: start.Add(time.Hour), Amount: -0.1, Currency: "USD", Resource: "credit", Source: "provider-export"},
		{StartTime: start, EndTime: start.Add(time.Hour), Amount: 2, Currency: "EUR", Resource: "node-b", Source: "provider-export"},
	}
	summary, err := SummarizeMeasurements(readings, items, 0.3, "usd")
	if err != nil {
		t.Fatalf("SummarizeMeasurements() error = %v", err)
	}
	if summary.EnergyKWh != 0.2 || summary.ElectricityCost != 0.06 {
		t.Fatalf("integrated energy/cost = %.6f kWh / %.6f USD, want 0.2 / 0.06", summary.EnergyKWh, summary.ElectricityCost)
	}
	if summary.BillingCostByCurrency["USD"] != 1.15 || summary.BillingCostByCurrency["EUR"] != 2 {
		t.Fatalf("billing currencies were not kept separate: %+v", summary.BillingCostByCurrency)
	}
	if summary.PowerReadingCount != 2 || summary.BillingLineItemCount != 3 || summary.PowerCoveredSeconds != 3600 {
		t.Fatalf("measurement coverage metadata = %+v", summary)
	}
}

func TestSummarizeMeasurementsRejectsUnorderedAndInsufficientPowerSamples(t *testing.T) {
	now := time.Now().UTC()
	if _, err := SummarizeMeasurements([]PowerReading{{Timestamp: now, PowerW: 100}}, nil, -1, ""); err == nil {
		t.Fatal("expected error for a single power reading")
	}
	unordered := []PowerReading{
		{Timestamp: now, PowerW: 100},
		{Timestamp: now.Add(-time.Second), PowerW: 110},
	}
	if _, err := SummarizeMeasurements(unordered, nil, -1, ""); err == nil {
		t.Fatal("expected error for out-of-order power timestamps")
	}
}

func TestReadMeasurementCSVs(t *testing.T) {
	dir := t.TempDir()
	powerPath := filepath.Join(dir, "power.csv")
	if err := os.WriteFile(powerPath, []byte("timestamp_utc,power_w,source\n2026-10-17T10:00:00Z,120,meter\n2026-10-17T10:00:01Z,125,meter\n"), 0600); err != nil {
		t.Fatal(err)
	}
	readings, err := ReadPowerCSV(powerPath)
	if err != nil {
		t.Fatalf("ReadPowerCSV() error = %v", err)
	}
	if len(readings) != 2 || readings[0].PowerW != 120 || readings[0].Source != "meter" {
		t.Fatalf("unexpected power readings: %+v", readings)
	}
	billingPath := filepath.Join(dir, "billing.csv")
	if err := os.WriteFile(billingPath, []byte("start_time_utc,end_time_utc,amount,currency,resource,source\n2026-10-17T10:00:00Z,2026-10-17T11:00:00Z,0.12,USD,node-1,cloud-export\n"), 0600); err != nil {
		t.Fatal(err)
	}
	items, err := ReadBillingCSV(billingPath)
	if err != nil {
		t.Fatalf("ReadBillingCSV() error = %v", err)
	}
	if len(items) != 1 || items[0].Currency != "USD" || items[0].Amount != 0.12 {
		t.Fatalf("unexpected billing items: %+v", items)
	}
}

func TestAppendMeasurementRecordsRequiresMatchingRunID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.jsonl")
	recorder, err := NewRecorder(path, 0, models.ExperimentRunManifest{RunID: "run-123"})
	if err != nil {
		t.Fatal(err)
	}
	if err := recorder.RecordDashboardStatus(map[string]float64{"rps": 1}); err != nil {
		t.Fatal(err)
	}
	if err := recorder.Close("completed"); err != nil {
		t.Fatal(err)
	}
	summary := ResourceMeasurementSummary{ImportedAt: time.Now().UTC()}
	if err := AppendMeasurementRecords(recorder.LogPath(), "other-run", nil, nil, summary); err == nil {
		t.Fatal("expected mismatched run ID to be rejected")
	}
	if err := AppendMeasurementRecords(recorder.LogPath(), "run-123", nil, nil, summary); err != nil {
		t.Fatalf("AppendMeasurementRecords() error = %v", err)
	}
	file, err := os.Open(recorder.LogPath())
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 10*1024*1024)
	found := false
	for scanner.Scan() {
		var record models.ExperimentRecord
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatal(err)
		}
		if record.RecordType == "resource_measurement_summary" && record.RunID == "run-123" {
			found = true
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("measurement summary was not appended to the run log")
	}
}
