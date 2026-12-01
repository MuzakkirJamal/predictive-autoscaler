# Matched Synthetic Campaign: Exploratory Analysis

- Dataset: this campaign directory only; historical campaign and instrumentation pilot were not combined.
- Runs: 35 completed eligible runs in 5 complete randomized matched blocks; per-repetition order seeds 20261026–20261030.
- Analysis status: descriptive and exploratory. Five independent blocks are limited evidence; no significance tests, winner declaration, or optimal-weight claim is made.
- Configuration consistency: all runs share the campaign trace hash and manifest settings: 5-second synthetic steps, 60-second warm-up, 2 initial replicas, 10-second collection/scaling intervals, 32 concurrency, request timeout 10 seconds, and 180-second settle timeout. Run metadata records trace timing as unseeded; order randomization is seeded.

## Metric definitions

- Client step P95/P99 are completed-request-weighted averages of the 100 per-step quantiles within each run (`sum(step quantile × step completed) / total completed`). These are averages of step quantiles, **not pooled request-level P95/P99**.
- Collector pod-rolling P99 is the arithmetic mean of `latency_p99` across complete scaler snapshots, converted from seconds to milliseconds. Each snapshot field is itself the mean across responding pods; it is **not a service-wide request percentile**.
- Client successful throughput is total successful client requests divided by summed step wall durations. Collector goodput is the arithmetic mean of successful `throughput` across complete scaler snapshots. They are separate estimands.
- Client success rate is total succeeded divided by total dispatched requests. Failures and timeouts are reported separately as counts.
- Replica-hours are recomputed by trapezoidal integration of observed actual replica counts between consecutive scaler snapshot monotonic elapsed times. This is modeled replica usage, not energy use or provider billing.
- Overall completeness is complete/expected measurement snapshots. Scale-up/down denominators use the runner’s documented transition-window classification, which includes the scale-up window through the first complete post-readiness snapshot. Transition counts are shown separately; these windows are not independent trials.

## Per-run results

