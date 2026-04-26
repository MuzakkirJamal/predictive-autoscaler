// web/dashboard/src/App.tsx
import React, { useEffect, useState } from 'react';
import {
  LineChart, Line, XAxis, YAxis, CartesianGrid,
  Tooltip, Legend, ResponsiveContainer
} from 'recharts';

// Use explicit API URL for local preview/dev; fallback to same-origin in-cluster proxy.
const API_BASE_URL = process.env.REACT_APP_API_BASE_URL?.replace(/\/$/, '') || '';
const API_URL = API_BASE_URL ? `${API_BASE_URL}/api/status` : '/api/status';
interface Metrics {
  current_rps: number;
  predicted_rps: number;
  replicas: number;
  history: number[];
  timestamp: string;
}

type ScaleSignal = 'Scale Up' | 'Scale Down' | 'Stable';
type ScaleEvent = {
  time: string;
  from: number;
  to: number;
  reason: string;
};
type AccuracyRow = {
  window: string;
  samples: number;
  mae: number;
  rmse: number;
  mape: number;
  bias: number;
};

const computeAccuracy = (points: Metrics[]): Omit<AccuracyRow, 'window'> => {
  if (points.length === 0) {
    return { samples: 0, mae: 0, rmse: 0, mape: 0, bias: 0 };
  }
  let absSum = 0;
  let sqSum = 0;
  let biasSum = 0;
  let mapeSum = 0;
  let mapeCount = 0;

  for (const p of points) {
    const err = p.predicted_rps - p.current_rps;
    absSum += Math.abs(err);
    sqSum += err * err;
    biasSum += err;
    if (p.current_rps >= 1) {
      mapeSum += Math.abs(err) / p.current_rps;
      mapeCount++;
    }
  }

  const n = points.length;
  return {
    samples: n,
    mae: absSum / n,
    rmse: Math.sqrt(sqSum / n),
    mape: mapeCount > 0 ? (mapeSum / mapeCount) * 100 : 0,
    bias: biasSum / n,
  };
};

