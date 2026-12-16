# Phase 6 | Final integration and demonstration

14 December 2026 IST · `kubesentinel/development`

**Phase 6 complete.** One authorized live eviction and replacement verified. Both classroom options are ready. Phase 7 has not started.

## Start and demonstrate

From Windows PowerShell on the lab workstation run

```powershell
Set-Location D:\KubeSentinel
.\deploy\kubesentinel\demo.ps1 -Step Prepare
```

Open [the local dashboard](http://127.0.0.1:8765/). See the [full operator guide](../../../KUBESENTINEL.md) for prerequisites, exact commands, emergency stop and troubleshooting. The [source walkthrough](WALKTHROUGH.md) maps the working implementation to functions, line numbers and excerpts.

- Full live option. Prepare the observer at least 22–25 minutes ahead. Allow 600 seconds of fresh data, obtain one-target growth approval and start Grow with the selected UID. The scoped CLI builds another 600-second window. Obtain separate explicit authorization for a single eviction. Only issue Authorize on a new successful dry-run for the approved target while the ramp is still running. The CLI independently rechecks the next qualifying observation. Allow time for verification and 30 seconds of stable health. A delayed approval can outlast the safe ramp. Do not reuse a previous decision.
- Short classroom option. Show live healthy pods and the actual [growth](63377268cfa146d79637b38985786559/screenshots/growth-monitoring.png), [prediction](63377268cfa146d79637b38985786559/screenshots/eligible-predictions.png) and [eligibility](63377268cfa146d79637b38985786559/screenshots/eligible-recovery.png) recordings. Use the [verified Phase 6 timeline](63377268cfa146d79637b38985786559/screenshots/action.png) in Recovery History to explain replacement. Phase 3 remains separately labeled. Show the [research comparison](screenshots/research.png). No growth or eviction is needed.

## Architecture and changes

The dashboard's Go process independently reads Prometheus and Kubernetes, maintains its own estimator histories and serves Svelte on loopback. One separately launched scoped CLI is the only process capable of submitting a recovery. A Windows mutex prevents a second active lab controller. The operator writes original JSONL and an atomic typed summary. The dashboard consumes only the fixed summary path through GET /api/v1/overview. There is no browser authorization or mutation route.

- [PowerShell workflow](../../../deploy/kubesentinel/demo.ps1), [operator](../../phase6.py) and [offline gate tests](../../test_phase6.py) handle preflight, growth, separate authorization, cleanup and evidence. The operator imports existing read, probe and signal helpers without invoking a Phase 4 trial.
- [Feed reader](../../../workdir/cmd/kubesentinel-dashboard/demo.go), [tests](../../../workdir/cmd/kubesentinel-dashboard/demo_test.go) and [HTTP integration](../../../workdir/cmd/kubesentinel-dashboard/api.go) limit snapshots to 128 KiB and 32 decisions. A heartbeat expires at 12 seconds, forecasts at 30 seconds. STOP, missing live identity, stale data or a completed run suppress the live CLI forecast. Recorded decisions retain action IDs and timestamps.
- [App.svelte](../../../dashboard/src/App.svelte), [History.svelte](../../../dashboard/src/History.svelte), [data.js](../../../dashboard/src/data.js) and [component tests](../../../dashboard/src/archive.test.js) distinguish observer and CLI evidence. [Browser suite](../../../dashboard/browser-test.cjs) and [capture helper](../../../dashboard/capture-demo.cjs) write only Phase 6 evidence. The [dashboard guide](../../../dashboard/README.md), [project guide](../../../KUBESENTINEL.md) and [project context](../../../PROJECT_CONTEXT.md) document the handoff.

## Verified live recovery · 14 December 2026

[Run 63377268](63377268cfa146d79637b38985786559/) used a fresh, explicitly approved bounded ramp and separate approval for one conditional eviction after a new dry-run. The dashboard observer had already collected ten minutes of idle samples. The single scoped CLI then built its own ten-minute observation history. Times in this table are UTC. The screenshots use local IST.

| Event | Measurement |
|---|---|
| Growth started | 05:50:52.813, initial working set 14,286,848 bytes |
| First qualifying prediction | 06:00:52.204, 76.39% utilization, ETA 255.31 s, 100% rising-pair agreement |
| Dry-run passed | 06:01:16.241, third qualifying sample, 229.45 s remaining |
| Action 57083d51c66e2428 | 06:01:48.323, sixth qualifying sample, 199.38 s remaining |
| Decision sample | 54,239,232 bytes (51.73 MiB), 80.82% of 64 MiB |
| Eviction accepted | HTTP 201 at 06:01:48.374 |
| Replacement first seen in operator snapshot | 06:01:50.345 |
| Replacement Ready | 06:02:02, 13.68 s from initiation |
| Full verification | 06:02:10.416, 22.09 s from initiation |
| Replacement working set at verification | 19,173,376 bytes (18.29 MiB), 28.57% |
| Post-observation | Ended 06:02:41.706, 19,435,520 bytes and 2/2 available |
| Service probes | 237/237 passed, minimum sampled capacity 1/2 |
| New OOMs / container restarts | 0 / 0 observed |

Original pod experiment-7447d6b9cb-jzm5t (UID c01b617d-f21f-4a8c-9f64-bf9af579a2b9) was replaced by experiment-7447d6b9cb-88xtp (UID 0c8663c0-3865-4bab-8dd3-01a2bf88854e). Peer xxl8d retained UID 5d32c409-3375-4d1e-ae7e-2e73f39662d6 and its original container. The replacement started with growth off. The original in-process mappings could not survive eviction. Neither the peer nor the replacement was signaled.

The [CLI JSONL](63377268cfa146d79637b38985786559/controller.jsonl) records the accepted HTTP status and timestamp. The client discards the response body. [Initial identity](63377268cfa146d79637b38985786559/initial.json), [final identity](63377268cfa146d79637b38985786559/final.json), [Kubernetes observations](63377268cfa146d79637b38985786559/kubernetes.jsonl), [telemetry](63377268cfa146d79637b38985786559/metrics.jsonl), [probes](63377268cfa146d79637b38985786559/http.jsonl) and [run metadata](63377268cfa146d79637b38985786559/run.json) support the table. A passed probe is a sample, not proof of continuous availability. The forecast was never tested against an actual exhaustion time in this run.

### Live dashboard evidence

[Growth](63377268cfa146d79637b38985786559/screenshots/growth-monitoring.png) · [CLI projection and observer](63377268cfa146d79637b38985786559/screenshots/eligible-predictions.png) · [Eligibility](63377268cfa146d79637b38985786559/screenshots/eligible-recovery.png) · [Live verified action](63377268cfa146d79637b38985786559/screenshots/action.png) · [Replacement](63377268cfa146d79637b38985786559/screenshots/verified-monitoring.png) · [Recorded timeline after restart](63377268cfa146d79637b38985786559/screenshots/restart-history.png) · [Fresh observer after restart](63377268cfa146d79637b38985786559/screenshots/restart-predictions.png)

The final UI displayed the CLI forecast separately while the observer's longer window did not qualify. Both used the unchanged algorithm. After restart, the five CLI events remained available as recorded evidence. No forecast was carried over into either live stream.

## First bounded run · interrupted before authorization

[Run 2161ef37](2161ef3732d44a839a18cee16e31b3fb/) targeted experiment-7447d6b9cb-jzm5t, UID c01b617d-f21f-4a8c-9f64-bf9af579a2b9. Peer xxl8d remained untouched. The target had one prior restart on entry. Its old termination record predates this demonstration. No new restart or OOM was observed.

| Measurement | Observed result |
|---|---|
| Initial working set | 14,290,944 bytes of 67,108,864 |
| Growth started | 05:25:38.902 UTC |
| First forecast emitted | 05:35:38.202 UTC, 75.67%, 263.17 s ETA, 99.945% trend agreement |
| Third qualifying observation | 77.51%, 52,019,200 bytes |
| Dry-run decision | 05:35:54.229 UTC, would_recover, safety_checks_passed |
| Action ID and remaining ETA | 63c7a974037d9f8f · 239.25 s |
| Highest CLI sample | 62,922,752 bytes, 93.76% |
| Application release | 05:38:57.488 UTC, mappings released |
| First post-release sample | 14,041,088 bytes |
| Service probes | 268/268 passed, minimum sampled availability 2/2 |
| Eviction response, replacement, Ready and verification durations | Unobserved. No request was sent. |

The approved ramp ended naturally before active approval. The runner recorded an interruption and requested release on the unchanged target. It removed the gate and restored its own STOP. The Phase 4 STOP was never moved. The CLI's [original log](2161ef3732d44a839a18cee16e31b3fb/controller.jsonl), [initial](2161ef3732d44a839a18cee16e31b3fb/initial.json) and [final](2161ef3732d44a839a18cee16e31b3fb/final.json) identities, [HTTP probes](2161ef3732d44a839a18cee16e31b3fb/http.jsonl), metrics and Kubernetes snapshots are separate from Phase 4.

The [original prediction screen](screenshots/eligible-predictions.png) showed the CLI forecast while the pre-warmed observer had no qualifying trend. Their histories began ten minutes apart. The final UI provides a separate CLI chart anchored at the matching container's decision sample. [Labeled replay](screenshots/forecast-replay.png) uses the saved [actual API snapshot](screenshots/eligible-predictions.json) and its original clock in an isolated browser test. It is not a second live run. The previous [idle extrapolation](../phase5/screenshots/forecast-replay.png) remains informational. Trend agreement does not measure failure probability.

## Tests and safety

The Windows Go controller and dashboard built, and Vite produced the production bundle. [Go tests and race checks](go-tests.txt), focused vet, [nine frontend tests](frontend-tests.txt), two offline authorization tests and [Chrome checks](browser-tests.txt) passed. Verified [Overview](screenshots/overview.png), [Monitoring](screenshots/monitoring.png), [Predictions](screenshots/predictions.png), [Recovery](screenshots/recovery.png), [History](screenshots/history.png), [Research](screenshots/research.png), [mobile navigation](screenshots/mobile.png), all seven figures and automatic reconnection. After restart the [recorded timeline](screenshots/restart-history.png) remained separate from [new observer histories](screenshots/restart-predictions.png).

[Before](before.txt) and [after](after.txt) checks found the same seven running Kind container IDs across three clusters and unchanged catalog/frontend UIDs, readiness and restart counts. Both lab replicas and Prometheus were Ready. No other cluster was targeted for mutation. No active CLI or enabled gate remained. All 114 Phase 4 entries verified. No permission grants, policy changes, experiment reruns, commits or pushes were made. The scoped ServiceAccount token goes through stdin. API tests check for credential exposure. Historical measurements cannot substitute for live verification.

All five endpoints returned HTTP 200 after the final restart. No credential markers were found in the API responses or 35 JSON and JSONL files checked. The dashboard remains running on loopback in observe mode. The operator exited successfully, both STOP safeguards are present, no enabled file remains and the disruption budget allows one disruption. The outcome is ready for Phase 7 review. A new demonstration requires new approval and a fresh target identity.