| Rep | Order | Policy | Run ID | Client P95 ms | Client P99 ms | Collector P99 ms | Client goodput RPS | Collector goodput RPS | Success % | Failed | Timeouts | Replica-hours | Overall complete | Scale-up complete | Scale-down complete |
|---:|---:|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 0 | Adaptive Hybrid (λ=0.7) | `5286e21a` | 1.029 | 1.578 | 2.967 | 110.69 | 108.38 | 100.0000 | 0 | 0 | 1.60969 | 51/51 (100.0%) | 19/19 | 8/8 |
| 1 | 1 | Adaptive Hybrid (λ=0.1) | `e9490e27` | 1.101 | 1.897 | 4.926 | 110.69 | 110.39 | 100.0000 | 0 | 0 | 1.57637 | 50/50 (100.0%) | 19/19 | 9/9 |
| 1 | 2 | Adaptive Hybrid (λ=1) | `530efb96` | 1.038 | 1.685 | 4.301 | 110.69 | 108.17 | 100.0000 | 0 | 0 | 1.59859 | 51/51 (100.0%) | 19/19 | 8/8 |
| 1 | 3 | Adaptive Window (λ=0) | `1aaf61d0` | 0.993 | 1.641 | 2.709 | 110.69 | 110.63 | 100.0000 | 0 | 0 | 1.56525 | 50/50 (100.0%) | 17/17 | 8/8 |
| 1 | 4 | Adaptive Hybrid (λ=0.3) | `662eb68e` | 0.991 | 1.525 | 3.729 | 110.69 | 110.79 | 100.0000 | 0 | 0 | 1.57637 | 50/50 (100.0%) | 18/18 | 9/9 |
| 1 | 5 | Custom reactive baseline | `c072bb5d` | 1.030 | 1.529 | 4.220 | 110.69 | 108.38 | 100.0000 | 0 | 0 | 1.59858 | 51/51 (100.0%) | 19/19 | 9/9 |
| 1 | 6 | Adaptive Hybrid (λ=0.5) | `2ac27c81` | 1.113 | 1.812 | 3.280 | 110.69 | 110.68 | 100.0000 | 0 | 0 | 1.56526 | 50/50 (100.0%) | 17/17 | 8/8 |
| 2 | 0 | Adaptive Hybrid (λ=1) | `66d04603` | 1.047 | 1.932 | 4.284 | 110.69 | 108.10 | 99.9982 | 1 | 0 | 1.59857 | 51/51 (100.0%) | 21/21 | 8/8 |
| 2 | 1 | Adaptive Hybrid (λ=0.5) | `1ae39b7f` | 0.791 | 1.019 | 1.314 | 110.69 | 108.19 | 99.9982 | 1 | 0 | 1.59861 | 51/51 (100.0%) | 19/19 | 8/8 |
| 2 | 2 | Adaptive Hybrid (λ=0.3) | `e45e8416` | 0.803 | 0.991 | 1.299 | 110.69 | 108.24 | 100.0000 | 0 | 0 | 1.60970 | 51/51 (100.0%) | 19/19 | 8/8 |
| 2 | 3 | Adaptive Hybrid (λ=0.7) | `32ad1e89` | 0.807 | 1.019 | 1.150 | 110.69 | 108.06 | 100.0000 | 0 | 0 | 1.59860 | 51/51 (100.0%) | 18/18 | 8/8 |
| 2 | 4 | Adaptive Window (λ=0) | `13c98a2f` | 0.788 | 0.980 | 1.057 | 110.69 | 108.10 | 100.0000 | 0 | 0 | 1.60971 | 51/51 (100.0%) | 18/18 | 9/9 |
| 2 | 5 | Adaptive Hybrid (λ=0.1) | `febdc340` | 0.830 | 1.247 | 2.026 | 110.69 | 110.56 | 100.0000 | 0 | 0 | 1.57637 | 50/50 (100.0%) | 16/16 | 9/9 |
| 2 | 6 | Custom reactive baseline | `0d18f897` | 0.798 | 1.079 | 1.561 | 110.69 | 108.13 | 100.0000 | 0 | 0 | 1.59860 | 51/51 (100.0%) | 18/18 | 8/8 |
| 3 | 0 | Adaptive Hybrid (λ=0.1) | `2a79ed6c` | 0.827 | 1.124 | 1.150 | 110.69 | 110.30 | 100.0000 | 0 | 0 | 1.56945 | 50/50 (100.0%) | 18/18 | 8/8 |
| 3 | 1 | Adaptive Hybrid (λ=1) | `f48c9958` | 0.796 | 0.992 | 1.109 | 110.69 | 108.08 | 100.0000 | 0 | 0 | 1.59860 | 51/51 (100.0%) | 18/18 | 9/9 |
| 3 | 2 | Adaptive Window (λ=0) | `38cd5f87` | 0.824 | 1.174 | 1.264 | 110.69 | 110.52 | 100.0000 | 0 | 0 | 1.57637 | 50/50 (100.0%) | 16/16 | 8/8 |
| 3 | 3 | Adaptive Hybrid (λ=0.7) | `09ce3ec7` | 0.817 | 1.111 | 1.055 | 110.69 | 108.18 | 100.0000 | 0 | 0 | 1.59861 | 51/51 (100.0%) | 20/20 | 8/8 |
| 3 | 4 | Custom reactive baseline | `9ecf7841` | 0.800 | 1.105 | 1.262 | 110.67 | 110.26 | 99.9801 | 11 | 0 | 1.56944 | 50/50 (100.0%) | 18/18 | 8/8 |
| 3 | 5 | Adaptive Hybrid (λ=0.3) | `ebe591c7` | 0.830 | 1.051 | 1.363 | 110.69 | 108.09 | 100.0000 | 0 | 0 | 1.60970 | 51/51 (100.0%) | 19/19 | 8/8 |
| 3 | 6 | Adaptive Hybrid (λ=0.5) | `ea1e8b32` | 0.808 | 1.022 | 1.300 | 110.69 | 108.14 | 100.0000 | 0 | 0 | 1.59859 | 51/51 (100.0%) | 18/18 | 8/8 |
| 4 | 0 | Adaptive Hybrid (λ=1) | `03652f54` | 0.817 | 1.022 | 1.133 | 110.69 | 108.29 | 100.0000 | 0 | 0 | 1.59859 | 51/51 (100.0%) | 19/19 | 10/10 |
| 4 | 1 | Custom reactive baseline | `76a66810` | 0.789 | 1.163 | 1.392 | 110.68 | 108.12 | 99.9928 | 4 | 0 | 1.59860 | 51/51 (100.0%) | 18/18 | 8/8 |
| 4 | 2 | Adaptive Hybrid (λ=0.1) | `bcb55fc7` | 0.742 | 0.961 | 1.038 | 110.69 | 110.60 | 100.0000 | 0 | 0 | 1.57637 | 50/50 (100.0%) | 17/17 | 8/8 |
| 4 | 3 | Adaptive Hybrid (λ=0.5) | `7c223b1b` | 1.222 | 1.855 | 3.241 | 110.69 | 110.73 | 100.0000 | 0 | 0 | 1.57640 | 50/50 (100.0%) | 17/17 | 8/8 |
| 4 | 4 | Adaptive Hybrid (λ=0.3) | `9d2e7153` | 1.230 | 1.873 | 4.305 | 110.68 | 110.73 | 99.9910 | 5 | 0 | 1.56111 | 50/50 (100.0%) | 20/20 | 9/9 |
| 4 | 5 | Adaptive Hybrid (λ=0.7) | `8c00bc94` | 1.160 | 2.522 | 7.286 | 110.69 | 108.24 | 100.0000 | 0 | 0 | 1.59855 | 51/51 (100.0%) | 20/20 | 8/8 |
| 4 | 6 | Adaptive Window (λ=0) | `d9bb764d` | 1.029 | 1.681 | 5.764 | 110.69 | 110.56 | 100.0000 | 0 | 0 | 1.57630 | 50/50 (100.0%) | 17/17 | 10/10 |
| 5 | 0 | Adaptive Hybrid (λ=0.7) | `5aa9dd98` | 1.041 | 1.456 | 3.203 | 110.69 | 110.77 | 100.0000 | 0 | 0 | 1.56947 | 50/50 (100.0%) | 19/19 | 10/10 |
| 5 | 1 | Adaptive Hybrid (λ=1) | `d0a65c9a` | 1.097 | 1.708 | 4.113 | 110.69 | 108.50 | 100.0000 | 0 | 0 | 1.59860 | 51/51 (100.0%) | 20/20 | 8/8 |
| 5 | 2 | Adaptive Hybrid (λ=0.3) | `4170cf8b` | 1.106 | 2.799 | 6.885 | 110.69 | 108.39 | 100.0000 | 0 | 0 | 1.60971 | 51/51 (100.0%) | 18/18 | 9/9 |
| 5 | 3 | Custom reactive baseline | `a1401daf` | 1.010 | 1.482 | 3.885 | 110.69 | 108.20 | 100.0000 | 0 | 0 | 1.59860 | 51/51 (100.0%) | 20/20 | 9/9 |
| 5 | 4 | Adaptive Hybrid (λ=0.1) | `53ef5000` | 1.076 | 2.283 | 5.900 | 110.68 | 110.61 | 99.9910 | 5 | 0 | 1.56528 | 50/50 (100.0%) | 20/20 | 9/9 |
| 5 | 5 | Adaptive Window (λ=0) | `30163f65` | 1.032 | 1.790 | 3.264 | 110.69 | 108.17 | 100.0000 | 0 | 0 | 1.60963 | 51/51 (100.0%) | 18/18 | 8/8 |
| 5 | 6 | Adaptive Hybrid (λ=0.5) | `27c50685` | 1.144 | 2.615 | 5.953 | 110.69 | 110.78 | 99.9982 | 1 | 0 | 1.57632 | 50/50 (100.0%) | 19/19 | 8/8 |

