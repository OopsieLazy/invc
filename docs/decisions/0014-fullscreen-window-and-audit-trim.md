# ADR 0014 — Real fullscreen window, Esc-to-windowed, and codebase audit trim

- **Status:** Accepted / Implemented (2026-12-28, v0.2.0)
- **Deciders:** Owner ("fullscreen that hides the OS bar and Esc that returns to
  normal mode"; "audit the entire codebase, refactor/trim obsolete, useless, or
  combinable parts"), Agent
- **Related:** `internal/server/app.html`, `internal/cli/window.go`,
  `internal/cli/window_windows.go`, `internal/cli/window_other.go`,
  `internal/cli/station.go`, `internal/server/server.go`, `internal/server/handlers.go`,
  `internal/store/store.go`, ADR 0006/0007/0013

## Context

v0.1.9 drew a Linux-terminal-style header (`#bar`, 34px `#2f3033`) with an app icon,
title/version, `key` button and three decorative min/max/close glyphs *inside* the
embedded page. Those glyphs were not real OS window controls, and the real
Chromium/Edge app window still supplied the OS title bar in normal mode. The
default window was 1024x640, and `--fullscreen` passed `--start-fullscreen` (which
does hide the Windows taskbar and cover the screen), but pressing **Esc did not
return to a normal window**: Chromium/Edge only exits browser-level fullscreen on
F11 (the on-screen hint says so), not Esc. Esc was also always `preventDefault()`ed
by the page.

A full-codebase audit at the same time found code left over from the parent INV.OS
app that INVC never calls:

- `Store.SharedParts`, `GET /api/v1/shared-parts` and the remote/store
  implementations existed only for the removed INV.OS galaxy view.
- `Store.BulkUpdate`, `ItemPatch`, `POST /api/v1/items/bulk-update` and the remote
  implementation were left from a `tidy apply` / doctor-repair flow that INVC does
  not have.
- `App.UpdatedExe` was an unused field, `ops.go` had a placeholder
  `var _ = context.Background`, and package/help comments still mentioned the old
  layout or middle-dot (`·`) separators.
- CLI `stats`, `health`, `map`, help/usage text and the `/scan` page still emitted
  middle-dot separators even though the window UI had banned them.
- When `--base-path` was configured and a reverse proxy stripped the prefix,
  `isAppPath` accepted `/`, `/scan`, `/api/...` but not `/app` or `/info`.

## Decision

1. **Remove the in-page OS/titlebar and fake window controls.** The embedded page
   is one pure-black terminal pane filling the whole window (`#term` starts at the
   top, prompt in flow). `key` remains a command (and opens the token bar); window
   decoration belongs to the real OS/Chromium window. Default window stays
   1024x640.
2. **Fullscreen hides the OS bar.** `--fullscreen` (aliases `kiosk`, `fullscreen`)
   still launches with `--start-fullscreen`, now paired with
   `--window-size=1024,640` so leaving fullscreen restores the normal footprint.
3. **Esc returns from fullscreen to the normal window.** Esc keeps its layered
   behaviour (selection -> menu/live results -> typed input). When there is
   nothing left to clear and the window is fullscreen, the page calls
   `POST <base>/api/v1/window/fullscreen` with `{"fullscreen":false}`.
   - `invc station` installs a `WindowControl` callback on its in-process server
     only in dedicated-window mode (`Server.SetWindowControl` is mutex-protected).
   - Windows (`window_windows.go`, build tag `windows`, no CGO) finds the browser
     window owned by the launched process, checks its rect against the monitor's
     rect, and if it really is fullscreen focuses it and sends F11 with
     `keybd_event` (the same key a user would press); it is a no-op when already
     windowed.
   - Linux (`!windows`) tries `xdotool key F11`; macOS tries System Events
     Ctrl+Cmd+F; both are best effort because synthetic keys depend on the desktop
     session / Accessibility permission. Native F11 (Windows/Linux) and
     Ctrl+Cmd+F (macOS) remain fallbacks; the endpoint returns a clear error if no
     dedicated window exists (headless `serve` or default-browser fallback).
   - The endpoint is covered by the existing same-origin write guard, private
     network guard and token middleware; it only controls the station's own app
     window.
4. **Trim obsolete code and fix the audit findings:**
   - removed `SharedPart`, `ItemPatch`, `Store.SharedParts`, `Store.BulkUpdate`,
     their SQLite/remote implementations, the two HTTP routes and handler methods,
     and their docs/test references (existing old `bulkBefore` undo log payloads
     remain readable for databases written by earlier versions);
   - removed unused `App.UpdatedExe` and `var _ = context.Background`;
   - replaced remaining visible UI/CLI/scan-page middle-dot (`·`) separators with
     ` | ` (or existing spacing);
   - added `/app` and `/info` to stripped-prefix path recognition;
   - changed the station startup line from "close the window or ctrl+c to stop" to
     "press ctrl+c in this terminal to stop" because closing the Edge window does
     not stop the station server;
   - refreshed stale comments/package docs and regenerated
     `docs/assets/app-window.png` without the fake titlebar.
5. **Storage scale answer (no code change):** this single-shop inventory does not
   need Postgres. SQLite WAL with pagination, FTS5 and approximate live search is
   more than enough for a shop's item count and one-writer/handful-of-readers
   pattern, and keeps the one-binary/no-daemon invariant. The `Store` interface
   would allow a Postgres implementation later only if a multi-tenant SaaS product
   is pursued; that is not planned for the shop product.

## Consequences

**Positive:** fullscreen now behaves as expected on the station PC (screen covered,
taskbar hidden; Esc restores the 1024x640 window; second Esc is harmless); the UI
has no fake/decorative OS chrome; the Store/API surface is smaller and no longer
carries galaxy/tidy remnants; visible terminal/scan output consistently avoids
middle dots; stripped-prefix co-hosting works for every page.

**Negative / limits:** Esc-to-windowed relies on a synthetic browser fullscreen key.
It is verified end to end on Windows/Edge (the station host); Linux needs
`xdotool` and Wayland compositors may refuse synthetic keys, macOS requires
Accessibility permission — native F11/Ctrl+Cmd+F always works. Removing the two
unused endpoints is a small API break for any external caller that used
`/api/v1/shared-parts` or `/api/v1/items/bulk-update`; neither CLI nor UI ever
called them. Closing the app window still does not stop the station process.

## Verification

- `gofmt -l .` empty; `go vet ./...`; `go test ./...` (new server tests for the
  window endpoint: bad body 400, no control 501, callback 200/500; stripped `/app`
  `/info` `/scan` 200; fullscreen args include both `--start-fullscreen` and
  `--window-size=1024,640`).
- Real `invc station --fullscreen` on Windows/Edge: initial window rect
  `0,0..1920,1080` (screen 1920x1080, work area 1920x1040 -> OS taskbar hidden);
  Esc -> `10,10..1034,650` (1024x640 window); Esc again unchanged; F11 ->
  `0,0..1920,1080`; Esc -> `10,10..1034,650`.
- Playwright: no `#bar`/`.wbtn`, terminal box `1024x640` starting at `y=0`, `key`
  command opens token bar, windowed Esc clears menu/input without calling the
  window endpoint, all existing keyboard nav and `/scan` tests pass, no middle
  dots in HTML/results, no external requests or console errors; screenshot
  refreshed.
- Cross-build 6 targets into `dist/` with `SHA256SUMS`.
