# Phase 6B | Can checkout keep working when an Inventory replica is at risk?

14 December 2026 · Kind `microservices-lab` · namespace `kubesentinel-demo`

**Live baseline verified.** Order accepted 31 requests and reported zero failures. The first was a manual connectivity check. The two saved client runs account for the other 30. Both Inventory replicas handled real traffic. No growth, eviction, replacement or measurement during recovery was performed in Phase 6B. Those steps require separate approvals. Phase 4 remains the frozen comparative study.

[Overview](overview.png) · [Live monitoring](monitoring.png) · [Warm-up](warmup.png) · [Predictions](predictions.png) · [Recovery](recovery.png) · [API snapshot](overview.json)

## Architecture

```mermaid
flowchart LR
  subgraph demo["kubesentinel-demo"]
    P["Prometheus pod"] -->|"wget probe · POST /orders"| O["order:8000 · ClusterIP"]
    O --> A["Order · 1 pod"]
    A -->|"GET /inventory"| S["inventory:8000 · ClusterIP"]
    S --> I1["Inventory A · 64 MiB"]
    S --> I2["Inventory B · 64 MiB"]
    P -. "scrape via headless DNS" .-> A
    P -. "scrape" .-> I1
    P -. "scrape" .-> I2
  end
  P -->|"validated samples"| D["Go observer + Svelte · 8766"]
  P -->|"Inventory only"| C["Scoped Go CLI · separate estimator"]
  K["Kubernetes API"] -->|"identity and health"| D
  C -->|"typed decision feed"| D
  H["Operator · separate authorizations"] -->|"bounded local signal for one UID"| I1
  H -->|"named Role grant and UID file"| C
  C -->|"policy/v1 eviction with UID precondition"| K
  K -->|"PDB and Deployment"| R["Replacement · verify Ready and fresh metrics"]
  F["Phase 4 archive"] -->|"Research Results only"| D
```

A and B illustrate interchangeable replicas. The operator chooses a current UID. A replacement in the diagram describes the planned path.

## Professor-facing walkthrough

Allow about 25 minutes for a full run. Use Windows PowerShell at the repository root in each terminal. This workstation needs Docker Desktop Linux, Kind, kubectl, an authenticated host context, Node/npm, Python 3.11+ and the existing Ubuntu WSL Go installation and offline cache. The host operator needs permission to read the cluster, exec into demo pods, request the scoped token and update the demo Role. Neither application mounts a Kubernetes token. Do not run alongside another experiment.

**1. Start the observer.** The namespace already exists on this workstation. Only on a fresh cluster with no demo namespace, first run `.\deploy\kubesentinel\shop.ps1 -Step Deploy`. That command builds the local image, loads it into this Kind cluster, creates the [manifest](../../../deploy/kubesentinel/shop.yaml) and waits for readiness. It refuses to overwrite an existing namespace.

```powershell
Set-Location D:\KubeSentinel
.\deploy\kubesentinel\shop.ps1 -Step Prepare
.\deploy\kubesentinel\shop.ps1 -Step Status
```

