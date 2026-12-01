# Results and Discussion: Matched Synthetic Autoscaling Campaign

## Results

### Campaign execution and measurement completeness

The matched synthetic campaign evaluated seven autoscaling policies across five matched blocks, yielding 35 planned runs. All 35 runs were recorded and eligible; no runs were rejected or left unattempted. Each block contained one run for each policy. The campaign used one recorded synthetic trace version, while the trace-timing seed was unset (`trace_seed = null`; `trace_timing_seeded = false`). The run-order seed controlled policy ordering, not workload timing.

An independent audit reconciled the run ledger, manifests, summaries, integrity sidecars, scaler records, load-generator records, and available logs. It recomputed 245 integrity-sidecar SHA-256 entries and 105 summary-embedded hashes without a mismatch. The audit parsed 4,083 scaler JSONL records and 3,500 load-generator step records. All 1,770 expected scaler snapshots were complete, including 646/646 scale-up transition windows and 296/296 scale-down transition windows. No incomplete snapshots, missing-pod snapshots, invalid-rate snapshots, non-finite numeric values, or run-to-artifact identity discrepancies were found. These checks support the integrity and completeness of the exported observations under the implemented audit rules; they do not establish that the experiment is free of all measurement bias.

### Policy-level outcomes

Table 1 reports descriptive means and sample standard deviations across the five run-level observations for each policy. Client step P95/P99 values are completed-request-weighted averages of per-step quantiles, not pooled request-level percentiles. Collector pod-rolling P99 is the mean of recorded per-pod rolling P99 values across complete snapshots; it is not a service-wide request percentile. The two latency measures therefore represent different estimands and should not be interpreted as interchangeable.

| Policy | Client step P95 (ms), mean ± SD | Client step P99 (ms), mean ± SD | Collector pod-rolling P99 (ms), mean ± SD | Client successful throughput (RPS), mean ± SD | Failed requests | Timeouts | Replica-hours, mean ± SD |
|---|---:|---:|---:|---:|---:|---:|---:|
| Custom reactive baseline | 0.885 ± 0.123 | 1.272 ± 0.216 | 2.464 ± 1.459 | 110.69 ± 0.01 | 15 | 0 | 1.59276 ± 0.01304 |
| Adaptive Window (λ = 0) | 0.933 ± 0.118 | 1.453 ± 0.355 | 2.811 ± 1.898 | 110.69 ± 0.00 | 0 | 0 | 1.58745 ± 0.02078 |
| Adaptive Hybrid (λ = 0.1) | 0.915 ± 0.162 | 1.503 ± 0.563 | 3.008 ± 2.255 | 110.69 ± 0.00 | 5 | 0 | 1.57277 ± 0.00515 |
| Adaptive Hybrid (λ = 0.3) | 0.992 ± 0.181 | 1.648 ± 0.738 | 3.516 ± 2.322 | 110.69 ± 0.00 | 5 | 0 | 1.59332 ± 0.02308 |
| Adaptive Hybrid (λ = 0.5) | 1.016 ± 0.201 | 1.665 ± 0.669 | 3.018 ± 1.910 | 110.69 ± 0.00 | 2 | 0 | 1.58304 ± 0.01491 |
| Adaptive Hybrid (λ = 0.7) | 0.971 ± 0.154 | 1.537 ± 0.597 | 3.132 ± 2.527 | 110.69 ± 0.00 | 0 | 0 | 1.59498 ± 0.01505 |
| Adaptive Hybrid (λ = 1.0) | 0.959 ± 0.141 | 1.468 ± 0.432 | 2.988 ± 1.706 | 110.69 ± 0.00 | 1 | 0 | 1.59859 ± 0.00001 |

The custom reactive baseline had the lowest descriptive mean client step P95 (0.885 ms), client step P99 (1.272 ms), and collector pod-rolling P99 (2.464 ms). Among the hybrid configurations, λ = 1.0 had the lowest mean client step P99 (1.468 ms), but it did not outperform the reactive baseline on that measure. Adaptive Hybrid λ = 0.1 had the lowest mean modeled replica-hours (1.57277), with a mean paired difference from the baseline of −0.01999 replica-hours. This is a modeled replica-usage estimate, not a measurement of energy consumption or cloud expenditure.

Mean client successful throughput was approximately 110.69 RPS for all policies, with only small differences at the reported precision. There were no recorded timeouts. Adaptive Window and Adaptive Hybrid λ = 0.7 recorded zero failed requests. The reactive baseline recorded 15 failures; λ = 0.1 and λ = 0.3 recorded five each, λ = 0.5 recorded two, and λ = 1.0 recorded one. These are observed counts over this campaign, not evidence of a stable policy-level failure probability.

### Matched-block comparisons

