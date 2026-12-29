# ADR 0019 — Department drill-in swap + cursor-based robust listing

- **Status:** Accepted / Implemented (2026-12-29, v0.7.0) — opens Phase 5
  (listing robustness/navigation); owner deferred native service/signing.
  **Department row layout refined by ADR 0020 (v0.8.0)** into the Fallout-style
  labelled table; cursor paging behavior unchanged.
- **Deciders:** Owner ("new phase then, other stuff comes later as long as it
  works does not need to have native or cert. instead of list 1 list 2 when
  department is clicked swap with the department that was clicked. What backend
  improvements are there, better listing robust size?"), Agent
- **Related:** `internal/server/app.html`, `internal/store/store.go`,
  `internal/store/sqlite.go`, `internal/store/schema.sql`,
  `internal/server/handlers.go`, `internal/remote/remote.go`,
  `internal/cli/items.go`, `docs/api.md`

## Context

Two issues in one new phase:

1. **Department navigation:** clicking a home department row (or Space/Enter on
   it) ran `list N` through `/api/v1/command`, echoing `› list 1` / `› list 2`
   and appending output into scrollback. The owner wants the department click to
   **swap** the department index for the clicked department's view instead.
2. **Robust listing at full-shop size:** the station UI's department/list view
   had no paging beyond CLI `list` (200 rows / `--all` capped at 1000), and
   `allItems` (used by labels/export/bins/doctor) paged with growing `OFFSET`,
   which rescans the index and can skip/duplicate rows under concurrent writes.
   Server API already had limit/offset, but no stable continuation token or way
   to omit repeated exact counts.

## Decision

### 1. Department drill-in swap in the station window

- `loadHome` caches department labels/counts and makes each department row open
  `openDepartment(n, label)` instead of running `list N`.
- `openDepartment` fetches `GET <base>/api/v1/items?dept=N&sort=bin&limit=100`,
  clears/swap-replaces `#out`, and renders:
  - a clickable `‹ DEPARTMENTS` back row (mouse/touch) with `Backspace` on an
    empty prompt also returning home;
  - the clicked department number/label header and `N items | M pcs` from the
    cached home counts;
  - up to 100 item rows in the same terminal row format as `list` (C-ID color,
    qty/min, name/value/package, LOW warning), still clickable and keyboard
    selectable, with inspector preview;
  - a clickable/selectable `more (shown of total)` row when `nextCursor` exists.
- Clicking `more` fetches the next page with `cursor=<nextCursor>&count=0` and
  appends rows; stale loads are ignored via a view sequence token. Commands typed
  in the prompt still run normally; `list N` remains available.
- Backspace with empty prompt in department view returns home; `clear`/Ctrl+L
  reset view to home; Back button increments the sequence and ignores stale
  fetches.

### 2. Backend keyset listing

- **Stable shelf order:** default order is `bin, name COLLATE NOCASE, cid` with a
  new `idx_items_bin_name_cid` index so equal bin/name rows have a deterministic
  tiebreaker.
- **Cursor paging:** `ItemQuery.Cursor` (opaque base64url `{bin,name,cid}`) and
  `Page.NextCursor`; row WHERE adds `(bin, name COLLATE NOCASE, cid) > (?, ?, ?)`
  while the total count uses only the real filters (so `total` remains the full
  match count). Row query fetches `limit+1` to detect more rows without a second
  query. Supported only for shelf order (`Sort` empty/`bin`, not `Desc`, not
  `Approx`); HTTP returns 400 for unsupported combinations.
- **Skip count:** `ItemQuery.SkipCount` / API `count=0` omits the exact count on
  continuation pages (`total` is 0; callers keep the total from page 1). The
  station `more` request uses it.
- **Whole-set consumers:** `allItems` (labels, export, bins, doctor, duplicate
  check) continues shelf-order pages with cursor + `SkipCount`, falling back to
  offset only for non-shelf sorts; avoids deep OFFSET scans at full-shop size.
- Remote client passes `cursor` and `count=0`; `docs/api.md` updated.

### Backend improvements noted (implemented vs optional later)

Implemented in this phase: keyset cursor + deterministic shelf index, count
skip, cursor-aware allItems, existing read snapshots/indexes/bulk fast path.

Worth doing later only if a real dataset needs it:
- SQL aggregate `Store.Bins` (avoid loading all items just to group bins);
- streaming CSV export / streaming `labels` instead of `allItems` in memory;
- optional rows-per-page setting in UI / virtualized very long dept view;
- HTTP gzip/response compression for large pages;
- Postgres/multi-writer/HA is still out of scope for a single-shop station.

## Consequences

**Positive:** clicking a department now navigates into that department (swap,
no command echo clutter) with a clear back path; departments larger than 100
items page both via mouse and keyboard without rescanning deep offsets or
counting every page; concurrent writes can't cause cursor duplicates/skips in
shelf order; exports/labels get stable paging.

**Negative / limits:** department view fetches via JSON API (not `/api/v1/command`)
while commands still use the CLI bridge; `more` is a terminal row, not a
traditional pagination bar; Backspace has a UI meaning only in department view
with empty prompt; cursor paging intentionally limited to default shelf order
non-desc/non-approx; `export`/`labels` still hold all rows in memory; native
Windows service/code signing deferred by owner.

## Verification

- Store: `TestItemCursorPagingIsStable` (37 rows duplicate names/bins, 7-per-page
  cursor equals full query order, no dup/skip, skip-count page total 0 with next
  cursor, invalid/desc/approx/other-sort cursor rejection); existing cursor-free
  tests pass.
- UI Playwright on seeded 155-item department: click dept swaps home (no
  `› list 4` echo, header counts, first 100 rows + `more (100 of 155)`, 101
  `.line.idx` rows); click more loads 155 unique rows (C-155 present); back row
  restores home; keyboard Space on dept swaps; Backspace returns home; no console
  errors/external requests.
- Existing live suites (`look/check`, fullscreen-command, keyboard nav, `/scan`,
  inspector) re-run on v0.7.0; `gofmt/vet/test` clean; cross-build 6 binaries +
  6 release zips + 12-entry SHA256SUMS.
