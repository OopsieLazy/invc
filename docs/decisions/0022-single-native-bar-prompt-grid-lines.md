# ADR 0022 — Single native OS bar, `name@name>` prompt template, clean department grid lines

- **Status:** Accepted / Implemented (2026-12-29, v0.9.1) — refines ADR 0021
- **Deciders:** Owner (two OS bars appeared in the real station window; remove the
  grey Excel lines above/below the green line and add a prominent white divider
  between C-ID and BIN downward from the green line; implement the `name@name>`
  cmd/Linux-style prompt)
- **Related:** `internal/server/app.html`, `internal/cli/settings.go`,
  `internal/cli/cli_test.go`, `internal/server/server_test.go`, ADR 0021

## Context

v0.9.0 added an in-page `#winbar` styled like a classic Command Prompt titlebar.
In Playwright screenshots only the page was visible, but in the actual
Chromium/Edge `--app` window its own native titlebar also existed, producing two
OS-looking bars. Attempts to strip Chromium's client-drawn frame via Win32 style
bits do not remove Chromium's custom-drawn window chrome, so the honest fix is to
keep the single real OS bar (and set its title from settings) instead of drawing a
duplicate in the page.

The v0.9.0 department grid used 1px grey vertical/horizontal cell borders that
read as an Excel spreadsheet. The owner wants only the green header underline to
stay, plus a prominent white vertical divider between `C-ID` and `BIN` running
down the rows below the green line. The prompt was still a fixed `›` glyph; the
owner asked for a `name@name>` cmd/Linux-style prompt such as
`operator@shop>`.

## Decision

### 1. One native OS bar (drop the duplicate in-page titlebar)

- Remove `#winbar` markup/CSS/JS and the `window/control` endpoint/callback and
  platform control helpers introduced in v0.9.0. Native Chromium/Edge window
  controls (minimize/maximize/close) remain; `window/fullscreen` remains for
  `/fullscreen` and Esc.
- `applySettingsFromMap` updates `document.title` from `ui.title` (default
  `Command Prompt - INVC`), prefixed with `shop_name` when set, so the single OS
  bar shows the cmd-style title. The terminal keeps the classic 16px
  grey/dark scrollbar and the settings color tokens that feed it.

### 2. Clean department grid lines

- Remove all grey cell `border-right` rules and row `border-bottom` rules (and the
  header background band); keep `.depthead`'s green bottom border.
- Add `.deptrow .c-bin{border-left:2px solid var(--bright); padding-left:calc(1ch - 2px)}`
  so a 2px white vertical line separates C-ID from BIN below the green line while
  header and row text stay aligned. Shared-font grid tracks and responsive
  collapse are unchanged.

### 3. `name@name>` prompt template

- `ui.prompt` now accepts up to 80 runes and defaults to `{operator}@{shop}>`.
- The page expands placeholders `{operator}`/`{user}`/`{name}` from `operator` and
  `{shop}`/`{station}`/`{host}` from `shop_name`; blank names fall back to
  `invc` and `shop`, so the fresh prompt is `invc@shop>` and becomes
  `alice@Corner Shop>` once configured. A literal value such as `->` or `$` is
  used unchanged. The prompt is used for `#ps1` and for echoed command lines.

## Consequences

- Station UI now has one OS bar; setting `ui.title`/`shop_name` updates the native
  window title live. There is no custom minimize/maximize/close UI or drag
  endpoint; fullscreen/restore still works through the existing endpoint and
  native browser keys.
- Prompt shape is visible out of the box and fully configurable via `/settings`
  or `/vim`; placeholder names are documented in MANUAL/README.
- v0.9.0's `window/control` API route is removed from `docs/api.md` and tests.
- Chromium/Edge title bar colors/buttons stay OS/browser themed (cannot be
  custom-painted without a WebView/Electron shell, which violates the one-binary
  no-extra-runtime invariant).
