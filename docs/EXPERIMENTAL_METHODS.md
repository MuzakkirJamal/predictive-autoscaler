# Experimental methods and reproducibility

This document records the behavior implemented in this repository and a protocol
for collecting comparable experiments. It is not a report of completed matched
trials. No canonical run dataset or raw experiment export is currently included
in the repository; numerical comparisons must not be inferred from the demo
screenshots or synthetic trace definitions.

## Implemented system and default configuration

The scaler collects metrics every 5 seconds and makes scaling decisions every
10 seconds by default. The application Deployment manifest starts with 2
replicas, requests 100 millicores and 64 MiB per pod, and limits each pod to
200 millicores and 128 MiB. The scaler defaults to a minimum of 1 replica and
no configured maximum, a nominal capacity of 10 RPS per replica, a 30-second scale cooldown, a 60-sample
history buffer, and a prediction horizon of two samples.

The capacity setting is a configuration value, not a measured capacity
guarantee. At 10 RPS per replica and 10 replicas, the controller's nominal
mapped capacity is 100 RPS. An offered load of 10,000–12,500 RPS is therefore
not supported by that nominal mapping; measured request delivery and outcomes
must be examined before making any throughput or latency claim.
An unset/zero `MAX_REPLICAS` means no application-level upper bound. Kubernetes
replica counts are represented as signed 32-bit integers, while practical
scaling is constrained by available cluster resources, quotas, and scheduling.
An unbounded target can leave many pods Pending if the cluster lacks capacity;
set a finite `MAX_REPLICAS` when the deployment requires an operational safety
ceiling.

The ARIMA baseline is `ARIMA(1,0,1)`. The model form is
`y[t] = c + φ*y[t-1] + e[t] + θ*e[t-1]`; parameters are estimated by
conditional sum of squared innovations, with stationary/invertible parameter
constraints for the AR(1)/MA(1) terms. The Holt baseline is **Holt's linear
trend method**, configured with `alpha=0.3` and `beta=0.1`. The current baseline
does not include a seasonal component; it should not be presented as a seasonal
Holt-Winters model.

The Adaptive Window predictor uses windows from 3 through 10 **samples**,
selects its volatility from the trailing 10 samples, and tests smoothing
coefficients from 0.15 through 0.80 in increments of 0.05. At the default
5-second collection interval, a 10-sample window spans approximately 50
seconds. Its coefficient of variation is population standard deviation divided
by the mean; when the mean is at most `1e-9`, the implementation returns CV=0.
For CV values between 0.1 and 0.5, it linearly interpolates between the 10- and
3-sample endpoints and truncates the resulting window to an integer.

The configured prediction horizon is a count of samples, not seconds. The
default horizon is now two samples, matching the 10-second scaling interval
when collection runs every 5 seconds. If collection or scaling intervals are
changed, configure the horizon explicitly; forecast lead time must be reported
as `horizon_samples * collection_interval`, not assumed to equal the actuation
interval or measured pod startup delay. Adaptive smoothing chooses its
coefficient by one-step MAPE over the available trailing history; zero actual
values are omitted from that MAPE calculation. At each prediction call, only
the trailing observations already in the history buffer are used. Histories
shorter than three values use the latest observation.

The Adaptive Hybrid controller computes

`R_eff = (1 - λ) * R_pred + λ * R_current`

before converting the effective request rate to replicas with a ceiling and
the configured minimum/maximum bounds. `λ=0` is predictive, `λ=1` uses the
current measurement, and the configured default is `λ=0.3`. This is an
empirical feedback blend; the implementation does not establish a formal
closed-loop stability guarantee.

## Workload and measurement semantics

