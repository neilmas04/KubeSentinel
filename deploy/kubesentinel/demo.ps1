[CmdletBinding()]
param(
    [ValidateSet('Prepare','Grow','Authorize','Stop')][string]$Step='Prepare',
    [string]$TargetUid
)
$ErrorActionPreference='Stop'
Push-Location (Resolve-Path "$PSScriptRoot\..\..")
try {
    $out='experiments/results/phase6'
    $lab=@('--context','kind-microservices-lab','-n','kubesentinel-lab')
    if($Step -eq 'Stop'){
        Set-Content "$out/STOP" 'Operator stop' -Encoding ascii
        Get-ChildItem "$out/*/enabled" -File | ForEach-Object {Clear-Content -LiteralPath $_.FullName}
        Write-Host 'Requested stop. Verify the runner released the original and both replicas are Ready.'
        return
    }
    if($Step -eq 'Prepare'){
        docker version --format '{{.Server.Version}}'
        if($LASTEXITCODE){throw 'Start Docker Desktop'}
        kubectl @lab get nodes
        if($LASTEXITCODE){throw 'Kind lab unavailable'}
        kubectl @lab get deployment,pods,pdb
        if($LASTEXITCODE){throw 'Check lab namespace'}
        if(Get-Process kubesentinel-demo -ErrorAction SilentlyContinue){throw 'Controller running'}
        if(!(Test-Path "$out/STOP")){throw 'Inspect the previous run before restoring Phase 6 STOP'}
        wsl.exe -d Ubuntu -- sh -c 'cd workdir && GOPROXY=off GOOS=windows GOARCH=amd64 ~/.local/kubesentinel-4698793/go/bin/go build -o ../dashboard/kubesentinel-demo.exe ./cmd/kubesentinel'
        if($LASTEXITCODE){throw 'Controller build failed'}
        if(!(Get-Process server -ErrorAction SilentlyContinue | Where-Object {$_.Path -eq (Join-Path $pwd 'dashboard\server.exe')})){
            Start-Process powershell.exe -WindowStyle Hidden -ArgumentList '-NoProfile','-File','.\deploy\kubesentinel\dashboard.ps1' -RedirectStandardOutput dashboard/start.log -RedirectStandardError dashboard/start-error.log
        }
        for($i=0;$i -lt 90;$i++){
            try {$s=Invoke-RestMethod http://127.0.0.1:8765/api/v1/overview; if($s.fresh){break}} catch {}
            Start-Sleep 1
        }
        if(!$s.fresh -or $s.lab.ready -ne 2 -or $s.mode -ne 'observe' -or !$s.phase4_stop -or !($s.PSObject.Properties.Name -contains 'demo')){throw 'Check observe dashboard version, telemetry and STOP'}
        & .\dashboard\check-live.ps1
        $s.workloads | Select-Object pod,pod_uid,usage_bytes,status,@{Name='span_seconds';Expression={([DateTimeOffset]$_.points[-1].at-[DateTimeOffset]$_.points[0].at).TotalSeconds}} | Format-List
        Write-Host 'Open http://127.0.0.1:8765/ and wait for 600 s on both replicas. No growth or eviction authorized.'
        return
    }
    if(!$TargetUid){throw 'Supply the exact approved target UID'}
    $python="$env:USERPROFILE\.cache\codex-runtimes\codex-primary-runtime\dependencies\python\python.exe"
    if(!(Test-Path $python)){$python=(Get-Command python.exe).Source}
    & $python -B -u experiments/phase6.py $Step $TargetUid
    if($LASTEXITCODE){throw 'Inspect the Phase 6 log and lab health'}
} finally {Pop-Location}
