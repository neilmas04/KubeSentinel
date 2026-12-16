# KubeSentinel

**Predictive Failure Detection and Proactive Recovery in Kubernetes**

The revised prototype scope supersedes the earlier roadmap. Keep the original research, licensing, source and Phase 1A through 1B evidence. The canonical checkout is `D:\KubeSentinel`, branch `kubesentinel/development`, based on Apache-2.0 Ruptura 8.9.0 at `4698793118610ae7e98844f6e69982c63a576cda`.

## Goal and demonstration

Monitor a replicated stateless Deployment that explicitly opts in. Predict memory exhaustion as consumption rises gradually. Where safe, initiate replacement of the affected pod before OOM, verify the replacement becomes Ready and the Deployment recovers, and record the outcome. Compare against a run without recovery. CPU-driven replica scaling is optional only after the memory case works.

Use structured JSON events for sample time, workload and pod identity, usage and limit, forecast lead time and confidence, decision and reason, action time, replacement readiness, recovery duration and observed OOMs. Distinguish a forecast from an observed failure or a verified recovery.

## Approved architecture

Kubernetes workload metrics → Prometheus → Ruptura memory saturation forecaster → independent KubeSentinel recovery controller → Kubernetes Eviction API → health verification and JSON logs.

Use Option C, a small Go command in the existing module importing `workdir/internal/failuremodes`. Reuse `NewSaturation` and `Observe(at, usageBytes, limitBytes, restarts)` unchanged. The original backend needs in-cluster discovery and a Prometheus endpoint. Its demo uses predefined estimates. Avoid the full container stack for this prototype. Never present synthetic estimates as measured predictions.

Plan one estimator per pod UID and container, with fresh, increasing sample timestamps and a verified positive container memory limit. The current estimator requires at least five samples spanning ten minutes and checks trend quality. Allow enough time before exhaustion. Read limits and restart counts from the pod specification and status. Discard history on identity or limit changes.

## Phases

0. Research and baseline preparation completed. Retain prior results and the documented container-runtime limitations.
1. Minimal working environment. Confirm storage, isolated namespace, telemetry and connectivity.
2. Predictive failure detection. Feed live samples to the existing estimator and validate forecasts in observation-only mode.
3. Automated proactive recovery. Add guarded eviction, verification and event logging.
4. Comparative experimental evaluation.
5. UI and API integration.
6. Final integration and demonstration.
7. Research paper, project report, presentation and viva preparation.

Target approximately 5–8 working days, subject to infrastructure availability. Stop at phase boundaries for review.

## Safety requirements

- Use explicit context `kind-microservices-lab` and namespace `kubesentinel-lab` only for experiments. Use namespace-scoped RBAC and explicit opt-in. Existing workloads are out of scope.
- Default to dry-run. Provide a simple automation disable switch. Reject stale, unverified or mismatched predictions. Never execute recommendation text as a command.
- Recheck pod UID, controlling ReplicaSet and Deployment identity, stateless workload eligibility, ready replicas and disruption budget immediately before acting.
- Use the Eviction API with UID preconditions. Respect disruption denials, allow one operation at a time, apply a cooldown and verify post-action health.
- Preserve upstream forecasting and commercial gates. Require separate approval for cluster-wide permissions, system installations, persistent system changes and destructive operations.

## Phase 1 checkpoint — 13 December 2026

All three Kind clusters returned ready. The user selected `kind-microservices-lab` and approved creating the namespace, minimal Prometheus and a replicated stateless lab Deployment **after storage is safe**. No lab resources exist yet. No cluster-wide access changes were approved.

Both workers are Ready and schedulable. Read-only cAdvisor checks from the host found CPU counters and working-set samples aged 0.5–4.2 seconds. Both existing default-namespace workloads have 256 MiB limits. The limit gauge has no embedded timestamp. Check live pod configuration separately. No Prometheus or Ruptura deployment was found and the resource Metrics API is unavailable. Host access does not establish runtime permissions. Prefer namespace-local instrumentation or an approved telemetry path. Do not grant the controller node proxy access.

