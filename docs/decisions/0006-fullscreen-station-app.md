# ADR 0006 — Full-screen station application (native terminal UI, no browser)

- **Status:** Accepted / Implemented (2026-12-26, v0.1.3)
- **Deciders:** Owner (asked for the station app that runs server + database,
  fullscreen on Linux, looks/acts command-line like INV.OS without graph flutter),
  Agent
- **Related:** `internal/cli/station.go`, `internal/cli/serve.go`,
  `scripts/invc-station.sh`, `deploy/invc-station.desktop`, `internal/cli/termsize_*.go`

## Context

INVC v0.1.x was command-first with headless `serve` and a bare `/scan` phone page.
That left the station PC itself with no "application" surface: opening the app was
a shell command, and the only browser page was the scan utility. The owner asked
for an application that runs the server holding the database, can run fullscreen
on Linux, and looks/acts like a command line — similar to the old INV.OS station
experience but without the node graph/browser UI.

## Decision

1. **Native terminal UI in the same Go binary:** `invc station` (aliases `app`,
   `kiosk`, `fullscreen`) starts the embedded HTTP/scan/update server in-process
   against the local SQLite database, then uses the alternate screen buffer to
   render a fixed status header, scrollback body, `invc> ` prompt, and hint line.
   If stdin/stdout is not an interactive terminal (pipes, scripts, CI), it prints
   a plain banner and runs the same command loop without ANSI redraws.
2. **Same command language, full station surface:** every CLI command (`add`,
   `take`, `stock`, `find`, `low`, `project`, `build`, `count`, `scan`, `labels`,
   `import`/`export`, `undo`, `recent`, `who`, `doctor`, `backup`, `update`, ...)
   executes through the existing App dispatcher and is echoed into scrollback.
   `clear` clears scrollback; `exit`/`quit`/Ctrl+C restores the alternate screen
   and shuts the server down cleanly. Nested `serve`/`station` commands are refused
   with a clear message because the server is already owned.
3. **Shared runtime:** `startLocalServer` in `serve.go` is the single construction
   path for HTTP server + token/base-path/private-network guards + updater/wake
   channels, used by both headless `serve` and `station`. Station supports the same
   serve flags (`--addr`, `--port`, `--base-path`, `--token`, `--lan`,
   `--require-key`, `--open-to-internet`, TLS cert/key, updater flags) and the same
   verified auto-update activation (`Activate` + `spawnSelf`, or `--exit-on-update`
   for service managers; restores terminal before restart).
4. **Terminal size without a new runtime download:** Linux uses
   `golang.org/x/sys/unix` ioctl; Windows uses `golang.org/x/sys/windows`
   `GetConsoleScreenBufferInfo`; other targets fall back to `COLUMNS`/`LINES` or
   80×24. `golang.org/x/sys` was already a transitive dependency of the pure-Go
   SQLite driver; `go mod tidy` promotes it to a direct requirement (no new module
   fetched, no CGO).
5. **Linux fullscreen launch:** `scripts/invc-station.sh` runs `invc station`
   directly when on a TTY, otherwise launches it inside the first available
   fullscreen terminal emulator (kitty, alacritty, foot, gnome-terminal,
   xfce4-terminal, xterm). `deploy/invc-station.desktop` provides a desktop entry.
   Headless/phone access still uses `serve` or `station`'s embedded HTTP server
   (`/scan`, `/api/v1/...`).
6. **No browser UI, graph, canvas, themes, or framework.** The app is cmd-style by
   construction and remains one binary.

## Options considered

| Option | Chosen | Alternative | Why not |
| --- | --- | --- | --- |
| Station UI | Native terminal TUI in Go | Embedded single-file web UI + Chromium window | Contradicts command-first/no-glitter request; brings browser/PWA/web UI weight back |
| Input mode | Canonical terminal line input + ANSI alternate screen | Full raw-mode readline library | Avoids new terminal dependency; line editing/history remains the user's terminal; reliable on Windows/Linux |
| Runtime sharing | Shared `startLocalServer` used by `serve` and `station` | Duplicate HTTP startup | One path for security/updates/co-hosting; less drift |
| Terminal size | `x/sys` (already transitive) | New `x/term` dependency | No new module download; minimal platform files |
| Linux fullscreen | Launcher script tries fullscreen emulators; alternate screen | Require manual terminal setup | Works from TTY, desktop launcher, and kiosk |

## Consequences

**Positive:** station PC gets an actual full-screen application that owns the DB
and server; same commands as CLI; phone/scan API still served; auto-update works
inside station; no browser/runtime dependency; non-TTY fallback keeps scripts/tests
simple.

**Negative / limits:** canonical input means arrow-history/tab-completion are not
provided by the app itself (shell/terminal line editing or typed commands only);
no mouse; screen resize is picked up on next redraw/command rather than live
SIGWINCH; TUI is not drivable by Playwright-style browser tests, so renderer is
unit-tested and the live app is verified by process+health+frontend scan test;
Windows fullscreen depends on the host terminal window (Windows Terminal/PowerShell).

## Verification

- `go test ./...` includes `station_test.go`: local server health + `/scan` page,
  non-interactive station piped command persistence, wrap/render frame assertions
  (header/stats/prompt/cursor/ANSI fence); `serve_test.go` still covers flags.
- Cross-build Linux and Windows succeeds with platform terminal-size files.
- Live station process started on Windows (`invc.exe -db dev.db station ...`),
  health reported `v0.1.3`, PID owned port 8139, process stayed alive awaiting
  terminal input; `/scan` frontend Playwright test passed against that same
  station-hosted server (lookup/take/stock/C-ID/empty/overflow/no errors).