## Across-repetition summaries

Values are mean ± sample SD across the five run-level observations; ranges are in parentheses. These are descriptive summaries of five repetitions, not confidence intervals.

| Policy | Client step P95 (ms) | Client step P99 (ms) | Collector pod-rolling P99 mean (ms) | Client successful throughput (RPS) | Collector goodput mean (RPS) | Client success (%) | Failures | Timeouts | Replica-hours | Overall complete | Scale-up complete | Scale-down complete |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Adaptive Hybrid (λ=0.1) | 0.915 ± 0.162 (0.742–1.101) | 1.503 ± 0.563 (0.961–2.283) | 3.008 ± 2.255 (1.038–5.900) | 110.69 ± 0.00 (110.68–110.69) | 110.49 ± 0.14 (110.30–110.61) | 99.9982 ± 0.0040 (99.9910–100.0000) | 1.0 ± 2.2 (0–5) | 0 ± 0 (0–0) | 1.57277 ± 0.00515 (1.56528–1.57637) | 250/250 (100.0%) | 90/90 (100.0%) | 43/43 (100.0%) |
| Adaptive Hybrid (λ=0.3) | 0.992 ± 0.181 (0.803–1.230) | 1.648 ± 0.738 (0.991–2.799) | 3.516 ± 2.322 (1.299–6.885) | 110.69 ± 0.00 (110.68–110.69) | 109.25 ± 1.38 (108.09–110.79) | 99.9982 ± 0.0040 (99.9910–100.0000) | 1.0 ± 2.2 (0–5) | 0 ± 0 (0–0) | 1.59332 ± 0.02308 (1.56111–1.60971) | 253/253 (100.0%) | 94/94 (100.0%) | 43/43 (100.0%) |
| Adaptive Hybrid (λ=0.5) | 1.016 ± 0.201 (0.791–1.222) | 1.665 ± 0.669 (1.019–2.615) | 3.018 ± 1.910 (1.300–5.953) | 110.69 ± 0.00 (110.69–110.69) | 109.71 ± 1.40 (108.14–110.78) | 99.9993 ± 0.0010 (99.9982–100.0000) | 0.4 ± 0.5 (0–1) | 0 ± 0 (0–0) | 1.58304 ± 0.01491 (1.56526–1.59861) | 252/252 (100.0%) | 90/90 (100.0%) | 40/40 (100.0%) |
| Adaptive Hybrid (λ=0.7) | 0.971 ± 0.154 (0.807–1.160) | 1.537 ± 0.597 (1.019–2.522) | 3.132 ± 2.527 (1.055–7.286) | 110.69 ± 0.00 (110.69–110.69) | 108.73 ± 1.15 (108.06–110.77) | 100.0000 ± 0.0000 (100.0000–100.0000) | 0.0 ± 0.0 (0–0) | 0 ± 0 (0–0) | 1.59498 ± 0.01505 (1.56947–1.60969) | 254/254 (100.0%) | 96/96 (100.0%) | 42/42 (100.0%) |
| Adaptive Hybrid (λ=1) | 0.959 ± 0.141 (0.796–1.097) | 1.468 ± 0.432 (0.992–1.932) | 2.988 ± 1.706 (1.109–4.301) | 110.69 ± 0.00 (110.69–110.69) | 108.23 ± 0.17 (108.08–108.50) | 99.9996 ± 0.0008 (99.9982–100.0000) | 0.2 ± 0.4 (0–1) | 0 ± 0 (0–0) | 1.59859 ± 0.00001 (1.59857–1.59860) | 255/255 (100.0%) | 97/97 (100.0%) | 43/43 (100.0%) |
| Adaptive Window (λ=0) | 0.933 ± 0.118 (0.788–1.032) | 1.453 ± 0.355 (0.980–1.790) | 2.811 ± 1.898 (1.057–5.764) | 110.69 ± 0.00 (110.69–110.69) | 109.60 ± 1.33 (108.10–110.63) | 100.0000 ± 0.0000 (100.0000–100.0000) | 0.0 ± 0.0 (0–0) | 0 ± 0 (0–0) | 1.58745 ± 0.02078 (1.56525–1.60971) | 252/252 (100.0%) | 86/86 (100.0%) | 43/43 (100.0%) |
| Custom reactive baseline | 0.885 ± 0.123 (0.789–1.030) | 1.272 ± 0.216 (1.079–1.529) | 2.464 ± 1.459 (1.262–4.220) | 110.69 ± 0.01 (110.67–110.69) | 108.62 ± 0.92 (108.12–110.26) | 99.9946 ± 0.0087 (99.9801–100.0000) | 3.0 ± 4.7 (0–11) | 0 ± 0 (0–0) | 1.59276 ± 0.01304 (1.56944–1.59860) | 254/254 (100.0%) | 93/93 (100.0%) | 42/42 (100.0%) |

