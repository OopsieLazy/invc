# Review — classic cmd titlebar, settings tokens/editor, Excel department grid (v0.9.0)

- **Date:** 2026-12-29
- **Scope:** Phase 6 refinement — centered/large department banner with spelled-out
  `pieces`, aligned Excel-like department grid, tracked dummy-parts fixture,
  classic Command Prompt titlebar + scrollbar, `settings` command/menu, `/vim` and
  `/nano` settings editor, window minimize/close endpoint.
- **Decision record:** `docs/decisions/0021-cmd-titlebar-settings-editor-grid.md`

## Changes

| Area | Change | Evidence |
| --- | --- | --- |
| Department view | Centered banner (`DEPARTMENT n`, large name, `N items \| M pieces`); header and rows share a 13px base for `ch` grid tracks, header cells 11px green; cell borders; 9 columns fit at 1024 and collapse to 4 at <=760px | Playwright: banner computed `align-items:center`, title 22px, stats 15px, `pieces` string; header/row cell x positions equal; STATE not clipped; 390px no horizontal overflow |
| Dummy parts | `scripts/demo-parts.csv` (72 items across departments 0–9) unignored and imported into `dev.db` as one undoable step; C-001/C-002 preserved | `invc import scripts/demo-parts.csv` imported 72 items; dev.db stats 74 items / 2054 pieces / 16 low; import undo on temp copy removed all 72 |
| Classic cmd chrome | `#winbar` 26px dark bar with `C:\_` icon, title, buttons `winmin`/`winmax`/`winclose`; hidden in fullscreen; `#term` 16px scrollbar with track/thumb vars; `POST /api/v1/window/control {action:minimize\|close}`; Windows ShowWindow/PostMessage, Linux xdotool, headless 501 | Server test asserts 501 without callback, 400 bogus action, 200 minimize/close with callback order; Playwright mocks endpoint and checks bar visibility/background, button calls (minimize, fullscreen, close), scrollbar style |
| Settings command | `settings [list\|show]`, `settings get <key>`, `settings set <key> <value>`; keys `shop_name`, `operator`, `dept.0..9`, `ui.prompt`, `ui.page_size`, `ui.title`, 13 hex colour tokens; validation in CLI | `TestSettingsListGetSet` covers list/get/set for meta/dept/config/UI tokens, invalid page size/colour/prompt/dept/unknown key, and store/config read-back |
| Settings menu/editor | `/settings` palette/intercept opens row menu filling `settings set <key> `; Backspace→home; `edit settings file` / `/vim` / `/nano` opens `settings.cfg` overlay with gutter/status; Ctrl+S applies changed keys and UI tokens; Esc warns then discards; home refreshes | Playwright: `/settings` menu rows, clicking shop_name fills prompt, setting shop name updates `#wintitle`; editor load/change operator/dept/page_size/green/prompt/title, Ctrl+S updates meta/depts/CSS/title/prompt/status; Esc closes and refreshes home; `/nano` and `/vim` open editor |
| Palette search | `showMenu` now ranks prefix matches before description/substring matches so `/settings` selects `settings` instead of `config` | Playwright typed `/settings` and Enter opened settings menu |
| Docs | ADR 0021 + review; README/MANUAL/hosting/ARCHITECTURE/known-issues/roadmap/BUILDPLAN/CHANGELOG/HANDOFF/api updates | Docs diff |

## Correctness / safety review

- CLI validation covers all token kinds; metadata writes go through `Store.SetMeta`
  (remote Store implements the same interface), department writes use `SetDept`
  (logged transaction/undo), operator uses existing config/who path. Editor values
  are trimmed and empty keys/lines without `=` are rejected before any command is
  sent; partial failure reports the failing key in the editor status bar. `ui.title`
  and shop name are written with `textContent`, not HTML; colour tokens are
  regex-checked again in the browser before CSS variable assignment. No new
  external resources or CSP changes.
- Window control endpoint validates action (`minimize`/`close` only), accepts at
  most 1 KiB JSON, requires same-origin + auth middleware like other writes, and
  returns 501 when no dedicated window callback is installed. The callback uses the
  station-owned window PID, never an arbitrary window.
- Department grid keeps DOM textContent construction, keyboard selection and
  inspector hooks; the font-size alignment fix removes the header drift found in
  visual inspection. Inspector recent-activity rows now use a `max-content`
  timestamp column so full timestamps stop overlapping the activity text.

## Limits

- Titlebar minimize/close/maximize only control the dedicated Chromium/Edge app
  window; headless serve/fallback browser surfaces a readable error. Linux needs
  `xdotool`; macOS titlebar controls are not implemented (native window controls
  remain). The in-page bar is an additional content-level cmd header; during
  fullscreen it hides so the terminal fills the screen.
- Editor saves changed keys sequentially through `settings set` (no multi-key
  transaction); a bad value stops at that key. `ui.page_size` applies to department
  view paging only. Dummy parts are dev/test data; `dev.db` stays ignored.

## Verification gate

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass.
- Playwright settings/titlebar/dept-grid test PASS (plus alignment/no-overflow
  checks); existing keys, inspector, look/check, fullscreen-command, `/scan`,
  bibliography/photo suites PASS on a clean C-001/C-002 database; seeded dept
  paging test PASS; 390px dept/settings/editor no overflow.
- `scripts/build.ps1 -Version v0.9.0` 6 binaries + 6 zips + 12-entry SHA256SUMS;
  root `invc.exe` v0.9.0; live station restart health v0.9.0.
