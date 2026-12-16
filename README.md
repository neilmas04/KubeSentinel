# KubeSentinel

**Predictive memory failure detection and proactive recovery for Kubernetes**

KubeSentinel watches memory growth in a replicated, stateless application. It estimates when a container could hit its limit, checks whether a healthy replica can keep serving traffic, and lets an operator authorize one pod eviction. It then tracks the replacement until Kubernetes and fresh telemetry both confirm recovery.

In the recorded shop demonstration, **19 of 19 checkout requests succeeded** while Kubernetes replaced an Inventory pod. The replacement became Ready in about **2.71 seconds**. Full verification took **22.12 seconds**. [Inspect the run and request records](experiments/results/phase6b/f32b836ca1724faa9970f3359f8cf371/REPORT.md).

[Architecture](#architecture) · [Quick start](#quick-start) · [Shop demo](#shop-demo) · [Recovery policy](#recovery-policy) · [Results](#experimental-results) · [Development](#development)

![KubeSentinel shop overview with Order and Inventory health before the recorded recovery](experiments/results/phase6b/live-20261214-2143/before-overview.png)

*Recorded on 14 December 2026. All screenshots and results on this page come from saved experiments. You can follow the [five-minute walkthrough](experiments/results/phase6b/live-20261214-2143/WALKTHROUGH.md) without running a cluster.*

## Architecture

The workloads and Prometheus run inside a local Kind cluster. Two Go processes on the operator's workstation read the same sources independently. The dashboard observes. Only the scoped command-line controller can request an eviction.

```mermaid
flowchart TB
    subgraph cluster["Kind cluster · microservices-lab"]
        direction LR
        pods["Opted-in Deployment<br/>2 replicas"]
        prom["Prometheus<br/>10 s scrapes"]
        api["Kubernetes API<br/>Identity, readiness, PDB"]
        rs["ReplicaSet"]
        pods -->|cgroup v2 metrics| prom
        api -->|Accepted eviction| rs
        rs -->|Creates replacement| pods
    end
    subgraph host["Operator workstation"]
        inputs["Validated samples and pod identities"]
        obs["Go observer<br/>Independent forecast"]
        cli["Scoped Go CLI<br/>Forecast and dry-run"]
        gate{"Fresh checks and<br/>UID approval?"}
        verify["Verify replacement<br/>and record outcome"]
        ui["Read-only dashboard<br/>Svelte + Go API"]
        logs[("JSONL evidence")]
        inputs --> obs --> ui
        inputs --> cli --> gate
        gate -->|No action| logs
        cli -.->|Decision feed| ui
        verify --> logs
        inputs --> verify
    end
    prom -->|Service proxy| inputs
    api -->|Workload metadata| inputs
    gate -->|Yes · policy/v1 Eviction| api
```

The diagram groups the validation steps for readability. Each process maintains its own sample history. Starting a controller after the dashboard has warmed up starts a new ten-minute window. The dashboard can show both forecasts, and only the CLI forecast determines eligibility.

| Profile | Namespace | Workload | Local dashboard |
| --- | --- | --- | --- |
| Memory lab | `kubesentinel-lab` | Two Python experiment replicas with 64 MiB limits | [127.0.0.1:8765](http://127.0.0.1:8765/) |
| Shop | `kubesentinel-demo` | One Go Order pod calls two Inventory replicas through Kubernetes DNS. Only Inventory is eligible. | [127.0.0.1:8766](http://127.0.0.1:8766/) |

Both profiles target **`kind-microservices-lab`**. The shop Go build uses the `shop` tag. Neither profile requires a database, the upstream Ruptura service stack, or a cluster-wide recovery operator.

## Quick start

### 1. Check the environment

The supplied launchers target Windows x64 with PowerShell and Ubuntu on WSL. To explore the project without installing anything, start with the [recorded forecast](experiments/results/phase6b/f32b836ca1724faa9970f3359f8cf371/forecast.png), [recovery timeline](experiments/results/phase6b/f32b836ca1724faa9970f3359f8cf371/verified-history.png) and [comparison report](experiments/results/phase4/REPORT.md).

For a live session, use the following setup.

- **Cluster** — Docker Desktop running Linux containers, Kind, authenticated Windows `kubectl.exe`, and an existing Kind cluster named `microservices-lab` with cgroup v2. The recorded setup used one control plane and two workers.
- **Dashboard** — Node.js and npm on PATH. The tested versions were Node 26.15.0 and npm 12.2.3. The first build needs npm registry access or a populated cache.
- **Go** — The launchers expect Go 1.26.12 at `~/.local/kubesentinel-4698793/go/bin/go` inside WSL Ubuntu. They build with `GOPROXY=off`. Make the toolchain available there or adjust the launcher paths for your installation. Ensure any required modules are cached.
- **Demo scripts** — Python 3.12 on Windows. The shop deployment also needs the Docker and Kind CLIs.
- **Access** — Live observation reads pods, ReplicaSets, the Deployment and the Prometheus Service proxy. Dry-run also reads the PodDisruptionBudget (PDB). Creating the lab requires separate permission to install its resources.

Run the commands from the repository root. Skip cloning if you already have a checkout.

```powershell
git clone https://github.com/neilmas04/KubeSentinel.git
Set-Location KubeSentinel
docker version
kind get clusters
kubectl --context kind-microservices-lab get nodes
wsl -d Ubuntu -- sh -c '~/.local/kubesentinel-4698793/go/bin/go version'
node --version
npm.cmd --version
```

### 2. Prepare the memory lab

Skip provisioning if the lab is already installed. The [lab manifest](deploy/kubesentinel/lab.yaml) creates the namespace, experiment, Prometheus, configuration and Services. The [recovery manifest](deploy/kubesentinel/recovery.yaml) adds the PDB, ServiceAccount, Role and RoleBinding. **The Role grants permission to create pod evictions in the lab namespace.** Basic observation only needs the lab manifest and existing read access.

```powershell
kubectl --context kind-microservices-lab apply -f deploy/kubesentinel/lab.yaml
kubectl --context kind-microservices-lab -n kubesentinel-lab rollout status deployment/experiment
kubectl --context kind-microservices-lab -n kubesentinel-lab rollout status deployment/prometheus
```

For the full recovery lab, review the permissions before applying the second manifest.

```powershell
kubectl --context kind-microservices-lab apply -f deploy/kubesentinel/recovery.yaml
kubectl --context kind-microservices-lab -n kubesentinel-lab get deployments,pods,pdb
```

Expect two Ready experiment replicas and one Ready Prometheus replica. Allow DNS discovery and at least two scrapes before checking live measurements.

### 3. Start the read-only dashboard

```powershell
.\deploy\kubesentinel\dashboard.ps1
```

Open [http://127.0.0.1:8765/](http://127.0.0.1:8765/). The launcher installs locked frontend dependencies on first use, builds Svelte with Vite, cross-compiles the Go server and serves the UI and API together. Keep the terminal open.

1. In **Overview** and **Live Monitoring**, check the namespace, pod UIDs, sample ages and memory limits.
2. In **Failure Predictions**, wait for 600 seconds of distinct sample history. A healthy, flat workload may never produce a forecast.
3. In **Proactive Recovery**, inspect the policy and any separately labeled CLI activity.
4. In **Recovery History** and **Research Results**, distinguish current session activity from archived runs.

Stop with Ctrl+C or use the first command below from another terminal. The second command starts an optional read-only policy evaluation session.

```powershell
.\deploy\kubesentinel\dashboard.ps1 -Stop
.\deploy\kubesentinel\dashboard.ps1 -Mode dry-run
```

Neither dashboard mode starts memory growth or authorizes eviction. See the [dashboard guide](dashboard/README.md) for build options and browser checks.

## Shop demo

A request reaches Order, which checks stock through the Inventory Service. A continuous client records individual responses so that the operator can compare customer-visible outcomes with replica availability.

```mermaid
flowchart LR
    client["Traffic client"] --> order["Order · 1 pod"]
    order --> svc["Inventory Service"]
    svc --> a["Inventory A<br/>Selected target"]
    svc --> b["Inventory B<br/>Healthy peer"]
    a -.->|After eviction| c["New Inventory pod<br/>New UID"]
    svc -.->|Once Ready| c
```

For a **fresh namespace only**, run `.\deploy\kubesentinel\shop.ps1 -Step Deploy`. It builds the Go application, loads the Docker image into Kind and creates the [shop resources](deploy/kubesentinel/shop.yaml). For an existing deployment, start here.

```powershell
.\deploy\kubesentinel\shop.ps1 -Step Prepare
.\deploy\kubesentinel\shop.ps1 -Step Status
```

Open [http://127.0.0.1:8766/](http://127.0.0.1:8766/). To generate ordinary requests, run the following in a second terminal if no traffic client is running.

```powershell
.\deploy\kubesentinel\shop.ps1 -Step Traffic -Count 1500
```

Use `.\deploy\kubesentinel\shop.ps1 -Step Stop` to disarm the demo and stop the shop observer. The Deployments remain in the cluster.

### Recorded recovery

![Scoped CLI forecast and projected memory exhaustion for the selected Inventory replica](experiments/results/phase6b/f32b836ca1724faa9970f3359f8cf371/forecast.png)

The first forecast used 61 observations spanning 600 seconds. Inventory consumed **42.97 of 64 MiB** with an estimated **353.96 seconds** to exhaustion. The third qualifying forecast passed dry-run. The controller waited for separate approval while the pod continued serving requests.

![Recovery history showing the original and replacement pod identities and verification timeline](experiments/results/phase6b/f32b836ca1724faa9970f3359f8cf371/verified-history.png)

At eviction, the working set was **48.97 MiB**. Kubernetes accepted the request with HTTP 201. Inventory briefly had one available replica. At verification the replacement used **2.37 MiB**, the original was absent and both replicas were available. Of the 19 sampled checkout requests during recovery, the peer served 13 and the replacement served six.

[Growth](experiments/results/phase6b/f32b836ca1724faa9970f3359f8cf371/growth.png) · [Dry-run decision](experiments/results/phase6b/f32b836ca1724faa9970f3359f8cf371/eligible.png) · [Eviction response](experiments/results/phase6b/f32b836ca1724faa9970f3359f8cf371/accepted.png) · [Replacement](experiments/results/phase6b/f32b836ca1724faa9970f3359f8cf371/replacement.png) · [Client records](experiments/results/phase6b/f32b836ca1724faa9970f3359f8cf371/recovery-orders.json) · [Controller log](experiments/results/phase6b/f32b836ca1724faa9970f3359f8cf371/controller.jsonl)

## Recovery policy

### How the forecast works

The lab exports its cgroup v2 working set as `memory.current − inactive_file`, along with the memory limit and CPU counters. The [collector](workdir/internal/recovery/metrics.go) checks the measurements against Kubernetes metadata. Prometheus normally scrapes every 10 seconds, the observer polls every 8 seconds and the browser refreshes about every 4 seconds. Repeated reads of one scrape do not count as new observations.

The [Ruptura saturation estimator](workdir/internal/failuremodes/saturation.go) uses the median slope across pairs of samples (Theil–Sen). It requires at least five samples spanning ten minutes, retains up to 120 points within 30 minutes and checks for slowing or cyclical growth. At least 80% of changing pairs must rise.

**Estimated time to exhaustion = (memory limit − working set) / estimated growth rate**

Quartile growth rates provide early and late estimates. Agreement measures how consistently the observations rise. A 99% agreement score does **not** mean a 99% chance of an out-of-memory (OOM) failure. A forecast assumes the trend continues.

Histories are isolated by pod and container identity, restart count and validated limit. Stale or invalid snapshots, a gap over 30 seconds by default, or a sudden release of at least 10 percentage points of capacity can restart warm-up.

### From forecast to verified recovery

| Stage | Default behavior |
| --- | --- |
| Qualify | Require three consecutive distinct forecasts with at least 90% agreement, positive remaining time at most 600 seconds and samples at most 30 seconds old. |
| Check workload | Require explicit `kubesentinel.io/recovery: stateless` opt-in, matching pod UID, ReplicaSet and Deployment ownership, a healthy peer and disruption allowance. The lab PDB requires one available replica. |
| Dry-run | Record `would_recover` with the decision reason. The standalone CLI defaults to dry-run. |
| Authorize | Require separate approval for the current UID. In the shop, the operator temporarily grants eviction permission for one pod name. Recheck the next qualifying sample and workload state. |
| Act | Submit one `policy/v1` Eviction with a UID precondition using a short-lived ServiceAccount token. Respect API denials. The default cooldown is 600 seconds. |
| Verify | Within 120 seconds check for the original's absence, a new Ready pod, healthy peer, restored availability and fresh matching telemetry. The demonstration then observes stability for another 30 seconds. |

**Run only one experiment at a time.** The lock and cooldown are local. Use the [memory lab procedure](KUBESENTINEL.md) or [shop procedure](experiments/results/phase6b/live-20261214-2143/WALKTHROUGH.md) for a supervised run. Bounded growth and one eviction require separate approvals. Never reuse a recorded UID, gate or approval.

For the lab demo, run `.\deploy\kubesentinel\demo.ps1 -Step Stop` to disarm and request release on the original target. For the shop, use the shop Stop command above. An accepted eviction cannot be cancelled. Verify the STOP marker, absence of an enabled gate, controller exit and restored replicas before another run. Stopping the dashboard alone does not stop a separate CLI.

## Experimental results

The [Phase 4 study](experiments/results/phase4/REPORT.md) compared three policies under controlled memory growth. Each row summarizes **three completed trials**. Native utilization is the last sample before OOM. Proactive utilization is measured at the decision.

| Policy | Mean memory used | OOMs | Restarts / replacements | Mean Ready | Mean verified | HTTP probes passed |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Native Kubernetes | 99.51% | 3 | 3 / 0 | 11.33 s | 21.82 s | 938/939 |
| Fixed 85% threshold | 87.06% | 0 | 0 / 3 | 11.32 s | 19.38 s | 791/791 |
| Predictive | 74.94% | 0 | 0 / 3 | 11.22 s | 22.71 s | 677/677 |

![Phase 4 measured utilization at the last native sample or proactive intervention](experiments/results/phase4/figures/04-utilization.png)

- Predictive intervention left **12.11 percentage points more headroom** on average than the threshold policy, calculated from unrounded measurements. The threshold policy had the shortest mean verification time.
- In the three native trials, the first forecast preceded OOM by **284.21 seconds** on average. Mean absolute timing error was **10.24 seconds**. Proactive runs ended before the actual exhaustion time could be observed.
- A separate healthy control passed 229/229 probes with zero interventions. The 12-attempt ledger also preserves one interrupted native run and one threshold timeout.
- The later [integrated lab demonstration](experiments/results/phase6/REPORT.md) passed 237/237 probes and verified replacement in 22.09 seconds. That run and the shop demonstration are separate from the comparison.

[Protocol](experiments/results/phase4/protocol.md) · [Trial ledger](experiments/results/phase4/trials.csv) · [Summary CSV](experiments/results/phase4/summary.csv) · [All figures](experiments/results/phase4/figures/) · [Raw evidence](experiments/results/phase4/raw/)

### Limits of the evidence

These small, single-cluster experiments cover gradual, controlled memory growth in replicated stateless workloads. Fast spikes may exhaust memory before warm-up. Sampled HTTP successes cannot establish uninterrupted availability. Replacing a pod frees memory temporarily and leaves the underlying application defect unresolved. Histories reset on restart, Prometheus storage is ephemeral, and the prototype has no distributed lock or durable cooldown. CPU is displayed for context. Automated CPU scaling and stateful recovery are outside this implementation.

## Development

### Read-only API

Use the numeric loopback address and the dashboard's port. Endpoints accept GET requests without query parameters. The browser reads cached observer state.

| Path | Contents |
| --- | --- |
| `/api/v1/health` | Server liveness, independent of cluster connectivity |
| `/api/v1/overview` | Inventory, freshness, histories, forecasts, activity, decisions and policy |
| `/api/v1/recoveries` | Session and archived recovery records |
| `/api/v1/research/summary` | Recorded comparison summaries |
| `/api/v1/research/trials` | Individual attempts, including unfinished runs |

```powershell
Invoke-RestMethod http://127.0.0.1:8765/api/v1/health
Invoke-RestMethod http://127.0.0.1:8765/api/v1/overview
```

### Source map

| Path | Responsibility |
| --- | --- |
| [Go commands](workdir/cmd/) | `kubesentinel-check`, scoped `kubesentinel` CLI, `kubesentinel-dashboard` server and `shop` application |
| [Recovery package](workdir/internal/recovery/) | Collection, prediction, profiles, controller, eviction, verification and dashboard state |
| [Failure modes](workdir/internal/failuremodes/) | Upstream estimators, including memory saturation |
| [Dashboard](dashboard/src/) | Svelte views, charts, history, research tables and frontend tests |
| [Deployment](deploy/kubesentinel/) | Kubernetes manifests, RBAC, Docker build and PowerShell launchers |
| [Experiments](experiments/) | Python runners, analysis, probes and recorded results |

### Tests and evidence checks

From the repository root with the toolchain above, run the focused checks below. Skip `npm ci` if locked dependencies are already installed. The race detector requires a Linux C compiler.

```powershell
npm.cmd --prefix dashboard ci
npm.cmd --prefix dashboard test
npm.cmd --prefix dashboard run build
wsl -d Ubuntu -- sh -c 'cd workdir && export PATH=$HOME/.local/kubesentinel-4698793/go/bin:/usr/bin:/bin && go test -race ./internal/recovery ./cmd/kubesentinel-dashboard && go vet ./internal/recovery ./cmd/kubesentinel ./cmd/kubesentinel-dashboard'
wsl -d Ubuntu -- sh -c 'cd workdir && ~/.local/kubesentinel-4698793/go/bin/go test -tags shop ./internal/recovery ./cmd/kubesentinel-dashboard ./cmd/shop'
wsl -d Ubuntu -- sha256sum --quiet -c experiments/results/phase4/final-sha256.txt
```

### Troubleshooting

| Symptom | What to check |
| --- | --- |
| Dashboard opens but metrics are missing | Check Docker, the explicit context, pod readiness, Service proxy access and Prometheus discovery. One invalid container can invalidate the combined snapshot. |
| No forecast after startup | Check the history span, sample freshness, limit and trend. A restart or memory release can reset history. |
| Forecasts disagree | Compare the CLI and observer start times, sample timestamps and target UIDs. Only the scoped CLI evaluates a live action. |
| Dashboard fails to build | Check the WSL Go path and offline cache. Use `dashboard.ps1 -Install` to reinstall locked frontend dependencies. |
| Recovery remains blocked | Read the decision reason, check the peer and PDB, and confirm the current UID. Leave the gate closed if any prerequisite fails. |

### Further reading and attribution

[Observation study](experiments/results/phase2/README.md) · [Guarded eviction](experiments/results/phase3/README.md) · [Dashboard integration](experiments/results/phase5/REPORT.md) · [Technical walkthrough](experiments/results/phase6/WALKTHROUGH.md) · [Shop baseline](experiments/results/phase6b/REPORT.md)

KubeSentinel builds on [Ruptura](README-Ruptura.md) 8.9.0 at commit `4698793118610ae7e98844f6e69982c63a576cda`. The upstream Go module name and saturation estimator are retained. The [upstream architecture](ARCHITECTURE.md), Helm charts, operators, original UI and benchmarks describe the broader Ruptura project. The KubeSentinel launchers use the components listed above.

The repository includes the [Apache License 2.0](LICENSE), [Go module license](workdir/LICENSE) and [IBM Plex Mono font license](dashboard/IBM-Plex-Mono-LICENSE.txt).