## Paired differences versus the custom reactive baseline

Each value is policy minus the custom reactive run in the same repetition; the five block-level differences are listed in repetition order, followed by their arithmetic mean. Negative favors the policy for latency and replica-hours; positive favors it for throughput and client success. For failures/timeouts, negative is favorable. No inferential test is applied.

| Policy | Client P95 ms | Client P99 ms | Collector P99 ms | Client goodput RPS | Client success pp | Replica-hours | Failures | Timeouts |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Adaptive Hybrid (λ=0.1) | 0.071; 0.032; 0.027; -0.047; 0.067; mean 0.030 | 0.368; 0.168; 0.019; -0.201; 0.801; mean 0.231 | 0.706; 0.465; -0.112; -0.354; 2.015; mean 0.544 | -0.002; 0.000; 0.022; 0.008; -0.008; mean 0.004 | 0.0000; 0.0000; 0.0199; 0.0072; -0.0090; mean 0.0036 | -0.02221; -0.02224; 0.00002; -0.02222; -0.03332; mean -0.01999 | 0; 0; -11; -4; 5; mean -2.0 | 0; 0; 0; 0; 0; mean 0 |
| Adaptive Hybrid (λ=0.3) | -0.039; 0.005; 0.030; 0.441; 0.096; mean 0.107 | -0.004; -0.088; -0.054; 0.711; 1.317; mean 0.376 | -0.491; -0.261; 0.101; 2.913; 3.000; mean 1.052 | 0.000; 0.001; 0.022; -0.002; -0.001; mean 0.004 | 0.0000; 0.0000; 0.0199; -0.0018; 0.0000; mean 0.0036 | -0.02221; 0.01109; 0.04026; -0.03749; 0.01111; mean 0.00055 | 0; 0; -11; 1; 0; mean -2.0 | 0; 0; 0; 0; 0; mean 0 |
| Adaptive Hybrid (λ=0.5) | 0.082; -0.006; 0.008; 0.433; 0.135; mean 0.130 | 0.283; -0.060; -0.083; 0.692; 1.133; mean 0.393 | -0.940; -0.246; 0.037; 1.849; 2.068; mean 0.554 | -0.000; 0.001; 0.023; 0.007; -0.003; mean 0.005 | 0.0000; -0.0018; 0.0199; 0.0072; -0.0018; mean 0.0047 | -0.03332; 0.00001; 0.02916; -0.02220; -0.02228; mean -0.00973 | 0; 1; -11; -4; 1; mean -2.6 | 0; 0; 0; 0; 0; mean 0 |
| Adaptive Hybrid (λ=0.7) | -0.001; 0.009; 0.017; 0.371; 0.031; mean 0.085 | 0.049; -0.060; 0.006; 1.359; -0.026; mean 0.265 | -1.253; -0.411; -0.208; 5.895; -0.682; mean 0.668 | 0.001; 0.004; 0.021; 0.008; 0.001; mean 0.007 | 0.0000; 0.0000; 0.0199; 0.0072; 0.0000; mean 0.0054 | 0.01111; -0.00000; 0.02917; -0.00005; -0.02913; mean 0.00222 | 0; 0; -11; -4; 0; mean -3.0 | 0; 0; 0; 0; 0; mean 0 |
| Adaptive Hybrid (λ=1) | 0.007; 0.249; -0.005; 0.028; 0.088; mean 0.073 | 0.155; 0.853; -0.113; -0.140; 0.226; mean 0.196 | 0.081; 2.724; -0.153; -0.259; 0.228; mean 0.524 | -0.003; -0.001; 0.022; 0.006; -0.001; mean 0.005 | 0.0000; -0.0018; 0.0199; 0.0072; 0.0000; mean 0.0051 | 0.00001; -0.00004; 0.02916; -0.00000; 0.00000; mean 0.00583 | 0; 1; -11; -4; 0; mean -2.8 | 0; 0; 0; 0; 0; mean 0 |
| Adaptive Window (λ=0) | -0.037; -0.010; 0.024; 0.240; 0.023; mean 0.048 | 0.112; -0.100; 0.069; 0.518; 0.308; mean 0.182 | -1.511; -0.504; 0.002; 4.372; -0.621; mean 0.347 | 0.003; 0.003; 0.023; 0.006; -0.000; mean 0.007 | 0.0000; 0.0000; 0.0199; 0.0072; 0.0000; mean 0.0054 | -0.03333; 0.01111; 0.00694; -0.02230; 0.01103; mean -0.00531 | 0; 0; -11; -4; 0; mean -3.0 | 0; 0; 0; 0; 0; mean 0 |