Docker Desktop Linux is reachable from Windows. Docker and Ubuntu disks are on C: (2.23 GiB free at inspection), D: has 95.08 GiB free. Defer builds, downloads and deployments. Use Docker Desktop's supported disk location control during approved downtime, verify the new backing drive and retain operating headroom on C:. A restart can interrupt all three clusters. Ubuntu Docker integration is unavailable and host port 8080 is occupied. Neither is required for direct Go forecasting. Go 1.26.12 and Helm 3.22.2 are under `~/.local/kubesentinel-4698793` in Ubuntu.

Resume Phase 1 with storage and cluster readiness checks. Establish a lab-only scrape path, verify CPU, working set, limits, freshness and connectivity from the intended runtime, then report before Phase 2.

## Phase 1 COMPLETE — 14 December 2026 IST

This supersedes the storage and deployment checkpoint above. Physical free space before deployment was 31.2 GiB on C: and 76.5 GiB on D:. Docker Desktop Linux 29.9.3 was reachable with backing file `D:\DockerDesktopWSL\disk\docker_data.vhdx`. All three nodes of `kind-microservices-lab` were Ready and the existing catalog and frontend pods were healthy.

Reproduce from the repository root with `kubectl --context kind-microservices-lab -n kubesentinel-lab apply -f deploy/kubesentinel/lab.yaml`. After both Deployments are Ready, allow DNS discovery and at least two scrapes. In Ubuntu WSL from `workdir`, run `GOPROXY=off ~/.local/kubesentinel-4698793/go/bin/go run ./cmd/kubesentinel-check`. Go 1.26.12 uses the host's authenticated kubectl.exe and Kubernetes Service proxy to query Prometheus. This requires the host context, pod read access and Service proxy access. No cluster permissions were added.

Prometheus 1/1 Ready, ephemeral storage with 2h/64MB retention settings. Both experiment targets up via headless DNS, one replica per worker, 24Mi requested and 64Mi limited per container. Each stateless Python process exports its own cgroup v2 working set (memory.current minus inactive_file), memory.max and cumulative CPU seconds from usage_usec. Neither deployment mounts a service account token.

Go verified six series against live pod UIDs, readiness and configured limits. Consecutive samples were 10s apart with zero pod restarts. Snapshot by pod suffix follows.

| Pod suffix | Working set (bytes) | Limit (bytes) | CPU (s) | Age (s) |
|---|---:|---:|---:|---:|
| c5ml4 | 12963840 | 67108864 | 0.535467 | 6.14 |
| 2vvx6 | 11743232 | 67108864 | 0.497805 | 4.39 |

The unchanged `./internal/failuremodes` package built offline. Phase 2 can integrate the estimator in observation-only mode. The current workload has no deliberate growth and the check performs no forecasting or recovery.

## Phase 2 COMPLETE — 14 December 2026 IST

The observation-only application in `workdir/cmd/kubesentinel` uses `internal/recovery` to poll the existing authenticated Service proxy every eight seconds, validate pod and ownership metadata and feed distinct raw samples to unchanged Ruptura NewSaturation/Observe. Independent histories are keyed by pod UID, container ID, names, restart count and validated limit. Invalid snapshots, stale data, gaps over 30s by default and abrupt releases invalidate history. The provisional warning and critical ETAs are 15 and 5 minutes. No controller actions exist.

The lab now supports a bounded, signal-controlled mmap ramp. Growth is off. During an 11m30s live run, one replica grew from 11.4 MiB to 31.6 MiB at the first forecast. After ten minutes of samples, Ruptura estimated 931.69s remaining with 911.54–941.34s bounds and 0.99945 rising-pair agreement. The control stayed healthy. Growth stopped after 9m53.5s of allocation. Both pods stayed Ready with zero restarts. No OOM was attempted.

