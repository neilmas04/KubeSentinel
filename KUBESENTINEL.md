# KubeSentinel | Live demonstration

KubeSentinel observes one explicitly opted-in stateless Deployment, forecasts memory exhaustion and verifies a separately authorized Kubernetes eviction. This project builds on [Apache-2.0 Ruptura](LICENSE). The original upstream README, licenses and notices remain intact.

The [dashboard](dashboard/README.md) reads Prometheus and Kubernetes through the existing Go client. The separate scoped CLI owns the actual recovery decisions. A local read-only feed carries the latest demonstration's target forecast and up to 32 decisions. Only the operator can create the authorization file. Docker, Windows kubectl, the existing kind-microservices-lab, kubesentinel-lab manifests and RBAC, Node/npm, Python 3.12 and the provisioned WSL Ubuntu Go 1.26 toolchain are required. See the dashboard guide for installation paths. No additional cluster permissions are installed.

## A · Full live option

Allow about 25 minutes. In Windows PowerShell from the repository root, start about 22–25 minutes before the professor arrives. Have the approving operator available near the end. Never leave a ramp running unattended.

```powershell
Set-Location D:\KubeSentinel
.\deploy\kubesentinel\demo.ps1 -Step Prepare
```

Open http://127.0.0.1:8765/. Wait for both dashboard histories to span 600 seconds. Recheck the pod names and UIDs in Live Monitoring. Select a target with a working set at most 17 MiB and adequate total cgroup headroom, leaving the other healthy. Both must be below 20 MiB. If either check fails, wait for healthy idle baselines or use option B. Never reuse a past pod UID. Prepare does not start growth. Use one dashboard and one controller. The dashboard and scoped CLI start separate histories. A pre-warmed observer does not shorten CLI warm-up.

Only after explicit approval for a single bounded growth demonstration, in terminal A run

```powershell
$uid=Read-Host 'Approved target pod UID'
.\deploy\kubesentinel\demo.ps1 -Step Grow -TargetUid $uid
```

This starts a single disarmed scoped controller and the approved ALRM ramp (60 KiB/s, 64 MiB, automatic release before 95% total memory). No trial shortcut is used. Watch Live Monitoring, Failure Predictions and Proactive Recovery. Allow another ten minutes of measurements plus three qualifying forecasts. The dashboard observer may disagree with the CLI because their windows differ. Only the scoped CLI decides eligibility. An informational long-range forecast on an idle pod is an extrapolation, not proof of imminent failure.

Wait for the CLI's **would_recover** for this exact UID. Obtain separate explicit approval for one policy/v1 eviction. To avoid exceeding the bounded window, the operator may give approval in advance conditional on a fresh successful dry-run. Never open the gate before that decision. Only after approval, in terminal B at the same root run

```powershell
$uid=Read-Host 'Approved target pod UID'
.\deploy\kubesentinel\demo.ps1 -Step Authorize -TargetUid $uid
```

The next qualifying observation must pass normal preflight and UID checks. Show the eviction response, replacement Ready time, validation and 30 seconds of stable health. Check Recovery History and the unique run folder under [Phase 6](experiments/results/phase6/). Verify STOP, an absent enabled file, no remaining CLI and 2/2 available. The Phase 4 STOP file stays untouched.

If approval is withheld, metrics go stale or the demonstration must end, run in terminal B

```powershell
.\deploy\kubesentinel\demo.ps1 -Step Stop
kubectl --context kind-microservices-lab -n kubesentinel-lab get deployment,pods,pdb
```

Stop requests release on the unchanged original. An accepted eviction cannot be cancelled. If the runner was forcibly terminated, disarm with Stop, inspect current.json and the pod/container IDs, and send USR2 only to that same original if growth remains. Never signal a replacement. Do not retry until both replicas and fresh telemetry have recovered. If the 95% cap releases early, preserve the attempt. Do not increase the cap. For a stale dashboard build stop it and rerun Prepare. For missing telemetry check Docker, Kind, DNS, Prometheus and the explicit context.

## B · Short classroom option

Run `.\deploy\kubesentinel\dashboard.ps1` from the root. Open Overview and Live Monitoring for live health. Open Recovery History for the labeled recorded action. Show the [measured CLI forecast](experiments/results/phase6/63377268cfa146d79637b38985786559/screenshots/eligible-predictions.png), [verified timeline](experiments/results/phase6/63377268cfa146d79637b38985786559/screenshots/action.png) and [Phase 6 results](experiments/results/phase6/REPORT.md). Compare the [frozen Phase 4 results](experiments/results/phase4/REPORT.md) on Research Results. Allow two to four minutes. This path needs no signal, gate or eviction. The historical screenshots are recordings, never current predictions.

To close the read-only observer use `.\deploy\kubesentinel\dashboard.ps1 -Stop`. The dashboard also supports dry-run policy evaluation without mutation. Histories reset on restart. A replacement restores capacity but does not fix a leak in application code. The classroom workflow is local and has no distributed lock or durable cooldown.
