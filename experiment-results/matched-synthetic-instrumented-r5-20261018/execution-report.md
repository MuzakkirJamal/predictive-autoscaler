# Matched Synthetic Campaign Execution Report

- Output: `experiment-results/matched-synthetic-instrumented-r5-20261018`
- Campaign window (UTC, earliest run start to latest run end): 2026-10-18T06:42:49.1318857Z to 2026-10-18T12:50:39.5459233Z (06:07:50.414)
- Runner completion: successful; campaign summary written after all runs.
- Configuration: synthetic trace; 5 repetitions; 7 policies per repetition; run-order base seed 20261026; per-repetition seeds 20261026–20261030; 5-second workload steps; 60-second warm-up; 2 initial replicas; 180-second settle timeout; 10-second scaling interval (from manifests).
- Controller policies: Custom Reactive Baseline (last value, weight -1 sentinel / reactive mode, hybrid disabled); Adaptive Window (weight 0, hybrid disabled); Adaptive Hybrid weights 0.1, 0.3, 0.5, 0.7, 1.0.
- Runner behavior: no resume or skip-runs; one run at a time; five seeded shuffled blocks.

## Run ledger

| Rep | Order | Seed | Run ID | Policy | Weight | Status | Eligible | Complete snapshots | Scale-up complete/total | Scale-down complete/total |
|---:|---:|---:|---|---|---:|---|:---:|---:|---:|---:|
| 1 | 0 | 20261026 | 5286e21a-e448-44b0-9fb1-0bc4ba6dbc44 | Adaptive Hybrid | 0.7 | completed | True | 51/51 | 19/19 | 8/8 |
| 1 | 1 | 20261026 | e9490e27-c9c6-4a93-9219-cc9ecc0f12e3 | Adaptive Hybrid | 0.1 | completed | True | 50/50 | 19/19 | 9/9 |
| 1 | 2 | 20261026 | 530efb96-2ba4-4d29-ba15-b634d3071427 | Adaptive Hybrid | 1 | completed | True | 51/51 | 19/19 | 8/8 |
| 1 | 3 | 20261026 | 1aaf61d0-9cad-4198-910d-cdcd567c3255 | Adaptive Window | 0 | completed | True | 50/50 | 17/17 | 8/8 |
| 1 | 4 | 20261026 | 662eb68e-2d8a-4e11-b9e5-3193cd987e70 | Adaptive Hybrid | 0.3 | completed | True | 50/50 | 18/18 | 9/9 |
| 1 | 5 | 20261026 | c072bb5d-5497-4514-b955-c9485397f423 | Custom Reactive Baseline (last value) | -1 (sentinel; null in manifest) | completed | True | 51/51 | 19/19 | 9/9 |
| 1 | 6 | 20261026 | 2ac27c81-08c0-4b38-90dd-08f97b58ba3f | Adaptive Hybrid | 0.5 | completed | True | 50/50 | 17/17 | 8/8 |
| 2 | 0 | 20261027 | 66d04603-9838-40a4-9823-f3c4184c01f9 | Adaptive Hybrid | 1 | completed | True | 51/51 | 21/21 | 8/8 |
| 2 | 1 | 20261027 | 1ae39b7f-e388-4dca-8f17-fc8cc73db817 | Adaptive Hybrid | 0.5 | completed | True | 51/51 | 19/19 | 8/8 |
| 2 | 2 | 20261027 | e45e8416-35da-4c5c-874d-3806f852e79b | Adaptive Hybrid | 0.3 | completed | True | 51/51 | 19/19 | 8/8 |
| 2 | 3 | 20261027 | 32ad1e89-1184-402c-8c71-a51d7802cbe9 | Adaptive Hybrid | 0.7 | completed | True | 51/51 | 18/18 | 8/8 |
| 2 | 4 | 20261027 | 13c98a2f-3cc6-4a77-bbb2-38a6d2d8514f | Adaptive Window | 0 | completed | True | 51/51 | 18/18 | 9/9 |
| 2 | 5 | 20261027 | febdc340-b1ec-49ce-8fa3-2a2c54b1a1c4 | Adaptive Hybrid | 0.1 | completed | True | 50/50 | 16/16 | 9/9 |
| 2 | 6 | 20261027 | 0d18f897-35af-4470-903b-c27c635ecb0f | Custom Reactive Baseline (last value) | -1 (sentinel; null in manifest) | completed | True | 51/51 | 18/18 | 8/8 |
| 3 | 0 | 20261028 | 2a79ed6c-0674-405f-a0cd-9c2d4ba4f07a | Adaptive Hybrid | 0.1 | completed | True | 50/50 | 18/18 | 8/8 |
| 3 | 1 | 20261028 | f48c9958-88b9-48e5-8725-c453ebf58e19 | Adaptive Hybrid | 1 | completed | True | 51/51 | 18/18 | 9/9 |
| 3 | 2 | 20261028 | 38cd5f87-a10f-4b73-849c-0f610addf3fc | Adaptive Window | 0 | completed | True | 50/50 | 16/16 | 8/8 |
| 3 | 3 | 20261028 | 09ce3ec7-3705-4b62-8a91-473463d17003 | Adaptive Hybrid | 0.7 | completed | True | 51/51 | 20/20 | 8/8 |
| 3 | 4 | 20261028 | 9ecf7841-1957-42ed-a9e0-e95398b2e6cb | Custom Reactive Baseline (last value) | -1 (sentinel; null in manifest) | completed | True | 50/50 | 18/18 | 8/8 |
| 3 | 5 | 20261028 | ebe591c7-03a3-4884-8ef2-fefb117172ce | Adaptive Hybrid | 0.3 | completed | True | 51/51 | 19/19 | 8/8 |
| 3 | 6 | 20261028 | ea1e8b32-fa98-413d-9cb6-b4ed8eeaa5a5 | Adaptive Hybrid | 0.5 | completed | True | 51/51 | 18/18 | 8/8 |
| 4 | 0 | 20261029 | 03652f54-92e8-40b2-af0d-c07bcbc75a1a | Adaptive Hybrid | 1 | completed | True | 51/51 | 19/19 | 10/10 |
| 4 | 1 | 20261029 | 76a66810-87f8-46af-b1fa-c8b4474c9759 | Custom Reactive Baseline (last value) | -1 (sentinel; null in manifest) | completed | True | 51/51 | 18/18 | 8/8 |
| 4 | 2 | 20261029 | bcb55fc7-f5a6-475c-afe6-47a08f894de1 | Adaptive Hybrid | 0.1 | completed | True | 50/50 | 17/17 | 8/8 |
| 4 | 3 | 20261029 | 7c223b1b-68b5-4c44-8494-12c76fa15745 | Adaptive Hybrid | 0.5 | completed | True | 50/50 | 17/17 | 8/8 |
| 4 | 4 | 20261029 | 9d2e7153-ca02-4058-a0d1-c762bd50a090 | Adaptive Hybrid | 0.3 | completed | True | 50/50 | 20/20 | 9/9 |
| 4 | 5 | 20261029 | 8c00bc94-669a-496c-af0c-8198942421ff | Adaptive Hybrid | 0.7 | completed | True | 51/51 | 20/20 | 8/8 |
| 4 | 6 | 20261029 | d9bb764d-efff-4046-93bc-ddd3ed39e001 | Adaptive Window | 0 | completed | True | 50/50 | 17/17 | 10/10 |
| 5 | 0 | 20261030 | 5aa9dd98-a385-4595-9879-e09e703b064a | Adaptive Hybrid | 0.7 | completed | True | 50/50 | 19/19 | 10/10 |
| 5 | 1 | 20261030 | d0a65c9a-c7f7-406a-bc65-db649b665c47 | Adaptive Hybrid | 1 | completed | True | 51/51 | 20/20 | 8/8 |
| 5 | 2 | 20261030 | 4170cf8b-b929-4afa-b8b1-d2a80689fd64 | Adaptive Hybrid | 0.3 | completed | True | 51/51 | 18/18 | 9/9 |
| 5 | 3 | 20261030 | a1401daf-cf18-48fb-a2be-e684972b6a04 | Custom Reactive Baseline (last value) | -1 (sentinel; null in manifest) | completed | True | 51/51 | 20/20 | 9/9 |
| 5 | 4 | 20261030 | 53ef5000-61e4-4f4a-b688-349b8e8096dd | Adaptive Hybrid | 0.1 | completed | True | 50/50 | 20/20 | 9/9 |
| 5 | 5 | 20261030 | 30163f65-3eb5-4237-b175-bfa928749915 | Adaptive Window | 0 | completed | True | 51/51 | 18/18 | 8/8 |
| 5 | 6 | 20261030 | 27c50685-fb6b-4302-9394-b9ef43138b99 | Adaptive Hybrid | 0.5 | completed | True | 50/50 | 19/19 | 8/8 |

