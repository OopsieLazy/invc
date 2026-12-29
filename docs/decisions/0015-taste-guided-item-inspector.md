# ADR 0015 — Taste-guided item inspector beside the station terminal

- **Status:** Accepted / Implemented (2026-12-29, v0.3.0); **extended by ADR 0020
  (v0.8.0)** — the inspector rail became the ITEM BIBLIOGRAPHY with HUD-framed
  stored component images and description label; original pure-black hierarchy
  and behavior retained.
- **Deciders:** Owner ("adding to ui as taste dictates (keep a commit of this current
  build it looks good front end right now in case we want to come back)"), Agent
- **Related:** `internal/server/app.html`, `internal/server/server_test.go`,
  `docs/assets/app-window.png`, ADR 0009/0010/0011/0014

## Context

The owner installed the globally available `design-taste-frontend` and
`taste-copywriting` skills and asked to extend the station UI following that
guidance, while preserving the current v0.2.0 front end as a checkpoint if it needs
to be restored. The baseline is kept at annotated tag `v0.2.0` (commit `ef7010d`)
and branch `ui-baseline-v0.2.0`.

INVC still has hard identity constraints from `deepseek.md` and ADRs 0009/0010/0014:
command-first terminal, pure black, neutral/grey text with yellow warnings and red
errors, no blue/glow/gradients/rounded cards/middle dots, no framework or external
assets, prompt as the fast path, and no dashboard replacing it. The taste skill's
useful guidance for a working tool was filtered through those constraints: start
inside the task; pair answers with evidence; put controls by their result; group
labels, values and units at reading size; use space and type hierarchy instead of
cards, badges, uppercase mono eyebrows or decorative rules; recompose for narrow
screens; and test keyboard/pointer behaviour.

## Decision

1. **Add a quiet item inspector beside the terminal on wide screens.**
   - Layout: `#stage` holds the terminal pane plus `<aside id="inspector">`, a
     310px column separated by one 1px line, pure black background, same monospace
     palette. The terminal keeps all of its width when the inspector is closed.
     At `max-width:900px` the inspector is hidden so the phone/small layout stays
     single-column (the `/scan` page remains the phone interface).
   - Hierarchy uses space and scale, not boxes: C-ID dim caption, name bright
     15px, location/parent labels, stock number 20px with `pcs in stock`,
     `minimum N` and `low stock`/`out of stock` when applicable, values grouped in
     a two-column definition list, notes as plain wrapped text, then recent
     activity and added/updated/counted timestamps in dim type. Empty fields are
     omitted. No badges, cards, shadows, rounded corners, uppercase mono labels or
     middle-dot separators.
2. **Inspector follows the task and pairs evidence with actions:**
   - It previews the currently selected inventory row (scrollback list, live search
     or `/` result rows carrying a C-ID) via a debounced fetch of
     `GET /api/v1/items/{cid}` and `GET /api/v1/log?cid=...&limit=4`; section
     labels come from the existing `GET /api/v1/sections` endpoint (cached).
   - Clicking/opening `info C-###` or invoking an action pins the item; clearing a
     selection reverts to the pinned item; the `close` button closes the panel.
   - Four real `<button>` actions sit beside the stock answer: `take 1` and
     `stock 1` run the existing `take`/`stock` CLI command immediately (one
     pcs step), while `count` and `edit` fill the prompt with the command and
     C-ID so the user supplies the value. Actions run through the same
     `/api/v1/command` dispatcher and the inspector refreshes after every command.
   - Avatars/forms are not introduced; the terminal remains the canonical way to
     do arbitrary edits. `clear` closes the inspector; Esc keeps its existing
     layer order (selection, menu/live, input, fullscreen) and never closes a
     pinned item unexpectedly.
   - Coarse pointers get 44px minimum `.tbtn` height; buttons have explicit
     `aria-label`s; the panel is an `aria-label="Item details"` aside and uses
     text labels (LOW state is not colour-only).
3. **No new backend routes or dependencies.** The inspector uses existing JSON
   endpoints; `POST /api/v1/command` stays the single command path. No external
   assets/fonts/scripts; CSP unchanged.
4. **Preserve the baseline.** Tag `v0.2.0` and branch `ui-baseline-v0.2.0` keep the
   pre-inspector front end (including its screenshot at that commit). The new
   screenshot shows the inspector open on `C-001`.

## Consequences

**Positive:** the station now shows item evidence and the next action next to the
selection without leaving the terminal; stock edits are one click away and visibly
refresh in place; the hierarchy follows taste guidance without importing web-app
clutter, photos, shaders or a new palette; keyboard list navigation and all prior
command behaviours are unchanged; narrow screens remain clean.

**Negative / limits:** the 310px rail reduces terminal width on desktop while open
(1024px window leaves ~714px); inspector is desktop-only (hidden <=900px) by
design; selection previews issue small local reads (debounced 70ms, cached
sections) and there is no inline form for arbitrary field editing (use `edit` in
the prompt); inspector data is local to one window and not persisted across
reloads.

## Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` passes, including the
  embedded-page assertions for `id="inspector"`/`Item details` and existing no-dot
  /no-fake-titlebar checks.
- Playwright inspector test against the rebuilt live station: keyboard selection
  previews `10k resistor` with C-ID, `bin 1101`, `ELECTRICAL / RESISTORS`, stock
  50/pcs/minimum, action buttons, recent activity, 310px rail, terminal width
  shrinks without overflow; `take 1` persists qty 49 and refreshes inspector/log;
  `stock 1` restores 50; `count`/`edit` fill the prompt; close restores 1024px
  terminal; clicking row pins `C-002`; live search preview reverts/hides on Esc;
  390px hides inspector and has no overflow; no external requests/console errors.
- Existing keyboard-navigation and `/scan` suites still pass; `docs/assets/app-window.png`
  refreshed with inspector open.
- Cross-build 6 targets + `SHA256SUMS` for `v0.3.0`.
