# Independently verified pairwise analysis: matched synthetic campaign

## Audit scope and primary design

This analysis was independently recomputed from the 21 per-run scaler JSONL, load-generator JSONL, summaries, manifests, run metadata, and campaign summary. The campaign records 21/21 runs; all 21 are individually eligible and all manifests completed. Minimum overall complete-snapshot coverage is 82.0% (gate 80%). Recomputed recorded artifact hashes: 0 mismatches. Locust was stopped during controlled workloads.

**Interrupted matched block:** the randomized sequence completed five policies in repetition 3, then the cluster stopped; the final two policies ran after restart. Those runs are individually eligible, but repetition 3 is not a complete same-condition matched block. Use repetitions 1 and 2 for primary paired comparisons (14 run observations); treat all-three-run summaries as descriptive.

## Metric definitions

- **Client step P95/P99:** per-run sum of each 5-second step quantile multiplied by that step’s completed request count, divided by total completed requests. This completed-request-weighted average of step quantiles is not a pooled/global percentile.
- **Collector pod-rolling P99:** average `latency_p99` over complete scaler windows, converted from seconds to milliseconds. This field is itself the mean of per-pod rolling P99 values; it is not a service-wide request percentile.
- **Goodput:** arithmetic mean of successful throughput across complete scaler windows. Client success = total successful / total dispatched requests.
- **Replica-hours:** trapezoidal integration of observed actual replicas between consecutive scaler snapshots using monotonic elapsed time. This is a resource-use estimate, not measured energy or provider billing.
- Pairwise differences are A−B. Negative favors A for latency and replica-hours; positive favors A for success/goodput. Wins are strict (ties not counted). Two paired repetitions are exploratory only.

## Supporting worksheet: individual values for primary matched runs

These raw-derived run values allow recomputation of every repetition 1–2 paired difference below. Latencies are separately labeled by source and aggregation.

| Policy | Rep | Run ID | Client step P95 ms | Client step P99 ms | Collector pod-rolling P99 ms | Client success % | Goodput RPS | Replica-hours | Complete/expected | Up complete/total | Down complete/total |
|---|---:|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Custom last-value | 1 | `cd8c0260` | 1.149 | 2.174 | 3.814 | 99.9946 | 109.347 | 1.59863 | 42/51 (82.4%) | 18/27 | 8/8 |
| Custom last-value | 2 | `53aaf377` | 1.437 | 2.438 | 6.380 | 100.0000 | 109.730 | 1.59860 | 42/51 (82.4%) | 18/27 | 8/8 |
| Adaptive Window (λ=0) | 1 | `4cc00674` | 1.287 | 2.016 | 3.618 | 99.9946 | 110.282 | 1.56526 | 42/50 (84.0%) | 16/24 | 9/9 |
| Adaptive Window (λ=0) | 2 | `07f73119` | 1.325 | 2.244 | 6.391 | 99.9982 | 110.144 | 1.57639 | 42/50 (84.0%) | 16/24 | 8/8 |
| Hybrid λ=0.1 | 1 | `12588a83` | 1.131 | 2.239 | 4.896 | 99.9946 | 109.433 | 1.60971 | 42/51 (82.4%) | 18/27 | 8/8 |
| Hybrid λ=0.1 | 2 | `38852a40` | 1.145 | 1.767 | 6.120 | 99.9928 | 109.398 | 1.60973 | 42/51 (82.4%) | 18/27 | 8/8 |
| Hybrid λ=0.3 | 1 | `917857b8` | 1.316 | 2.027 | 4.979 | 100.0000 | 109.563 | 1.60972 | 42/51 (82.4%) | 18/27 | 9/9 |
| Hybrid λ=0.3 | 2 | `f434901d` | 1.361 | 2.129 | 3.929 | 100.0000 | 109.293 | 1.60970 | 42/51 (82.4%) | 18/27 | 8/8 |
| Hybrid λ=0.5 | 1 | `c1ed4610` | 1.089 | 1.447 | 2.337 | 100.0000 | 109.562 | 1.60969 | 42/51 (82.4%) | 18/27 | 10/10 |
| Hybrid λ=0.5 | 2 | `ae3c0be1` | 1.369 | 2.542 | 7.856 | 99.9964 | 111.492 | 1.55561 | 41/50 (82.0%) | 18/27 | 8/8 |
| Hybrid λ=0.7 | 1 | `cfe4b005` | 1.441 | 2.526 | 8.588 | 99.9892 | 109.280 | 1.59861 | 42/51 (82.4%) | 18/27 | 8/8 |
| Hybrid λ=0.7 | 2 | `670b4535` | 1.140 | 1.585 | 2.997 | 100.0000 | 109.505 | 1.59861 | 42/51 (82.4%) | 18/27 | 9/9 |
| Hybrid λ=1 | 1 | `e674057f` | 1.178 | 1.953 | 3.021 | 100.0000 | 109.356 | 1.59863 | 42/51 (82.4%) | 18/27 | 8/8 |
| Hybrid λ=1 | 2 | `479202ce` | 1.298 | 1.796 | 4.183 | 100.0000 | 111.622 | 1.56946 | 41/50 (82.0%) | 18/27 | 8/8 |