The trace workload generator supports fixed Google-inspired, Alibaba-inspired,
and synthetic arrays in `internal/workload/traces.go`. These are code-defined
patterns, not archived production traces. For each trace step, the generator
schedules requests at the requested rate, dispatches them through a bounded
queue to a configurable worker pool, and records offered, dispatched,
queue-rejected, completed, successful, failed, timed-out, HTTP status, and
client latency counts in JSONL. Offered rate is the scheduled request rate;
successful throughput is successful client responses divided by the measured
wall duration. The generator drains each step's outstanding requests before
starting the next trace step, so recorded step start/end timestamps must be
used to account for any drain gap. Request timing is not randomized from a
seed, and the built-in workload values are deterministic.
Each client record and the scaler run manifest include a built-in trace
definition version and SHA-256 hash of the JSON-encoded trace values. The
request schedule itself is not seeded, so matching the same trace hash does
not imply identical request timing.
The bounded queue described here is a client-side load-generator queue; the
repository does not implement a calibrated service-rate or queueing-theory
model, so queue stability or predicted waiting-time claims are not supported.

The demo application exposes a small JSON endpoint at `/`. Its metrics endpoint
reports cumulative per-pod total, success, and error counters. The collector
stores per-pod counter baselines and derives interval deltas, divided by each
pod's elapsed scrape time. Aggregate `RPS` is the observed request rate
(successful and failed application requests); `Throughput` is the successful
response rate; and `ErrorRate` is errors per second. `SuccessRate` and
`ErrorPercent` are computed from interval request deltas. These are server-side
application measurements, not client offered rates. Counter resets invalidate
that pod's interval until a fresh baseline and later sample are available.
Only non-terminating pods with a Kubernetes `Ready=True` condition are expected
to provide a scrape for a collection window; unready replicas are represented
separately by the recorded requested/actual/ready replica counts and do not
inflate the missing-metric count. A Ready pod whose HTTP metrics scrape fails
is recorded in `missing_pod_names`. For non-terminating pods with an IP, the
collector also attempts to scrape metrics before readiness; successful samples
prime a separate per-pod counter baseline and are not included in the
ready-pod aggregate. The first successful pre-ready sample is retained until
the pod becomes Ready, including across later failed pre-ready scrapes. If the
pod becomes Ready before such a scrape succeeds, its first Ready sample has no
valid counter-delta rate; this is recorded as `baseline_missing`, and the
window remains incomplete. If a pre-ready baseline was captured before the
Kubernetes Ready condition's `LastTransitionTime`, the first Ready sample
calculates its rate from the counter delta divided by the actual elapsed time
since the pre-ready scrape. The sample records both `pre_ready_baseline=true`
and `rate_baseline_timestamp`. This avoids dividing a counter delta that may
include pre-readiness activity by a shorter, later readiness interval. The
interpretation assumes ordinary service traffic is not routed to a pod before
it becomes Ready; startup or probe requests between the baseline and Ready
sample are included in the measured delta. A missing, zero, or out-of-range
readiness transition timestamp invalidates that rate rather than fabricating
one. Because the experiment recorder samples less frequently than the collector,
each snapshot also retains the run's `pre_ready_baseline_uses` entries, with
the pod name and original baseline and Ready timestamps. This preserves evidence
of the first valid transition sample if it occurs between experiment snapshots.

The experimental demo-app Deployment delays its first readiness probe by five
seconds and then checks `/api/metrics` every second. This gives the scaler's
pre-ready sampler, which polls no slower than once per second, an opportunity
to record a counter baseline after the container has an IP and metrics endpoint
but before it enters the Ready-pod measurement population. This is an explicit
testbed startup setting and contributes to observed pod startup/readiness time;
it is not evidence that production pods have the same readiness delay.

Counter resets, invalid elapsed intervals, and absent pre-ready baselines are
recorded in `rate_invalid_pod_names` with per-pod reasons (`baseline_missing`,
`baseline_timestamp_invalid`, `counter_reset`, or `non_positive_interval`).
Such windows are retained with `window_complete=false` and excluded from scaler
history and derived experiment latency statistics. Raw records are never
dropped. A valid pre-ready baseline is explicitly identified on the pod sample;
remaining invalid samples still require a later successful scrape before that
pod contributes a rate or the window can be complete.

