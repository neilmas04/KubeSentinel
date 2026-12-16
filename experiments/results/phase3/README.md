# Phase 3 | Proactive recovery in the Kind lab

## Measured run on 14 December 2026 IST

Action `f8bd0668bd4c92a6` used the scoped ServiceAccount in the gated launcher. Times below are UTC on 13 December. The [complete log](live.jsonl) contains all distinct samples and decisions. [Recovery events](recovery.jsonl) are the original five decision lines extracted from that log.

| Time | Observation |
| --- | --- |
| 19:11:52–19:14:57 | Initial ramp and manual release. Working set fell from 20,570,112 to 12,181,504 bytes, triggering a live memory_release history reset at 19:15:00.961. |
| 19:15:08.838 | Sustained ramp started on nxf6s. The other pod remained untouched. |
| 19:25:01.204 | First qualifying forecast after ten minutes of fresh history. |
| 19:25:25.229 | Third distinct prediction passed all checks. Dry-run reported would_recover. Both original UIDs remained Ready. |
| 19:25:57.222 | After operator authorization for nxf6s, prediction six triggered automatic eviction. The sample was 6.26s old. |
| 19:25:57.250 | API accepted policy/v1 Eviction (HTTP 201). Kubernetes reported replacement creation at 19:25:57. |
| 19:26:08 | Replacement Ready, about 10.8 seconds after initiation. |
| 19:26:20.264 | Replacement scrape measured 12,107,776 bytes (18.04% of 64 MiB). |
| 19:26:29.279 | Original absent, unchanged peer, fresh replacement telemetry and 2/2 available verified in 32.057s. |

The 19:25:50.961 observation measured 42,692,608 bytes (63.62%). Ruptura returned a warning at 512.145s ETA with bounds 508.136–517.272s and slope agreement 1.0. The elapsed-time-adjusted ETA was 505.883s at submission. This is a forecast. Actual time to OOM was not measured.

| Pod | UID |
| --- | --- |
| experiment-7f96f67444-nxf6s | 1bf25849-2829-40fd-9623-e6eaf001cdad |
| experiment-7f96f67444-ghfxw | 931a8205-2249-47f0-bd55-bbb562097f92 |
| experiment-7f96f67444-pg7rj (control) | 5ea31036-6919-4888-a82e-b7714f6f7341 |

[Probe records](probe.jsonl) span 19:24:11–19:27:05. All 155 HTTP requests succeeded, including 28 started during verification. Ten cycles recorded 1/2 available and 145 recorded 2/2. The control remained present in all 155 cycles. Sampling cannot exclude failures between probes. All observed container restart counts were zero. No OOMKilled status or OOMKilling event was observed. One sample recorded the original container's termination reason as Error at its eviction grace deadline (19:26:27). The probe did not capture its exit code. This run demonstrates replacement, not graceful shutdown or permanent remediation.

[Focused tests](tests.txt) passed, including the Phase 2 archived replay and deterministic mode and rejection tests. Go vet and Linux and Windows builds passed. The active process exited and the gate was cleared.

## Reproduction

Use PowerShell from `D:\KubeSentinel` with the Phase 1 Ubuntu Go installation. Keep the existing Prometheus and experiment in `kubesentinel-lab`. These commands build the Windows executable so the scoped client can reach Kind's Windows loopback endpoint. The Go module and upstream Ruptura estimator are unchanged.

```powershell
$lab=@("--context","kind-microservices-lab","-n","kubesentinel-lab")
kubectl @lab apply -f deploy/kubesentinel/lab.yaml
kubectl @lab apply -f deploy/kubesentinel/recovery.yaml
kubectl @lab rollout status deployment/experiment
kubectl @lab get pods,pdb
wsl -d Ubuntu -- sh -c 'cd workdir && export GOPROXY=off && ~/.local/kubesentinel-4698793/go/bin/go test -count=1 -v ./internal/recovery ./cmd/kubesentinel && ~/.local/kubesentinel-4698793/go/bin/go vet ./internal/recovery ./cmd/kubesentinel'
wsl -d Ubuntu -- sh -c 'cd workdir && GOPROXY=off GOOS=windows GOARCH=amd64 ~/.local/kubesentinel-4698793/go/bin/go build -o /tmp/kubesentinel-phase3.exe ./cmd/kubesentinel'
Copy-Item -LiteralPath '\\wsl.localhost\Ubuntu\tmp\kubesentinel-phase3.exe' -Destination "$env:TEMP\kubesentinel-phase3.exe"
.\deploy\kubesentinel\run.ps1 -Once
```