Two post-release forecasts in the raw run prompted a KubeSentinel history reset for a single drop of at least 10 percentage points of capacity. Replay verified that both live growth forecasts remained identical and both lagging predictions were suppressed. Build, vet, focused tests and the final live snapshot passed. See [evidence and commands](experiments/results/phase2/README.md). Phase 3 awaits explicit instruction. ETA accuracy against actual OOM and recovery safety remain untested.

## Phase 3 COMPLETE — 14 December 2026 IST

The Go command now defaults to dry-run. The scoped Windows launcher in `deploy/kubesentinel/run.ps1` obtains a short-lived token for the lab ServiceAccount. See [exact commands and evidence](experiments/results/phase3/README.md). The experiment opts in via `kubesentinel.io/recovery: stateless`. The PDB requires one available pod. The bounded workload now touches 184 KiB every four seconds on a signaled pod, with 32 MiB, 70% and 780s cutoffs. The Phase 2 release reset was confirmed live.

Active mode requires a successful dry-run decision, an explicit pod UID gate and a fresh qualifying prediction with repeated safety checks. Defaults are 600s remaining ETA, 0.90 agreement, three distinct forecasts, 30s freshness, one healthy peer, one operation, 600s cooldown and 120s verification. The launcher and cooldown are local to this workstation and process. The CLI exits after a terminal outcome. Only policy/v1 eviction with a UID precondition is used.

Live action `f8bd0668bd4c92a6` passed dry-run on observation three and evicted nxf6s on observation six with 505.88s remaining. HTTP 201 was followed by ghfxw Ready in about 11s and full verification in 32.06s. Working set changed from 40.71 to 11.55 MiB. Control pg7rj remained Ready. Availability dipped to 1/2 then returned to 2/2. All 155 sampled HTTP requests passed. No observed OOM or restart. The original container reported Error at its eviction grace deadline, so graceful shutdown remains unverified.

The controller exited, the enable file was cleared, and both current pods are Ready with growth off. Focused tests, vet and builds passed. No Phase 4 comparison has been run. Wait for explicit instructions before starting it.

## Phase 4 COMPLETE — 14 December 2026 IST

The [report](experiments/results/phase4/REPORT.md) and [checkpoint](experiments/results/phase4/CHECKPOINT.md) supersede the pause. Completed N | C A B | A B C | B C A. All three native trials recorded OOMKilled and one same-pod restart each. Three threshold and three predictive replacements verified without observed OOMs. Mean utilization was 87.06% and 74.94% respectively. Native first-forecast MAE was 10.24 s. Preserve the interrupted A, timed-out B and separate approved maintenance record. The runner exited, STOP is present, gates cleared, growth off and experiment 2/2.

Phase 5 UI and API integration requires a dedicated prompt. Phase 6 covers final integration and demonstration. Phase 7 covers the paper, report, presentation and viva.

## Phase 5 COMPLETE — 14 December 2026 IST

The [dashboard guide](dashboard/README.md) and [integration report](experiments/results/phase5/REPORT.md) supersede the Phase 5 waiting note. From the repository root run `.\deploy\kubesentinel\dashboard.ps1` and visit http://127.0.0.1:8765/. Use Ctrl+C or `.\deploy\kubesentinel\dashboard.ps1 -Stop` to stop only this dashboard. Default observe and optional dry-run are read-only. There is no active dashboard mode. The separate original CLI retains its authorization and safety requirements.

The isolated Svelte/Vite app and same-origin Go command use the existing collector, estimator and controller. Verified live identities, memory and timestamps against Kubernetes and Prometheus. The first real 600-second window included an informational long-horizon forecast below the agreement requirement. No growth was enabled or eviction attempted. Phase 3 history and frozen Phase 4 results remain separate. All 114 manifest entries verified. Focused Go tests, race checks, vet, eight frontend tests, production builds and six-page browser checks passed. See [screenshots](experiments/results/phase5/screenshots/).