Every run summary reports total, complete, and incomplete snapshots,
missing-pod counts, and invalid-rate reasons. The recorder emits
`measurement_start` and `measurement_end` records with process-monotonic
elapsed milliseconds. The runner calculates expected snapshots from those two
events and the configured scaling interval, rather than subtracting wall-clock
timestamps from different cluster processes. Wall timestamps and load-generator
step durations remain available for a separate clock-drift/timing audit. The
runner waits up to `-SettleTimeoutSeconds` (default 120) after the load finishes
for accepted scale actions and scale-up readiness to reach terminal records.
If settlement cannot be observed, it preserves the run and records the timeout;
a pending operation does not qualify as a completed experiment. A run qualifies
for cross-controller comparison only when at least 80% of expected measurement
snapshots are complete, settlement succeeds, all required artifacts validate,
and the scaler manifest closes with status `completed`.

Per-run summaries separate scale-up and scale-down transition windows. A
scale-up window extends through the first complete metric snapshot after the
scale-up readiness event, so baseline priming is visible and does not count as
successful rate measurement. Each transition summary reports complete and
incomplete windows, invalid-rate reasons, missing-pod scrapes, and
desired/actual/ready replica counts. Transition-incomplete periods remain
visible even when the overall 80% gate passes; they are not treated as
successful scaling evidence. Runs below any gate remain preserved with their
rejection reason and are excluded from cross-controller comparisons.

For controlled runs with a nonzero `EXPERIMENT_WARMUP_SECONDS`, the runner
starts the scaler before the load generator and verifies that the app remains
at its configured initial desired/actual/ready replica count. The collector
uses this pre-workload interval to establish counter baselines. The scaler
records no experiment snapshots and makes no scaling decisions until the
warm-up has elapsed and it observes a complete, positive-traffic collection
window. That first complete workload rate seeds a fresh forecast history so
idle warm-up samples do not bias the first control decision; the following
complete positive-traffic window starts the measured controller phase. The
warm-up and first-rate seed are baseline priming, not measured workload time;
every snapshot in the experiment JSONL remains part of the measurement record
and is evaluated against the expected-window denominator and 80% completeness
rule.

Each pod retains at most 1,000 latency samples. The application computes
per-pod P95/P99 using nearest rank (`sorted[ceil(p*n)-1]`) from that rolling
sample buffer, in microseconds. The collector
converts those values to milliseconds and takes an unweighted arithmetic mean
of the responding pods' percentiles. This is **not** the global request-level
P99. Describe it as the mean of per-pod rolling-window P99 values unless the
measurement implementation is changed and validated.

Experiment metric calculations have these semantics:

| Field | Current calculation | Interpretation limit |
|---|---|---|
| `p99_latency_avg_ms` | Arithmetic mean over complete snapshots only | Mean of sampled per-pod-mean rolling P99 values, not request-level P99 over the full run |
| `p99_latency_max_ms` | Maximum complete-snapshot P99 value | Maximum sampled value; depends on the collection/decision cadence |
| `scale_events` | Count of controller-accepted actions for which an actual replica count change was later observed | Readiness is recorded separately; an accepted Deployment API update alone is not an executed event |
| `scale_oscillations` | Count of adjacent executed events with opposite directions | Not a general stability proof or a duration-based oscillation measure |
| `recovery_time_sec` | Mean time from a sampled P99 spike (>=150% local baseline) to the first of two consecutive complete samples at or below 110% of baseline | `recovery_measurement_count` distinguishes measured recoveries from none observed |
| `replica_hours` | Time-weighted replica count accumulated from snapshots | Accounting depends on snapshot cadence and does not include non-application cluster resources |
| `energy_kwh` | `replica_hours * configured_watts_per_replica / 1000` | Modeled estimate, not a physical energy measurement |
| `estimated_cost_usd` | `replica_hours * configured_cost_per_replica_hour` | Configured estimate, not a cloud bill |

The built-in dashboard/accounting fields remain modeled estimates. To attach
real external readings or provider charges after a run, import canonical CSV
exports into that run's JSONL record stream:

