# Senior-developer review — embedded command window frontend (v0.1.4)

- **Date:** 2026-12-26
- **Scope:** owner-requested window UI (reviewed original INV.OS `window.go` +
  single-file terminal UI approach), embedded `app.html`, `/api/v1/command`
  bridge, station default window mode, window launcher, TUI preserved as `--tui`,
  live Edge app window + Playwright checks.
- **Verdict:** Approved. The station now opens its own dedicated `INVC` window that
  looks/acts like a cmd terminal (like original INV.OS, without graph glitter),
  and the actual app process + window are running.

## Findings / resolutions

| Area | Decision / check | Evidence |
| --- | --- | --- |
| Framework choice | Owner asked Qt "or something"; reviewed original INV.OS: Go binary + single-file HTML + Chromium/Edge `--app=` window. Ported that approach instead of Qt to keep one static binary, no CGO/toolchain per OS, no new runtime dependency. | ADR 0007; `window.go`; `app.html`; Edge window title `INVC` launched from station. |
| Single source of command logic | UI must not reimplement CLI CRUD/undo/validation. Added `POST /api/v1/command` calling `App.ExecuteCommand` (mutex-serialized, captured output, request ctx attribution); nested server commands refused. | `server/app.go`, `cli/command.go`; tests in `station_test.go` for add/list/refusal + 2-item dev.db preserved. |
| Messy terminal output | Old TUI dumped plain scrollback. New window has fixed header with version + live stats, structured command blocks, classed output lines (LOW/SHORT amber, errors red, dim system text), welcome card, prompt hint row, `clear`, ↑/↓ history, Tab command completion, and a `key` token bar for require-key stations. | Playwright app tests (all PASS, screenshot `%TEMP%\invc-app-window.png`); CSS classes + DOM construction use `textContent` (no HTML injection). |
| Root route change | Root `/` used to be plain-text info; now `/` and `/app` serve app HTML, `/info` retains plain text. | Server tests updated; `/invc/`, `/invc/app`, `/invc/info` assertions; unrelated paths still 404. |
| Window lifecycle | Initial monitor killed station when Chromium launcher process exited early (handoff). Removed launcher-exit shutdown; station stays alive until Ctrl+C/process stop like INV.OS launcher; activation still closes/reopens window via spawn/exit. | Observed failure then fix; station PID 32368 stayed alive past 6 s and during both frontend test suites; documented known limitation. |
| Fullscreen/Linux | `--fullscreen` adds `--start-fullscreen` to Chromium app args; aliases `kiosk`/`fullscreen`; `scripts/invc-station.sh` simplified to launch `invc station --fullscreen`; TUI remains `--tui`. | `chromiumWindowArgs` unit test; cross-compile. |
| Non-TTY/test path | Station default could launch browser in tests/pipes; kept explicit `--tui` for plain piped tests; default window fallback to TUI on interactive terminals when window cannot open. | `TestStationNonInteractive...` uses `--tui`; parseStationOptions tests `--tui`/`--no-window` conflict, `--fullscreen`. |
| Security/UI | CSP unchanged (inline style/script allowed, connect-src self); app page has no external URLs/assets; prompt uses textContent; token stored in window-profile localStorage only; same-origin/auth middleware applies to `/api/v1/command`. | Server tests reject external URLs in app HTML; Playwright tracked all requests (no external), no console errors; token header support tested via JS bar toggle. |

## Verification (actual)

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- Built v0.1.4 `invc.exe`; live station process PID **32368** on
  `http://127.0.0.1:8139/invc` (DB `dev.db`); Edge app window PID **14728** title
  `INVC`; health `{"ok":true,"service":"invc","version":"v0.1.4","basePath":"/invc"}`.
- Playwright app window test (1280×800 + 390×844): title/header/stats/welcome,
  list, add (stats 3 items), take, two undo (stats 2 items), red error line,
  search fallback, ArrowUp history, token bar toggle, clear, overflow 0, no
  external requests, no console/page errors — **all PASS**.
- Playwright `/scan` frontend test against the same station — **all PASS**; dev.db
  restored to C-001 qty 50 / C-002 qty 2 (plus test UI log entries).
- Cross-build `scripts/build.ps1 -Version v0.1.4` (6 targets + SHA256SUMS).

## Remaining limits / next

- Closing the command window does not stop the station server process; Ctrl+C or
  stop the process/service (matches original launcher model; could add a UI
  "stop station" button later under a new ADR).
- No graph/dashboard by design; Qt/WebView native shell could be a future ADR if
  the browser dependency is undesirable on a specific host.
- Phase 4 packaging/deploy (service wrapper/install helper/CI/signing) still next;
  Phase 3 ML gated on owner approval.