Phase 6 is ready for a dedicated prompt. Do not begin integration, demonstration or academic work automatically.

## Phase 6 COMPLETE — 14 December 2026 IST

See [startup and demonstration](KUBESENTINEL.md), [integration report](experiments/results/phase6/REPORT.md) and [technical walkthrough](experiments/results/phase6/WALKTHROUGH.md). The read-only dashboard displays the separate scoped CLI feed with identity and freshness checks. Its independent observer can report a different trend. The scoped CLI alone makes the recovery decision. The original estimator, policy and RBAC are unchanged.

The first approved bounded ramp (2161ef37) released before authorization. It remains interrupted with 268/268 probes passed. The separately approved fresh run 63377268 passed dry-run on prediction three and evicted jzm5t on prediction six. Action 57083d51c66e2428 at 80.82% utilization received HTTP 201. Replacement 88xtp became Ready in 13.68 s and verified in 22.09 s with 237/237 probes passed. Availability dipped to 1/2 and returned to 2/2. Peer xxl8d did not restart. The controller exited and growth is off. Both STOP files are present, no gate remains and the observer restarted with fresh histories and recorded decisions. All 114 Phase 4 checksum entries passed. Both permissions were single-run and are consumed. Never reuse the old UID or action.

Phase 7 awaits a dedicated prompt. No academic report or paper was started.

## Layout and scope limits

- `workdir/cmd/kubesentinel/` for the Go entry point and `workdir/internal/recovery/` for later recovery logic.
- `deploy/kubesentinel/` for lab manifests, `experiments/memory-leak/` for the scenario and `experiments/results/` for measurements.

Advanced deadline scheduling, resource optimization, dependency ranking, custom ML, a separate database, manual approval dashboard, advanced incident management, Chaos Mesh, AWS, frontend redesign, exhaustive upstream runtime validation and large evidence packages are out of scope. Reuse the dashboard only if practical.

## Phase 6B | Live e-commerce baseline · 14 December 2026 IST

The isolated shop is the approved exception to the lab-only namespace rule, on the same explicit `kind-microservices-lab` context. Keep Phase 4 closed and preserve all previous scripts, data and attribution. Do not run concurrent experiments. [Procedure, architecture, screenshots, exact changes and evidence](experiments/results/phase6b/REPORT.md) cover the new demonstration.

Order (one pod) checks stock through Inventory (two pods) via Kubernetes DNS. Demo Prometheus scrapes real cgroup v2 measurements. Both Inventory pods handled requests. The healthy Order process reported 31 successes and zero failures including 30 saved client probes. Both 64 MiB limits were verified. No growth, active eviction or shop replacement has been tested. These require two separate approvals for the current target. Never reuse previous authorizations.

From the repository root run `.\deploy\kubesentinel\shop.ps1 -Step Prepare` and open http://127.0.0.1:8766/. Use `-Step Traffic -Count 1500` in a second terminal, `-Step Status` to check the 600-second histories and `-Step Stop` to disarm and stop this observer. Use `-Step Deploy` only for a fresh namespace. Stop leaves the demo Deployments idle. The default build and original dashboard on 8765 remain independent.

Build tag `shop` fixes recovery to Inventory in `kubesentinel-demo`. Order is display-only. No idle eviction rule exists. A fresh successful dry-run and separate authorization allow a temporary namespace Role grant for one Inventory pod name and a UID gate. The original CLI safety checks, estimator and policy remain in force. The operator records outcomes under `experiments/results/phase6b/`. Both build profiles passed focused tests. All 114 Phase 4 checksums were checked before and after. Phase 7 remains separate.

The [Phase 6B snapshot](experiments/results/phase6b/overview.json) includes 61 samples over 600 seconds per Inventory pod. Informational estimates of 16,481.78 and 8,736.64 seconds were both outside the action window. Neither pod qualified.
