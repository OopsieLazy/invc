# ADR 0021 — Classic cmd titlebar, settings tokens, vim/nano settings editor, Excel-style department grid

- **Status:** Accepted / Implemented (2026-12-29, v0.9.0) — Phase 6 refinement
- **Deciders:** Owner (department grid should read like Excel with a centered/large
  department header and spelled-out *pieces*; add dummy parts for testing; style
  the OS bar/scrollbar like the classic Windows Command Prompt screenshot; add a
  `Settings` command menu for names/operator/departments/UI tokens and a `/vim`
  or `/nano` text-editor style settings screen), Agent
- **Related:** `internal/server/app.html`, `internal/cli/settings.go`,
  `internal/cli/app.go`, `internal/cli/window.go`, `internal/cli/window_windows.go`,
  `internal/cli/window_other.go`, `internal/cli/station.go`,
  `internal/server/server.go`, `internal/server/handlers.go`,
  `scripts/demo-parts.csv`, ADR 0009/0014/0019/0020

## Context

The v0.8.0 Fallout department table had two rough edges: its header and rows used
different font sizes with `ch` grid tracks, so columns drifted, and the banner/table
still read like a listing (`N items | M pcs`). The station window relied only on the
browser's native app-mode titlebar, and there was no in-app way to rename the shop,
operator, departments or UI colours without typing individual commands. The owner
asked for an Excel-like grid with a centered/large department heading and `pieces`
written out, dummy parts for testing, a classic Command Prompt style OS bar and
scrollbar, a selectable settings menu, and `/vim`/`/nano` editor-style editing.

- **ADR 0021 is partially superseded for window chrome by ADR 0022 (v0.9.1):**
  the in-page `#winbar` / `window/control` endpoint were removed so the native app
  window bar is the only OS bar; settings tokens/editor and the department grid
  remain (with the v0.9.1 line cleanup and prompt template).

## Decision

### 1. Department view: centered banner + Excel-like grid

- The department banner is centered: kicker `DEPARTMENT n`, large department
  name, and `N items | M pieces` (with `piece`/`pieces` spelled out; no `pcs`).
- Header and rows share the same 13px font-size for grid track calculation
  (header cells themselves are 11px letter-spaced green); columns are
  `9ch 6ch 22ch 10ch 6ch 5ch 10ch 7ch minmax(0,1fr)` and cells have right-hand
  single-pixel borders, giving a crisp spreadsheet grid. At <=760px secondary
  columns collapse; no horizontal overflow at 390px.
- `scripts/demo-parts.csv` is a tracked 72-row fixture covering every department,
  used to populate `dev.db` through normal `import` (one undoable step); the
  existing C-001/C-002 test items are preserved.

### 2. Classic cmd window bar + scrollbar

- The page draws `#winbar`: a 26px dark title bar with a bordered `C:\_` icon, a
  title text (default `Command Prompt - INVC`, prefixed by `shop_name` when set),
  and real `<button>` controls for minimize, maximize/restore and close. The bar is
  hidden while fullscreen (`body.isfullscreen`).
- `#term` uses a 16px classic-style scrollbar with visible track/thumb colours from
  CSS variables (`--scroll-track`, `--scroll-thumb`).
- Minimize/close call `POST /api/v1/window/control`; maximize calls the existing
  `POST /api/v1/window/fullscreen` endpoint (the button toggles fullscreen/restore
  and updates its label). On Windows the station uses Win32 `ShowWindow(SW_MINIMIZE)`
  and `PostMessage(WM_CLOSE)` on the dedicated window; Linux uses `xdotool`; other
  platforms report that native controls are unavailable. Headless `serve` returns
  `501` with a readable message; actions never affect a browser tab the station does
  not own.

### 3. Settings tokens (`settings` command, menu, editor)

- New `internal/cli/settings.go`: `settings` / `settings list` / `settings show`
  prints a key = value document; `settings get <key>` and
  `settings set <key> <value>` read/write it. Keys:
  - `shop_name` (`meta.shop_name`)
  - `operator` (local `who` config, same as `who <name>`)
  - `dept.0` … `dept.9` (`Store.SetDept`, rename a department)
  - `ui.prompt` (nonempty, <=8 runes), `ui.page_size` (10–500; department page
    size), `ui.title` (<=80 runes), and hex colour tokens `ui.color.bg/fg/dim/
    bright/accent/green/yellow/red/title_bg/title_fg/title_border/scroll_track/
    scroll_thumb` (`#rgb` or `#rrggbb`).
- UI tokens are stored in SQLite meta as `settings.<key>`; departments remain in
  `depts`; operator stays a client config value (attribution, not authentication).
  Validation lives in the CLI so every surface (one-shot CLI, station `/api/v1/
  command`, menu, editor) applies the same rules.
- `/settings` (or `settings` in the palette) opens a selectable terminal menu
  listing every key with its current value plus `edit settings file (vim / nano)`
  and `access token (key)`. Clicking/activating a key fills the prompt with
  `settings set <key> `; Backspace on an empty prompt returns to departments.
- `/vim`, `/nano` (also `vim`/`nano` and `settings edit`) open a full-screen
  `settings.cfg` overlay: line-number gutter, monospace textarea, status bar.
  Ctrl+S parses `key = value` lines (comments/blank lines ignored), sends only
  changed keys through `POST /api/v1/command` as `settings set`, re-reads the
  canonical document, applies UI tokens (CSS variables, prompt, titlebar title,
  department page size) and marks home for refresh. Esc warns once on unsaved
  changes and discards/closes on the second press.

## Consequences

- Settings are tokenized, validated and editable without a separate form stack;
  unknown keys are rejected. Multi-key editor saves are applied key-by-key (each
  key validation/mutation is atomic; a failure stops at the bad line and reports it
  in the editor status bar rather than pretending everything saved).
- The in-page cmd titlebar is intentionally styled like classic Command Prompt; the
  native Chromium/Edge app window still supplies OS chrome when windowed. Titlebar
  controls are only wired for the dedicated station window and gracefully report an
  error in headless/fallback-browser modes.
- `ui.page_size` changes department paging only; CLI `list` keeps its existing
  default/limits. Dummy data remains local (`dev.db` is ignored); only the CSV
  fixture is tracked.
