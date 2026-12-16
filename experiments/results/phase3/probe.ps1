# Operator-side measurement only. Run independently of the scoped controller.
param([string]$OutputFile, [int]$Seconds=150)
$lab=@("--context","kind-microservices-lab","-n","kubesentinel-lab")
$end=[DateTime]::UtcNow.AddSeconds($Seconds)
$stream=[IO.StreamWriter]::new($OutputFile,$false,[Text.UTF8Encoding]::new($false))
$stream.AutoFlush=$true
try {
 while ([DateTime]::UtcNow -lt $end) {
  $at=[DateTime]::UtcNow.ToString("o")
  $response=kubectl @lab --request-timeout=5s exec deployment/prometheus -- wget -q -T 2 -O - http://experiment:8000/metrics
  $ok=($LASTEXITCODE -eq 0) -and ($response -match '^container_memory_working_set_bytes')
  $served=$null
  if (($response -join ' ') -match 'pod="([^"]+)"') { $served=$Matches[1] }
  $pods=kubectl @lab get pods -l app=experiment -o json | ConvertFrom-Json
  $dep=kubectl @lab get deployment experiment -o json | ConvertFrom-Json
  $row=[ordered]@{
   timestamp=$at
   http_ok=[bool]$ok
   served_by=$served
   deployment_uid=$dep.metadata.uid
   desired=$dep.spec.replicas
   available=$dep.status.availableReplicas
   ready=$dep.status.readyReplicas
   pods=@(foreach ($p in $pods.items) {
    $c=$p.status.containerStatuses[0]
    [ordered]@{name=$p.metadata.name;uid=$p.metadata.uid;created=$p.metadata.creationTimestamp
     deleting=$p.metadata.deletionTimestamp;ready=$c.ready;restarts=$c.restartCount
     last_reason=$c.lastState.terminated.reason;termination=$c.state.terminated.reason}
   })
  }
  $stream.WriteLine(($row | ConvertTo-Json -Depth 5 -Compress))
  Start-Sleep -Milliseconds 800
 }
} finally { $stream.Dispose() }