## Validation and outcomes

- Campaign summary: 35 planned, 35 recorded, 0 not attempted; 35 eligible and 0 rejected; all run statuses completed.
- Matched blocks: 5/5 complete; every repetition contains exactly one of each of the seven policy configurations with order indices 0–6 and the expected seed.
- Artifacts: 35 manifests, 35 run summaries, 35 run metadata files, 35 integrity sidecars; 245 sidecar SHA-256 entries and 105 summary-embedded SHA-256 entries independently matched. Manifest/run/summary/sidecar IDs agree.
- JSONL: all scaler and load-generator records parsed; all record run IDs matched; 4,083 total scaler records (including lifecycle and scaling events), of which 1,770 measurement snapshots matched the per-run summary counts and all 1,770 were complete; 3,500 load-generator step records (100 per run) matched summary counts.
- Scale-up completeness recomputed from per-run summaries: 646/646 (100%); scale-down: 296/296 (100%). No incomplete measurement snapshots, missing-pod snapshots, or rate-invalid snapshots were reported. These transition denominators count transition-window snapshots and are not the overall snapshot denominator.
- Settlement: all 35 summaries report settled, with no pending scale actions or pending readiness at settlement. All 35 runs satisfy the recorded comparison eligibility gate.
- Runner summary records prior runner failures: 0. No retries, relabeling, or recovery runs were used. The network interruption concern did not require restarting the runner; the same run process completed.
- Locust was stopped after execution (deployment replicas 0); no active campaign Job remained at verification.