The five matched blocks allow each candidate policy to be compared with the reactive baseline within the same repetition. Across the five blocks, mean paired differences in client step P95 were +0.030 ms for λ = 0.1, +0.107 ms for λ = 0.3, +0.130 ms for λ = 0.5, +0.085 ms for λ = 0.7, +0.073 ms for λ = 1.0, and +0.048 ms for Adaptive Window. Positive differences indicate higher values for the candidate than for the baseline. The corresponding mean paired differences in client step P99 were +0.231, +0.376, +0.393, +0.265, +0.196, and +0.182 ms, respectively.

For mean paired replica-hours, the differences were −0.01999 for λ = 0.1, +0.00055 for λ = 0.3, −0.00973 for λ = 0.5, +0.00222 for λ = 0.7, +0.00583 for λ = 1.0, and −0.00531 for Adaptive Window. Thus, the direction of the descriptive resource-use difference depended on the policy. These averages are descriptive summaries of five paired observations; they are not inferential estimates and do not establish statistical significance.

### Failed-request observations

The load-generator records contained 28 failed requests and zero timeouts among 1,937,565 dispatched requests, corresponding to an overall recorded failure rate of approximately 0.00145%. The failures appeared in eight aggregate five-second step records. Several occurred during the synthetic trace’s post-burst tail, when scale-down targets were pending; one λ = 0.1 failure-bearing step was classified as burst peak/decay. Adjacent telemetry was complete, but sampled snapshots do not provide instantaneous replica state at each request.

The available artifacts do not include request-level failure identifiers, exact failure timestamps, or per-request error details. The load generator can count transport errors, non-2xx responses, and response-body/close errors as failures, but the exported records do not identify which mechanism occurred. The evidence therefore does not support attributing the failures to scale-down, readiness, or any other specific cause.

## Discussion

The campaign demonstrates that the implemented measurement and artifact-validation pipeline produced a complete and internally reconciled dataset for this experiment. This is an important prerequisite for comparative analysis: all planned runs were retained, all expected snapshots were complete, and the integrity checks found no discrepancies. However, measurement completeness should not be conflated with experimental validity or external generalizability.

The observed results do not establish that predictive-hybrid control outperforms the custom reactive baseline. The reactive baseline had the lowest descriptive mean client latency and collector pod-rolling P99. Hybrid configurations showed mixed outcomes across latency, failed-request counts, and modeled replica-hours. The λ = 0.1 configuration had the lowest mean replica-hours, but its mean client latency was higher than the baseline and its run-level failure count was five. Conversely, λ = 0.7 and Adaptive Window had zero observed failures, but neither was consistently better across the latency and resource-use measures. No policy dominated all outcomes, and no feedback weight can be identified as optimal from these data.

The near-identical client throughput means suggest that the tested policies delivered similar aggregate successful throughput under this particular trace and testbed. This similarity does not imply equivalent transient behavior: the latency summaries and clustered failures varied across runs. In addition, client successful throughput and collector goodput are different estimands and should be reported separately rather than treated as interchangeable measures of delivered work.

The failure events warrant targeted follow-up, but their cause remains unresolved. The concentration of several failures in post-burst tail steps is a temporal association, not causal evidence that scale-down caused request failures. Because the records do not retain per-request timestamps or error details, a stronger diagnosis would require additional instrumentation that logs a request-level error category and timestamp and aligns those events with pod readiness, endpoint membership, scale actions, and request dispatch. The present data should not be used to assert a specific failure mechanism.

### Threats to validity

First, the experiment contains five matched blocks in one Minikube environment and uses one synthetic trace version. The five run-level observations per policy provide limited information about variability and do not justify population-level claims. Second, the run order was randomized using block-specific seeds, but the ordering was not balanced across five repetitions. The blocks were executed sequentially over approximately six hours, so block number may also reflect changes in cluster state or other temporal conditions. Third, the workload timing was not seeded: `trace_seed` was null and `trace_timing_seeded` was false. The randomized run-order seed must not be described as a workload-timing seed. Fourth, the latency summaries are averages of per-step or per-snapshot statistics, not pooled request-level percentiles. Fifth, replica-hours were estimated by trapezoidal integration of observed replica counts and do not measure power, energy, or provider billing. Finally, missing request-level failure details prevent causal attribution of the 28 failures.

### Conclusion and future work

For this five-block, single-testbed synthetic campaign, the audit found 35/35 eligible runs, 1,770/1,770 complete snapshots, complete reconstructed scale-up and scale-down windows, and no integrity or reconciliation discrepancies. The observed performance comparison is mixed: the reactive baseline had the lowest descriptive mean client latency and collector pod-rolling P99; Adaptive Hybrid λ = 0.1 had the lowest modeled replica-hours; and Adaptive Window and λ = 0.7 had zero recorded failures. These results do not demonstrate hybrid superiority, identify an optimal feedback weight, or establish energy or cost savings.

Future work should repeat the matched comparison across more independent blocks and workload traces, make workload timing reproducible, and control or record cluster state and resource conditions. It should also add request-level failure timestamps and error classifications, report request-level latency distributions where feasible, and measure power or provider cost directly if energy or cost efficiency is a research claim. Any inferential analysis should use the matched block as the experimental unit and be specified before evaluating a winner.
