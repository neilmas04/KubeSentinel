param(
 [ValidateSet("observe","dry-run","active")][string]$Mode="dry-run",
 [string]$Binary="$env:TEMP\kubesentinel-phase3.exe",
 [string]$EnableFile="",
 [string]$Duration="20m",
 [switch]$Disabled,
 [switch]$Once,
 [switch]$Samples
)
$ErrorActionPreference="Stop"
$lab=@("--context","kind-microservices-lab","-n","kubesentinel-lab")
$flags=@("-scoped","-mode",$Mode,"-duration",$Duration)
if ($Once) { $flags+="-once" }
if ($Samples) { $flags+="-samples" }
if ($Disabled) { $flags+="-disabled" }
if ($Mode -eq "active") {
 if (!$EnableFile -or (Test-Path -LiteralPath $EnableFile)) { throw "Supply a new, absent enable file for this run" }
 $flags+=@("-enable-file",$EnableFile)
}
$server=kubectl @lab config view --minify -o jsonpath='{.clusters[0].cluster.server}'
$ca=kubectl @lab config view --minify --raw -o jsonpath='{.clusters[0].cluster.certificate-authority-data}'
if (!$server -or !$ca) { throw "Missing lab endpoint or CA" }
$token=kubectl @lab create token kubesentinel --duration=30m
if ($LASTEXITCODE -ne 0 -or !$token) { throw "TokenRequest failed" }
$lock=$null
if ($Mode -eq "active") {
 $lock=[System.Threading.Mutex]::new($false,"Local\KubeSentinelMicroservicesLab")
 if (!$lock.WaitOne(0)) { throw "Another active lab controller is running" }
}
try {
 "$server $ca $token" | & $Binary @flags
 if ($LASTEXITCODE -ne 0) { throw "KubeSentinel exited with code $LASTEXITCODE" }
} finally {
 $token=$null
 if ($lock) { $lock.ReleaseMutex(); $lock.Dispose() }
}
