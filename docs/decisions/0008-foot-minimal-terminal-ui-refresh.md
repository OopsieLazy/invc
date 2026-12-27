# ADR 0008 — Foot-minimal terminal UI refresh copying the original INV.OS terminal shell

- **Status:** Accepted / Implemented (2026-12-26, v0.1.5); palette refined in
  ADR 0009 (v0.1.6: pure black cmd, no blue, square corners, crisp monospace);
  layout and original-shell interactions below remain unchanged
- **Deciders:** Owner (asked to copy much of the original UI, make it look similar
  to foot — minimalistic and quick — and continue building), Agent
- **Related:** `internal/server/app.html`, `internal/server/app.go`,
  original `invos/internal/web/ui/index.html`, ADR 0007

## Context

v0.1.4 introduced the embedded command window in Chromium/Edge app mode, but its UI
was a simpler block-oriented form. The owner reviewed it and asked to copy much of
the original INV.OS terminal UI and restyle it to feel like **foot** — a minimal,
fast, flat Wayland terminal emulator — so the station window looks and behaves like
its own clean cmd/CLI rather than a styled web form.

The original INV.OS terminal shell had: one scrollback `#term` containing `#out`,
`#live`, and a prompt row **in the flow** (the prompt is the last line of output,
not a pinned bar), a block cursor when empty, ghost example text, live item search
as you type with clickable/selectable rows, a `/` command palette, history
(↑/↓), Tab completion, line classes (`.g/.d/.a/.w/.c`), a department-index home
screen with a COMMANDS row, and clickable C-ID rows. The graph/photo/theme/PWA
parts are not applicable to INVC.

## Decision

1. **Copy the original terminal-shell structure and interactions** into
   `internal/server/app.html`:
   - `#bar` titlebar → `#term` (`#out`, `#live`, `#promptrow` with `#ps1 › `,
     `#idle` block cursor, `#ghost`, `#cmd` input) — prompt in flow with
     `margin-top:auto`, exactly like the original terminal shell, so it scrolls
     with scrollback.
   - Home screen loaded from `/api/v1/depts` + `/api/v1/stats`: INVC title/version,
     type-to-search hint, phone scan path, department rows with item/piece counts
     (clickable → `list N`), and a `COMMANDS` row (click/`/` opens palette).
   - Live item search for non-command fragments: `/api/v1/items?q=...&limit=8`;
     rows show C-ID, bin, qty, name (LOW amber), clickable + ↓/↑ selection,
     Enter opens `info C-###`. Guarded by 90 ms debounce and stale-query check.
   - `/` command palette with filter, ↑/↓ selection, Tab cycle, clickable rows;
     fill-commands prefill the prompt (and ghost example), run-commands execute.
   - Ghost examples: full example strings (`add "10k resistor" x50 @1101`, take,
     stock, move, edit, del, info, find, labels, project, build, scan, merge,
     count, import, export) show the untyped remainder behind the cursor, erasing
     as you type; block cursor `#idle` shows when input is empty.
   - History ↑/↓, Tab first-word completion (command list), clickable C-ID output
     rows (click → `info C-###`), output line classing (errors red, LOW/SHORT
     yellow, system meta dim, C-IDs cyan), Ctrl+L clear, Ctrl+U/W/A/E line keys,
     Esc closes menu/live/clears input.
   - Commands still run via `POST /api/v1/command` through the Go CLI dispatcher;
     no command logic is duplicated in JS. `clear`/`cls` is handled client-side.
2. **Restyle to a minimal foot-like palette:** flat solarized-dark defaults
   (`--bg:#002b36`, `--fg:#839496`, `--dim:#586e75`, `--bright:#fdf6e3`,
   `--cyan:#2aa198`, `--yellow:#b58900`, `--red:#dc322f`, `--green:#859900`,
   `--panel:#073642`), no gradients, glow, drop shadows, rounded cards or external
   fonts; standard monospace stack; compact 28 px title bar; thin 6 px scrollbar;
   inverse-video selection; wrapping at ≤760 px with 16 px input to avoid mobile
   zoom. Footer is not pinned; prompt lives inside `#term` in flow.
3. **Staleness protection:** `/`, `/app` and `/scan` HTML responses now send
   `Cache-Control: no-store` so a long-lived Chromium/Edge window profile cannot
   keep serving an old embedded UI after an update.
4. **Not copied (deliberately out of scope):** graph canvas/3D/HUD, photos/cards,
   theme picker/settings screens, PWA/service worker, legacy import, mobile
   pinch/keyboard-specific graph logic, command wizard screens. INVC keeps its
   smaller command surface.

## Options considered

| Option | Chosen | Alternative | Why not |
| --- | --- | --- | --- |
| Look/feel | Foot-like flat solarized-dark minimal terminal | Keep v0.1.4 block UI / INVOS Campbell cyan-glow styling | Owner asked foot-minimal similarity; no decoration/glow |
| UI surface | Copy original terminal shell behaviours | Full web dashboard/recreate graph | "without all the graph flutter"; command-first remains |
| Command execution | Server `/api/v1/command` → Go CLI | JS reimplementation | One source of truth for grammar/undo/validation |
| Search | Live REST item preview + click info | Server text output only | Copies original live-search usability without duplicating rules |
| Prompt placement | In `#term` flow with auto top margin | Fixed footer bar | Matches original recent design: prompt is last line of output |

## Consequences

**Positive:** station window now closely resembles the original INV.OS command
terminal feel and interactions while staying minimal/flat like foot; no new
dependencies; no graph/browser bloat; live search, `/` palette, ghost examples,
block cursor, clickable rows and department home all work; stale HTML cache issue
fixed.

**Negative / limits:** theme picker/graph/photo/etc intentionally absent; live
search only for non-command fragments; ghost examples are fixed inline strings;
output is plain text lines (no rich info-card/pick-list forms); closing the app
window still does not stop the station process.

## Verification

Playwright app-window test against live station v0.1.5 passed all checks: foot
background `rgb(0, 43, 54)`, original-like home (departments + COMMANDS), prompt
inside `#term`, idle block cursor, click department → list, clear, live search +
ArrowDown selection + Enter info, ghost remainder `ke C-001 5`, `/` menu filter +
fill, add/take/undo stats updates, red error line, clickable output row → info,
token bar toggle, ArrowUp history, 1280/390 no overflow, no external requests, no
console/page errors; `/scan` test remains green. Screenshot stored at
`docs/assets/app-window.png`.
