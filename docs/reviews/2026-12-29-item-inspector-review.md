# Review — taste-guided item inspector (v0.3.0)

- **Date:** 2026-12-29
- **Scope:** add the item inspector rail to the station window following
  `design-taste-frontend` guidance, without breaking INVC's terminal identity.
- **Baseline preserved:** tag `v0.2.0` / branch `ui-baseline-v0.2.0` (commit
  `ef7010d`, pre-inspector UI).
- **Decision record:** `docs/decisions/0015-taste-guided-item-inspector.md`

## Taste rules applied to a terminal tool

| Guidance | How it is applied |
| --- | --- |
| Start inside the task; controls by their result | Inspector shows the item being examined; take 1/stock 1/count/edit sit directly under stock/location, with prompt fill for commands needing input |
| Pair answers with evidence | Shows bin + department/section labels, stock vs minimum, value/package/part/supplier/source/link/notes, recent activity and timestamps from existing APIs |
| Group labels, values and units at reading size | Stock number 20px with `pcs in stock`/`minimum N`; location on one line; details as a simple definition grid; empty fields omitted |
| Space and type hierarchy, not decoration | One 1px structural divider, spacing and scale only; no cards, badges, uppercase labels, shadows, gradients, rounded corners, neon, or middle-dot separators |
| Match identity and stack | Pure black, neutral grey/white/yellow/red, crisp monospace, inline single-file HTML, no framework/assets/new endpoints |
| Recompose for narrow screens | Inspector hidden at <=900px; terminal stays single-column with no overflow at 390px; `/scan` remains the phone surface |
| Keyboard, accessibility, touch | Real `<button>`s with aria-labels, aside landmark, layered Esc unchanged, prompt remains focus; `.tbtn` gets 44px min height on coarse pointers |

## Functional review

| Area | Result | Evidence |
| --- | --- | --- |
| Selection preview | List/live rows carry `data-cid`; ArrowUp/Down preview through debounced `items/{cid}` + `log?cid=` fetches; clearing selection reverts to pinned item or hides | Playwright inspector test: dept -> list -> ArrowDown opens inspector; live search preview + Esc hides |
| Pinning | Clicking an item row (`info C-###`) or pressing an inspector action pins; close button resets pinned/preview; `clear` closes | Playwright: focus close restores 1024px; row click pins C-002; action survives take refresh |
| Mutations | `take 1`/`stock 1` call `run('take C-00N 1')` through `/api/v1/command`; inspector refreshes after `run`; store read back | qty 49 then 50 read via API; recent log shows `now 49`/`now 50`; dev.db ends C-001 qty 50, C-002 qty 2 |
| Prompt-fill actions | `count`/`edit` set prompt to `count C-00N ` / `edit C-00N ` and focus input | Playwright checks input values; Esc clears |
| No regression | Existing terminal width/height, keyboard nav, live/palette/ghost/cursor, fullscreen Esc, no dots/no titlebar, scan page | Existing v0.2.0 UI/keyboard/scan Playwright suites pass; Go tests pass |
| Security | DOM built with textContent/createElement (no innerHTML), existing token headers, same-origin reads, CSP unchanged, no external requests | `page.on('request')` zero external; server HTML tests pass |

## Verification gate

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass (embedded
  page test now asserts `id="inspector"` and `aria-label="Item details"`).
- Playwright inspector test all assertions PASS; existing keyboard `/scan` suites
  PASS; no console/page errors or external requests.
- Screenshot `docs/assets/app-window.png` refreshed at 1024x640 with inspector open
  on C-001.
- Cross-build `scripts/build.ps1 -Version v0.3.0` -> 6 targets + `SHA256SUMS`.

## Limits / next

- Inspector is hidden at <=900px by design; no inline form for arbitrary field
  edits beyond count/edit prompt fills; take/stock are single-piece quick actions.
- Next: robust full-size-shop backend phase (scale tests, query/index and
  concurrency hardening, maintenance/observability) per the owner's direction.