## Missingness, integrity, and interpretation limits

- Independent artifact validation for this analysis found no mismatches: 245 sidecar file hashes plus 105 summary-embedded hashes; all manifests, metadata, summaries, sidecars, and JSONL records carry matching run IDs. Parsed record totals: 4083 scaler JSONL records and 3500 client load-generator records.
- All 35 runs settled, were eligible, and had 100% complete expected measurement snapshots. Aggregate scale-up completeness was 646/646 and scale-down completeness 296/296 using the run summaries. No missing-pod or invalid-rate snapshots were reported. Full observed completeness does not prove absence of all systematic measurement bias; the per-transition denominator is limited to observed classified transition windows.
- There were five randomized blocks but the workload timing itself was not seeded. All policies use the same built-in synthetic trace version/hash; order is seeded per repetition. This is a single testbed and trace, so external validity is limited.
- Client and collector latency measures have different scopes and aggregation. Do not compare them as if they were the same percentile; do not interpret the weighted average of step quantiles as a pooled request percentile.
- Successful throughput and success rate reflect observed client records under this generated workload; they do not establish calibrated sustainable per-replica capacity. Replica-hours exclude other cluster resources and do not represent measured energy or cloud charges.
- Five repetitions support exploratory matched-block comparisons only. The paired mean differences may be sensitive to order, cluster state, and workload timing. No claim of statistical significance, universal superiority, or an optimal feedback weight follows from this report.

## Reproducibility

- Inputs are the 35 `*-run.json`, `*-manifest.json`, `*-summary.json`, `*-integrity.json`, `*-scaler.jsonl`, `*-loadgen.jsonl` files and `campaign-summary.json` in this directory. This analysis does not alter those inputs or `execution-report.md`.
