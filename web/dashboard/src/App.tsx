import React, { useEffect, useMemo, useState } from 'react';
import {
  LineChart, Line, XAxis, YAxis, CartesianGrid,
  Tooltip, Legend, ResponsiveContainer, BarChart, Bar
} from 'recharts';

const API_BASE_URL = process.env.REACT_APP_API_BASE_URL?.replace(/\/$/, '') || '';
const API_URL = API_BASE_URL ? `${API_BASE_URL}/api/status` : '/api/status';
const STORAGE_KEY = 'predictive-autoscaler-experiment-runs';

type ControllerRow = {
  method: string;
  key: string;
  predicted_rps: number;
  mae: number;
  rmse: number;
  r2: number;
  r2_defined: boolean;
  sample_count: number;
  horizon_samples: number;
  active: boolean;
};

type ExperimentMetrics = {
  p99_latency_avg_ms: number;
  p99_latency_max_ms: number;
  p99_latency_current_ms: number;
  energy_kwh: number;
  estimated_cost_usd: number;
  scale_oscillations: number;
  recovery_time_sec: number;
  scale_events: number;
  duration_sec: number;
  sample_count: number;
  replica_hours: number;
};

type NoveltyInfo = {
  title: string;
  components: string[];
  objectives: string[];
  controllers: string[];
};

type ScaleEventAPI = {
  timestamp: string;
  from_replicas: number;
  to_replicas: number;
  reason: string;
  predicted_rps: number;
  current_rps: number;
};

type StatusResponse = {
  current_rps: number;
  predicted_rps: number;
  replicas: number;
  history: number[];
  predictor_mode: string;
  hybrid_mode: boolean;
  active_controller: string;
  active_controller_key: string;
  latency_p95: number;
  latency_p99: number;
  throughput: number;
  success_rate: number;
  error_percent: number;
  controller_comparison: ControllerRow[];
  experiment_metrics: ExperimentMetrics;
  novelty: NoveltyInfo;
  cost_summary: {
    method: string;
    replica_hours: number;
    estimated_cost_usd: number;
    scale_events: number;
  };
  scale_events: ScaleEventAPI[];
  scale_event_count: number;
};

type TimeSeriesPoint = {
  time: string;
  current: number;
  predicted: number;
  p99: number;
  replicas: number;
  timestamp: string;
};

type ExperimentRun = {
  id: string;
  method: string;
  startedAt: string;
  endedAt: string;
  p99Avg: number;
  p99Max: number;
  energyKwh: number;
  costUsd: number;
  oscillations: number;
  recoveryTimeSec: number;
  scaleEvents: number;
  durationSec: number;
  samples: number;
};

const CONTROLLER_OPTIONS = [
  'Custom Reactive Baseline (last value)',
  'ARIMA',
  'Holt Linear (non-seasonal)',
  'Adaptive Window',
  'Adaptive Hybrid Controller',
];

const loadSavedRuns = (): ExperimentRun[] => {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    return raw ? JSON.parse(raw) : [];
  } catch {
    return [];
  }
};

const saveRuns = (runs: ExperimentRun[]) => {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(runs));
};

