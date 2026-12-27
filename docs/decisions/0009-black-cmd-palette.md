# ADR 0009 — Pure black cmd palette, sharp corners (no blue)

- **Status:** Accepted / Implemented (2026-12-26, v0.1.6); chrome streamlined in
  ADR 0010 (v0.1.7: stats banner and home intro removed, no middle-dot separators)
- **Deciders:** Owner ("no blue, black like cmd. sharp script, and commandline
  feel"), Agent
- **Related:** `internal/server/app.html`, ADR 0008, `docs/assets/app-window.png`

## Context

v0.1.5 adopted the original INV.OS terminal-shell behaviours with a foot-like
flat **solarized-dark** palette (blue-green `#002b36` background/teal accents).
The owner reviewed the live window and asked for no blue: a black cmd-style
terminal with a sharp script/monospace and command-line feel.

## Decision

1. **Pure black cmd palette, zero blue:**
   - `--bg:#000000`, `--panel:#0a0a0a`, `--line:#333333`
   - `--fg:#cccccc`, `--dim:#808080`, `--bright:#ffffff`, `--accent:#f2f2f2`
   - `--yellow:#f9f1a5` (cmd warning), `--red:#f14c4c`, `--green:#9ccc65`
   - selection inverse `--sel-bg:#d0d0d0` / `--sel-fg:#000000`
   - removes `#002b36`/`#073642`/cyan/blue variables entirely
2. **Sharp script/terminal feel:** no border-radius anywhere (0), flat borders
   only, no shadows/gradients/glow; monospace stack begins `Cascadia Mono`,
   `Consolas`, `Lucida Console`, `DejaVu Sans Mono`; ligatures and font synthesis
   disabled; `-webkit-font-smoothing:none`, `text-rendering:optimizeSpeed`.
3. **Prompt/cursor/details:** prompt `›` and C-IDs use neutral white accent (never
   blue); idle block cursor `#idle` is hidden while typing and shown as inverse
   block only when the input is empty (also fixes a faint cursor-under-text overlap
   from the previous revision); thin grey scrollbar on black.
4. **All v0.1.5 interactions retained:** original shell layout (prompt in flow,
   home department index + COMMANDS, live search, `/` palette, ghost examples,
   clickable rows, history/Tab/Ctrl keys, line classes, no-store HTML caching).
5. **Docs/screenshot refreshed** to the black UI (`docs/assets/app-window.png`).

## Consequences

**Positive:** cmd-like black terminal identity, no blue/teal solarized tint,
sharper square corners/typography, cleaner empty-prompt cursor, all original
shell behaviours preserved.

**Negative / limits:** no theme picker by design; scan page remains its own minimal
light phone page; palette is fixed dark cmd.

## Verification

Playwright UI test rerun against live station v0.1.6: computed body background is
`rgb(0, 0, 0)`; home departments + COMMANDS, prompt in flow, block cursor, click
department, clear, live search/selection/info, ghost, `/` palette fill, add/take/
undo/stats, error line, clickable row info, token bar, history, Ctrl+L, 1280/390
overflow 0, no external requests, no console/page errors — all PASS.
