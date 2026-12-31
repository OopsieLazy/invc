# PowerShell equivalent of scripts/build.sh for Windows hosts.
# Usage: .\scripts\build.ps1 [version]
# Builds the six cross-platform binaries, then wraps each binary with README,
# LICENSE and MANUAL in a release zip and writes SHA256SUMS for the current version.
param([string]$Version = "dev")
$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
$src = if ($env:INVC_SOURCE_URL) { $env:INVC_SOURCE_URL } else { "https://github.com/OopsieLazy/invc" }
$out = if ($env:INVC_DIST) { $env:INVC_DIST } else { Join-Path $repoRoot "dist" }
New-Item -ItemType Directory -Force $out | Out-Null
$outFull = (Resolve-Path $out).Path
$targets = @(
  @("windows","amd64"), @("windows","arm64"),
  @("linux","amd64"), @("linux","arm64"),
  @("darwin","amd64"), @("darwin","arm64")
)
$current = @()
foreach ($t in $targets) {
  $goos, $goarch = $t[0], $t[1]
  $name = "invc-$goos-$goarch"
  if ($goos -eq "windows") { $name += ".exe" }
  $env:GOOS = $goos; $env:GOARCH = $goarch; $env:CGO_ENABLED = "0"
  go build -trimpath -ldflags "-s -w -X main.version=$Version -X main.sourceURL=$src" -o (Join-Path $outFull $name) ./cmd/invc
  if ($LASTEXITCODE -ne 0) { throw "go build failed for $name" }
  Write-Host "built $out/$name"
  $current += $name
  if ($goos -eq "windows" -and $goarch -eq "amd64") {
    # Same Go program built as a Windows GUI-subsystem executable: launching
    # `invc-desktop.exe station --attach` opens only the app window, never a console.
    $desktop = "invc-windows-amd64-desktop.exe"
    go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$Version -X main.sourceURL=$src" -o (Join-Path $outFull $desktop) ./cmd/invc
    if ($LASTEXITCODE -ne 0) { throw "go build failed for $desktop" }
    Write-Host "built $out/$desktop"
    $current += $desktop
  }
}
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue

foreach ($t in $targets) {
  $goos, $goarch = $t[0], $t[1]
  $name = "invc-$goos-$goarch"
  if ($goos -eq "windows") { $name += ".exe" }
  $inside = if ($goos -eq "windows") { "invc.exe" } else { "invc" }
  $archive = "invc-$Version-$goos-$goarch.zip"
  $stage = Join-Path $outFull ".stage-$goos-$goarch"
  Remove-Item -Recurse -Force $stage -ErrorAction SilentlyContinue
  New-Item -ItemType Directory -Force $stage | Out-Null
  Copy-Item (Join-Path $outFull $name) (Join-Path $stage $inside)
  if ($goos -eq "windows" -and $goarch -eq "amd64") {
    Copy-Item (Join-Path $outFull "invc-windows-amd64-desktop.exe") (Join-Path $stage "invc-desktop.exe")
  }
  foreach ($doc in @("README.md", "LICENSE", "MANUAL.md")) {
    $docPath = Join-Path $repoRoot $doc
    if (Test-Path $docPath) { Copy-Item $docPath (Join-Path $stage $doc) }
  }
  foreach ($asset in @(@("assets\icon.ico","invc.ico"), @("assets\icon-512.png","invc.png"))) {
    $assetPath = Join-Path $repoRoot $asset[0]
    if (Test-Path $assetPath) { Copy-Item $assetPath (Join-Path $stage $asset[1]) }
  }
  $archivePath = Join-Path $outFull $archive
  Remove-Item -Force $archivePath -ErrorAction SilentlyContinue
  Compress-Archive -Path (Join-Path $stage "*") -DestinationPath $archivePath -CompressionLevel Optimal
  Remove-Item -Recurse -Force $stage
  Write-Host "packaged $out/$archive"
  $current += $archive
}

$lines = @()
$current | Sort-Object -Unique | ForEach-Object {
  $hash = (Get-FileHash (Join-Path $outFull $_) -Algorithm SHA256).Hash.ToLower()
  $lines += "$hash  $_"
}
$lines | Set-Content (Join-Path $outFull "SHA256SUMS") -Encoding ascii
Write-Host "version $Version; 6 binaries + Windows desktop launcher + 6 release zips; checksums in $out/SHA256SUMS"
