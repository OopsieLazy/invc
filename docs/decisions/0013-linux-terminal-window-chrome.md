# ADR 0013 — Linux terminal window chrome and sizing

- **Status:** Accepted / Implemented (2026-12-28, v0.1.9); **superseded in part by
  ADR 0014 (v0.2.0)** — the in-page Linux titlebar and decorative window controls
  were removed and replaced by real fullscreen + Esc-to-windowed behaviour.
- **Deciders:** Owner ("Want the ui to look like a linux terminal window, adjust
  sizing as needed"), Agent
- **Related:** `internal/server/app.html`, `internal/cli/window.go`,
  `internal/cli/station_test.go`, ADR 0007/0009/0010

## Context

After the pure-black cmd palette and streamlined chrome (v0.1.6–v0.1.8), the
window title bar was a single dark strip with only `INVC vX` + `key`, and the
default Chromium app window was 1180×780 with 14px terminal text. The owner asked
for the UI to look like a Linux terminal window and to adjust sizing accordingly.

## Decision

1. **GNOME/Adwaita-style Linux terminal titlebar** (`#bar`, 34px high, flat
   `#2f3033` with `#1b1b1b` bottom rule):
   - left: small square terminal app icon (`>_`), lowercase `invc` title, version
   - right: functional `key` button + three circular window-control glyphs
     (minimise, maximise, close) clearly styled as a Linux terminal headerbar.
     The three window controls are visual only (`aria-hidden`, pointer-events none)
     because the Chromium app window keeps real OS window controls; the `key`
     button remains functional.
   - no stats banner, intro text or middle-dot separators (v0.1.7–v0.1.8 kept).
2. **Terminal sizing tuned for a terminal window:**
   - body font `13px/1.38` (from 14px/1.4), `#term` padding `8px 12px 10px`,
     line min-height `1.38em`, thin 6px grey scrollbar on black, subtle 1px
     inset window outline.
   - default Chromium app window `--window-size=1024,640` (from 1180×780) so the
     station opens at a comfortable Linux terminal-like footprint; fullscreen
     unchanged (`--start-fullscreen`). Narrow/mobile media query keeps 32px bar,
     20px controls and 16px input.
3. **Behaviour unchanged:** black pure palette (no blue), sharp square terminal
   pane, original shell interactions (home departments + COMMANDS, live search,
   `/` palette, ghost, block cursor, clickable rows, keyboard arrows/Enter/Space,
   PageUp/PageDown, history/Tab/Ctrl keys) and `/api/v1/command` Go CLI bridge.
4. Docs/screenshot refreshed; default window size test updated.

## Consequences

**Positive:** station window now reads as a Linux terminal window (dark headerbar
with icon/title/window buttons, black terminal pane, tighter 13px monospace) and
opens at a more appropriate 1024×640 footprint; all command-line behaviours and
no-blue/streamlined rules remain.

**Negative / limits:** window-control glyphs are decorative until a native
Qt/WebView shell exists (real OS window controls come from Chromium app mode);
closed window still leaves the station server running (stop via Ctrl+C/process);
`key` and browser focus remain the only interactive titlebar control.

## Verification

Playwright v0.1.9 tests against live station:
- titlebar background `rgb(47, 48, 51)`, height 34px, app icon `>_`, 3 `.wbtn`
  controls incl close, body font 13px, `#term` 1024×606 at 1024×640, no overflow;
- full v0.1.7 UI checks and v0.1.8 keyboard navigation checks all still PASS;
- screenshot refreshed. `go test ./...` updated for 1024×640 window args.