const App: React.FC = () => {
  const [data, setData] = useState<Metrics[]>([]);
  const [latest, setLatest] = useState<Metrics | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const fetchMetrics = async () => {
      try {
        const response = await fetch(API_URL);
        if (!response.ok) {
          throw new Error(`HTTP ${response.status}`);
        }
        const json = await response.json();
        const newMetrics: Metrics = {
          current_rps: json.current_rps,
          predicted_rps: json.predicted_rps,
          replicas: json.replicas,
          history: json.history || [],
          timestamp: new Date().toISOString(),
        };
        setLatest(newMetrics);
        setData(prev => [...prev.slice(-50), newMetrics]);
        setError(null);
      } catch (err) {
        console.error('Failed to fetch metrics', err);
        setError('Unable to connect to scaler API');
      }
    };

    fetchMetrics();
    const interval = setInterval(fetchMetrics, 2000);
    return () => clearInterval(interval);
  }, []);

  const chartData = data.map(d => ({
    time: new Date(d.timestamp).toLocaleTimeString(),
    current: d.current_rps,
    predicted: d.predicted_rps,
  }));

  const currentSeries = data.map(d => d.current_rps);
  const avgRPS = currentSeries.length
    ? currentSeries.reduce((acc, v) => acc + v, 0) / currentSeries.length
    : 0;
  const minRPS = currentSeries.length ? Math.min(...currentSeries) : 0;
  const maxRPS = currentSeries.length ? Math.max(...currentSeries) : 0;

  const previous = data.length > 1 ? data[data.length - 2] : null;
  const trendDelta = latest && previous ? latest.current_rps - previous.current_rps : 0;
  const trendLabel = trendDelta > 0 ? 'Rising' : trendDelta < 0 ? 'Falling' : 'Flat';
  const predictionGap = latest ? latest.predicted_rps - latest.current_rps : 0;
  const predictionErrorPct = latest && latest.current_rps > 0
    ? (Math.abs(predictionGap) / latest.current_rps) * 100
    : 0;
  const targetRPSPerReplica = 10;
  const minReplicas = 1;
  const maxReplicas = 10;
  const recommendedReplicas = latest
    ? Math.min(maxReplicas, Math.max(minReplicas, Math.ceil(latest.predicted_rps / targetRPSPerReplica)))
    : minReplicas;
  const scaleSignal: ScaleSignal = latest
    ? (recommendedReplicas > latest.replicas
      ? 'Scale Up'
      : recommendedReplicas < latest.replicas
        ? 'Scale Down'
        : 'Stable')
    : 'Stable';

  const signalColor = scaleSignal === 'Scale Up'
    ? '#b91c1c'
    : scaleSignal === 'Scale Down'
      ? '#1d4ed8'
      : '#166534';
  const signalBg = scaleSignal === 'Scale Up'
    ? '#fee2e2'
    : scaleSignal === 'Scale Down'
      ? '#dbeafe'
      : '#dcfce7';

  const scaleEvents: ScaleEvent[] = [];
  for (let i = 1; i < data.length; i++) {
    const prev = data[i - 1];
    const curr = data[i];
    if (curr.replicas !== prev.replicas) {
      scaleEvents.push({
        time: new Date(curr.timestamp).toLocaleTimeString(),
        from: prev.replicas,
        to: curr.replicas,
        reason: curr.replicas > prev.replicas ? 'Load increased' : 'Load decreased',
      });
    }
  }
  const recentScaleEvents = scaleEvents.slice(-6).reverse();

  const accuracyRows: AccuracyRow[] = [
    { window: 'Last 10', ...computeAccuracy(data.slice(-10)) },
    { window: 'Last 30', ...computeAccuracy(data.slice(-30)) },
    { window: 'Last 50', ...computeAccuracy(data.slice(-50)) },
    { window: 'All visible', ...computeAccuracy(data) },
  ];

  return (
    <div style={{ padding: '20px', fontFamily: 'sans-serif', maxWidth: '1200px', margin: '0 auto' }}>
      <h1>📈 Predictive Autoscaler Dashboard</h1>
      {error && <div style={{ color: 'red', marginBottom: '10px' }}>⚠️ {error}</div>}
      {latest && (
        <div style={{ marginBottom: '20px', background: '#f5f5f5', padding: '15px', borderRadius: '8px' }}>
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: '12px', marginBottom: '12px' }}>
            <div style={{ padding: '8px 12px', background: '#ffffff', borderRadius: '6px' }}>
              <strong>🔹 Current RPS:</strong> {latest.current_rps.toFixed(1)}
            </div>
            <div style={{ padding: '8px 12px', background: '#ffffff', borderRadius: '6px' }}>
              <strong>🔸 Predicted RPS:</strong> {latest.predicted_rps.toFixed(1)}
            </div>
            <div style={{ padding: '8px 12px', background: '#ffffff', borderRadius: '6px' }}>
              <strong>🔄 Replicas:</strong> {latest.replicas}
            </div>
            <div style={{ padding: '8px 12px', background: '#ffffff', borderRadius: '6px' }}>
              <strong>📊 History points:</strong> {latest.history.length}
            </div>
          </div>

          <div style={{ display: 'flex', flexWrap: 'wrap', gap: '12px' }}>
            <div style={{ padding: '8px 12px', background: signalBg, borderRadius: '6px', color: signalColor }}>
              <strong>⚙️ Scaling Signal:</strong> {scaleSignal} (recommended: {recommendedReplicas}, limits: {minReplicas}-{maxReplicas})
            </div>
            <div style={{ padding: '8px 12px', background: '#ffffff', borderRadius: '6px' }}>
              <strong>🎯 Prediction error:</strong> {predictionErrorPct.toFixed(1)}%
            </div>
            <div style={{ padding: '8px 12px', background: '#ffffff', borderRadius: '6px' }}>
              <strong>📈 Traffic trend:</strong> {trendLabel} ({trendDelta >= 0 ? '+' : ''}{trendDelta.toFixed(1)} RPS)
            </div>
            <div style={{ padding: '8px 12px', background: '#ffffff', borderRadius: '6px' }}>
              <strong>📉 Min/Avg/Max RPS:</strong> {minRPS.toFixed(1)} / {avgRPS.toFixed(1)} / {maxRPS.toFixed(1)}
            </div>
          </div>
        </div>
      )}
      <ResponsiveContainer width="100%" height={400}>
        <LineChart data={chartData}>
          <CartesianGrid strokeDasharray="3 3" />
          <XAxis dataKey="time" />
          <YAxis label={{ value: 'RPS', angle: -90, position: 'insideLeft' }} />
          <Tooltip />
          <Legend />
          <Line type="monotone" dataKey="current" stroke="#8884d8" name="Current RPS" strokeWidth={2} />
          <Line type="monotone" dataKey="predicted" stroke="#82ca9d" name="Predicted RPS" strokeWidth={2} strokeDasharray="5 5" />
        </LineChart>
      </ResponsiveContainer>
      <div style={{ marginTop: '16px', background: '#f8fafc', borderRadius: '8px', padding: '12px' }}>
        <h3 style={{ margin: '0 0 10px 0' }}>🕒 Recent Scale Events</h3>
        {recentScaleEvents.length === 0 ? (
          <p style={{ margin: 0, color: '#475569' }}>No replica changes yet. Start/stop load to show autoscaling actions.</p>
        ) : (
          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '14px' }}>
            <thead>
              <tr style={{ textAlign: 'left', borderBottom: '1px solid #cbd5e1' }}>
                <th style={{ padding: '6px' }}>Time</th>
                <th style={{ padding: '6px' }}>Action</th>
                <th style={{ padding: '6px' }}>Replica Change</th>
                <th style={{ padding: '6px' }}>Reason</th>
              </tr>
            </thead>
            <tbody>
              {recentScaleEvents.map((ev, idx) => (
                <tr key={`${ev.time}-${idx}`} style={{ borderBottom: '1px solid #e2e8f0' }}>
                  <td style={{ padding: '6px' }}>{ev.time}</td>
                  <td style={{ padding: '6px' }}>{ev.to > ev.from ? 'Scale Up' : 'Scale Down'}</td>
                  <td style={{ padding: '6px' }}>{ev.from} → {ev.to}</td>
                  <td style={{ padding: '6px' }}>{ev.reason}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
      <div style={{ marginTop: '16px', background: '#f8fafc', borderRadius: '8px', padding: '12px' }}>
        <h3 style={{ margin: '0 0 10px 0' }}>📐 Prediction Accuracy Table</h3>
        <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '14px' }}>
          <thead>
            <tr style={{ textAlign: 'left', borderBottom: '1px solid #cbd5e1' }}>
              <th style={{ padding: '6px' }}>Window</th>
              <th style={{ padding: '6px' }}>Samples</th>
              <th style={{ padding: '6px' }}>MAE</th>
              <th style={{ padding: '6px' }}>RMSE</th>
              <th style={{ padding: '6px' }}>MAPE %</th>
              <th style={{ padding: '6px' }}>Bias</th>
            </tr>
          </thead>
          <tbody>
            {accuracyRows.map((row) => (
              <tr key={row.window} style={{ borderBottom: '1px solid #e2e8f0' }}>
                <td style={{ padding: '6px' }}>{row.window}</td>
                <td style={{ padding: '6px' }}>{row.samples}</td>
                <td style={{ padding: '6px' }}>{row.mae.toFixed(2)}</td>
                <td style={{ padding: '6px' }}>{row.rmse.toFixed(2)}</td>
                <td style={{ padding: '6px' }}>{row.mape.toFixed(2)}</td>
                <td style={{ padding: '6px' }}>{row.bias.toFixed(2)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!latest && !error && <p>Loading metrics...</p>}
    </div>
  );
};

export default App;