## Policy-level measurement completeness

| Policy | Runs | Complete / expected snapshots | Scale-up complete / total | Scale-down complete / total |
|---|---:|---:|---:|---:|
| Adaptive Hybrid λ=0.1 | 5 | 250/250 | 90/90 | 43/43 |
| Adaptive Hybrid λ=0.3 | 5 | 253/253 | 94/94 | 43/43 |
| Adaptive Hybrid λ=0.5 | 5 | 252/252 | 90/90 | 40/40 |
| Adaptive Hybrid λ=0.7 | 5 | 254/254 | 96/96 | 42/42 |
| Adaptive Hybrid λ=1 | 5 | 255/255 | 97/97 | 43/43 |
| Adaptive Window | 5 | 252/252 | 86/86 | 43/43 |
| Custom Reactive Baseline | 5 | 254/254 | 93/93 | 42/42 |

## Deviations, interpretation, and eligibility

- Recorded deviations/failures: none in the campaign summary; no runs are missing or incomplete.
- All 35 runs are eligible and form five complete matched blocks for future matched-block analysis. Eligibility and integrity do not establish an outcome advantage.
- This report records execution and measurement validation, not comparative performance conclusions. Do not infer a winning policy or optimal feedback weight without the planned analysis. Distinguish client step P95/P99 from collector pod-rolling P99, and do not call averages of step percentiles pooled request percentiles.
- Modeled replica-hours are not energy consumption or cloud billing. Systematic missingness should be assessed in analysis even though this campaign recorded full completeness.
- Historical campaign, pilot, and research reports remain separate and were not edited. Historical campaign summary SHA-256: `7B17FEDB121448737AC211EFFDE31E0734AAFFD1D0F3ECF64EBC925B5757FC93`; historical `peer-to-peer-analysis.md` SHA-256: `19972E9505AFA22C4DDA2298DE8044D0A45E04DFFDDC4422974DD3C39D2907DD`.