Wait for two fresh snapshots from distinct Ready replicas and a PDB allowing one disruption. Use one mode at a time. The launcher requests a 30-minute ServiceAccount token and passes it through stdin with the public CA and endpoint. It defaults to a 20-minute run. It never writes the token to the evidence. The operator needs permission to request that token. The controller needs only the Role in recovery.yaml.

```powershell
# Prediction only
.\deploy\kubesentinel\run.ps1 -Mode observe
# Policy and validation without mutation (default)
.\deploy\kubesentinel\run.ps1
# Recovery disabled
.\deploy\kubesentinel\run.ps1 -Disabled
# Gated active run. Use a new absent path for each run.
$gate=Join-Path $env:TEMP "ks-$([guid]::NewGuid()).enable"
$gate
.\deploy\kubesentinel\run.ps1 -Mode active -EnableFile $gate -Samples
```

The active launcher holds a local mutex. The controller requires a successful dry-run decision and a subsequent distinct qualifying observation before it can submit an eviction. While the gate is absent it stays in dry-run. Use a second PowerShell terminal for the following operator commands. Select one pod with low baseline usage (about 11–12 MiB) and keep the other untouched.

```powershell
$lab=@("--context","kind-microservices-lab","-n","kubesentinel-lab")
kubectl @lab get pods -l app=experiment -o wide
$pod=Read-Host "Exact target pod name"
$uid=kubectl @lab get pod $pod -o jsonpath='{.metadata.uid}'
$gate=Read-Host "New gate path printed by the launcher"
kubectl @lab exec $pod -- /bin/sh -c 'kill -USR1 1'
```

For the release check, wait for an increase of at least 7 MiB (about three minutes), send USR2 as below, wait for `history_reset=memory_release`, then send USR1 again. The sustained run needs ten minutes of fresh history and three qualifying predictions. The 46 KiB/s setting maps and touches 184 KiB every four seconds. Independent release limits are 780 seconds, 32 MiB allocated, or before the next allocation reaches 70% of the cgroup limit. If any safety check fails, leave the gate absent and stop the ramp while the original pod is still running.

```powershell
# Stop growth on the original replica
kubectl @lab exec $pod -- /bin/sh -c 'kill -USR2 1'
```

Around minute nine of sustained growth, run the probe in a third PowerShell terminal. It samples HTTP through the headless Service from the lab Prometheus container using wget, then reads pod and Deployment status. It uses the operator's kubectl access, independently of the controller. Probe timestamps mark the start of each sampling cycle. The status reads follow the request and are not atomic.

```powershell
.\experiments\results\phase3\probe.ps1 -OutputFile "$env:TEMP\ks-probe-$([guid]::NewGuid()).jsonl" -Seconds 180
```

After a real `would_recover` for the selected UID, check that the original two UIDs are still Ready and the PDB allows disruption. To authorize that UID only, run the following in the second terminal. Emptying the file disables submission before the final check. An accepted eviction cannot be cancelled.

```powershell
kubectl @lab get pods -l app=experiment -o custom-columns=NAME:.metadata.name,UID:.metadata.uid,READY:.status.containerStatuses[0].ready
kubectl @lab get pdb experiment
Set-Content -LiteralPath $gate -Value $uid -Encoding ascii
```

After the terminal result or to disarm early, run

```powershell
Clear-Content -LiteralPath $gate
kubectl @lab get deployment experiment
kubectl @lab get pods -l app=experiment
```

## Policy and boundaries

The defaults are `-window 10m -confidence 0.90 -consecutive 3 -fresh 30s -cooldown 10m -verify-timeout 2m -min-remaining 1`. These are experimental thresholds. Remaining ETA subtracts metric age. Confidence measures rising-pair agreement. The app never acts on utilization alone. For custom thresholds, add the corresponding arguments to the launcher's $flags array.

Each attempt rechecks deployment opt-in, ReplicaSet ownership, stable desired capacity, Ready peers, the PDB, exact pod and container identity, restarts, limit and latest scrape. An intervening scrape defers action until requalified. Only policy/v1 Eviction with a UID precondition is submitted. HTTP errors including 403, 404, 409 and 429 fail closed. No deletion fallback exists.

The CLI exits after one accepted and verified operation, rejection, unknown outcome or timeout. The slot and cooldown are in memory. Run one launcher on this workstation. There is no cross-host coordination or durable cooldown. A new process must rebuild its full forecast history. Replacement verification checks the old UID leaving the experiment pod list, a new Ready UID from the same ReplicaSet, unchanged peer identities, restored Deployment capacity and fresh telemetry. A pod replacement cannot repair an application leak.
