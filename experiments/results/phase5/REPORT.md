# Phase 5 | KubeSentinel dashboard and live integration

**Complete** · 14 December 2026 IST · Branch `kubesentinel/development`

## Run locally

```powershell
Set-Location D:\KubeSentinel
.\deploy\kubesentinel\dashboard.ps1
```

Open [KubeSentinel](http://127.0.0.1:8765/). The PowerShell launcher builds both components, runs the observer in the foreground and prevents duplicate launches. Press Ctrl+C or use `.\deploy\kubesentinel\dashboard.ps1 -Stop`. Use `-Mode dry-run` after stopping the observer to evaluate the existing policy. See the [operator guide and demonstration sequence](../../../dashboard/README.md) for prerequisites and troubleshooting.

## Implementation

The browser polls a single loopback Go process. A background collector uses the fixed Kind context and existing kubectl reader. It reads the lab inventory, validates Prometheus memory pairs through the existing matcher, gathers optional CPU counter rates and counts Ready nodes. One recovery.Engine receives each validated snapshot and one recovery.Controller consumes its events. The dashboard keeps only bounded, synchronized display history. No additional predictor, database, web proxy, Kubernetes deployment or permissions were added.

- [Go server](../../../workdir/cmd/kubesentinel-dashboard/) contains the runtime, HTTP handlers and API tests. [Collector adapter](../../../workdir/internal/recovery/dashboard.go) and [adapter tests](../../../workdir/internal/recovery/dashboard_test.go) extend the recovery package without changing the original collector, estimator, eviction or verification implementations.
- [Frontend](../../../dashboard/) uses isolated Svelte 5, Vite 8, Vitest and IBM Plex Mono from the upstream toolchain. The SVG chart uses the actual per-container points and estimator output. The upstream console and its backend proxy remain untouched.
- [Windows launcher](../../../deploy/kubesentinel/dashboard.ps1), [live comparison](../../../dashboard/check-live.ps1), [browser check](../../../dashboard/browser-test.cjs) and [project context](../../../PROJECT_CONTEXT.md) cover operation and verification. All new evidence is confined to this Phase 5 directory.

## Browser views

| Screenshot | Demonstration |
| --- | --- |
| [Overview](screenshots/overview.png) | Cluster readiness, replica availability, active predictions, mode, chart, activity and runtime health |
| [Live Monitoring](screenshots/monitoring.png) | Select a pod, inspect memory, CPU, restarts, timestamps and immutable identities |
| [Failure Predictions](screenshots/predictions.png) | Independent warm-up and forecast states, ETA bounds, trend agreement and projection when available |
| [Proactive Recovery](screenshots/recovery.png) | Policy, safeguards, STOP status and current session timeline |
| [Recovery History](screenshots/history.png) | Separate Phase 3 archive and session records, including the probe that first saw the new UID |
| [Research Results](screenshots/research.png) | Frozen CSV comparisons, control, native accuracy, expandable ledger and seven original figures |
| [Mobile overview](screenshots/mobile.png) | Responsive layout at 390 CSS pixels |

## API examples

Each link opens a captured JSON response. All five routes are GET-only. The health route establishes process liveness. Check the overview for telemetry and upstream connectivity.

| Route | Captured response |
| --- | --- |
| /api/v1/health | [Application status](health.json) |
| /api/v1/overview | [Consolidated live snapshot](overview.json) |
| /api/v1/recoveries | [Phase 3 events and separate session array](recoveries.json) |
| /api/v1/research/summary | [Four aggregate rows](research-summary.json) |
| /api/v1/research/trials | [Twelve recorded attempts](research-trials.json) |

The browser receives no bearer tokens, kubeconfig, arbitrary Kubernetes responses or environment dumps. Only built assets and the seven allowlisted PNGs are served as files. The server checks the host, origin, request method, path, query and body, limits file reads and uses HTTP timeouts. It has no endpoint to alter growth, recovery gates or workloads. The existing host kubectl configuration supplies authentication. The application only requests fixed read operations. It does not install a new Role or change the current context.

## Verification

- The existing Windows lab returned three Ready nodes, experiment 2/2 and Prometheus 1/1. Both current container logs were checked for growth. The runner STOP file remained present. No active recovery gate or experiment runner was found.
- Before rebuilding, direct comparisons matched the observed working sets for jzm5t (13,213,696 bytes at 04:57:20.308 UTC) and xxl8d (17,047,552 bytes at 04:57:21.848 UTC), both with 67,108,864-byte limits. UID, container ID, restart count and readiness matched Kubernetes.
- [Focused Go tests and race checks](go-tests.txt) covered the recovery adapter, API and existing controller. Vet passed on both commands and the recovery package. The original CLI has no command-level test files.
- [Eight frontend tests](frontend-tests.txt) covered navigation, stale and empty states, error handling, rejection, archival rendering and projection using a measured Phase 3 event. The normal observer did not inject a fault. The archived forecast test is separate from live observations.
- [Desktop and mobile browser checks](browser-tests.txt) passed in isolated Chrome. The test covered initial loading, all routes, selection, chart rendering, empty session decisions, Phase 3 history, all seven figures, 12 ledger rows, 390-pixel navigation and automatic recovery after blocked overview requests. The cluster remained online throughout.
- Clean npm installation, Vite production compilation, Windows Go cross-build, duplicate launch detection, targeted stop and restart passed. The final launcher started in observe mode. On the rebuilt server all five routes returned HTTP 200. Direct matching repeated at 05:07 UTC with 13,463,552 and 17,117,184 bytes. The [live check](../../../dashboard/check-live.ps1) can repeat the comparison from PowerShell.
- The original Phase 4 manifest verified before and after integration (114 entries). No evidence was regenerated or replaced. No growth, eviction, experimental rerun, commit or push occurred.

## Observation after ten minutes

The [captured snapshot](after-window.json) contained 61 distinct samples per container, each spanning 600 seconds. jzm5t had no qualifying trend. At 05:04:51.848 UTC, xxl8d used 17,117,184 of 67,108,864 bytes. The real estimator produced an informational ETA of 172,305.88 seconds, an early bound of 41,450.94 seconds and 87.07% rising-pair agreement. No late bound was supplied. This was outside the 600-second window and below 90% agreement. The live observer never attempted recovery.

The [initial browser capture](screenshots/after-window.png) shows a subsequent forecast before the chart refinement. The [labeled replay](screenshots/forecast-replay.png) shows the final display using the exact saved ten-minute response and its recorded clock in an isolated test. A divider separates observed time from the longer projected scale. The normal dashboard has no replay mode. An informational extrapolation on an idle workload is not evidence of an impending OOM. No actual failure time exists for this session.

## Boundaries and handoff

The service uses fixed paths, host kubectl read access and an in-memory window. No background service is installed. Launching a new process resets the observation window. The dashboard never controls or follows a separate active controller. Current-session policy decisions require dry-run and qualifying data. Historical evictions remain separately labeled. Browser disconnection was exercised through request interception and the Prometheus failure path through focused tests. No infrastructure outage or live recovery was induced.

Phase 5 is complete. Phase 6 integration and demonstration await the next instruction.
