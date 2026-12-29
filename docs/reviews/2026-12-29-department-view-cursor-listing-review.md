# Review — department drill-in swap + cursor list paging (v0.7.0)

- **Date:** 2026-12-29
- **Scope:** Phase 5 opening slice — replace department click `list N` echo with a
  swapped department view; add keyset cursor listing/count-skip backend for
  robust full-size listing; defer native Windows service/signing per owner.
- **Decision record:** `docs/decisions/0019-department-drill-in-and-cursor-listing.md`

## Changes

| Area | Change | Evidence |
| --- | --- | --- |
| Department swap | Home dept rows call `openDepartment` (fetch `items?dept=N&sort=bin&limit=100`), clear output and render back row, dept header/counts, item rows, more row; no `› list N` echo | Playwright seeded 155-item dept: click swaps home, header `4 WOODWORKING`, `155 items | 1450 pcs`, 100 rows + more, no list echo; back row restores home |
| Department paging | `more (100 of 155)` clickable/selectable row fetches `cursor=...&count=0` and appends remaining 55 rows | Same test: 155 unique `.line.idx` rows after click, C-155 present, no duplicates |
| Keyboard | Space/Enter on dept swaps; Backspace on empty prompt returns home; row selection/inspector preview still works on dept rows | Playwright: Space swaps, Backspace home; existing keys/inspector suites pass |
| Cursor backend | `ItemQuery.Cursor`, `Page.NextCursor`, stable shelf order `bin, name NOCASE, cid`, schema index `idx_items_bin_name_cid`, `(bin,name,cid) > (?,?,?)` row filter, count excludes cursor filter, limit+1 detects next page | `TestItemCursorPagingIsStable`: 37 rows duplicate names/bins, 7/page paged CIDs equal full order; invalid cursor/desc/approx/sort name rejected |
| Count skip | `ItemQuery.SkipCount`, HTTP `count=0`, remote param; station more row uses it; page total 0 on continuation | Store test: skip-count page has total 0, nonempty rows and next cursor; Playwright more request uses count=0 |
| Whole-set paging | `allItems` (labels/export/bins/doctor) uses cursor + SkipCount for shelf order, offset fallback other sorts | Existing labels/export tests pass; code review |
| Docs/API | `docs/api.md` cursor/count route params; README/MANUAL department view; ADR 0019 + review; roadmap/BUILDPLAN new Phase 5 | Diff review |

## Correctness / risk review

- Cursor contains only `{bin,name,cid}` base64url JSON (not SQL); decode rejects
  malformed/base64/unknown or CID<=0; cursor condition uses parameters; total
  count remains full filter total. Sorting uses explicit `name COLLATE NOCASE`
  and CID tiebreak matching the index.
- Server validates `cursor` only with shelf order (`sort=bin`/empty, not
  desc/approx) returning 400; remote passes `cursor`/`count=0`.
- UI view sequence prevents stale fetch results replacing a newer home/department
  view; `deptLoading` guards double clicks; item rows use textContent/appendLine
  safe DOM (no innerHTML); no new external requests.
- Department view uses JSON API rows with same formatting as CLI printItem;
  existing `list N`/`find`/`look` commands unchanged. `closeInspector` on swap
  keeps panel state clean. Backspace only intercepted when prompt empty and view
  is department; typing/backspace editing otherwise unchanged.

## Limits / future backend options

- UI department page size fixed at 100; more row appended at bottom (not virtualized).
- Cursor only default shelf order asc; other sorts still use offset.
- Export/labels still load matching rows into memory; possible future SQL `Bins`
  aggregate, streaming export/labels, gzip responses, configurable page size.
- Native Windows service executable and code signing explicitly deferred per owner.

## Verification gate

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass.
- Seeded 155-item temp station Playwright department test PASS; live v0.7.0
  suites (`look/check`, fullscreen-command, keyboard, `/scan`, inspector) PASS;
  dev.db restored C-001 qty 50, C-002 qty 2.
- `scripts/build.ps1 -Version v0.7.0` 6 binaries + 6 zips + 12-entry SHA256SUMS;
  root `invc.exe` v0.7.0.