Open [the shop dashboard](http://127.0.0.1:8766/). The original lab remains separate on 8765. Prepare reuses an existing observer. After a code change use Stop then Prepare to rebuild. A restart resets observation history.

**2. Show a real checkout.** In a second terminal run the traffic command. It prints the evidence directory and cumulative client counts. It pauses one second between completed probes. A separate sampler in Grow records its own requests about every three seconds and continues through verification.

```powershell
Set-Location D:\KubeSentinel
.\deploy\kubesentinel\shop.ps1 -Step Traffic -Count 1500
```

In the first terminal inspect the response and compare the returned Inventory UID with Live Monitoring.

```powershell
$orders = Get-ChildItem .\experiments\results\phase6b\orders-* -Directory |
    Sort-Object CreationTime -Descending | Select-Object -First 1
Get-Content "$($orders.FullName)\http.jsonl" -Tail 1 | ConvertFrom-Json | ConvertTo-Json -Depth 6
.\deploy\kubesentinel\shop.ps1 -Step Status
```

Explain that the HTTP response came through two ClusterIP Services. Show Ready counts, per-process accepted and failed orders, then select each Inventory pod to compare its UID, container ID, working set and limit. Use Failure Predictions to explain warm-up. Wait for **both** Status spans to reach 600 seconds. Each identity needs at least five distinct fresh observations. A gap or release can reset the estimator. An idle extrapolation alone does not authorize action.

**3. Only after explicit approval for growth on one current Inventory UID**, run the following in the first terminal. Leave it open. Never paste a historical UID from a report.

```powershell
$target = Read-Host 'Approved Inventory UID for growth'
.\deploy\kubesentinel\shop.ps1 -Step Grow -TargetUid $target
```

The operator checks both STOP safeguards from the lab, its own STOP, the shared controller mutex, opt-in, PDB, two Ready pods, identities, fresh telemetry, baseline headroom and a successful order. It starts a scoped CLI with a closed gate. The CLI begins an independent ten-minute observation window. Compare the target with its peer. On Failure Predictions show the **scoped CLI** estimate and agreement. The observer has a longer history and can disagree.

**4. Wait for eligibility.** On Proactive Recovery find the current run and its `would_recover` decision. The existing policy requires three distinct qualifying forecasts, positive remaining ETA at most 600 seconds, at least 90% trend agreement, samples no older than 30 seconds, a healthy peer and fresh safety checks. A green service alone is insufficient. No forecast or a stopped ramp means no action.

**5. Only after separate approval for one eviction of the same UID**, use a third terminal. Check Status again immediately before Authorize.

```powershell
Set-Location D:\KubeSentinel
.\deploy\kubesentinel\shop.ps1 -Step Status
$target = Read-Host 'Separately approved Inventory UID for eviction'
.\deploy\kubesentinel\shop.ps1 -Step Authorize -TargetUid $target
```

The operator checks the live heartbeat, identity, growth log, dry-run and current forecast. It temporarily adds a single named pod to the namespace Role for eviction and creates a run-specific UID gate. The scoped CLI rechecks a subsequent forecast, owners, stateless opt-in, peer, budget and UID before submitting an eviction. The operator removes the grant after acceptance or during cleanup. The dashboard cannot initiate either operation. If permission arrives too late, stop and obtain fresh approval for another run.

**6. Verify the outcome.** On Recovery History compare the original and replacement names and UIDs. Wait for `recovery_verified` and the operator's 30-second post-check. Acceptance alone does not prove recovery. Verify original absence, unchanged peer, replacement Ready, fresh memory, two available replicas and the final outcome.

```powershell
$root = '.\experiments\results\phase6b'
$feed = Get-Content "$root\current.json" -Raw | ConvertFrom-Json
$run = Join-Path $root $feed.run
Get-Content "$run\run.json" -Raw
Get-Content "$run\final.json" -Raw
Get-Content "$run\http.jsonl" | ConvertFrom-Json | Group-Object ok
```

`orders_ok` and `orders_failed` cover the operator's own probes. For accepted and verified actions, `recovery_ok` and `recovery_failed` count probes **started** from initiation through verification. Divide successes by the sum only if at least one probe began in the interval. Zero samples mean unknown availability. The dashboard counts all requests handled by the current Order process, including traffic from other terminals.

**7. Stop safely.** In a free terminal run

```powershell
Set-Location D:\KubeSentinel
.\deploy\kubesentinel\shop.ps1 -Step Stop
```

Stop writes the demo STOP, clears gates, removes the temporary Role grant and closes the shop observer. Traffic exits on the next loop or Ctrl+C. The foreground operator requests release only for the matching original container. Wait for its terminal to finish. An accepted eviction cannot be reversed. If the operator was forcibly killed, confirm the bounded ramp has ended before reuse. Idle Deployments remain available. For full teardown **only after stopping, checking the namespace contains exclusively the disposable demo, and intentionally choosing to remove its ephemeral data**, use

```powershell
kubectl --context kind-microservices-lab -n kubesentinel-demo get all,pdb,role,rolebinding
kubectl --context kind-microservices-lab delete namespace kubesentinel-demo
```

The manifest includes the entire demo namespace. Deletion removes its contents. Local evidence remains. The original lab is outside this manifest.

## How the code works

- [Go services](../../../workdir/cmd/shop/main_linux.go) use one static binary with two roles. Order accepts a single-unit ceramic mug checkout, looks up stock over DNS with a two-second timeout, validates the answer and returns HTTP 201 with an order ID and upstream identity or HTTP 503. Closing upstream connections allows Kubernetes to distribute subsequent calls. Inventory serves a fixed in-memory catalog entry. There is no stock reservation, persistence or payment processing.
- Both expose `/healthz`, `/readyz` and `/metrics`. Readiness checks the local server. Only an actual checkout tests the dependency. The lab's cgroup v2 convention is preserved. Working set equals memory.current minus inactive_file, the limit comes from memory.max and CPU seconds from usage_usec. Ten-second scrapes use separate headless DNS records for individual pod addresses.
- Only Inventory listens for local ramp signals. The exec helper checks the downward API UID. No HTTP route starts growth. The process touches 240 KiB of anonymous pages every four seconds, capped at 195 blocks, 790 seconds and a pre-allocation check below 90% of total cgroup memory. Stop releases mappings. These bounds reduce risk but cannot guarantee against OOM from other pressure. Restart always starts idle.
- Build tag `shop` selects the fixed demo namespace, Inventory workload, phase6b feed and port 8766. The default build keeps the lab. Existing identity partitioning includes pod UID, container ID, restart count and limit. Order counters are matched to the running pod and scrape time on a display-only path. The shop CLI rejects comparison shortcuts and non-default recovery settings. Ruptura's estimator, recovery policy, verification and original attribution are unchanged.

## Validation and evidence

| Check | Outcome |
|---|---|
| Preflight | The lab dashboard was running. The most recent Phase 6 feed was interrupted, STOP files were present, no active runner was detected, and the two original pods were Ready. The same pod names and restart counts persisted. |
| Deployment | [Live pods and PDB](pods.txt) showed the two Inventory replicas on different workers, one Order replica, Prometheus and one permitted disruption. Final YAML passed server dry-run. |
| Checkout | [First batch](orders-f7bb2ce938e5426b93dfc86aa9d265d9/http.jsonl) passed 25/25 and [second batch](orders-ff5da66a37b0416792962fee0b212065/http.jsonl) passed 5/5. The logs identify hx8mc on 9 responses and l6tn7 on 21. [Warm-up snapshot](warmup.json) recorded 31 accepted and zero failed including the initial smoke check. |
| Memory | The [scoped dry-run](scoped.jsonl) independently read 4,485,120 and 9,469,952 bytes against 67,108,864 bytes on both pods. This supports the 64 MiB limit for the observed baseline. |
| Access | [Kubernetes authorization checks](rbac.txt) denied eviction for every demo pod under the idle ServiceAccount. No ClusterRole or cluster-wide binding was added. The scoped token passes through stdin. |
| Backend | [Go race tests](go-tests.txt) passed on both profiles including order routing, failure counters, matching, policy, UID checks, verification and dashboard feed tests. Vet passed for both profiles. The unchanged failuremodes tests, original Windows command builds and both shop Windows builds passed. |
| Operator | [Eight offline tests](operator-tests.txt) passed, including grant scope, stale and mismatched gates, ended growth, interval counts and traffic stop. Stop, Prepare, Status and Traffic were exercised. Initial deployment used the corresponding build, load and create commands directly. |
| UI | [Nine Vitest tests](frontend-tests.txt), production build and [Chrome checks](browser-tests.txt) passed across six pages. The browser checked both identities, the displayed counters, mobile width, separation of research and denial of POST to overview. |
| Preservation | The Phase 4 final manifest matched all 114 entries before and after. No Phase 4 analysis or runner was invoked. The new Python operator imports only generic file, time and assertion helpers from phase4.py. |

### What the live predictions mean

The [ten-minute snapshot](overview.json) contains 61 distinct samples over 600 seconds for each Inventory pod. hx8mc used 6,901,760 bytes and the observer estimated 16,481.78 seconds remaining with 96.83% rising-pair agreement. l6tn7 used 12,673,024 bytes and the estimate was 8,736.64 seconds with 90.48% agreement. Both extrapolations were informational and outside the 600-second action window. No controlled ramp was running. These projections do not demonstrate imminent failure. For a short classroom session, use [this screen](predictions.png) to explain why the controller should leave healthy replicas alone.

### Limitations

This is a single-cluster classroom demonstration. A fixed product and quantity keep the request path reproducible. App counters reset with the Order process and exclude failures before the request reaches it. Client logs include exec and transport errors. Sampling can miss short outages. One Order replica has no redundancy. The Inventory PDB covers voluntary disruptions and does not guarantee availability. The acceptance rate above covers healthy operation only. No claim of successful shop recovery, forecast accuracy or uninterrupted checkout during eviction follows from it.

The live grant path, bounded ramp and post-eviction verification still require an approved run. A workstation crash can interrupt cleanup. Use Stop, inspect the Role, original pod logs and service readiness before another run. Locking is local to this Windows session. Access to host kubectl is privileged. The observer uses only reads, and the scoped CLI cannot edit Roles. History is in memory and the Prometheus volume is ephemeral. The lab-specific check command remains fixed to the original experiment. Phase 3 history and Phase 4 comparisons retain their original attribution and labels.

## Exact file inventory

Paths below are relative to the repository root. The checkout already contained untracked project files. The lists distinguish the changes for this phase.

**Added**

```text
deploy/kubesentinel/shop.ps1
deploy/kubesentinel/shop.yaml
deploy/kubesentinel/shop/.gitignore
deploy/kubesentinel/shop/Dockerfile
workdir/cmd/shop/main_linux.go
workdir/cmd/shop/main_linux_test.go
workdir/internal/recovery/lab_profile.go
workdir/internal/recovery/shop_profile.go
workdir/internal/recovery/order.go
workdir/internal/recovery/order_test.go
experiments/phase6b.py
experiments/test_phase6b.py
dashboard/shop-test.cjs
```

**Modified**

```text
PROJECT_CONTEXT.md
dashboard/.gitignore
dashboard/src/App.svelte
dashboard/src/History.svelte
dashboard/src/archive.test.js
dashboard/src/style.css
workdir/cmd/kubesentinel/main.go
workdir/cmd/kubesentinel-dashboard/api.go
workdir/cmd/kubesentinel-dashboard/main.go
workdir/cmd/kubesentinel-dashboard/demo.go
workdir/cmd/kubesentinel-dashboard/demo_test.go
workdir/internal/recovery/actions.go
workdir/internal/recovery/actions_test.go
workdir/internal/recovery/controller_test.go
workdir/internal/recovery/dashboard.go
workdir/internal/recovery/metrics.go
workdir/internal/recovery/metrics_test.go
```

**Generated local files** include the ignored Linux image input `deploy/kubesentinel/shop/shop`, Windows executables `dashboard/shop-server.exe` and `dashboard/shop-cli.exe`, runtime log `dashboard/shop.log` and the ignored Vite build below. Dependency caches are excluded.

```text
dashboard/shop-dist/index.html
dashboard/shop-dist/assets/ibm-plex-mono-latin-400-normal-CvHOgSBP.woff
dashboard/shop-dist/assets/ibm-plex-mono-latin-400-normal-DMJ8VG8y.woff2
dashboard/shop-dist/assets/index-B0b4aJoB.css
dashboard/shop-dist/assets/index-BgltnNjS.js
```

**New evidence and documentation under `experiments/results/phase6b/`**

```text
REPORT.md
STOP
browser-tests.txt
frontend-tests.txt
go-tests.txt
monitoring.png
operator-tests.txt
orders-f7bb2ce938e5426b93dfc86aa9d265d9/http.jsonl
orders-ff5da66a37b0416792962fee0b212065/http.jsonl
overview.json
overview.png
pods.txt
predictions.png
rbac.txt
recovery.png
scoped.jsonl
warmup.json
warmup.png
```
