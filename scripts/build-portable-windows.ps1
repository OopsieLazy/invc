# Build a portable Windows INVC client folder configured to attach to a Linux
# hub (no local SQLite/server) and install it into the user's app folder with a
# Desktop shortcut using the embedded icon.
#
# Usage:
#   .\scripts\build-portable-windows.ps1 -Version v1.0.0 `
#       -Server https://<host>.<tailnet>.ts.net/invc
#   # token defaults to the token in %APPDATA%\invc\config.json unless -Token is given.
param(
  [string]$Version = "v1.0.0",
  [string]$Server = "",
  [string]$Token = "",
  [string]$ConfigFile = (Join-Path $env:APPDATA "invc\config.json"),
  [string]$AppDir = "C:\Apps\INVC",
  [string]$Binary = "",
  [switch]$NoInstall
)
$ErrorActionPreference = "Stop"
$repo = Split-Path -Parent $PSScriptRoot

$cfg = $null
if (Test-Path -LiteralPath $ConfigFile) {
  $cfg = Get-Content -LiteralPath $ConfigFile -Raw | ConvertFrom-Json
}
if (-not $Server -and $cfg) { $Server = [string]$cfg.serverUrl }
if (-not $Token -and $cfg) { $Token = [string]$cfg.token }
$Server = $Server.Trim()
$Token = $Token.Trim()
if (-not $Server -or $Server -match '[<>]' -or $Server -notmatch '^https?://') {
  throw "Portable remote server URL is missing/placeholder. Pass -Server https://<host>.<tailnet>.ts.net/invc"
}
if (-not $Token -or $Token -match '[<>]' -or $Token.Length -lt 16) {
  throw "Portable remote token is missing/too short. Pass -Token <token> or configure %APPDATA%\invc\config.json"
}
if (-not $Binary) {
  $Binary = Join-Path $repo "dist\invc-windows-amd64.exe"
}
if (-not (Test-Path -LiteralPath $Binary)) {
  throw "Windows binary not found: $Binary`nRun .\scripts\build.ps1 -Version $Version first."
}
$Binary = (Resolve-Path -LiteralPath $Binary).Path

$out = if ($env:INVC_DIST) { $env:INVC_DIST } else { Join-Path $repo "dist" }
New-Item -ItemType Directory -Force $out | Out-Null
$out = (Resolve-Path -LiteralPath $out).Path

# Build the GUI-subsystem twin of invc.exe. The CLI binary is console-subsystem
# (correct for terminals); this twin has the same code, embedded icon and no
# console window, so double-clicking the app/shortcut opens only the app window.
$desktopBinary = Join-Path $out "invc-windows-amd64-desktop.exe"
$srcUrl = if ($env:INVC_SOURCE_URL) { $env:INVC_SOURCE_URL } else { "https://github.com/OopsieLazy/invc" }
$oldGoos = $env:GOOS; $oldGoarch = $env:GOARCH; $oldCgo = $env:CGO_ENABLED
try {
  $env:GOOS = "windows"; $env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
  Push-Location -LiteralPath $repo
  try {
    go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$Version -X main.sourceURL=$srcUrl" -o $desktopBinary ./cmd/invc
    if ($LASTEXITCODE -ne 0) { throw "go build failed for desktop launcher" }
  } finally { Pop-Location }
} finally {
  $env:GOOS = $oldGoos; $env:GOARCH = $oldGoarch; $env:CGO_ENABLED = $oldCgo
}
Write-Host "built desktop launcher: $desktopBinary"

$folderName = "invc-$Version-windows-amd64-portable"
$portable = Join-Path $out $folderName
if (Test-Path -LiteralPath $portable) { Remove-Item -LiteralPath $portable -Recurse -Force }
New-Item -ItemType Directory -Force (Join-Path $portable "data") | Out-Null

Copy-Item -LiteralPath $Binary -Destination (Join-Path $portable "invc.exe") -Force
Copy-Item -LiteralPath $desktopBinary -Destination (Join-Path $portable "invc-desktop.exe") -Force
Copy-Item -LiteralPath (Join-Path $repo "assets\icon.ico") -Destination (Join-Path $portable "invc.ico") -Force
foreach ($doc in @("README.md", "LICENSE", "MANUAL.md")) {
  $p = Join-Path $repo $doc
  if (Test-Path -LiteralPath $p) { Copy-Item -LiteralPath $p -Destination (Join-Path $portable $doc) -Force }
}
# Marker switches config.DataDir() to <exe dir>\data.
Set-Content -LiteralPath (Join-Path $portable "invc.portable") -Value "portable INVC remote client" -Encoding ascii

$configObj = [ordered]@{
  serverUrl = $Server
  token = $Token
  operator = "desktop"
  dbPath = ""
}
$configJson = $configObj | ConvertTo-Json
$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
[System.IO.File]::WriteAllText((Join-Path $portable "data\config.json"), $configJson, $utf8NoBom)