```text
power.csv:
timestamp_utc,power_w,source
2026-10-17T10:00:00Z,120,host-meter
2026-10-17T10:00:05Z,135,host-meter

billing.csv:
start_time_utc,end_time_utc,amount,currency,resource,source
2026-10-17T10:00:00Z,2026-10-17T10:05:00Z,0.12,USD,node-1,provider-export
```

```powershell
go run .\cmd\experiment import-measurements `
  -records .\results\experiment.jsonl `
  -run-id <run-id> `
  -power-csv .\results\power.csv `
  -electricity-rate 0.15 `
  -electricity-currency USD `
  -billing-csv .\results\billing.csv
```

Power is integrated with the trapezoidal rule over the supplied timestamped
watts; the electricity tariff calculation is reported separately from provider
billing. Signed provider amounts are retained so credits/refunds are accounted
for. Different billing currencies are totaled separately. Export/filter records
to the experiment's exact time window and resources before import. This is a
post-run import, not a live sensor or provider billing connection, and it does
not overwrite the modeled dashboard fields.

Every full `/api/status` response is also appended as a `dashboard_status`
record when the endpoint is polled. These records share the run JSONL/PVC and
therefore reflect actual polling activity; long-running polling increases the
log's storage use.

Requested actions, cooldown suppression, no-op actions, API failures, accepted
Deployment updates, observed replica transitions, and scale-up readiness are
persisted as separate typed records. Snapshots contain desired, actual, and
ready replica counts plus per-pod creation/readiness timestamps. Readiness
latency is sampled at the scaler's decision cadence, so it is bounded by the
time between snapshots rather than an exact watch event. API failures include
their returned error text.

## Matched-run protocol

The script `scripts/run-matched-experiments.ps1` automates a matched sweep over
`λ ∈ {0, 0.1, 0.3, 0.5, 0.7, 1.0}` using one selected built-in trace. It
randomizes the order with a recorded order seed, resets app replicas, applies
the same controller and capacity configuration, pauses and verifies that the
`locust-tester` Deployment has no active pods, restarts the app at the configured
initial replica count, waits through the stabilization period, and only then
starts the scaler and trace Job. It records the desired, actual, and ready app
replica counts at measurement start. Every raw record, manifest, and summary is
checked for the run ID; artifact hashes and snapshot completeness counts are
written to the run summary. A run with missing or invalid artifacts is marked
incomplete. `-Repetitions` runs additional independently ordered sweeps with
reproducible order seeds. The scaler and load generator share the experiment-data
PVC. With Minikube's hostPath provisioner, the bound volume is node-local and
may not have PV node affinity. The runner therefore pins both the load-generator
Job and temporary artifact reader to the scaler's node, and rejects a run if the
scaler changes nodes before export. This script collects data; it does not
calibrate per-replica capacity, prove the generated workload was sustained,
calculate independent-trial confidence intervals, or certify scientific
results. Inspect the run manifests and client/server logs before using results.

The custom reactive baseline is not Kubernetes HPA. A true HPA comparison
requires a separately configured Kubernetes HPA experiment and must not run
simultaneously with this scaler targeting the same Deployment.

For a primary controller comparison, hold cluster topology, application image,
resource requests and limits, initial replica count, replica bounds, capacity
mapping, cooldown, workload sequence, collection interval, scaling interval,
warm-up, and run duration constant. Compare at least:

1. Custom last-value reactive baseline (`λ=1` input to the scaler).
2. Adaptive Window (`λ=0`).
3. Adaptive Hybrid (`λ=0.3`).
4. A feedback sensitivity sweep at `λ ∈ {0, 0.1, 0.3, 0.5, 0.7, 1.0}`.

Randomized application latency and real cluster scheduling make repeated runs
necessary. Use the same workload sequence and initial conditions for each
controller within a repetition, vary the order of controller runs across
repetitions, and report independent repetitions separately from within-run
time samples. Do not pool short exploratory, low-load, and long-duration runs
with the matched high-dynamic comparison.

