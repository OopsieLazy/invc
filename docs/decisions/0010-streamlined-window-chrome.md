# ADR 0010 — Streamlined window chrome (no stats banner, no intro lines, no dot separators)

- **Status:** Accepted / Implemented (2026-12-26, v0.1.7); refines ADR 0009
- **Deciders:** Owner ("remove the banner with items pcs low project and bin.
  Streamline. remove top type to search ... phone scanner: /invc/scan. No dots
  between things spacing or /"), Agent
- **Related:** `internal/server/app.html`, `docs/assets/app-window.png`

## Context

After the black cmd palette (v0.1.6), the window still showed a live stats banner
in the title bar (`N items · N pcs · N low · N projects · N bins`), an intro block
on the home screen (`type to search · / or help for commands · ↑↓ history · Tab
complete` and `phone scanner: /invc/scan`), and middle-dot separators in menu/live
hints and command descriptions. The owner asked to remove those and streamline the
window.

## Decision

1. **Remove the title-bar stats banner entirely:** `#stats` element, its CSS, its
   JS renderer and stats fetching are gone. Title bar now shows only `INVC` +
   version on the left and the `key` button on the right. (Stats remain available
   through the `stats` command/API.)
2. **Remove home intro block:** home starts directly with `DEPARTMENTS`, the
   department rows, a blank line, and `COMMANDS` (plain label, no "press /" hint).
   No `type to search…` line, no `phone scanner: /invc/scan` line, no duplicate
   title line.
3. **Remove middle-dot separators (`·`) from all window UI text:** menu/live hints
   use plain spacing (`↑↓ select   ↵ fill   esc close`, `click or ↓ then ↵ opens
   info`), command descriptions use words (`or`), no `·` remains in the UI HTML.
   Slashes are kept where they are part of real content/labels (e.g. department
   names) and paths remain only in the API/scan page, not the app intro.
4. Prompt, block cursor, ghost, live search, `/` palette, clickable rows, history,
   Tab completion, token key bar, line colour classes and all original-shell
   behaviours remain unchanged.

## Consequences

**Positive:** cleaner, quieter black cmd window; top bar is just brand/version/key;
home is the department index immediately; no separator dots or helper clutter.

**Negative / limits:** discoverability hints are reduced; `help` and `/` still list
everything; no live counts at a glance in the window (use `stats` or home rows).

## Verification

Playwright v0.1.7 UI test against live station: HTML contains no `·`; `#stats` does
not exist; title bar has no items/pcs/low/projects/bins words; home begins with
`DEPARTMENTS`; removed intro strings absent; all interactions (dept click, clear,
live search/select/info, ghost, `/` palette, add/take/two undo, red error,
clickable row info, key bar, history, Ctrl+L, 1280/390 no overflow, no external
requests, no console errors) PASS; screenshot refreshed.
