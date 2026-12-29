# Review — `look` and `check` word-friendly commands (v0.6.0)

- **Date:** 2026-12-29
- **Scope:** owner-requested `look` (context viewer) and `check` (stock audit +
  optional count) commands with Zork-like phrasing kept close to the existing
  cmd/foot grammar; per-item count history endpoint used by `check`.
- **Clarifications:** owner selected Context viewer / Audit + optional count;
  phrasing "keep similar to cmd/foot commands".
- **Decision record:** `docs/decisions/0018-look-check-word-commands.md`

## Changes

| Area | Change | Evidence |
| --- | --- | --- |
| `look` | `look`/`around`/`about`/`map` = shelf map; C-ID/`at` = info; bin/`in bin|drawer` = bin contents; 1/2-digit scope/`shelf` = dept/section list; text/`for`/`up` = search; `look up` resolves C-ID/bin/INV scan codes; aliases `examine`, `inspect`, `x`; strips articles/locator nouns only before a real ref | `TestLookAndCheckZorkWords` covers map, `look at the C-001`, `x`, `inspect`, `look in drawer 1601`, scope 1/16, multi-bin 1101, search text/for/up, `look up INV:1601`, `look at` usage error |
| `check` | Read-only audit: bin + dept/section, stock/min/ok|LOW, last counted/never, recent counts with expected/actual/delta; optional trailing integer records a count via existing `RecordCount`/undo/log; `on/at/in` + article/locator stripping; text target resolves unique item or errors with candidates; `check`/`low`/`all` = low list; `health`; alias `verify` | Tests cover read-only leaves `CountedAt` nil, audit LOW, low/health, multi-bin name-a-C-ID refusal, single-item bin count, by-name count, history order `expected 2, actual 9 (+7)` then `expected 9, actual 4 (-5)`, verify alias, undo restores qty, negative actual error, missing item/empty bin, ambiguous `widget` error |
| Count history | Added `Store.CountLogFor(ctx,cid,limit)`: SQLite indexed `(cid, ts DESC, id DESC)` query; remote GET `items/{cid}/countlog?limit=`; server route + handler | `remote.Store` CLI flow in `server_test.go` runs remote `check C-002` and sees `stock` + `expected` from the HTTP route; local tests pass |
| UI | Palette entries `look`/`check` with descriptions/fills; COMMAND_WORDS aliases; ghost examples `look C-001`/`check C-001` | Playwright look/check suite + palette HTML assertions |
| Docs | README/MANUAL tables, `docs/api.md` route, ADR 0018 + review, CHANGELOG, BUILDPLAN/roadmap/HANDOFF | Commit/docs review |

## Correctness / safety review

- `look` is read-only except `look up INV:...` which calls `scan` with no action
  (resolve only); `check` only mutates when an explicit `actual` integer is
  present, and that path calls the same `RecordCount` transaction + log/undo as
  `count`. `check` read-only never touches `counted_at` or qty (asserted in test).
- Reference parsing reuses `parseCID`, `parseBin`, `resolveItem`, `cmdInfo`,
  `cmdList`, `cmdMap`, `cmdLow`, `cmdHealth`, `cmdScan`; no duplicated store logic.
- Ambiguous name checks fail with candidate C-IDs instead of picking silently;
  multi-item bin with actual fails with existing `name a C-ID` message; negative
  actual rejected; empty bin read-only prints empty; `check 9999 1` errors.
- `CountLogFor` is parameterized SQL; no schema change (uses existing countlog
  index from v0.4.0); remote HTTP route is behind existing auth/same-origin/private
  middleware; docs/api.md updated.
- Existing commands `take/stock/count/find/list` unchanged; unknown words still
  search; new verbs are reserved as expected.

## Limits

- `check` count records one item at a time; no multi-item count session.
- `look`/`check` are not arbitrary natural-language sentence parsing; only the
  documented prepositions/articles/aliases.
- `check` shows the 5 newest count entries; `countlog [n]` remains the full
  shop-wide view (and can be extended later with per-item filter if needed).
- Help/manual/palette updated; `deepseek.md` not modified.

## Verification gate

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass.
- `scripts/build.ps1 -Version v0.6.0` 6 binaries + 6 release zips + 12-entry
  `SHA256SUMS` verified.
- Playwright look/check UI test PASS; keyboard nav, `/scan`, inspector,
  fullscreen-command suites PASS on live v0.6.0; dev.db C-001 qty 50, C-002 qty 2.
