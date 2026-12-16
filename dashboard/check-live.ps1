# Run on the lab workstation while the read-only dashboard is collecting.
$lab=@('--context','kind-microservices-lab','-n','kubesentinel-lab')
$ErrorActionPreference='Stop'
$api='http://127.0.0.1:8765/api/v1'
$d=Invoke-RestMethod "$api/overview"
if(!$d.fresh -or $d.recovery_enabled -or !$d.phase4_stop -or $d.workloads.Count -ne 2){throw 'snapshot'}
$pods=(kubectl @lab get pods -l app=experiment -o json | ConvertFrom-Json).items
$query='{job="experiment",namespace="kubesentinel-lab",container="experiment",__name__=~"container_memory_working_set_bytes|container_spec_memory_limit_bytes"}[60s]'
$url='/api/v1/namespaces/kubesentinel-lab/services/prometheus:9090/proxy/api/v1/query?query='+[Uri]::EscapeDataString($query)
$series=(kubectl @lab get --raw $url | ConvertFrom-Json).data.result
foreach($p in $d.workloads){
 $pod=$pods | Where-Object {$_.metadata.uid -eq $p.pod_uid}
 $st=$pod.status.containerStatuses[0]
 if(!$st.ready -or $st.containerID -ne $p.container_id -or $p.restarts -ne $st.restartCount -or $pod.metadata.name -ne $p.pod -or $pod.spec.containers[0].resources.limits.memory -ne '64Mi'){throw 'identity'}
 $ms=([DateTimeOffset]$p.observed_at).ToUnixTimeMilliseconds()
 foreach($key in 'container_memory_working_set_bytes','container_spec_memory_limit_bytes'){
 $m=$series | Where-Object {$_.metric.uid -eq $p.pod_uid -and $_.metric.__name__ -eq $key}
 $expected=if($key -eq 'container_memory_working_set_bytes'){$p.usage_bytes}else{$p.limit_bytes}
 $ok=$false
 foreach($point in $m.values){if([Math]::Round($point[0]*1000) -eq $ms -and [int64]$point[1] -eq $expected){$ok=$true}}
 if(!$ok){throw "No matching $key"}
 }
 "$($p.pod) $($p.observed_at) $($p.usage_bytes) / $($p.limit_bytes) $($p.status) matched"
}

if ($d.lab.ready -ne 2 -or $d.lab.desired -ne 2){throw 'Expected 2/2 Ready'}
Write-Host 'Live snapshot matches the fixed Kind experiment.'
