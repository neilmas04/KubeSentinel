[CmdletBinding()]
param(
    [ValidateSet('Deploy','Prepare','Traffic','Status','Grow','Authorize','Stop')]
    [string]$Step='Status',
    [string]$TargetUid,
    [ValidateRange(1,100000)][int]$Count=1500
)
$ErrorActionPreference='Stop'
$env:Path="$env:LOCALAPPDATA\Programs\DockerDesktop\resources\bin;$env:LOCALAPPDATA\Microsoft\WinGet\Links;$env:Path"
Push-Location (Resolve-Path "$PSScriptRoot\..\..")
try {
    $k=@('--context','kind-microservices-lab','-n','kubesentinel-demo')
    $out='experiments/results/phase6b'
    $python="$HOME\.cache\codex-runtimes\codex-primary-runtime\dependencies\python\python.exe"
    if(!(Test-Path $python)){$python=(Get-Command python.exe).Source}
    $url='http://127.0.0.1:8766/api/v1/overview'
    $binary=Join-Path $PWD 'dashboard\shop-server.exe'
    $running=Get-Process shop-server -ErrorAction SilentlyContinue | Where-Object {$_.Path -eq $binary}
    if($Step -eq 'Stop'){
        Set-Content "$out/STOP" 'Operator stop' -Encoding ascii
        & $python -B experiments/phase6b.py Stop
        if($LASTEXITCODE){throw 'Check the demo role and STOP file'}
        for($i=0;$i -lt 20 -and (Get-Process shop-cli -ErrorAction SilentlyContinue);$i++){Start-Sleep 1}
        if(Get-Process shop-cli -ErrorAction SilentlyContinue){throw 'Check CLI and ramp release before closing'}
        if($running){Stop-Process -InputObject $running}
        kubectl @k get pods,pdb
        return
    }
    if($Step -in 'Deploy','Prepare'){
        foreach($phase in 'phase4','phase6','phase6b'){
            if(!(Test-Path "experiments/results/$phase/STOP") -or (Get-ChildItem "experiments/results/$phase/*/enabled" -File)){throw "Check $phase before continuing"}
        }
        if(Get-Process kubesentinel*,shop-cli -ErrorAction SilentlyContinue){throw 'Controller running'}
    }
    if($Step -eq 'Deploy'){
        $exists=kubectl @k get namespace kubesentinel-demo --ignore-not-found -o name
        if($LASTEXITCODE -or $exists){throw 'Requires a reachable cluster and a new namespace. For an existing demo use Prepare.'}
        wsl -d Ubuntu -- sh -c 'cd workdir && CGO_ENABLED=0 GOPROXY=off ~/.local/kubesentinel-4698793/go/bin/go build -o ../deploy/kubesentinel/shop/shop ./cmd/shop'
        if($LASTEXITCODE){throw 'Go build failed'}
        docker build -t kubesentinel-shop:6b deploy/kubesentinel/shop
        if($LASTEXITCODE){throw 'Image build failed'}
        kind load docker-image kubesentinel-shop:6b --name microservices-lab
        if($LASTEXITCODE){throw 'Kind load failed'}
        kubectl @k create -f deploy/kubesentinel/shop.yaml
        if($LASTEXITCODE){throw 'Inspect partial deployment'}
        kubectl @k wait --for=condition=Available deployments --all --timeout=180s
        if($LASTEXITCODE){throw 'Check demo pods'}
        return
    }
    if($Step -eq 'Prepare'){
        if(!$running){
            if(!(Test-Path dashboard/node_modules/.bin/vite.cmd)){
                npm.cmd --prefix dashboard ci --no-fund --no-audit
                if($LASTEXITCODE){throw 'Dependency installation failed'}
            }
            npm.cmd --prefix dashboard run build -- --outDir shop-dist
            if($LASTEXITCODE){throw 'Dashboard build failed'}
            wsl -d Ubuntu -- sh -c 'cd workdir && export GOPROXY=off GOOS=windows GOARCH=amd64 && ~/.local/kubesentinel-4698793/go/bin/go build -tags shop -o ../dashboard/shop-server.exe ./cmd/kubesentinel-dashboard && ~/.local/kubesentinel-4698793/go/bin/go build -tags shop -o ../dashboard/shop-cli.exe ./cmd/kubesentinel'
            if($LASTEXITCODE){throw 'Observer or controller build failed'}
            Start-Process -FilePath $binary -WindowStyle Hidden -RedirectStandardError "$PWD\dashboard\shop.log"
        }
        for($i=0;$i -lt 90;$i++){
            try{$s=Invoke-RestMethod $url; if($s.fresh -and $s.lab.order.metrics -and $s.lab.ready -eq 2){break}}catch{}
            Start-Sleep 1
        }
        if(!$s.fresh -or !$s.lab.order.metrics -or $s.lab.ready -ne 2){throw 'Inspect telemetry and dashboard/shop.log'}
        Write-Host 'Open http://127.0.0.1:8766/'
    }
    if($Step -in 'Status','Prepare'){
        $s=Invoke-RestMethod $url
        if($s.namespace -ne 'kubesentinel-demo'){throw 'Unexpected dashboard'}
        $s.lab.order.metrics | Select-Object pod,pod_uid,usage_bytes,success,failed
        $s.workloads | Select-Object pod,pod_uid,usage_bytes,status,@{Name='span_seconds';Expression={([DateTimeOffset]$_.points[-1].at-[DateTimeOffset]$_.points[0].at).TotalSeconds}} | Format-List
        if($s.demo){$s.demo | ConvertTo-Json -Depth 6}
        return
    }
    if($Step -eq 'Traffic'){
        & $python -B -u experiments/phase6b.py Traffic $Count
    }else{
        if(!$TargetUid){throw 'Supply the separately approved Inventory pod UID'}
        & $python -B -u experiments/phase6b.py $Step $TargetUid
    }
    if($LASTEXITCODE){throw 'Inspect Phase 6B evidence'}
} finally {Pop-Location}
