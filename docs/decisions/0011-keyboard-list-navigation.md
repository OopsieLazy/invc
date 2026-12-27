# ADR 0011 — Keyboard list navigation in the station window

- **Status:** Accepted / Implemented (2026-12-26, v0.1.8)
- **Deciders:** Owner ("items in departments/compartments and lists should be
  scrollable with arrow keys and enter/space for select")
- **Related:** `internal/server/app.html`

## Context

The embedded command window had clickable department/list rows and live-search
rows, but existing scrollback rows (home department index, `list`/`find`/`low`
outputs) could only be opened by mouse click. The owner asked for keyboard list
navigation: arrow keys scroll/select rows, Enter or Space selects.

## Decision

1. **Unified row selection for scrollback lists:**
   - Each command run gets a batch id; selectable rows appended by that command
     (`#out .line.idx`) form the current list scope (home department rows +
     COMMANDS row are batch 0). Arrow keys move a single `.sel` highlight through
     the current list; the selected row is scrolled into view via
     `scrollIntoView({block:"nearest"})`.
   - ArrowDown from no selection selects the first row; ArrowUp moves back and
     clears selection past the top (so ArrowUp on an empty prompt still recalls
     command history).
   - Enter or **Space** activates the selected row (same action as clicking:
     run `list N`, open `info C-###`, open command palette for COMMANDS). Space
     only selects when something is highlighted; otherwise it types a normal
     space in the prompt.
   - Typing (input event) or Escape clears scrollback selection; Escape clears
     selection before clearing text/menu/live results.
2. **Live search and `/` menu:** live results and menu rows keep their own
   selection; ArrowUp/Down wrap/step, Enter or Space activates (menu fill/run,
   live result `info C-###`); selected rows scroll into view after re-render.
3. **Scrolling:** PageUp/PageDown scroll the `#term` scrollback container by ~80%
   of viewport height; arrow selection also scrolls the highlighted row into view.
   No mouse dependency; mouse click behaviour remains.
4. **Prompt focus stays in `#cmd`** while selecting rows so Enter/Space/arrow
   keys work continuously without Tab-ing or clicking between rows.

## Consequences

**Positive:** departments ("compartments"), inventory lists, live search rows and
palette entries are all operable from the keyboard; long lists scroll cleanly;
Space does not break normal typing; selection is batch-scoped so after running a
list, arrows navigate that list instead of old home rows above it.

**Negative / limits:** selection is not a multi-select/cursor that persists across
commands; after Esc clears selection you re-enter at the first row of the current
batch; no PgUp/PgDn key repeat beyond browser defaults; scrollback from older
batches is reachable via PageUp/PageDown but not arrow selection.

## Verification

Playwright keyboard test against live station v0.1.8 passed: home ArrowDown selects
dept 0 then ELECTRICAL, Space runs `list 1`; list ArrowDown/Up selects C-001/C-002,
Enter opens `info C-001`; live search ArrowDown + Space opens info; Space types
normally when nothing selected; Space picks `/add` palette fill; PageUp/PageDown
scroll terminal; selected row scrolls into view; no console/page errors.
