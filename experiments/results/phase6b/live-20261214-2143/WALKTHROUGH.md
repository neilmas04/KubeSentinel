# KubeSentinel | Five-minute walkthrough

**0:00–1:00 · Show checkout.** Open Overview and show both Ready Inventory pods. Each test client sends a real POST to Order through its Kubernetes Service. Order calls Inventory over Service DNS. The response names the Inventory replica that checked stock. This is an in-memory shop without payments or stock reservations. The counter on screen counts requests processed by Order. Client logs also catch requests that never receive a valid response.

**1:00–2:00 · Show the input.** On Live Monitoring, select the approved replica and compare it with its peer. Every ten seconds Prometheus scrapes the container working set, calculated from cgroup memory minus inactive file cache. The system verifies the limit against Kubernetes. The pod UID, container ID, restart count and limit keep histories separate. A replacement starts fresh. One controlled process can touch 240 KiB every four seconds. The estimator sees only the resulting measurements.

**2:00–3:00 · Explain the forecast.** In Failure Predictions, point out the scoped CLI and the independent dashboard observer. The CLI starts a fresh history. Ruptura's saturation estimator needs at least five different samples spanning ten minutes. It estimates the trend using the median slope across pairs of observations, called the Theil–Sen estimator. It checks for sustained growth, slowing growth and repeating cycles. At least 80% of changing pairs must rise. Dividing unused capacity by the estimated growth rate gives time to exhaustion if that trend continues. Quartile slopes give the early and late estimates. Agreement measures trend consistency, not the probability of an OOM.

**3:00–4:00 · Explain the decision.** Show the CLI's dry-run in Proactive Recovery. The predictive policy requires three distinct qualifying forecasts, at least 90% agreement, positive remaining time within 600 seconds and data no older than 30 seconds. The controller checks ownership, stateless opt-in, disruption allowance and a healthy peer. A successful dry-run does not evict anything. Separate operator approval temporarily allows one pod name in the namespace Role and opens a UID gate. The CLI rechecks the next qualifying sample.

**4:00–5:00 · Follow the Kubernetes API.** The CLI authenticates with a short-lived ServiceAccount token over TLS. It sends a policy/v1 Eviction object to the pod's eviction subresource with the original UID as a precondition. Kubernetes can deny disruption. If accepted, the ReplicaSet creates a new pod. Compare the old and new UIDs, verify the original is gone, and show the peer stayed healthy. Distinguish time to Ready from time to verified recovery, which also needs full replica availability and fresh matching telemetry. Finish with the actual client counts during that interval, including failures. If no requests were sampled, availability is unknown.

## Repeat from PowerShell

Run each terminal from D:\KubeSentinel. Start at least 25 minutes early for a cold observer. For a five-minute presentation, start the approved ramp about eight minutes before presenting once the observer is warm. Timing varies. If an event has not happened, show the actual state and wait.

Terminal A

```powershell
Set-Location D:\KubeSentinel
.\deploy\kubesentinel\shop.ps1 -Step Prepare
.\deploy\kubesentinel\shop.ps1 -Step Status
```

Terminal B, only if no traffic client is running

```powershell
Set-Location D:\KubeSentinel
.\deploy\kubesentinel\shop.ps1 -Step Traffic -Count 1500
```

Terminal A, after both spans reach 600 seconds and only with approval for one current UID

```powershell
.\deploy\kubesentinel\shop.ps1 -Step Status
$target = Read-Host 'Approved current Inventory UID for growth'
.\deploy\kubesentinel\shop.ps1 -Step Grow -TargetUid $target
```

Terminal C, check for a live matching would_recover and obtain separate approval before running Authorize

```powershell
Set-Location D:\KubeSentinel
.\deploy\kubesentinel\shop.ps1 -Step Status
$target = Read-Host 'Separately authorized UID for this eviction'
.\deploy\kubesentinel\shop.ps1 -Step Authorize -TargetUid $target
```

After the operator finishes its post-check, inspect the actual records. Use Ctrl+C in the traffic terminal if it is still running. The Python Stop operation disarms the shop and leaves the observer open. For emergency stop use that same operation and wait for release. The PowerShell Stop wrapper also closes the dashboard.

```powershell
$root = '.\experiments\results\phase6b'
$feed = Get-Content "$root\current.json" -Raw | ConvertFrom-Json
$run = Join-Path $root $feed.run
Get-Content "$run\run.json","$run\final.json"
$python = "$HOME\.cache\codex-runtimes\codex-primary-runtime\dependencies\python\python.exe"
& $python -B experiments/phase6b.py Stop
.\deploy\kubesentinel\shop.ps1 -Step Status
```