$shortcutCmd = @(
  '@echo off',
  'setlocal',
  'set "INVC_APP=%~dp0invc-desktop.exe"',
  'set "INVC_DIR=%~dp0"',
  'powershell -NoProfile -ExecutionPolicy Bypass -Command "$ws = New-Object -ComObject WScript.Shell; $desktop = [Environment]::GetFolderPath(''Desktop''); $lnk = $ws.CreateShortcut((Join-Path $desktop ''INVC.lnk'')); $lnk.TargetPath = $env:INVC_APP; $lnk.Arguments = ''station --attach''; $lnk.WorkingDirectory = $env:INVC_DIR; $lnk.IconLocation = $env:INVC_APP + '',0''; $lnk.Description = ''INVC inventory terminal (attached to Linux hub)''; $lnk.Save()"',
  'if errorlevel 1 (echo Could not create the desktop shortcut. & pause & exit /b 1)',
  'echo Created INVC on your Desktop.',
  'pause'
) -join "`r`n"
[System.IO.File]::WriteAllText((Join-Path $portable "Create Desktop Shortcut.cmd"), $shortcutCmd + "`r`n", [System.Text.Encoding]::ASCII)

$readme = @"
INVC $Version - portable Windows remote client
===============================================

This folder is a portable client for the INVC hub on your Linux PC. It connects
to the shared server (like the phone PWA) and does NOT keep a local database.

Server: $Server

How to use
----------
1. Keep this whole folder together (for example in C:\Apps\INVC). You can
   move/copy it like any portable app.
2. Double-click "invc-desktop.exe" (or the INVC Desktop shortcut). It opens only
   the app window with the INVC icon and no console window.
3. Enter the INVC API token once in the window token bar (click "set"); the
   dedicated profile in data\window-attach remembers it. The token is also in
   data\config.json for CLI use.
4. For a Desktop shortcut, run "Create Desktop Shortcut.cmd" in this folder or
   use the already-created INVC shortcut. It launches:
       invc-desktop.exe station --attach
   with this folder as working dir and the embedded app icon.

Remote server requirement
-------------------------
The Linux hub must be reachable via Tailscale HTTPS at the Server URL above.
On the Arch host enable Tailscale Serve once (proxies loopback:8139 at the
tailnet HTTPS name):
    sudo tailscale serve --bg 8139
Then verify: curl https://<host>.<tailnet>.ts.net/invc/api/v1/health with the token.
The portable config already points at that URL.

CLI examples
------------
Open a terminal in this folder:
    invc.exe find resistor
    invc.exe take C-001 1
    invc.exe health
(Config comes from data\config.json because of the invc.portable marker.)
"@
[System.IO.File]::WriteAllText((Join-Path $portable "README.txt"), $readme, $utf8NoBom)

$hashLines = @()
Get-ChildItem -LiteralPath $portable -File | Where-Object { $_.Name -ne "SHA256SUMS.txt" } | Sort-Object Name | ForEach-Object {
  $h = (Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash.ToLower()
  $hashLines += "$h  $($_.Name)"
}
$hashLines | Set-Content -LiteralPath (Join-Path $portable "SHA256SUMS.txt") -Encoding ascii

$zip = Join-Path $out "$folderName.zip"
Remove-Item -LiteralPath $zip -Force -ErrorAction SilentlyContinue
Compress-Archive -LiteralPath $portable -DestinationPath $zip -CompressionLevel Optimal
Write-Host "built portable folder: $portable"
Write-Host "built portable zip:    $zip"

if (-not $NoInstall) {
  if (-not (Test-Path -LiteralPath $AppDir)) { New-Item -ItemType Directory -Force $AppDir | Out-Null }
  $AppDir = (Resolve-Path -LiteralPath $AppDir).Path
  # Preserve an existing browser profile in data\window-attach; refresh executable/config.
  Copy-Item -Path (Join-Path $portable "*") -Destination $AppDir -Recurse -Force
  # Older builds shipped a console Start INVC.cmd; remove it so nobody launches a cmd window.
  Remove-Item -LiteralPath (Join-Path $AppDir "Start INVC.cmd") -ErrorAction SilentlyContinue
  Write-Host "installed app folder:  $AppDir"
  $shell = New-Object -ComObject WScript.Shell
  $lnkPath = Join-Path ([Environment]::GetFolderPath("Desktop")) "INVC.lnk"
  $lnk = $shell.CreateShortcut($lnkPath)
  $desktopTarget = Join-Path $AppDir "invc-desktop.exe"
  $lnk.TargetPath = $desktopTarget
  $lnk.Arguments = "station --attach"
  $lnk.WorkingDirectory = $AppDir
  $lnk.IconLocation = $desktopTarget + ",0"
  $lnk.Description = "INVC inventory terminal (attached to Linux hub)"
  $lnk.Save()
  Write-Host "created shortcut:      $lnkPath"
}
