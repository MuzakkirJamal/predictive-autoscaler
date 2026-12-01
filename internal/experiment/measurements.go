package experiment

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/MuzakkirJamal/predictive-autoscaler/pkg/models"
)

type PowerReading struct {
	Timestamp time.Time `json:"timestamp"`
	PowerW    float64   `json:"power_w"`
	Source    string    `json:"source"`
}

type BillingLineItem struct {
	StartTime time.Time `json:"start_time"`
	EndTime   time.Time `json:"end_time"`
	Amount    float64   `json:"amount"`
	Currency  string    `json:"currency"`
	Resource  string    `json:"resource"`
	Source    string    `json:"source"`
}

type ResourceMeasurementSummary struct {
	EnergyKWh             float64            `json:"measured_energy_kwh,omitempty"`
	PowerReadingCount     int                `json:"power_reading_count"`
	PowerSource           string             `json:"power_source,omitempty"`
	PowerCoveredSeconds   float64            `json:"power_covered_seconds,omitempty"`
	ElectricityRatePerKWh float64            `json:"electricity_rate_per_kwh,omitempty"`
	ElectricityCurrency   string             `json:"electricity_currency,omitempty"`
	ElectricityCost       float64            `json:"electricity_cost,omitempty"`
	BillingLineItemCount  int                `json:"billing_line_item_count"`
	BillingCostByCurrency map[string]float64 `json:"billing_cost_by_currency,omitempty"`
	BillingSources        []string           `json:"billing_sources,omitempty"`
	ImportedAt            time.Time          `json:"imported_at"`
}

func ReadPowerCSV(path string) ([]PowerReading, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open power CSV: %w", err)
	}
	defer file.Close()
	rows, err := readCSVRows(file, []string{"timestamp_utc", "power_w"})
	if err != nil {
		return nil, fmt.Errorf("parse power CSV: %w", err)
	}
	readings := make([]PowerReading, 0, len(rows))
	for index, row := range rows {
		line := index + 2
		timestamp, err := time.Parse(time.RFC3339Nano, row["timestamp_utc"])
		if err != nil {
			return nil, fmt.Errorf("power CSV line %d timestamp_utc: %w", line, err)
		}
		watts, err := strconv.ParseFloat(row["power_w"], 64)
		if err != nil || math.IsNaN(watts) || math.IsInf(watts, 0) || watts < 0 {
			return nil, fmt.Errorf("power CSV line %d power_w must be finite and nonnegative", line)
		}
		readings = append(readings, PowerReading{
			Timestamp: timestamp.UTC(),
			PowerW:    watts,
			Source:    strings.TrimSpace(row["source"]),
		})
	}
	return readings, nil
}

func ReadBillingCSV(path string) ([]BillingLineItem, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open billing CSV: %w", err)
	}
	defer file.Close()
	rows, err := readCSVRows(file, []string{"start_time_utc", "end_time_utc", "amount", "currency", "resource", "source"})
	if err != nil {
		return nil, fmt.Errorf("parse billing CSV: %w", err)
	}
	items := make([]BillingLineItem, 0, len(rows))
	for index, row := range rows {
		line := index + 2
		start, err := time.Parse(time.RFC3339Nano, row["start_time_utc"])
		if err != nil {
			return nil, fmt.Errorf("billing CSV line %d start_time_utc: %w", line, err)
		}
		end, err := time.Parse(time.RFC3339Nano, row["end_time_utc"])
		if err != nil {
			return nil, fmt.Errorf("billing CSV line %d end_time_utc: %w", line, err)
		}
		amount, err := strconv.ParseFloat(row["amount"], 64)
		if err != nil || math.IsNaN(amount) || math.IsInf(amount, 0) {
			return nil, fmt.Errorf("billing CSV line %d amount must be finite", line)
		}
		currency := strings.ToUpper(strings.TrimSpace(row["currency"]))
		if currency == "" {
			return nil, fmt.Errorf("billing CSV line %d currency must not be empty", line)
		}
		if end.Before(start) {
			return nil, fmt.Errorf("billing CSV line %d ends before it starts", line)
		}
		items = append(items, BillingLineItem{
			StartTime: start.UTC(),
			EndTime:   end.UTC(),
			Amount:    amount,
			Currency:  currency,
			Resource:  strings.TrimSpace(row["resource"]),
			Source:    strings.TrimSpace(row["source"]),
		})
	}
	return items, nil
}

