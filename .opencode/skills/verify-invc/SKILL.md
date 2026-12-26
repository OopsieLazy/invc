---
name: verify-invc
description: Use after any code or config change in INVC before committing or ending a work chunk; runs gofmt, go vet, all Go tests, a versioned build, and an isolated real-binary CLI + remote-phone smoke, reporting exact evidence.
---

# Verify INVC

This skill captures the verification gate proven on the v0.1 branch-out. It does
not override `deepseek.md`; if anything conflicts, `deepseek.md` wins.

Never point tests at a real shop database or real config/update folder. Always set
`INVC_DATA_DIR` to a throwaway directory for manual smokes.

## 1. Automated gate

From the repository root:

```bash
gofmt -l .                 # must print nothing (fix with: gofmt -w .)
go vet ./...
go test ./...
go build -ldflags "-X main.version=v0.1.0" -o invc ./cmd/invc
```

Expected packages: `internal/cli`, `internal/server`, `internal/store`,
`internal/update` all `ok`. Report the exact commands and outcomes; fix failures
before continuing. Do not mark a check passed if it was not run.

## 2. Isolated CLI smoke

Use a fresh temp dir so real data is never touched.

```powershell
$env:INVC_DATA_DIR = Join-Path $env:TEMP ("invc-smoke-" + [guid]::NewGuid())
.\invc.exe add "10k resistor" x50
.\invc.exe add "ESP32 DevKit" x2 @1601 --min 2
.\invc.exe take C-001 5
.\invc.exe undo
.\invc.exe find 10k
.\invc.exe add "Resistor 10kΩ" x5 @1102
.\invc.exe find 10kohm
.\invc.exe project new drone
.\invc.exe project add drone C-001 2
.\invc.exe project add drone C-002 1
.\invc.exe build drone
.\invc.exe undo
.\invc.exe scan INV:1601
.\invc.exe labels -o (Join-Path $env:INVC_DATA_DIR "labels.html")
```

Check the output actually shows the expected C-IDs/quantity changes, and the label
HTML exists and contains `<svg`. `undo` after take must restore quantity; `undo`
after build must restore stock.

## 3. Shared store + phone addition smoke

Build once, then start a token-protected station on a spare loopback port with a
base path and a throwaway DB:

```powershell
$token = "0123456789abcdef0123456789abcdef"
$db = Join-Path $env:INVC_DATA_DIR "station.db"
$p = Start-Process .\invc.exe -ArgumentList @("-db",$db,"serve","--addr","127.0.0.1:18139","--base-path","/invc","--token",$token) -PassThru -RedirectStandardOutput "$env:INVC_DATA_DIR\srv.out" -RedirectStandardError "$env:INVC_DATA_DIR\srv.err" -WindowStyle Hidden
Start-Sleep -Milliseconds 800
Invoke-RestMethod "http://127.0.0.1:18139/invc/api/v1/health" -Headers @{"X-INVC-Token"=$token}
```

Then add an item as the phone would (POST `/invc/api/v1/items` with token +
`X-INVC-Operator: iphone`), and run the CLI in remote mode a *separate* process:

```powershell
$env:INVC_SERVER = "http://127.0.0.1:18139/invc"
$env:INVC_TOKEN = $token
.\invc.exe find ESP32
.\invc.exe recent
```

The laptop CLI must see the phone addition immediately (shared store). Stop the
test server and clear `INVC_SERVER`/`INVC_TOKEN` afterwards. For auto-update
verification use the separate `update-invc` skill.

## 4. Docs and handoff

Confirm `docs/HANDOFF.md` records what was actually run, any check that could not
run, and the next step. Update ADR/architecture/known-issues if behaviour changed.
