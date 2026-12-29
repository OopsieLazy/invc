# ADR 0018 — `look` and `check` word-friendly commands

- **Status:** Accepted / Implemented (2026-12-29, v0.6.0)
- **Deciders:** Owner ("add check and look for commands that work like count,
  think like the great dungeon zork having like words work... keep similar to
  cmd/foot commands"; clarified: look = context viewer, check = audit + optional
  count, phrasing similar to cmd/foot commands), Agent
- **Related:** `internal/cli/words.go`, `internal/cli/app.go`,
  `internal/store/maintenance.go`, `internal/server/handlers.go`,
  `internal/server/app.html`, `docs/api.md`, ADR 0011/0016

## Context

Neither `look` nor `check` existed in the roadmap/manual; the closest existing
commands were `info <C-ID|bin>` (full card + recent log), `list`/`find`/`map`,
`low`, `health`, and `count <C-ID|bin> <actual>` (cycle-count mutation with
undo + `countlog`). The owner explicitly added the commands and chose:

- `look`: context viewer — shelves map with no target; item info for a C-ID;
  bin contents for a bin; shelf listing for a department/section; search for
  text.
- `check`: audit + optional count — read-only stock/min/LOW/last-counted/count
  history for an item/bin; `check <ref> <actual>` records a cycle count like
  `count`; no-arg/low audits low stock; `check health` checks health.
- Phrasing: keep it close to the existing cmd/foot command grammar, accepting a
  few Zork-like prepositions/aliases rather than a broad natural-language parser
  rewrite.

## Decision

1. **`look` context viewer** (`internal/cli/words.go`):
   - `look` / `look around` / `look about` / `look map` → shelf map (`cmdMap`).
   - `look <C-ID>` / `look at [the] <C-ID>` / `examine` / `inspect` / `x` →
     item card (`cmdInfo`).
   - `look <bin>` / `look in [the] bin|drawer <bin>` → bin contents
     (`cmdInfo` bin); 1- or 2-digit numeric scope (`look 1`, `look 15`,
     `look shelf 15`) lists department/section (`cmdList`).
   - `look <text>` / `look for <text>` / `look up <text>` → inventory search
     (`cmdList` find semantics); `look up <C-ID|bin|INV:...>` resolves the
     reference (item/bin/scan) first.
   - Leading articles (`the/a/an`) and locator nouns (`bin/drawer/shelf/section/
     department/dept/item`) are ignored only when followed by a real reference,
     so searching `"drawer handle"` still works.
2. **`check` audit + optional count** (`verify` alias):
   - `check <C-ID|bin|text> [actual]`: strips optional `on/at/in`, articles and
     locator nouns; optional final integer is the actual counted quantity.
     - Read-only audit prints C-ID/name, bin + department/section labels,
       `stock N pcs  min M  ok|LOW`, last counted timestamp (or `never`), and the
       item's recent count history (up to 5 entries with expected/actual/delta).
     - With `<actual>`, records the count through the same transactional
       `Store.RecordCount` + undo/log path as `count`, printing
       `counted C-### name: N (was M)`. A multi-item bin with an actual returns
       the same “name a C-ID” error as `count`; a bin with one item works.
     - A non-reference text target resolves by search when unique; multiple
       matches return an error listing the candidate C-IDs, none returns
       `no item matches ...`.
     - `check` / `check low [scope]` / `check all` list low stock; `check health`
       prints health.
   - Added `Store.CountLogFor(ctx, cid, limit)` (SQLite query using the existing
     `(cid, ts)` countlog index; HTTP route
     `GET /api/v1/items/{cid}/countlog?limit=20`; remote client method) so item
     history is not limited to the shop-wide newest 1000 counts.
3. **No broad parser rewrite:** `take`/`stock`/`count` keep their existing forms;
   `look`/`check`/`examine`/`inspect`/`x`/`verify` are added to the dispatcher,
   CLI help, and station palette/COMMAND_WORDS/ghost examples. Unknown words
   still fall back to search.
4. **Docs/roadmap:** MANUAL/README tables, `docs/api.md`, roadmap/BUILDPLAN
   milestone, CHANGELOG, ADR + review; owner explicitly requested this command
   pair, so it is recorded as owner-approved scope.

## Consequences

**Positive:** users can explore the inventory with `look` (shelves, bin, item,
search, scan code) and audit/check stock with `check` (read-only or count in one
step) using familiar words; item count history is now an indexed query; the
existing command grammar and output style remain intact.

**Negative / limits:** `look`/`check` reserve two words that previously fell
through to search; `look` is intentionally read-only and `check` count only
records one item at a time (multi-item bins need a C-ID); no arbitrary
natural-language sentence parsing; `x` alone opens the map rather than searching
for "x"; count history shows up to 5 recent entries in `check` (full `countlog`
still lists shop-wide/limit).

## Verification

- Go: `gofmt -l .`, `go vet ./...`, `go test ./...` pass. New
  `TestLookAndCheckZorkWords` covers look map/item/dept/section/bin/search/scan
  aliases, read-only check audit, low/health, multi-bin refusal, bin/name
  counts, history ordering/deltas, verify alias, undo restoring qty, negative
  actual, missing item/empty bin, ambiguous search; remote server flow also
  exercises `check`/`look` through `remote.Store` and the new countlog route.
- Playwright: station palette shows `look`/`check`; typing `look C-001`,
  `look in bin 1601`, `check C-001`, `verify C-002` works in the window; existing
  keyboard/inspector/scan/fullscreen suites pass; dev.db restored to C-001 qty
  50, C-002 qty 2.
- Cross-build + packaged archives for v0.6.0 verified.
