# Phase 4 | Comparative evaluation of memory recovery

14 December 2026 IST · KubeSentinel · kind-microservices-lab / kubesentinel-lab

Predictive eviction began with **12.11 percentage points more memory headroom** on average than fixed-threshold eviction. Both proactive policies completed three replacements without an observed OOM. All three native trials reached OOMKilled. Readiness took about 11 seconds for each policy. Earlier intervention did not yield the shortest mean verification time.

## Completed comparisons

Each row covers three completed trials. The native utilization is the last working-set sample before OOM. B and C use the decision sample. Restarts are changes within the original pod during a trial. Replacements have new pod UIDs.

| Policy | OOM | Restarts | Replacements | Mean utilization ± sample SD | HTTP passed | Success / failure |
|---|---:|---:|---:|---:|---:|---:|
| A · Native | 3 | 3 | 0 | 99.51 ± 0.11% | 938/939 | 99.894% / 0.106% |
| B · 85% threshold | 0 | 0 | 3 | 87.06 ± 0.16% | 791/791 | 100% / 0% |
| C · Predictive | 0 | 0 | 3 | 74.94 ± 0.21% | 677/677 | 100% / 0% |

All six proactive actions used three distinct qualifying samples, returned HTTP 201 and verified the new pod. B crossed 85% before the third observation. Each policy reached a sampled minimum of one available replica. All completed runs ended at 2/2 after the post-observation period. The sole failed probe began at 03:17:58.786 UTC on December 14, 5.21 s before the second native OOM. It lasted 2.141 s including exec overhead. Adjacent probes passed. No backend or cause was recorded.

The active healthy control N ran without a ramp for 650 s plus the observation period. Both replicas remained available, all 229 probes passed, and there were zero interventions, restarts or OOMs.

## Recovery duration in seconds

Time starts at Kubernetes termination for A or eviction initiation for B/C. Ready refers to the restarted container's pod or replacement pod. Full verification also requires changed identity, two available replicas, fresh matching telemetry and original pod absence for B/C. The subsequent 30 s stability check is separate.

| Policy | Ready mean ± SD | Median [range] | Verified mean ± SD | Median [range] |
|---|---:|---:|---:|---:|
| A | 11.33 ± 0.58 | 11.00 [11.00–12.00] | 21.82 ± 4.45 | 22.03 [17.27–26.16] |
| B | 11.32 ± 0.44 | 11.18 [10.97–11.82] | 19.38 ± 3.05 | 20.04 [16.04–22.04] |
| C | 11.22 ± 0.49 | 11.09 [10.80–11.76] | 22.71 ± 3.05 | 22.05 [20.04–26.04] |

## First valid native forecasts

Lead runs from emission to observed OOM. Signed error equals sample time plus forecast ETA minus recorded OOM time. Each row uses one forecast for the original container. Negative errors mean early predictions.

| Block | Lead (s) | Signed error (s) | Absolute error (s) |
|---|---:|---:|---:|
| 1 | 293.19 | −4.22 | 4.22 |
| 2 | 266.48 | −23.23 | 23.23 |
| 3 | 292.97 | −3.28 | 3.28 |

Mean lead was 284.21 s (sample SD 15.36 s). Mean signed error was −10.24 s. Mean absolute error was 10.24 s and median absolute error was 4.22 s. The second trial contributed most of the absolute error. No OOM timing error was inferred for proactive, control or unfinished runs.

## Attempts and limitations

The [ledger](trials.csv) retains all 12 attempts. [Summary](summary.csv) performance measures use completed trials. Attempt counts and all_attempts_oom cover the full ledger. No Phase 3 demonstration data enter either file.

- Native fd84b5 was stopped by the operator before OOM (202/202 probes). Its interruption record preserves the distinction from an experimental failure. The replacement trial started after Docker startup and fresh telemetry checks. Both pod UIDs persisted across startup. Restart counts at entry were excluded.
- Threshold 550f92 timed out (371/371 probes, no intervention). Growth released after about 549 s. The highest controller reading was 70.54%. The 95% safety check uses total cgroup memory while the measured working set excludes inactive file cache. [Post-release diagnostics](threshold-timeout.txt) show 15,142,912 bytes of inactive file cache. This could explain the early release, but the exact release condition was not logged. The whole-attempt growth slope includes the release and idle tail. One [approved maintenance eviction](maintenance.txt) refreshed the idle target outside the trials. The retry kept the same peer, runner and policy. B completed three of four attempts.
- The fixed 60 KiB/s allocation schedule produced measured working-set slopes of 58.77–61.55 KiB/s. The second native trial had the lowest slope. Starting memory, cache, cluster restart and scheduling varied. Separate controller histories and rotated order reduce some carryover, but the trials shared a cluster and peer.
- Three completions per policy and one healthy control support descriptive comparisons only. This single stateless workload cannot establish general reliability, statistical significance or a false-positive rate. Proactive growth was bounded, so unobserved OOMs cannot be assumed. Some evicted containers disappeared between snapshots. Zero observed OOMs is limited to the captured evidence.
- Probes sampled the Service about every 3 s and could hit the healthy peer or miss brief failures. Counts vary with trial length. Kubernetes timestamps, 10 s scrapes, 8 s controller polling and the native runner's sampling cycle constrain timing precision. Verification duration includes observation delays.

## Figures and reproduction

Each figure has PNG and scalable SVG versions in [figures](figures/). [First-block memory traces](figures/01-memory.svg), [OOM counts](figures/02-oom.svg), [recovery](figures/03-recovery.svg), [utilization](figures/04-utilization.svg), [HTTP](figures/05-http.svg), [exhaustion](figures/06-exhaustion.svg) and [signed error](figures/07-error.svg) use completed measurements.

From the repository root in PowerShell, verify the archive before rebuilding the tables and charts offline with Ubuntu WSL and Matplotlib 3.10.7. The checksums cover the archived files before regeneration. SVG metadata and identifiers can change.

```powershell
wsl -d Ubuntu -- sha256sum -c experiments/results/phase4/final-sha256.txt
wsl -d Ubuntu -- python3 experiments/analyze_phase4.py
```

The [protocol](protocol.md) specifies the rotation, timeouts and measurements. [Runner](../../phase4.py) and [analysis](../../analyze_phase4.py) use [raw trial directories](raw/) with UTC timestamps. Each trial.json pins the image, executable and manifest. For a separately authorized replication use an isolated checkout with an empty results directory, the same manifest and verified executable, and the [historical preflight](paused-checkpoint.md) with the actual healthy peer UID. Confirm idle growth, matching images, fresh samples, two Ready replicas, PDB allowance and no competing runner or gate. The full sequence argument for a new replication is NCABABCBCA. The actual resume used ABCBCA then BCBCA after timeout. Preserve every attempt and restore STOP on exit. This archive is closed.