Before interpreting results, calibrate sustainable per-replica throughput using
the same application image, resources, request path, and cluster setup. Record
both the configured nominal capacity and the measured calibration result.
Confirm that the client sustains each intended phase; otherwise label it as an
attempted/requested workload and report the achieved client and server rates.

## Run record and data dictionary

The scaler writes one versioned JSONL record stream and one sidecar manifest per
run ID. The matched-run script also writes one local summary per run ID. The
default Kubernetes manifests mount a PVC at
`/var/lib/predictive-autoscaler`; the logger fails visibly if it cannot create
or write its records. The run manifest contains start/end timestamps, status,
controller, trace identity, runtime configuration, Go/OS/architecture and
Kubernetes API-server version, and artifact paths. `Close` marks runs incomplete
if requested replica changes or scale-up readiness are still pending. The
matched-run script copies the scaler stream, manifest, load-generator records,
container logs, node inventory, Kubernetes/client version output, deployment
configuration, and run-order metadata to its local output directory.

Each run manifest should include:

| Field | Meaning |
|---|---|
| `run_id` | Unique immutable identifier; one per controller execution |
| `controller`, `predictor_mode`, `hybrid_mode`, `feedback_weight` | Exact controller configuration |
| `trace_name`, `trace_version`, `trace_hash`, `trace_seed` | Workload identity; the built-in pattern is hashed, but client request timing is not seeded |
| `config` | All environment variables affecting collection, forecast, scaling, replicas, and accounting |
| `initial_replicas`, `min_replicas`, `max_replicas` | Initial and allowed replica configuration |
| `start_time`, `end_time`, `warmup_start`, `measurement_start` | RFC 3339 timestamps and phase boundaries |
| `environment` | OS, CPU allocation, Minikube version/profile/node count, Kubernetes version, Docker version, Go/toolchain and image digests |
| `resources` | Per-container CPU/memory requests and limits, plus node allocatable resources |
| `artifacts` | Paths and SHA-256 hashes for client logs, scaler JSONL/logs, deployment/pod timeline, and configuration snapshot |
| `status`, `exclusion_reason` | Completion status and a specific reason for any exclusion |

For every time-series sample, the scaler retains timestamp, per-pod raw
counters/deltas/rates/latencies, responding/missing pod count, actual ready
replicas, desired replicas, pod creation/readiness times, and forecast/effective
RPS. The load-generator stream independently retains client offered/completed/
error/timeout counts and response codes. Keep these client and server
measurements distinct.

## Environment and current reproducibility gaps

The manifests in this repository define a multi-node Minikube setup, but their
presence does not prove that a particular cluster topology or allocatable CPU
configuration was used in an experiment. Record actual node roles and
`kubectl get nodes -o json` allocatable CPU/memory per trial. The demo
Deployment specifies app resource requests/limits. The scaler requests
100m CPU/128 MiB and is limited to 500m CPU/256 MiB; the matched-run script
captures the deployed configuration and node inventory per run.

`go.mod` declares Go language version 1.21. `Dockerfile.scaler` uses
`golang:1.21-alpine`; `Dockerfile.demo-app` uses `golang:1.26-alpine`. These
are build-image tags, not evidence of the exact compiler image digest or
runtime versions used for past experiments. Capture `go version`, `minikube
version`, `kubectl version`, Docker version, and image digests from each actual
run.

The app uses randomized handler delays and this repository does not configure a
seed for those delays. The load generator also does not expose a random seed;
its built-in trace arrays are deterministic, but request timing is not. Record
this limitation and use repeated matched runs rather than claiming byte-for-byte
replayability.

The repository currently has no checked-in canonical experiment dataset or
scripts that regenerate paper tables and plots. The matched-run script creates
run artifacts but does not analyze them. Until you execute and verify the
matched runs and add analysis with uncertainty estimates, result tables, claims
of superiority, and conclusions about a best feedback weight remain
unvalidated.
