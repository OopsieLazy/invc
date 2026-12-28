# ADR 0007 — Embedded command window frontend (Chromium/Edge app mode) as default station UI

- **Status:** Accepted / Implemented (2026-12-26, v0.1.4); extends ADR 0006.
  Window chrome/sizing amended in ADR 0013 (v0.1.9: Linux terminal titlebar,
  default 1024×640 window).
- **Deciders:** Owner (asked for a real window / "qt frontend or something",
  referencing the original INV.OS window that looked like its own cmd/cli),
  Agent
- **Related:** `internal/server/app.html`, `internal/server/app.go`,
  `internal/cli/command.go`, `internal/cli/window.go`, `internal/cli/station.go`,
  `internal/cli/serve.go`, `docs/scanning.md`, original `invos/cmd/invos/window.go`

## Context

v0.1.3 added `invc station` as a full-screen *native terminal* TUI. The owner
reviewed it and pointed out the station has no actual window/UI; the original
INV.OS opened a dedicated window that looked and acted like its own cmd/cli
(embedded single-file HTML terminal UI served by the Go binary and launched in
Chromium/Edge `--app=` mode). They asked for "a qt frontend or something" and
wanted the cmd information to be clean rather than a messy terminal dump.

## Decision

1. **Mirror the original INV.OS window model: embedded single-file HTML UI +
   Chromium/Edge app mode, keeping one static Go binary.** `internal/server/app.html`
   is a self-contained terminal-styled command window (inline CSS/JS, no framework,
   no external assets, inline empty favicon dominated by the existing CSP). The
   server serves it at `<base>/` and `<base>/app`.
2. **Dedicated app window launcher** (`internal/cli/window.go`, ported from
   `cmd/invos/window.go`): finds Chromium/Edge/Chrome on Windows/Linux/macOS and
   runs `--app=<url> --user-data-dir=<data>/window --no-first-run
   --no-default-browser-check --disable-background-networking`, with
   `--start-fullscreen` when `--fullscreen`/`kiosk` is requested, else window size
   1180×780. If no Chromium-family browser exists it falls back to `rundll32
   FileProtocolHandler` / `open` / `xdg-open` default browser. No Qt, WebView,
   CGO, or GUI toolkit dependency (keeps cross-compiles one binary).
3. **Station command defaults to the window app:** `invc station` (aliases `app`,
   `gui`, `window`) starts DB + in-process HTTP server and opens the app window.
   `--fullscreen` (aliases `kiosk`, `fullscreen`) adds fullscreen; `--no-window`
   runs headless serve mode; `--tui` (alias `tui`) keeps the v0.1.3 full-screen
   terminal TUI for SSH/kiosk TTY/fallback. If the window cannot be opened on an
   interactive terminal, it falls back to TUI with a clear message.
4. **No duplicated command implementation in JavaScript:** the window's prompt
   sends each line to `POST <base>/api/v1/command` `{input}`; the server invokes
   the existing Cli App dispatcher (`App.ExecuteCommand`, serialized by a mutex,
   request context for attribution, output captured) and returns
   `{ok, output, error?, stats}`. This guarantees the window and terminal share
   the exact same grammar, validation, undo, and output. Dangerous nested server
   commands (`serve`, `station`, `tui`, etc.) are refused; `exit` explains how to
   stop the station process (Ctrl+C / close process).
5. **Clean cmd-style UI information design:** dark terminal palette (Campbell-like
   `#0c0c0c` background, cyan prompt/IDs, amber warnings, red errors, dim hints),
   fixed header with brand `INVC`, version, and live stats (`N items · N pcs ·
   N low · N projects · N bins`), scrollable log with distinct command blocks
   (`invc>` + output styled by line type: warn LOW/SHORT, error, dim metadata),
   welcome panel with help/scan link, fixed bottom prompt with placeholder/hint,
   command history (↑/↓), first-word Tab completion, `clear`, and an optional
   `key` token bar (localStorage per window profile) for `--require-key`
   deployments. `role="log" aria-live="polite"`, labelled input, focus returns to
   prompt, no horizontal overflow at 1280 and 390 widths, no external requests.
6. **Linux launcher simplified:** `scripts/invc-station.sh` runs
   `invc station --fullscreen "$@"` (the app window handles fullscreen itself;
   terminal emulator fallback is no longer needed for the default path; `--tui`
   remains for true terminal/kiosk console). Desktop entry remains a launcher.

## Options considered

| Option | Chosen | Alternative | Why not |
| --- | --- | --- | --- |
| Window frontend | Embedded single-file HTML in Chromium/Edge app mode | Qt (QML/Widgets via CGO or Qt binding) | Qt adds CGO/native toolchain per OS, huge binary/runtime, breaks single-binary cross-compile; original INV.OS already proved app-mode window pattern |
| UI language logic | `/api/v1/command` -> existing Go CLI dispatcher | Reimplement commands in JS | Avoids drift/duplicate CRUD/undo/validation; keeps one source of truth |
| Station default | App window | TUI only | Owner asked for real window/UI like INV.OS; TUI had no window and looked like raw terminal output |
| TUI | Kept as `--tui` | Remove | Useful for SSH, tty kiosk, headless/no-browser hosts, fallback |
| Terminal look | Dark Campbell cmd palette, structured blocks | Full web dashboard / graph | No glitter/graph request; command-line identity preserved |
| Window close detection | Station runs until Ctrl+C/stop (like INV.OS launcher) | Kill server when browser process exits | Chromium launchers hand off/spawn and exit early; tying lifecycle to launcher caused premature shutdown in testing |

- **Amendment (2026-12-26, v0.1.5):** the UI layout/styling decisions in this ADR
  were refreshed in ADR 0008: `app.html` now copies the original INV.OS terminal
  shell (department home, live search, `/` palette, ghost examples, block cursor,
  prompt-in-flow, clickable rows). The app-window launcher, `/api/v1/command`
  bridge and default station modes remain as decided here.
- **Amendment (2026-12-26, v0.1.6):** palette refined in ADR 0009 to pure black cmd
  with no blue, square corners and crisp monospace; idle cursor hidden while typing.

## Consequences

**Positive:** station now opens its own "INVC" command window like the original
INV.OS; full command language works in the window with clean readable output;
mobile `/scan` and remote CLI still hit the same server/DB; no Qt/WebView/CGO;
Linux fullscreen via `--start-fullscreen`; TUI/headless modes still available.

**Negative / limits:** closing the window does not currently stop the station
server process (Ctrl+C/Stop-Process/service stop does — matching the old
INV.OS launcher model); a Chromium-family browser must be installed for a
dedicated app window (fallback is the default browser tab); window UI is a
text/command interface, not a visual graph; TUI still has canonical-input limits.

## Verification

- Go: `go test ./...` covers `/`, `/app` app HTML, `/api/v1/command` real CLI
  dispatcher (`add`, `list`, nested `serve` refusal), `/scan`, station TUI render
  and station options/window args.
- Real station run: PID 32368, health v0.1.4, Edge app window title `INVC`
  (PID 14728); Playwright app window test passed: load/header/stats/welcome,
  `list`, `add` → stats 3 items, `take` + two `undo` → stats 2 items, error red
  line, search fallback, ArrowUp history, token bar toggle, 0 overflow at 1280
  and 390, clear, no external requests, no console/page errors, screenshot
  `%TEMP%\invc-app-window.png`. `/scan` frontend test also passed against the same
  station; dev.db restored to 2 sample items.
