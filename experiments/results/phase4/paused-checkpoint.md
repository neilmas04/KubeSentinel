# Phase 4 paused safely | 14 December 2026, 02:11 IST

Do not auto-resume. The user's shutdown request interrupted the second native run. No next trial was launched. The STOP file remains in place. No Phase 5 work has begun.

## Saved runs in execution order

Each link is the individual directory under `experiments/results/phase4/raw/`. IDs and raw timestamps use UTC.

| Trial ID | Approach and outcome | HTTP success |
| --- | --- | ---: |
| [20261213T193836Z-N-dbbbd1](raw/20261213T193836Z-N-dbbbd1/) | Healthy active control completed, no intervention, 2/2 throughout | 229/229 |
| [20261213T194959Z-C-0ef8e2](raw/20261213T194959Z-C-0ef8e2/) | Predictive completed, evicted at 74.81%, Ready 11.09s, verified 26.04s | 226/226 |
| [20261213T200113Z-A-ce8db4](raw/20261213T200113Z-A-ce8db4/) | Native completed, OOMKilled, same pod restarted once, Ready 11.00s, verified 26.16s | 318/318 |
| [20261213T201703Z-B-2b85cd](raw/20261213T201703Z-B-2b85cd/) | Threshold completed, evicted at 87.23%, Ready 11.18s, verified 22.04s | 267/267 |
| [20261213T203020Z-A-fd84b5](raw/20261213T203020Z-A-fd84b5/) | Interrupted before OOM, no eviction or restart. Last recorded working set 49,242,112 bytes. | 202/202 |

The last forecast still estimated about 288 seconds to exhaustion. The runner chains trials without pausing, so STOP was used to protect the no-next-trial boundary. The raw trial.json retains its generic abort code. [interruption.json](raw/20261213T203020Z-A-fd84b5/interruption.json) records the operator stop, release log and shutdown health check. No actual failure time exists for this attempt. Exclude it from completed-trial performance and accuracy calculations.

The five directories contain trial configuration, initial state, controller events, Prometheus samples, Kubernetes snapshots and HTTP logs. Completed runs also have final.json. The [checksums](checkpoint-sha256.txt) cover all 35 archived files at pause. [Trials](trials.csv), [summary](summary.csv) and [figures](figures/) are preliminary. The first completed A trial had 293.19s of lead time and signed error −4.22s. There is one completed comparison per approach.

## Shutdown state

At 20:41:07 UTC on 13 December, the experiment Deployment was 2/2 available in `kind-microservices-lab`, namespace `kubesentinel-lab`. Pod `experiment-7447d6b9cb-6ltqp` released its mappings at 20:40:25 UTC and subsequently measured 12,599,296 bytes. Peer `experiment-7447d6b9cb-xxl8d` measured 17,506,304 bytes. Both were Ready with zero restarts. Prometheus was 1/1 Ready, the Service responded and PDB minAvailable 1 allowed one disruption.

No Phase 4 runner, probe, prediction or recovery process remains. No enabled files exist. Kubernetes and Docker were left running normally with the lab idle. Growth is off and cannot survive process restart. The runner exited through the intentional stop path. The short-lived ServiceAccount credential was piped to the process, never saved.

## Frozen protocol and remaining work

[Protocol](protocol.md) and [runner](../../phase4.py) govern the comparison. Two replicas, 24 MiB request, 64 MiB limit, 60 KiB/s touched in 240 KiB steps every 4s, 10s scrapes, 8s polls, nominal 3s probe cycles and 30s post-observation. A uses observation only. B uses 85% utilization. C uses 600s remaining ETA and 0.90 agreement. B/C require three fresh distinct observations, 30s maximum age, scoped UID eviction, 600s cooldown, one healthy peer and 120s verification. All runs use the SIGTERM-fixed application. Manifest and Go executable SHA-256 and image digest are in each trial.json.

Remaining order **A B C | B C A**. Begin a fresh A trial for the interrupted slot. Never append to the interrupted run, repeat N or the completed C A B block, or include Phase 3. Six successful trials remain, including two controlled OOMs and four scoped proactive trials. Recheck sequence against trials.csv if further work occurs after this checkpoint.

## Resume only when requested

Start Docker Desktop and wait for Kind and WSL. In PowerShell use the following read-only checks and rebuild if the temporary executable has expired. If either pod UID changed, identify the healthy peer and confirm the same workload and protocol before adjusting the control UID. Do not blindly relaunch on a changed cluster.

```powershell
Set-Location D:\KubeSentinel
$ErrorActionPreference='Stop'
$lab=@('--context','kind-microservices-lab','-n','kubesentinel-lab')
$dir='experiments/results/phase4'
$control='5d32c409-3375-4d1e-ae7e-2e73f39662d6'
$python="$env:USERPROFILE\.cache\codex-runtimes\codex-primary-runtime\dependencies\python\python.exe"
$exe="$env:TEMP\kubesentinel-phase4.exe"
kubectl @lab get deployment,pods,pdb
$pods=(kubectl @lab get pods -l app=experiment -o json | ConvertFrom-Json).items
if ($pods.Count -ne 2 -or $control -notin $pods.metadata.uid) { throw 'Check peer identity' }
if (Get-ChildItem "$dir/raw" -Recurse -Filter enabled) { throw 'Unexpected gate' }
foreach ($line in Get-Content "$dir/checkpoint-sha256.txt") {
  $hash,$path=$line -split '  ',2
  if ((Get-FileHash -LiteralPath $path).Hash -ne $hash) { throw "Changed evidence $path" }
}
if (!(Test-Path -LiteralPath $exe)) {
  wsl -d Ubuntu -- sh -c 'cd workdir && GOPROXY=off GOOS=windows GOARCH=amd64 ~/.local/kubesentinel-4698793/go/bin/go build -o /tmp/kubesentinel-phase4.exe ./cmd/kubesentinel'
  if ($LASTEXITCODE) { throw 'Build failed' }
  Copy-Item -LiteralPath '\\wsl.localhost\Ubuntu\tmp\kubesentinel-phase4.exe' -Destination $exe
}
$prior=Get-Content "$dir/raw/20261213T203020Z-A-fd84b5/trial.json" -Raw | ConvertFrom-Json
if ((Get-FileHash $exe).Hash -ne $prior.binary -or (Get-FileHash deploy/kubesentinel/lab.yaml).Hash -ne $prior.manifest) { throw 'Check version drift' }
& .\deploy\kubesentinel\run.ps1 -Binary $exe -Mode observe -Once
if ($LASTEXITCODE) { throw 'Check fresh telemetry' }
```

Confirm both replicas Ready, PDB allowing one disruption and fresh 64 MiB limits. The following is the actual six-trial launch, only after the user resumes. It archives the pause marker and reinstates the stop guard when the sequence exits.

```powershell
Rename-Item -LiteralPath "$dir/STOP" -NewName "pause-20261214-0211.txt"
try {
  & $python -u experiments/phase4.py ABCBCA --control $control --allow-oom --allow-active
  if ($LASTEXITCODE) { throw 'Sequence stopped. Reconcile new evidence before proceeding.' }
} finally {
  Set-Content -LiteralPath "$dir/STOP" -Value 'Paused after sequence' -Encoding ascii
}
wsl -d Ubuntu -- python3 experiments/analyze_phase4.py
```

Emergency stop from a second PowerShell in the repository with `Set-Content -LiteralPath experiments/results/phase4/STOP -Value pause`. Check pod health and all gates after stopping. Finish Phase 4 analysis and documentation only after the remaining trials.