## All pairwise deltas with individual repetition values

Each metric cell is `rep 1 Δ; rep 2 Δ; mean Δ [strict A wins/2]`. The deltas are calculated from the individual measurements above.

| A | B | Collector P99 ms | Client step P95 ms | Replica-hours | Client success pp | Goodput RPS |
|---|---|---:|---:|---:|---:|---:|
| Custom last-value | Adaptive Window (λ=0) | 0.195; -0.011; 0.092 [1/2] | -0.138; 0.113; -0.013 [1/2] | 0.03337; 0.02221; 0.02779 [0/2] | 0.0000; 0.0018; 0.0009 [1/2] | -0.935; -0.414; -0.674 [0/2] |
| Custom last-value | Hybrid λ=0.1 | -1.082; 0.261; -0.411 [1/2] | 0.018; 0.292; 0.155 [0/2] | -0.01108; -0.01113; -0.01111 [2/2] | 0.0000; 0.0072; 0.0036 [1/2] | -0.086; 0.332; 0.123 [1/2] |
| Custom last-value | Hybrid λ=0.3 | -1.165; 2.452; 0.643 [1/2] | -0.167; 0.076; -0.045 [1/2] | -0.01109; -0.01111; -0.01110 [2/2] | -0.0054; 0.0000; -0.0027 [0/2] | -0.216; 0.437; 0.110 [1/2] |
| Custom last-value | Hybrid λ=0.5 | 1.477; -1.476; 0.000 [1/2] | 0.061; 0.068; 0.065 [0/2] | -0.01106; 0.04299; 0.01596 [1/2] | -0.0054; 0.0036; -0.0009 [1/2] | -0.215; -1.762; -0.989 [0/2] |
| Custom last-value | Hybrid λ=0.7 | -4.774; 3.383; -0.695 [1/2] | -0.291; 0.297; 0.003 [1/2] | 0.00002; -0.00001; 0.00000 [1/2] | 0.0054; 0.0000; 0.0027 [1/2] | 0.067; 0.225; 0.146 [2/2] |
| Custom last-value | Hybrid λ=1 | 0.793; 2.197; 1.495 [0/2] | -0.029; 0.139; 0.055 [1/2] | 0.00000; 0.02914; 0.01457 [0/2] | -0.0054; 0.0000; -0.0027 [0/2] | -0.009; -1.892; -0.951 [0/2] |
| Adaptive Window (λ=0) | Hybrid λ=0.1 | -1.278; 0.271; -0.503 [1/2] | 0.156; 0.180; 0.168 [0/2] | -0.04445; -0.03334; -0.03889 [2/2] | 0.0000; 0.0054; 0.0027 [1/2] | 0.849; 0.746; 0.798 [2/2] |
| Adaptive Window (λ=0) | Hybrid λ=0.3 | -1.360; 2.462; 0.551 [1/2] | -0.029; -0.036; -0.032 [2/2] | -0.04446; -0.03331; -0.03888 [2/2] | -0.0054; -0.0018; -0.0036 [0/2] | 0.719; 0.850; 0.785 [2/2] |
| Adaptive Window (λ=0) | Hybrid λ=0.5 | 1.281; -1.465; -0.092 [1/2] | 0.199; -0.044; 0.077 [1/2] | -0.04443; 0.02078; -0.01182 [1/2] | -0.0054; 0.0018; -0.0018 [1/2] | 0.720; -1.349; -0.314 [1/2] |
| Adaptive Window (λ=0) | Hybrid λ=0.7 | -4.969; 3.394; -0.788 [1/2] | -0.153; 0.184; 0.016 [1/2] | -0.03334; -0.02222; -0.02778 [2/2] | 0.0054; -0.0018; 0.0018 [1/2] | 1.002; 0.639; 0.820 [2/2] |
| Adaptive Window (λ=0) | Hybrid λ=1 | 0.598; 2.208; 1.403 [0/2] | 0.109; 0.026; 0.068 [0/2] | -0.03337; 0.00693; -0.01322 [1/2] | -0.0054; -0.0018; -0.0036 [0/2] | 0.926; -1.479; -0.276 [1/2] |
| Hybrid λ=0.1 | Hybrid λ=0.3 | -0.083; 2.191; 1.054 [1/2] | -0.185; -0.216; -0.200 [2/2] | -0.00001; 0.00002; 0.00001 [1/2] | -0.0054; -0.0072; -0.0063 [0/2] | -0.130; 0.105; -0.013 [1/2] |
| Hybrid λ=0.1 | Hybrid λ=0.5 | 2.559; -1.736; 0.411 [1/2] | 0.043; -0.224; -0.091 [1/2] | 0.00002; 0.05412; 0.02707 [0/2] | -0.0054; -0.0036; -0.0045 [0/2] | -0.129; -2.094; -1.112 [0/2] |
| Hybrid λ=0.1 | Hybrid λ=0.7 | -3.691; 3.123; -0.284 [1/2] | -0.310; 0.005; -0.152 [1/2] | 0.01111; 0.01112; 0.01111 [0/2] | 0.0054; -0.0072; -0.0009 [1/2] | 0.153; -0.107; 0.023 [1/2] |
| Hybrid λ=0.1 | Hybrid λ=1 | 1.876; 1.936; 1.906 [0/2] | -0.047; -0.154; -0.100 [2/2] | 0.01108; 0.04027; 0.02568 [0/2] | -0.0054; -0.0072; -0.0063 [0/2] | 0.077; -2.224; -1.074 [1/2] |
| Hybrid λ=0.3 | Hybrid λ=0.5 | 2.642; -3.928; -0.643 [1/2] | 0.227; -0.008; 0.110 [1/2] | 0.00003; 0.05409; 0.02706 [0/2] | 0.0000; 0.0036; 0.0018 [1/2] | 0.001; -2.199; -1.099 [1/2] |
| Hybrid λ=0.3 | Hybrid λ=0.7 | -3.609; 0.931; -1.339 [1/2] | -0.125; 0.221; 0.048 [1/2] | 0.01111; 0.01109; 0.01110 [0/2] | 0.0108; 0.0000; 0.0054 [1/2] | 0.283; -0.212; 0.036 [1/2] |
| Hybrid λ=0.3 | Hybrid λ=1 | 1.958; -0.255; 0.852 [1/2] | 0.138; 0.062; 0.100 [0/2] | 0.01109; 0.04025; 0.02567 [0/2] | 0.0000; 0.0000; 0.0000 [0/2] | 0.207; -2.329; -1.061 [1/2] |
| Hybrid λ=0.5 | Hybrid λ=0.7 | -6.251; 4.859; -0.696 [1/2] | -0.352; 0.229; -0.062 [1/2] | 0.01109; -0.04300; -0.01596 [1/2] | 0.0108; -0.0036; 0.0036 [1/2] | 0.282; 1.987; 1.135 [2/2] |
| Hybrid λ=0.5 | Hybrid λ=1 | -0.684; 3.673; 1.495 [1/2] | -0.090; 0.071; -0.009 [1/2] | 0.01107; -0.01385; -0.00139 [1/2] | 0.0000; -0.0036; -0.0018 [0/2] | 0.206; -0.130; 0.038 [1/2] |
| Hybrid λ=0.7 | Hybrid λ=1 | 5.567; -1.186; 2.190 [1/2] | 0.263; -0.158; 0.052 [1/2] | -0.00002; 0.02915; 0.01457 [1/2] | -0.0108; 0.0000; -0.0054 [0/2] | -0.076; -2.117; -1.097 [0/2] |