const App: React.FC = () => {
  const [data, setData] = useState<TimeSeriesPoint[]>([]);
  const [status, setStatus] = useState<StatusResponse | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [recording, setRecording] = useState(false);
  const [recordStart, setRecordStart] = useState<string | null>(null);
  const [selectedMethod, setSelectedMethod] = useState('Adaptive Window');
  const [savedRuns, setSavedRuns] = useState<ExperimentRun[]>(loadSavedRuns);
  const [sessionSamples, setSessionSamples] = useState<TimeSeriesPoint[]>([]);

  useEffect(() => {
    const fetchMetrics = async () => {
      try {
        const response = await fetch(API_URL);
        if (!response.ok) throw new Error(`HTTP ${response.status}`);
        const json: StatusResponse = await response.json();
        const point: TimeSeriesPoint = {
          time: new Date().toLocaleTimeString(),
          timestamp: new Date().toISOString(),
          current: json.current_rps,
          predicted: json.predicted_rps,
          p99: json.latency_p99 || 0,
          replicas: json.replicas,
        };
        setStatus(json);
        setSelectedMethod(json.active_controller || selectedMethod);
        setData(prev => [...prev.slice(-100), point]);
        if (recording) {
          setSessionSamples(prev => [...prev, point]);
        }
        setError(null);
      } catch (err) {
        console.error('Failed to fetch metrics', err);
        setError('Unable to connect to scaler API');
      }
    };

    fetchMetrics();
    const interval = setInterval(fetchMetrics, 2000);
    return () => clearInterval(interval);
  }, [recording, selectedMethod]);

  const sessionMetrics = useMemo(() => {
    if (sessionSamples.length === 0) return null;
    const p99Values = sessionSamples.map(s => s.p99);
    const p99Avg = p99Values.reduce((a, b) => a + b, 0) / p99Values.length;
    const p99Max = Math.max(...p99Values);
    return { p99Avg, p99Max, samples: sessionSamples.length };
  }, [sessionSamples]);

  const startRecording = () => {
    setSessionSamples([]);
    setRecordStart(new Date().toISOString());
    setRecording(true);
  };

  const stopRecording = () => {
    if (!status || !recordStart) {
      setRecording(false);
      return;
    }
    const run: ExperimentRun = {
      id: `${Date.now()}`,
      method: status.active_controller || selectedMethod,
      startedAt: recordStart,
      endedAt: new Date().toISOString(),
      p99Avg: status.experiment_metrics?.p99_latency_avg_ms ?? sessionMetrics?.p99Avg ?? 0,
      p99Max: status.experiment_metrics?.p99_latency_max_ms ?? sessionMetrics?.p99Max ?? 0,
      energyKwh: status.experiment_metrics?.energy_kwh ?? 0,
      costUsd: status.experiment_metrics?.estimated_cost_usd ?? 0,
      oscillations: status.experiment_metrics?.scale_oscillations ?? 0,
      recoveryTimeSec: status.experiment_metrics?.recovery_time_sec ?? 0,
      scaleEvents: status.experiment_metrics?.scale_events ?? 0,
      durationSec: status.experiment_metrics?.duration_sec ?? 0,
      samples: status.experiment_metrics?.sample_count ?? sessionSamples.length,
    };
    const updated = [...savedRuns, run];
    setSavedRuns(updated);
    saveRuns(updated);
    setRecording(false);
    setRecordStart(null);
  };

  const clearSavedRuns = () => {
    setSavedRuns([]);
    localStorage.removeItem(STORAGE_KEY);
  };

  const exportRuns = () => {
    const blob = new Blob([JSON.stringify(savedRuns, null, 2)], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `experiment-runs-${Date.now()}.json`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const exportCSV = () => {
    const header = 'Method,Mean per-pod rolling P99 avg (ms),Mean per-pod rolling P99 max (ms),Energy estimate (kWh),Cost estimate ($),Oscillations,Recovery (s),Scale Events,Duration (s),Samples,Started,Ended\n';
    const rows = savedRuns.map(r =>
      `${r.method},${r.p99Avg.toFixed(2)},${r.p99Max.toFixed(2)},${r.energyKwh.toFixed(4)},${r.costUsd.toFixed(4)},${r.oscillations},${r.recoveryTimeSec.toFixed(1)},${r.scaleEvents},${r.durationSec.toFixed(0)},${r.samples},${r.startedAt},${r.endedAt}`
    ).join('\n');
    const blob = new Blob([header + rows], { type: 'text/csv' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `experiment-comparison-${Date.now()}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const exp = status?.experiment_metrics;
  const novelty = status?.novelty;

  const comparisonChartData = savedRuns.map(r => ({
    method: r.method.replace(' Controller', '').replace(' (Reactive)', ''),
    p99: r.p99Avg,
    cost: r.costUsd * 1000,
    energy: r.energyKwh * 1000,
    oscillations: r.oscillations,
    recovery: r.recoveryTimeSec,
  }));

  return (
    <div style={{ padding: '20px', fontFamily: 'Segoe UI, sans-serif', maxWidth: '1280px', margin: '0 auto', color: '#0f172a' }}>
      <h1 style={{ marginBottom: '4px' }}>Predictive Autoscaler — Experiment Dashboard</h1>
      <p style={{ marginTop: 0, color: '#475569' }}>
        Adaptive Hybrid Multi-Objective Predictive Autoscaling for Cloud-Native Systems
      </p>

      {error && <div style={{ color: '#b91c1c', marginBottom: '12px', padding: '10px', background: '#fee2e2', borderRadius: '8px' }}>{error}</div>}

      {novelty && (
        <div style={{ marginBottom: '20px', background: '#eff6ff', border: '1px solid #bfdbfe', borderRadius: '10px', padding: '16px' }}>
          <h2 style={{ margin: '0 0 8px 0', fontSize: '18px' }}>Research Novelty</h2>
          <p style={{ margin: '0 0 10px 0', fontWeight: 600 }}>{novelty.title}</p>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: '16px' }}>
            <div>
              <strong>Components:</strong>
              <ul style={{ margin: '4px 0 0 0', paddingLeft: '18px' }}>
                {novelty.components.map(c => <li key={c}>{c}</li>)}
              </ul>
            </div>
            <div>
              <strong>Experiment Metrics:</strong>
              <ul style={{ margin: '4px 0 0 0', paddingLeft: '18px' }}>
                {novelty.objectives.map(o => <li key={o}>{o}</li>)}
              </ul>
            </div>
            <div>
              <strong>Controllers Compared:</strong>
              <ul style={{ margin: '4px 0 0 0', paddingLeft: '18px' }}>
                {novelty.controllers.map(c => <li key={c}>{c}</li>)}
              </ul>
            </div>
          </div>
        </div>
      )}

      {/* Live status */}
      {status && (
        <div style={{ marginBottom: '20px', background: '#f8fafc', padding: '16px', borderRadius: '10px', border: '1px solid #e2e8f0' }}>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: '10px', marginBottom: '12px' }}>
            <Badge label="Active Controller" value={status.active_controller} highlight />
            <Badge label="Current RPS" value={status.current_rps.toFixed(1)} />
            <Badge label="Predicted RPS" value={status.predicted_rps.toFixed(1)} />
            <Badge label="Replicas" value={String(status.replicas)} />
            <Badge label="Mean per-pod rolling P99" value={`${(status.latency_p99 || 0).toFixed(1)} ms`} />
            <Badge label="Throughput" value={`${(status.throughput || 0).toFixed(1)} req/s`} />
            <Badge label="Success Rate" value={`${(status.success_rate || 0).toFixed(1)}%`} />
          </div>
        </div>
      )}

      {/* Experiment recorder */}
      <div style={{ marginBottom: '20px', background: '#fff', border: '1px solid #e2e8f0', borderRadius: '10px', padding: '16px' }}>
        <h2 style={{ margin: '0 0 12px 0', fontSize: '18px' }}>Experiment Recorder</h2>
        <p style={{ margin: '0 0 12px 0', color: '#64748b', fontSize: '14px' }}>
          Run each controller (set <code>PREDICTOR_MODE</code> / <code>HYBRID_MODE</code> on scaler), start recording during load test, then stop to save results for comparison.
        </p>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: '10px', alignItems: 'center', marginBottom: '16px' }}>
          <select
            value={selectedMethod}
            onChange={e => setSelectedMethod(e.target.value)}
            style={{ padding: '8px 12px', borderRadius: '6px', border: '1px solid #cbd5e1' }}
            disabled={recording}
          >
            {CONTROLLER_OPTIONS.map(m => <option key={m} value={m}>{m}</option>)}
          </select>
          {!recording ? (
            <button onClick={startRecording} style={btnStyle('#166534', '#dcfce7')}>Start Recording</button>
          ) : (
            <button onClick={stopRecording} style={btnStyle('#b91c1c', '#fee2e2')}>Stop &amp; Save Run</button>
          )}
          <button onClick={exportRuns} disabled={savedRuns.length === 0} style={btnStyle('#1d4ed8', '#dbeafe')}>Export JSON</button>
          <button onClick={exportCSV} disabled={savedRuns.length === 0} style={btnStyle('#1d4ed8', '#dbeafe')}>Export CSV</button>
          <button onClick={clearSavedRuns} disabled={savedRuns.length === 0} style={btnStyle('#64748b', '#f1f5f9')}>Clear Runs</button>
          {recording && (
            <span style={{ color: '#b91c1c', fontWeight: 600 }}>● Recording… {sessionSamples.length} samples</span>
          )}
        </div>

        {/* Live experiment metrics from scaler */}
        {exp && (
          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '14px' }}>
            <thead>
              <tr style={{ textAlign: 'left', borderBottom: '2px solid #cbd5e1', background: '#f1f5f9' }}>
                <th style={thStyle}>Mean per-pod rolling P99 avg (ms)</th>
                <th style={thStyle}>Mean per-pod rolling P99 max (ms)</th>
                <th style={thStyle}>Energy estimate (kWh)</th>
                <th style={thStyle}>Cost estimate (USD)</th>
                <th style={thStyle}>Oscillations</th>
                <th style={thStyle}>Recovery (s)</th>
                <th style={thStyle}>Scale Events</th>
                <th style={thStyle}>Duration (s)</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td style={tdStyle}>{exp.p99_latency_avg_ms.toFixed(2)}</td>
                <td style={tdStyle}>{exp.p99_latency_max_ms.toFixed(2)}</td>
                <td style={tdStyle}>{exp.energy_kwh.toFixed(4)}</td>
                <td style={tdStyle}>{exp.estimated_cost_usd.toFixed(4)}</td>
                <td style={tdStyle}>{exp.scale_oscillations}</td>
                <td style={tdStyle}>{exp.recovery_time_sec.toFixed(1)}</td>
                <td style={tdStyle}>{exp.scale_events}</td>
                <td style={tdStyle}>{exp.duration_sec.toFixed(0)}</td>
              </tr>
            </tbody>
          </table>
        )}
      </div>

      {/* Live forecast accuracy only; this does not compare scaling outcomes. */}
      {status?.controller_comparison && (
        <div style={{ marginBottom: '20px', background: '#fff', border: '1px solid #e2e8f0', borderRadius: '10px', padding: '16px' }}>
          <h2 style={{ margin: '0 0 8px 0', fontSize: '18px' }}>Forecast Model Accuracy (Live Backtest)</h2>
          <p style={{ margin: '0 0 12px 0', color: '#64748b', fontSize: '13px' }}>
            This compares request-rate forecasts, not end-to-end controller performance. Adaptive Hybrid uses the same Adaptive Window forecast; its feedback weight affects scaling decisions only.
          </p>
          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '14px' }}>
            <thead>
              <tr style={{ textAlign: 'left', borderBottom: '2px solid #cbd5e1', background: '#f1f5f9' }}>
                <th style={thStyle}>Forecast model</th>
                <th style={thStyle}>Predicted RPS</th>
                <th style={thStyle}>MAE</th>
                <th style={thStyle}>RMSE</th>
                <th style={thStyle}>R²</th>
                <th style={thStyle}>Horizon / n</th>
                <th style={thStyle}>Status</th>
              </tr>
            </thead>
            <tbody>
              {status.controller_comparison.map(row => (
                <tr key={row.key} style={{ borderBottom: '1px solid #e2e8f0', background: row.active ? '#ecfdf5' : 'transparent' }}>
                  <td style={tdStyle}>{row.method}</td>
                  <td style={tdStyle}>{row.predicted_rps.toFixed(1)}</td>
                  <td style={tdStyle}>{row.mae.toFixed(2)}</td>
                  <td style={tdStyle}>{row.rmse.toFixed(2)}</td>
                  <td style={tdStyle}>
                    {row.r2_defined
                      ? row.r2.toFixed(4)
                      : row.sample_count === 0
                        ? 'N/A (insufficient samples)'
                        : 'N/A (zero target variance)'}
                  </td>
                  <td style={tdStyle}>{row.horizon_samples} / {row.sample_count}</td>
                  <td style={tdStyle}>{row.active ? '● Active' : ''}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {/* Saved runs comparison */}
      {savedRuns.length > 0 && (
        <div style={{ marginBottom: '20px', background: '#fff', border: '1px solid #e2e8f0', borderRadius: '10px', padding: '16px' }}>
          <h2 style={{ margin: '0 0 12px 0', fontSize: '18px' }}>Recorded Experiment Runs ({savedRuns.length})</h2>
          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '14px' }}>
            <thead>
              <tr style={{ textAlign: 'left', borderBottom: '2px solid #cbd5e1', background: '#f1f5f9' }}>
                <th style={thStyle}>Controller</th>
                <th style={thStyle}>Per-pod P99 avg</th>
                <th style={thStyle}>Per-pod P99 max</th>
                <th style={thStyle}>Energy</th>
                <th style={thStyle}>Cost</th>
                <th style={thStyle}>Oscillations</th>
                <th style={thStyle}>Recovery</th>
                <th style={thStyle}>Scale Events</th>
                <th style={thStyle}>Samples</th>
              </tr>
            </thead>
            <tbody>
              {savedRuns.map(run => (
                <tr key={run.id} style={{ borderBottom: '1px solid #e2e8f0' }}>
                  <td style={tdStyle}>{run.method}</td>
                  <td style={tdStyle}>{run.p99Avg.toFixed(2)} ms</td>
                  <td style={tdStyle}>{run.p99Max.toFixed(2)} ms</td>
                  <td style={tdStyle}>{run.energyKwh.toFixed(4)} kWh</td>
                  <td style={tdStyle}>${run.costUsd.toFixed(4)}</td>
                  <td style={tdStyle}>{run.oscillations}</td>
                  <td style={tdStyle}>{run.recoveryTimeSec.toFixed(1)} s</td>
                  <td style={tdStyle}>{run.scaleEvents}</td>
                  <td style={tdStyle}>{run.samples}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {/* Charts */}
      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '16px', marginBottom: '20px' }}>
        <ChartPanel title="RPS: Current vs Predicted">
          <ResponsiveContainer width="100%" height={280}>
            <LineChart data={data}>
              <CartesianGrid strokeDasharray="3 3" />
              <XAxis dataKey="time" tick={{ fontSize: 11 }} />
              <YAxis tick={{ fontSize: 11 }} />
              <Tooltip />
              <Legend />
              <Line type="monotone" dataKey="current" stroke="#6366f1" name="Current RPS" strokeWidth={2} dot={false} />
              <Line type="monotone" dataKey="predicted" stroke="#22c55e" name="Predicted RPS" strokeWidth={2} strokeDasharray="5 5" dot={false} />
            </LineChart>
          </ResponsiveContainer>
        </ChartPanel>

        <ChartPanel title="Mean per-pod rolling P99 (ms)">
          <ResponsiveContainer width="100%" height={280}>
            <LineChart data={data}>
              <CartesianGrid strokeDasharray="3 3" />
              <XAxis dataKey="time" tick={{ fontSize: 11 }} />
              <YAxis tick={{ fontSize: 11 }} />
              <Tooltip />
              <Legend />
              <Line type="monotone" dataKey="p99" stroke="#f59e0b" name="Mean per-pod rolling P99" strokeWidth={2} dot={false} />
            </LineChart>
          </ResponsiveContainer>
        </ChartPanel>
      </div>

      {comparisonChartData.length > 0 && (
        <ChartPanel title="Recorded Runs — Mean per-pod rolling P99 comparison">
          <ResponsiveContainer width="100%" height={300}>
            <BarChart data={comparisonChartData}>
              <CartesianGrid strokeDasharray="3 3" />
              <XAxis dataKey="method" tick={{ fontSize: 11 }} />
              <YAxis tick={{ fontSize: 11 }} />
              <Tooltip />
              <Legend />
              <Bar dataKey="p99" fill="#6366f1" name="Mean per-pod rolling P99 avg (ms)" />
              <Bar dataKey="oscillations" fill="#ef4444" name="Oscillations" />
            </BarChart>
          </ResponsiveContainer>
        </ChartPanel>
      )}

      {/* Scale events */}
      {status?.scale_events && status.scale_events.length > 0 && (
        <div style={{ marginTop: '20px', background: '#fff', border: '1px solid #e2e8f0', borderRadius: '10px', padding: '16px' }}>
          <h2 style={{ margin: '0 0 12px 0', fontSize: '18px' }}>Recent Scale Events</h2>
          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '14px' }}>
            <thead>
              <tr style={{ textAlign: 'left', borderBottom: '2px solid #cbd5e1' }}>
                <th style={thStyle}>Time</th>
                <th style={thStyle}>Change</th>
                <th style={thStyle}>Current RPS</th>
                <th style={thStyle}>Predicted RPS</th>
                <th style={thStyle}>Reason</th>
              </tr>
            </thead>
            <tbody>
              {[...status.scale_events].reverse().slice(0, 10).map((ev, idx) => (
                <tr key={idx} style={{ borderBottom: '1px solid #e2e8f0' }}>
                  <td style={tdStyle}>{new Date(ev.timestamp).toLocaleTimeString()}</td>
                  <td style={tdStyle}>{ev.from_replicas} → {ev.to_replicas}</td>
                  <td style={tdStyle}>{ev.current_rps.toFixed(1)}</td>
                  <td style={tdStyle}>{ev.predicted_rps.toFixed(1)}</td>
                  <td style={tdStyle}>{ev.reason}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {!status && !error && <p>Loading metrics...</p>}
    </div>
  );
};

const Badge: React.FC<{ label: string; value: string; highlight?: boolean }> = ({ label, value, highlight }) => (
  <div style={{
    padding: '8px 14px',
    background: highlight ? '#dcfce7' : '#fff',
    border: highlight ? '1px solid #86efac' : '1px solid #e2e8f0',
    borderRadius: '8px',
    fontSize: '14px',
  }}>
    <strong>{label}:</strong> {value}
  </div>
);

const ChartPanel: React.FC<{ title: string; children: React.ReactNode }> = ({ title, children }) => (
  <div style={{ background: '#fff', border: '1px solid #e2e8f0', borderRadius: '10px', padding: '16px' }}>
    <h3 style={{ margin: '0 0 12px 0', fontSize: '16px' }}>{title}</h3>
    {children}
  </div>
);

const thStyle: React.CSSProperties = { padding: '8px 10px' };
const tdStyle: React.CSSProperties = { padding: '8px 10px' };

const btnStyle = (color: string, bg: string): React.CSSProperties => ({
  padding: '8px 16px',
  borderRadius: '6px',
  border: `1px solid ${color}`,
  background: bg,
  color,
  cursor: 'pointer',
  fontWeight: 600,
  fontSize: '14px',
});

export default App;
