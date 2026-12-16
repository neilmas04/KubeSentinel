[CmdletBinding()]
param(
    [ValidateSet('observe','dry-run')][string]$Mode='observe',
    [switch]$Stop,
    [switch]$Install
)
$ErrorActionPreference='Stop'
$root=(Resolve-Path (Join-Path $PSScriptRoot '..\..')).Path
$binary=Join-Path $root 'dashboard\server.exe'
$existing=@(Get-Process -Name server -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $binary })
if($Stop){
    foreach($process in $existing){Stop-Process -InputObject $process}
    Write-Host "Dashboard instances stopped: $($existing.Count)"
    return
}
if($existing.Count){Write-Host 'Dashboard already running at http://127.0.0.1:8765. Stop it before rebuilding or changing modes.';return}
Push-Location $root
try {
    if(!(Get-Command kubectl.exe -ErrorAction SilentlyContinue)){
        $dockerBin=Join-Path $env:LOCALAPPDATA 'Programs\DockerDesktop\resources\bin'
        if(Test-Path "$dockerBin\kubectl.exe"){$env:Path="$dockerBin;$env:Path"}
    }
    if(!(Get-Command kubectl.exe -ErrorAction SilentlyContinue)){Write-Warning 'kubectl.exe missing. Only archived data will be available.'}
    Push-Location dashboard
    try {
        if($Install -or !(Test-Path 'node_modules\.bin\vite.cmd')){
            npm.cmd ci --no-fund --no-audit
            if($LASTEXITCODE){throw 'Dashboard dependency installation failed'}
        }
        npm.cmd run build
        if($LASTEXITCODE){throw 'Dashboard UI build failed'}
    } finally {Pop-Location}
    wsl.exe -d Ubuntu -- sh -c 'cd workdir && GOPROXY=off GOOS=windows GOARCH=amd64 ~/.local/kubesentinel-4698793/go/bin/go build -o ../dashboard/server.exe ./cmd/kubesentinel-dashboard'
    if($LASTEXITCODE){throw 'Go build failed. Check the Ubuntu Go installation and offline module cache.'}
    Write-Host "Open http://127.0.0.1:8765 ($Mode). Press Ctrl+C to stop."
    & $binary -mode $Mode
    if($LASTEXITCODE -and $LASTEXITCODE -ne -1073741510){throw "Dashboard exited with code $LASTEXITCODE"}
} finally {Pop-Location}