func readCSVRows(reader io.Reader, required []string) ([]map[string]string, error) {
	parser := csv.NewReader(reader)
	parser.TrimLeadingSpace = true
	header, err := parser.Read()
	if err != nil {
		return nil, err
	}
	columns := make(map[string]int, len(header))
	for index, name := range header {
		columns[strings.ToLower(strings.TrimSpace(name))] = index
	}
	for _, name := range required {
		if _, ok := columns[name]; !ok {
			return nil, fmt.Errorf("required column %q is missing", name)
		}
	}
	rows := make([]map[string]string, 0)
	for {
		values, err := parser.Read()
		if errors.Is(err, io.EOF) {
			return rows, nil
		}
		if err != nil {
			return nil, err
		}
		row := make(map[string]string, len(columns))
		for name, index := range columns {
			if index < len(values) {
				row[name] = strings.TrimSpace(values[index])
			}
		}
		rows = append(rows, row)
	}
}

func SummarizeMeasurements(readings []PowerReading, items []BillingLineItem, electricityRate float64, electricityCurrency string) (ResourceMeasurementSummary, error) {
	summary := ResourceMeasurementSummary{
		PowerReadingCount:     len(readings),
		BillingLineItemCount:  len(items),
		BillingCostByCurrency: make(map[string]float64),
		ImportedAt:            time.Now().UTC(),
	}
	if math.IsNaN(electricityRate) || math.IsInf(electricityRate, 0) || (electricityRate < 0 && electricityRate != -1) {
		return summary, errors.New("electricity rate must be finite and nonnegative, or -1 when omitted")
	}
	for i, reading := range readings {
		if reading.Timestamp.IsZero() || math.IsNaN(reading.PowerW) || math.IsInf(reading.PowerW, 0) || reading.PowerW < 0 {
			return summary, fmt.Errorf("power reading %d must have a timestamp and finite nonnegative watts", i+1)
		}
	}
	for i, item := range items {
		if item.StartTime.IsZero() || item.EndTime.IsZero() || item.EndTime.Before(item.StartTime) {
			return summary, fmt.Errorf("billing line item %d must have valid start and end times", i+1)
		}
		if math.IsNaN(item.Amount) || math.IsInf(item.Amount, 0) || strings.TrimSpace(item.Currency) == "" {
			return summary, fmt.Errorf("billing line item %d must have a finite amount and currency", i+1)
		}
	}
	if len(readings) == 1 {
		return summary, errors.New("at least two power readings are required to integrate energy")
	}
	if len(readings) > 1 {
		for i := 1; i < len(readings); i++ {
			previous, current := readings[i-1], readings[i]
			if !previous.Timestamp.Before(current.Timestamp) {
				return summary, fmt.Errorf("power readings must have strictly increasing timestamps (rows %d and %d)", i, i+1)
			}
			elapsedSeconds := current.Timestamp.Sub(previous.Timestamp).Seconds()
			segmentEnergy := ((previous.PowerW + current.PowerW) / 2) * elapsedSeconds / 3_600_000
			if math.IsNaN(segmentEnergy) || math.IsInf(segmentEnergy, 0) {
				return summary, fmt.Errorf("power readings %d and %d produce non-finite energy", i, i+1)
			}
			summary.EnergyKWh += segmentEnergy
			summary.PowerCoveredSeconds += elapsedSeconds
		}
		if math.IsNaN(summary.EnergyKWh) || math.IsInf(summary.EnergyKWh, 0) {
			return summary, errors.New("integrated energy is non-finite")
		}
		if len(readings) > 0 {
			summary.PowerSource = readings[0].Source
		}
		for _, reading := range readings[1:] {
			if reading.Source != summary.PowerSource {
				summary.PowerSource = "multiple"
				break
			}
		}
	}
	if electricityRate >= 0 {
		if len(readings) < 2 {
			return summary, errors.New("electricity rate requires at least two power readings")
		}
		currency := strings.ToUpper(strings.TrimSpace(electricityCurrency))
		if currency == "" {
			return summary, errors.New("electricity currency is required when an electricity rate is supplied")
		}
		summary.ElectricityRatePerKWh = electricityRate
		summary.ElectricityCurrency = currency
		summary.ElectricityCost = summary.EnergyKWh * electricityRate
		if math.IsNaN(summary.ElectricityCost) || math.IsInf(summary.ElectricityCost, 0) {
			return summary, errors.New("electricity cost is non-finite")
		}
	} else if electricityCurrency != "" {
		return summary, errors.New("electricity currency cannot be supplied without an electricity rate")
	}
	for _, item := range items {
		currency := strings.ToUpper(strings.TrimSpace(item.Currency))
		summary.BillingCostByCurrency[currency] += item.Amount
		if math.IsNaN(summary.BillingCostByCurrency[currency]) || math.IsInf(summary.BillingCostByCurrency[currency], 0) {
			return summary, fmt.Errorf("billing total for currency %s is non-finite", currency)
		}
		if item.Source != "" {
			summary.BillingSources = appendUnique(summary.BillingSources, item.Source)
		}
	}
	if len(summary.BillingCostByCurrency) == 0 {
		summary.BillingCostByCurrency = nil
	}
	return summary, nil
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func AppendMeasurementRecords(path, runID string, readings []PowerReading, items []BillingLineItem, summary ResourceMeasurementSummary) error {
	if !validRunID(runID) {
		return errors.New("measurement run ID is invalid")
	}
	existing, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open existing run records: %w", err)
	}
	scanner := bufio.NewScanner(existing)
	scanner.Buffer(make([]byte, 64*1024), 10*1024*1024)
	if !scanner.Scan() {
		_ = existing.Close()
		if err := scanner.Err(); err != nil {
			return fmt.Errorf("read existing run records: %w", err)
		}
		return errors.New("cannot import measurements into an empty run log")
	}
	var firstRecord models.ExperimentRecord
	if err := json.Unmarshal(scanner.Bytes(), &firstRecord); err != nil {
		_ = existing.Close()
		return fmt.Errorf("decode first existing run record: %w", err)
	}
	if err := existing.Close(); err != nil {
		return fmt.Errorf("close existing run records: %w", err)
	}
	if firstRecord.RunID != runID {
		return fmt.Errorf("measurement run ID %q does not match log run ID %q", runID, firstRecord.RunID)
	}
	var records bytes.Buffer
	encoder := json.NewEncoder(&records)
	appendRecord := func(recordType string, timestamp time.Time, payload interface{}) error {
		data, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("marshal %s payload: %w", recordType, err)
		}
		record := models.ExperimentRecord{
			SchemaVersion: 1,
			RunID:         runID,
			RecordType:    recordType,
			Timestamp:     timestamp.UTC(),
			Payload:       data,
		}
		return encoder.Encode(record)
	}
	for _, reading := range readings {
		if err := appendRecord("power_measurement", reading.Timestamp, reading); err != nil {
			return err
		}
	}
	for _, item := range items {
		if err := appendRecord("billing_line_item", item.EndTime, item); err != nil {
			return err
		}
	}
	if err := appendRecord("resource_measurement_summary", summary.ImportedAt, summary); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0640)
	if err != nil {
		return fmt.Errorf("open run JSONL for measurement import: %w", err)
	}
	defer file.Close()
	if _, err := file.Write(records.Bytes()); err != nil {
		return fmt.Errorf("append measurement records: %w", err)
	}
	return nil
}
