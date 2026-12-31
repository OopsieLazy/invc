# Deploy/install INVC to a Linux Arch/niri host over SSH from Windows.
#
# Reads/copies from this repo over SSH; installs the binary + launchers + systemd
# user unit, generates a token if the env still has the placeholder, starts the
# service, checks /api/v1/health, and optionally adds niri kiosk autostart.
#
# Usage (from Windows PowerShell in the repo root):
#   .\scripts\deploy-linux-ssh.ps1 -Target user@arch-niri
#   .\scripts\deploy-linux-ssh.ps1 -Target user@arch-niri -ConfigureNiri
#   .\scripts\deploy-linux-ssh.ps1 -Target user@arch-niri -IdentityFile $HOME\.ssh\id_ed25519 -Port 22
param(
  [Parameter(Mandatory = $true)]
  [string]$Target,
  [string]$IdentityFile = "",
  [int]$Port = 0,
  [string]$Binary = "",
  [switch]$ConfigureNiri
)
$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot

foreach ($tool in @("ssh", "scp")) {
  if (-not (Get-Command $tool -ErrorAction SilentlyContinue)) {
    throw "$tool not found in PATH (install/enable Windows OpenSSH Client)"
  }
}

$binPath = if ($Binary) {
  (Resolve-Path -LiteralPath $Binary).Path
} else {
  Join-Path $repoRoot "dist\invc-linux-amd64"
}
if (-not (Test-Path -LiteralPath $binPath)) {
  throw "Linux binary not found: $binPath`nBuild it first: .\scripts\build.ps1 -Version v0.20.0 (or pass -Binary)"
}

$sshBase = @()
$scpBase = @()
if ($IdentityFile) {
  $id = (Resolve-Path -LiteralPath $IdentityFile).Path
  $sshBase += @("-i", $id)
  $scpBase += @("-i", $id)
}
if ($Port -gt 0) {
  $sshBase += @("-p", "$Port")
  $scpBase += @("-P", "$Port")
}

$remoteDir = "~/invc-deploy"
Write-Host "==> preparing $Target`:~/invc-deploy"
& ssh @sshBase $Target "rm -rf $remoteDir && mkdir -p $remoteDir/dist"
if ($LASTEXITCODE -ne 0) { throw "ssh staging failed (target=$Target)" }

Write-Host "==> copying repo scripts, deploy templates and docs"
$sources = @()
foreach ($item in @("scripts", "deploy", "README.md", "MANUAL.md", "LICENSE")) {
  $p = Join-Path $repoRoot $item
  if (Test-Path -LiteralPath $p) { $sources += $p }
}
& scp @scpBase -r @sources "${Target}:$remoteDir/"
if ($LASTEXITCODE -ne 0) { throw "scp repo files failed" }

Write-Host "==> copying Linux binary ($([IO.Path]::GetFileName($binPath)))"
& scp @scpBase $binPath "${Target}:$remoteDir/dist/invc-linux-amd64"
if ($LASTEXITCODE -ne 0) { throw "scp binary failed" }

if (Test-Path -LiteralPath (Join-Path $repoRoot "dist\SHA256SUMS")) {
  & scp @scpBase (Join-Path $repoRoot "dist\SHA256SUMS") "${Target}:$remoteDir/dist/SHA256SUMS" | Out-Null
}

$niriFlag = if ($ConfigureNiri) { "1" } else { "0" }
Write-Host "==> running remote installer / service setup"
& ssh @sshBase $Target "cd $remoteDir && INVC_CONFIGURE_NIRI=$niriFlag sh scripts/install-linux-remote.sh"
if ($LASTEXITCODE -ne 0) { throw "remote install failed (see output above)" }

Write-Host ""
Write-Host "Done. Copy the INVC_TOKEN printed above into Windows clients:"
Write-Host "  .\invc.exe config server https://<host>.<tailnet>.ts.net/invc"
Write-Host "  .\invc.exe config token <token>"
Write-Host "  .\invc.exe station --attach"
Write-Host "If you used -ConfigureNiri, restart/reload niri (or run invc-kiosk) to start the kiosk."
