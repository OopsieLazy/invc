# Review — fullscreen toggle/windowed + exit/quit/Ctrl+C close (v0.9.3)

- **Date:** 2026-12-29
- **Scope:** Toggle `/fullscreen`, add `windowed`, quit station via `exit`/`quit`
  and Ctrl+C at the prompt; close dedicated window and stop local server.
- **Decision record:** `docs/decisions/0024-window-toggle-exit-ctrl-c.md`

## Changes

| Area | Change | Evidence |
| --- | --- | --- |
| Fullscreen | `/fullscreen`/`fullscreen` sends `!isFullscreen()`; `windowed`/`/windowed`/`window`/`/window` sends `{fullscreen:false}`; palette updated and command words added | Playwright `invc-fullscreen-cmd.cjs`: windowed 1024×640 / screen 1920×1080 sends true for `/fullscreen`, palette click, plain `fullscreen`; all windowed forms send false; fullscreen-sized page (screen=viewport) sends false for `fullscreen` and `/fullscreen`; no errors/external |
| Exit/quit | UI intercepts `exit`/`quit`/`/exit`/`/quit`, calls `POST /api/v1/station/quit`; server `SetQuit` callback + handler flush then async quit; station loop closes window + shuts server; headless 501 | Playwright `invc-quit-ui.cjs`: `exit`, `quit`, `/exit`, `/quit` each call quit endpoint once, clear input, never hit `/api/v1/command`; Go `TestStationQuitEndpoint` 501 without callback, 200 + callback invoked with callback; real temp station window POST quit -> invc process and Edge window both gone within 2s |
| Ctrl+C | Document keydown listener catches Ctrl+C outside editor/inputs, prevents default and quits; ignored in editor textarea so copy works | Playwright: `Control+c` at prompt calls quit endpoint; inside open `/vim` editor it does not quit |
| Docs | ADR 0024 + review; README/MANUAL/hosting/ARCHITECTURE/known-issues/API/roadmap/BUILDPLAN/CHANGELOG/HANDOFF updated | Docs diff |

## Correctness / safety review

- Quit endpoint is behind existing same-origin/auth/private-network middleware;
  only the dedicated station process sets the callback. Handler writes/flushes
  response before scheduling shutdown, avoiding a client error on close.
- Station loop shutdown path mirrors the SIGINT branch (stops updater, closes
  dedicated browser process, shuts HTTP listener/store); `defer stopUpdater()` is
  idempotent. Headless serve can never be stopped via the route.
- Ctrl+C guard checks `editorOpen` and editable targets so copying in the editor
  or token input still works; no new HTML/interactive elements.
- `isFullscreen()` uses existing document/fullscreen geometry heuristic; in tests
  screen size distinguishes windowed vs fullscreen; the Playwright page with
  screen=viewport covers the toggle-off branch.

## Limits

- OS window close button still leaves the station server running (console Ctrl+C
  or `exit`/`quit`/prompt Ctrl+C stops it); headless `serve` returns 501 for quit.
- Ctrl+C closes rather than cancels the typed line in the station prompt.
- Real keyboard Ctrl+C was verified by focusing a temp station window and
  injecting Win32 Ctrl+C (`keybd_event`): both window and station process exited;
  Playwright covers the DOM handler and editor exception.

## Verification gate

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass.
- Playwright fullscreen toggle/windowed PASS; quit UI PASS; real station window
  quit endpoint closed window+process PASS; existing station suites PASS.
- `scripts/build.ps1 -Version v0.9.3`: 6 binaries + 6 zips + 12-entry SHA256SUMS;
  root `invc.exe` v0.9.3; live station restarted v0.9.3.
