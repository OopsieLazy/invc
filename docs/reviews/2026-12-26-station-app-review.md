# Senior-developer review — full-screen station application (v0.1.3)

- **Date:** 2026-12-26
- **Scope:** `invc station` app (server+DB+TUI), shared local server runtime
  refactor, terminal-size platform files, Linux fullscreen launcher/desktop entry,
  docs/ADR 0006, live station run + frontend check.
- **Verdict:** Approved. The station PC now runs the actual application (not only
  the `/scan` page): one process owns SQLite, serves HTTP/scan/updates, and shows
  the full-screen command-line UI.

## Changes / review table

| Area | Finding / design check | Resolution / evidence |
| --- | --- | --- |
| Station owns server + DB | `station` needed to be the app, not a second frontend. | `cmdStation` calls shared `startLocalServer` (local SQLite + in-process HTTP) then runs the full-screen TUI; live station process PID served health v0.1.3 and `/scan`. |
| Shared runtime | Duplicating serve setup would drift security/update behavior. | Extracted `localServer`/`startLocalServer`/`shutdown`/`baseURL` in `serve.go`; `cmdServe` and `cmdStation` share it; `serve` tests unchanged + station tests. |
| Fullscreen behavior | Need fullscreen on Linux and command-line look/feel without graph/browser. | ANSI alternate screen (`\x1b[?1049h` / restore), header bar, scrollback wrapping, prompt at fixed row, hint row, cursor restored to prompt; works over any TTY; Linux launcher selects fullscreen terminal emulator when launched outside a TTY. |
| Input/terminal modes | Raw-mode dependency seemed unnecessary/risky. | Canonical line input via scanner; terminal handles editing; app echoes prompt/scrollback; no new terminal dependency. Documented arrow-history is not app-provided. |
| Terminal size | Needed width/height on Linux and Windows without new downloads. | Linux `x/sys/unix` `TIOCGWINSZ`; Windows `GetConsoleScreenBufferInfo`; fallback env/80×24; `golang.org/x/sys` was already transitive (promoted to direct, no new module download/CGO); Linux and Darwin cross-builds passed. |
| Updater in station | Background update logs must not corrupt TUI, and activation needs terminal restore and server shutdown. | `updaterLoop` takes injected `logf` (station sends to background channel, appended without clearing user input); activation returns from TUI (defer restores terminal), `Activate()` swaps, server `Shutdown()` before `spawnSelf()`/`--exit-on-update`; same verified flow as `serve`. |
| Non-TTY fallback | Tests/scripts need deterministic behavior. | `isTerminalWriter` check; non-TTY runs plain banner + normal REPL while server still started; tested with piped `add/list/stats/exit` persisting to SQLite. |
| Nested server commands | `serve` inside station would try to bind the same port. | TUI refuses nested serve/station aliases with clear message. |
| Rendering tests | Browser test cannot drive a native TUI. | Unit tests assert frame content: header stats/url, separator width, text wrapping, tail clipping to body rows, prompt row/cursor position, ANSI clear/alternate-home markers. |
| Live run | Owner asked to run the application, not just frontend. | Built v0.1.3; launched `invc.exe -db dev.db station --addr 127.0.0.1:8139 --base-path /invc --no-update` as process PID 32816; health v0.1.3; process alive awaiting terminal input; Playwright `/scan` frontend test ran against the station-hosted server and passed all checks. |

## Verification (actual)

- `gofmt -l .` empty, `go vet ./...` clean, `go test ./...` all packages pass.
- Cross-build Linux amd64 + Darwin amd64 compile check passed; `scripts/build.ps1`
  cross-build run for release (6 targets + `SHA256SUMS`).
- Station-piped run printed banner/server/scan URL, executed `list`/`stats`, and
  persisted commands to SQLite.
- Live station server health: `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.1.3"}`.
- Frontend via live station: all Playwright checks passed (lookup, take 1,
  stock 1 restore, C-002 Enter, empty bin, 0 overflow, no external requests, no
  console/page errors); sample DB restored to C-001 qty 50, C-002 qty 2.

## Limits / next

- TUI uses canonical input (no in-app arrow history/tab completion/resize live
  redraw until next command); no mouse/graph/theme/browser UI by design.
- Windows fullscreen depends on the console host window (Windows Terminal/PowerShell
  already maximise normally); Linux launcher covers fullscreen terminal emulators.
- Phase 4 packaging/deploy (Windows service wrapper, Linux install helper, CI
  cross-build workflow, signing) remains next; Phase 3 ML is gated.
