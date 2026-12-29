# ADR 0024 — Fullscreen toggle/windowed, exit/quit and Ctrl+C close the station

- **Status:** Accepted / Implemented (2026-12-29, v0.9.3)
- **Deciders:** Owner ("typing fullscreen again or windowed should window the
  screen, typing exit or quit should quit. and control c should actually close")
- **Related:** `internal/server/app.html`, `internal/server/server.go`,
  `internal/server/handlers.go`, `internal/cli/station.go`, ADR 0017/0022

## Context

`/fullscreen` always requested `{fullscreen:true}`; there was no command to return
to windowed mode except Esc. The station page had no `exit`/`quit` handling, and
Ctrl+C in a browser prompt did copy/nothing instead of closing the app window.
The owner wants command-prompt-like window and process lifecycle from inside the
station window.

## Decision

- **Fullscreen toggle + windowed:** `/fullscreen` and `fullscreen` call
  `requestWindowMode(!isFullscreen())`, so a second invocation returns to
  windowed; `windowed`/`/windowed`/`window`/`/window` call
  `requestWindowMode(false)` unconditionally. Esc still peels layers and leaves
  fullscreen. Palette entries updated (`toggle fullscreen`, new `windowed`).
- **Exit/quit:** intercept `exit`, `quit`, `/exit`, `/quit` in the station page
  `run()`, clear input/menus and call `POST /api/v1/station/quit`. The server
  gains `SetQuit(fn func() error)` (only installed by `invc station` window mode)
  and `POST /api/v1/station/quit`: responds `{ok:true}`, flushes, then calls the
  callback after 80 ms. `cmdStation` wires a buffered `quitCh`; the station loop
  handles it like an interrupt signal (`stopUpdater`, `win.Close()` to kill the
  dedicated browser process, `ls.shutdown()`), so the station process exits and
  the window closes. Headless `serve` leaves the callback nil and returns 501.
- **Ctrl+C:** a document keydown listener catches Ctrl+C (no alt/shift) when the
  target is not the editor textarea or a non-prompt input and the editor is not
  open; it prevents default and calls `quitStation()`. Inside the settings editor
  Ctrl+C remains copy.

## Consequences

- Window/session lifecycle is now controllable from the prompt: toggle/window,
  exit/quit, Ctrl+C; palette includes `windowed`, `exit`, `quit`.
- The OS window close button still only closes the browser window (station server
  keeps running as documented), and headless `serve`/`station --no-window` cannot
  be quit through the page (501) so a remote client cannot stop a shared server.
- TUI/CLI REPL semantics remain unchanged (`exit`/`quit` leave; Ctrl+C signal
  stops the console process).
