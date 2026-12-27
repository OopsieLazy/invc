# Windows installer for INVC (user-local, no admin required).
#
# Usage:
#   .\scripts\install-windows.ps1 [-Binary <path\invc.exe>] [-NoShortcut]
#
# Installs invc.exe to %LOCALAPPDATA%\Programs\invc and creates Desktop and
# Start Menu shortcuts that launch `invc station` (the embedded command window).
param(
  [string]$Binary = "",
  [switch]$NoShortcut
)
$ErrorActionPreference = "Stop"
$repo = Split-Path -Parent $PSScriptRoot
$src = $Binary
if (-not $src) {
  foreach ($candidate in @(
    (Join-Path $repo "invc.exe"),
    (Join-Path $repo "dist\invc-windows-amd64.exe")
  )) {
    if (Test-Path $candidate) { $src = $candidate; break }
  }
}
if (-not $src -or -not (Test-Path $src)) {
  throw "No invc.exe found. Build one first: go build -ldflags `"-X main.version=v0.1.5`" -o invc.exe ./cmd/invc"
}
$destDir = Join-Path $env:LOCALAPPDATA "Programs\invc"
New-Item -ItemType Directory -Force $destDir | Out-Null
$dest = Join-Path $destDir "invc.exe"
Copy-Item -LiteralPath $src -Destination $dest -Force
Write-Host "installed $dest"

if (-not $NoShortcut) {
  $shell = New-Object -ComObject WScript.Shell
  $targets = @(
    (Join-Path ([Environment]::GetFolderPath("Desktop")) "INVC.lnk"),
    (Join-Path ([Environment]::GetFolderPath("Programs")) "INVC.lnk")
  )
  foreach ($lnkPath in $targets) {
    $lnk = $shell.CreateShortcut($lnkPath)
    $lnk.TargetPath = $dest
    $lnk.Arguments = "station"
    $lnk.WorkingDirectory = $destDir
    $lnk.Description = "INVC inventory command station"
    $lnk.Save()
    Write-Host "shortcut $lnkPath"
  }
}

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($userPath -notlike "*$destDir*") {
  Write-Host ""
  Write-Host "Add this folder to your PATH to run invc from any terminal:"
  Write-Host "  setx PATH `"$destDir;$userPath`""
}
Write-Host "run: `"$dest`" station"
Write-Host "or:  `"$dest`" help"