## Scale-transition denominator audit

The runner buckets the unique union of snapshots within each scale transition: scale-up from action time through the first complete snapshot at/after pod readiness; scale-down from action time through the first snapshot at/below target with observed replicas ready. Snapshot timestamps are deduplicated within each direction. The denominator is therefore the number of transition-classified windows, not the fixed expected total measurement-window count. An independent reimplementation of these exact rules matched the saved scale-up and scale-down counts in all 21 summaries (zero mismatches).

| Policy | Executed scale-up actions | Scale-up windows complete/total | Executed scale-down actions | Scale-down windows complete/total | Missing-pod windows | Invalid-rate windows |
|---|---:|---:|---:|---:|---:|---:|
| Custom last-value | 27 | 54/81 | 12 | 24/24 | 0 | 27 |
| Adaptive Window (λ=0) | 24 | 48/72 | 13 | 27/27 | 0 | 24 |
| Hybrid λ=0.1 | 27 | 54/81 | 12 | 24/24 | 0 | 27 |
| Hybrid λ=0.3 | 27 | 54/81 | 12 | 25/25 | 0 | 27 |
| Hybrid λ=0.5 | 27 | 54/81 | 12 | 27/27 | 0 | 27 |
| Hybrid λ=0.7 | 27 | 54/81 | 12 | 25/25 | 0 | 27 |
| Hybrid λ=1 | 27 | 54/81 | 12 | 24/24 | 0 | 27 |

