# PowerShell equivalent of scripts/build.sh for Windows hosts.
# Usage: .\scripts\build.ps1 [version]
param([string]$Version = "dev")
$ErrorActionPreference = "Stop"
$src = if ($env:INVC_SOURCE_URL) { $env:INVC_SOURCE_URL } else { "https://github.com/OopsieLazy/invc" }
$out = if ($env:INVC_DIST) { $env:INVC_DIST } else { "dist" }
New-Item -ItemType Directory -Force $out | Out-Null
$targets = @(
  @("windows","amd64"), @("windows","arm64"),
  @("linux","amd64"), @("linux","arm64"),
  @("darwin","amd64"), @("darwin","arm64")
)
foreach ($t in $targets) {
  $goos, $goarch = $t[0], $t[1]
  $name = "invc-$goos-$goarch"
  if ($goos -eq "windows") { $name += ".exe" }
  $env:GOOS = $goos; $env:GOARCH = $goarch; $env:CGO_ENABLED = "0"
  go build -trimpath -ldflags "-s -w -X main.version=$Version -X main.sourceURL=$src" -o (Join-Path $out $name) ./cmd/invc
  Write-Host "built $out/$name"
}
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue
$lines = @()
Get-ChildItem $out -Filter "invc-*" | Where-Object { $_.Extension -ne ".txt" } | ForEach-Object {
  $hash = (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower()
  $lines += "$hash  $($_.Name)"
}
$lines | Set-Content (Join-Path $out "SHA256SUMS")
Write-Host "version $Version; checksums in $out/SHA256SUMS"
