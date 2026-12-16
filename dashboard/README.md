# KubeSentinel dashboard

A local, read-only view of the Kind experiment and the recorded research. The dashboard runs one instance of the existing Go estimator and controller. The [Phase 6 operator](../KUBESENTINEL.md) can publish a separate read-only summary of scoped CLI events. The summary is labeled separately and cannot change dashboard histories or authorize recovery. No database or Ruptura services are required.

## Start on Windows

From PowerShell on the lab workstation, run

```powershell
Set-Location D:\KubeSentinel
.\deploy\kubesentinel\dashboard.ps1
```

Open [the dashboard](http://127.0.0.1:8765/) and keep the terminal open. The script installs locked frontend dependencies on first use, builds the Svelte app with Vite, cross-compiles the Go server and runs it in **observe** mode. It serves the built frontend and JSON from the same address. No separate Vite server is needed. Use the numeric loopback address because the HTTP host is restricted.

To stop, press Ctrl+C or run the following from another PowerShell window at the repository root. The script stops only the server executable from this checkout.

```powershell
.\deploy\kubesentinel\dashboard.ps1 -Stop
```

For policy evaluation without mutation, stop the previous instance and run

```powershell
.\deploy\kubesentinel\dashboard.ps1 -Mode dry-run
```

Observe mode collects and forecasts. Dry-run additionally checks eligibility and records decisions when the real policy is triggered. Both modes use the read-only client. Active mode is rejected. No growth or eviction controls exist. The Phase 4 STOP indicator shows a file used by the separate experimental runner. It does not control live telemetry or grant authorization.

## Prerequisites and scope

- Windows x64, PowerShell, Node.js and npm on PATH (tested with Node 26.15.0 and npm 12.2.3). First installation needs the npm registry or a populated cache. Use the launcher with `-Install` to repeat a clean locked installation.
- Existing Ubuntu WSL distribution with Go 1.26.12 under `~/.local/kubesentinel-4698793/go/bin` and the project's existing offline Go module cache. The launcher uses the working directory mounted from Windows.
- For live data, Docker Desktop, the existing Kind cluster, and an authenticated Windows kubectl.exe. The fixed context is `kind-microservices-lab`. Only the opt-in experiment in `kubesentinel-lab` is displayed. The operator needs read access to the Deployment, ReplicaSets, pods and Prometheus Service proxy. Dry-run also reads the disruption budget. The node count uses the operator's existing node list access and displays a dash if unavailable. No permissions are installed.
- Results files remain in their original directories. The same application can show history and research when the cluster is offline. The evidence files contain workload identifiers. Use a trusted local workstation. Other local processes can access the loopback service.

## Short demonstration

1. Open Overview. Show the context, replica and node counts, latest sample, recovery state and the independent memory lines. Hover over the chart to see actual samples. The chart expands as data arrive.
2. Select either pod in Live Monitoring. Compare the UID, container ID, restarts, CPU in millicores, memory limit and observed working set. Select the other row to change the graph.
3. Open Failure Predictions. Each identity needs at least five distinct measurements spanning ten minutes. Leave the server running in advance. A flat workload can remain healthy indefinitely. A forecast adds a dashed guide to the estimator's ETA, early and late bounds, severity and rising-pair agreement. Agreement is not a failure probability.
4. Show Proactive Recovery. Explain the ETA, agreement, consecutive forecast and peer requirements. There are no action buttons. Observation alone does not produce policy decisions.
5. Open Recovery History. Identify the Phase 3 badge, dry-run, accepted eviction, first replacement probe, Ready transition and verification. Explain that these events belong to a recorded run.
6. Open Research Results. Compare memory headroom, OOM counts and durations. Expand the ledger to show interruptions and open a figure at full size. The small sample supports descriptive comparisons only.

## REST and freshness

All requests use GET at [the API root](http://127.0.0.1:8765/api/v1/health) with no query parameters. The UI polls the consolidated overview every four seconds after the previous request settles. The observer polls every eight seconds. A distinct Prometheus scrape normally arrives every ten seconds. The server retains up to 180 points per current container identity, 30 status transitions and 100 session decisions in memory. A process restart clears them. The browser hides live measurements on collection failure, API outage or expiry. The server checks data age again on each request. Readiness inventory can remain available independently of metrics.

| Path | Response |
| --- | --- |
| /api/v1/health | Process liveness only |
| /api/v1/overview | Status, freshness, inventory, sample histories, predictions, activity, session decisions, policy and STOP file |
| /api/v1/recoveries | Session decisions separate from Phase 3 decisions and UID-matched first detections |
| /api/v1/research/summary | Phase 4 CSV rows keyed by column name, with string values |
| /api/v1/research/trials | All recorded attempts, preserving empty CSV fields |

Seven fixed PNGs are served under /figures/. No arbitrary filesystem or cluster paths are accepted. Missing CSVs return 503, missing figures return 404 and missing history reports archive_available false. The Go server rejects foreign hosts and origins, non-GET methods and request bodies. Browser polling never triggers Kubernetes requests or controller transitions.

## Troubleshooting

- If the API is disconnected, check the launcher terminal and open [health](http://127.0.0.1:8765/api/v1/health). A running process can still report an unavailable cluster. If port 8765 is occupied by another application, leave it alone and resolve the conflict before launching.
- If telemetry is unavailable, run `kubectl --context kind-microservices-lab -n kubesentinel-lab get deployment,pods`. Wait for DNS discovery and fresh scrapes after Docker startup. Check the context, operator read access and lab opt-in. No cluster changes are needed by the dashboard.
- If one container is unready or the identity check fails, the collector rejects the combined memory snapshot. A gap, missing identity, restart or large memory release may restart warm-up. CPU is omitted when a valid pair of counter readings is unavailable.
- Rebuild through the launcher after source edits. The server discovers the built asset names at startup. The original Ruptura frontend and its proxy are unused.

## Focused verification

Run from the repository root. The Go tests read the archived fixtures without writing to them. The race detector requires a working Linux C compiler.

```powershell
npm.cmd --prefix dashboard test
wsl -d Ubuntu -- sh -c 'cd workdir && export GOPROXY=off && export PATH=$HOME/.local/kubesentinel-4698793/go/bin:/usr/bin:/bin && go test -race ./internal/recovery ./cmd/kubesentinel-dashboard && go vet ./internal/recovery ./cmd/kubesentinel ./cmd/kubesentinel-dashboard'
wsl -d Ubuntu -- sha256sum --quiet -c experiments/results/phase4/final-sha256.txt
```

The optional browser check needs Playwright available to Node and installed Chrome. Run with a healthy observe session. It uses an isolated headless browser, temporarily blocks only that browser's overview requests and writes screenshots under Phase 6. Phase 5 evidence stays frozen.

```powershell
$env:NODE_PATH="$env:USERPROFILE\.cache\codex-runtimes\codex-primary-runtime\dependencies\node\node_modules"
node dashboard/browser-test.cjs
```

This dashboard uses the existing Apache-2.0 Ruptura codebase and toolchain. See [upstream license](../LICENSE) and [Go module license](../workdir/LICENSE). IBM Plex Mono is bundled from Fontsource under its included font license.