Adaptive Window generated eight executed scale-up actions per run (24 total), while other policies generated nine per run (27 total), explaining 72 versus 81 scale-up windows under the same classification rule. Adaptive Window had one additional executed downscale in its post-restart third run (13 down actions total versus 12), explaining its 27 downscale windows versus 24–27 for the others. These counts do not indicate that incomplete windows were dropped: all incomplete windows remain in the denominator. Across runs, there were zero missing-pod windows; incomplete windows were associated with invalid pod-rate baselines.

## Descriptive summaries across all three repetitions

These individual-run means include all eligible observations but mix the post-restart repetition-3 pair with the preceding five policies. They are descriptive only. Values are mean ± sample SD; completeness and request counts are pooled.

| Policy | Complete/expected | Client step P95 ms | Client step P99 ms | Collector pod-rolling P99 ms | Goodput RPS | Replica-hours | Client success % | Failed/timeouts |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Custom last-value | 126/153 (82.4%) | 1.25 ± 0.16 | 2.16 ± 0.29 | 4.78 ± 1.39 | 109.52 ± 0.20 | 1.59861 ± 0.00002 | 99.9982 | 3/0 |
| Adaptive Window (λ=0) | 129/153 (84.3%) | 2.29 ± 1.71 | 7.57 ± 9.42 | 7.54 ± 4.60 | 107.91 ± 3.99 | 1.57735 ± 0.01260 | 99.9892 | 18/0 |
| Hybrid λ=0.1 | 125/152 (82.2%) | 1.11 ± 0.05 | 1.82 ± 0.40 | 5.10 ± 0.93 | 110.15 ± 1.27 | 1.59629 ± 0.02326 | 99.9958 | 7/0 |
| Hybrid λ=0.3 | 128/155 (82.6%) | 2.89 ± 2.69 | 7.82 ± 9.94 | 11.04 ± 11.42 | 108.42 ± 1.76 | 1.60602 ± 0.00639 | 99.9976 | 4/0 |
| Hybrid λ=0.5 | 125/152 (82.2%) | 1.20 ± 0.15 | 2.02 ± 0.55 | 5.06 ± 2.76 | 110.22 ± 1.10 | 1.59166 ± 0.03122 | 99.9958 | 7/0 |
| Hybrid λ=0.7 | 126/153 (82.4%) | 1.26 ± 0.16 | 1.97 ± 0.49 | 5.05 ± 3.08 | 109.44 ± 0.14 | 1.60231 ± 0.00640 | 99.9928 | 12/0 |
| Hybrid λ=1 | 125/152 (82.2%) | 1.21 ± 0.07 | 1.86 ± 0.08 | 3.42 ± 0.66 | 110.23 ± 1.22 | 1.58890 ± 0.01684 | 100.0000 | 0/0 |

## Reconciliation of the earlier custom-baseline P99

For the three custom last-value runs, client step P99 pooled as an unweighted mean over 300 step quantiles is 1.986 ms; averaging each run’s completed-request-weighted step-P99 mean equally across runs gives 2.155 ms; the collector’s complete-window pod-rolling P99 mean is 4.782 ms. Thus the earlier value near 1.986 ms matches the unweighted client step-quantile average; the 2.16 ms value reflects request-count weighting, and 4.78 ms is the distinct collector metric. The revised tables use one explicitly defined client weighting and separate collector metric throughout.

## Conclusion and caveats

There is no consistent metric-wise winner. The pairwise estimates vary with the latency measure, and two balanced repetitions are too few to establish superiority. Scale-up completeness remains lower because baseline-invalid newly Ready pods coincide with transitions, even though overall completeness passes the gate. Report transition completeness and exclusions alongside any complete-window metrics. The evidence covers one synthetic trace on one Minikube testbed; no measured energy or provider billing is available.

## Reproducibility

Inputs are the per-run `*-scaler.jsonl`, `*-loadgen.jsonl`, `*-summary.json`, `*-manifest.json`, `*-run.json`, and `campaign-summary.json` files in this folder. The individual primary-run worksheet provides the inputs for all displayed paired deltas; all raw records remain preserved.
