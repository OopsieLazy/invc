---
name: update-invc
description: Use after changing internal/update, serve restart/activation, or update push docs; builds two versioned binaries, stages/pushes an update to a live token-protected serve, and proves the running health version flips and pending clears.
---

# Verify INVC automatic updates

This is the two-version smoke proven in the v0.1 session. Use a throwaway
`INVC_DATA_DIR` and spare loopback port. Never push an update at a real shop
station unless the owner asked.

## 1. Build v1 and v2

```powershell
$root = Join-Path $env:TEMP ("invc-upd-" + [guid]::NewGuid())
New-Item -ItemType Directory -Force $root | Out-Null
$env:INVC_DATA_DIR = Join-Path $root "data"
$env:INVC_NO_AUTO_APPLY = "1"
go build -ldflags "-X main.version=v1" -o (Join-Path $root "invc.exe") ./cmd/invc
go build -ldflags "-X main.version=v2" -o (Join-Path $root "invc-v2.exe") ./cmd/invc
```

## 2. Start serve v1

```powershell
$token = "0123456789abcdef0123456789abcdef"
$p = Start-Process -FilePath (Join-Path $root "invc.exe") -ArgumentList @("serve","--addr","127.0.0.1:18140","--base-path","/invc","--token",$token,"--update-interval","1h") -PassThru -RedirectStandardOutput (Join-Path $root "srv.out") -RedirectStandardError (Join-Path $root "srv.err") -WindowStyle Hidden
Start-Sleep -Milliseconds 800
(Invoke-RestMethod "http://127.0.0.1:18140/invc/api/v1/health" -Headers @{"X-INVC-Token"=$token}).version
# expect: v1
```

## 3. Push v2 and prove automatic activation + restart

```powershell
& (Join-Path $root "invc-v2.exe") push-update (Join-Path $root "invc-v2.exe") --to "http://127.0.0.1:18140/invc" --version v2 --token $token
Start-Sleep -Seconds 2
(Invoke-RestMethod "http://127.0.0.1:18140/invc/api/v1/health" -Headers @{"X-INVC-Token"=$token}).version
# expect: v2
```

Also check:
- the old `$p.Id` process is no longer alive and a new process owns the port,
- `<data>\updates\pending` is gone,
- `srv.out` shows activation/restart lines,
- the on-disk exe was replaced and `.old` cleaned on the new process startup.

Clean up: stop the new listener process by owning PID (Get-NetTCPConnection on the
port), remove `$env:INVC_SERVER`/`$env:INVC_TOKEN` if set.

## 4. Negative/other checks

- `POST /invc/api/v1/update` without token → 401; bad SHA → 400; server without
  `-token` → 403 (covered by `go test ./internal/server`).
- Corrupt staged binary rejected at activation (covered by
  `go test ./internal/update`).
- Git source + dirty tree + build-failure retry covered by
  `go test ./internal/update` (`TestCheckGitRealRepository`,
  `TestCheckGitRetryAfterBuildFailure`). For a manual real-build git check, run
  `invc update check --git <clean clone of this repo>` in a temp `INVC_DATA_DIR`
  and then `invc update status`.
- If update docs changed, update `docs/updates.md` / `docs/decisions/0002-*` and
  `docs/HANDOFF.md` with actual outcomes.
