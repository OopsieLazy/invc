# ADR 0031 — Explicit item classification (dept/section) separate from physical bin

- **Status:** Accepted (owner request 2027-01-01, explicit choice of the
  "Explicit dept + section" option after being told it requires a data-model
  change/schema migration and overrides the old bin-derived-category invariant).
- **Deciders:** Owner, Agent
- **Related:** ADR 0001 (command-first model), ADR 0029 (live sync), ADR 0030
  (live refresh/autocomplete).

## Context

Physical bins are 4-digit Dewey numbers (`dept*1000 + section*100 + drawer`) and
were the only source of an item's department/section. Some items must be
classified under one department/section while physically living in a specific bin
that could also hold items from another department (mixed-classification bins).
The owner explicitly chose explicit classification in addition to physical bins.

## Decision

1. **Items store `class_dept` and `class_sec` (0–9).** They default to the
   physical bin digits when omitted, so all existing callers/data keep their old
   meaning. `Item` exposes them as JSON `dept`/`sec` (optional pointers in Go so
   "unset" can derive from the bin). `Item.Dept()`/`Section()` read the
   classification first, then fall back to the bin digits for legacy payloads.
2. **Schema v6 migration.** `migrate()` adds `class_dept(0-9)`/`class_sec(0-9)` to
   `items` and backfills every existing row from `bin/1000` and `(bin/100)%10`,
   adds classification indexes, then rebuilds `shelf_counts` from item
   classification. `items.bin` stays the physical primary bin and
   `item_locations` remains the physical stock distribution.
3. **Home/department views follow classification.** `Depts`, `Sections`,
   `shelf_counts` triggers, `SET dept/section` emptiness/reindex, and
   `ItemQuery{Dept,Sec}` filters use `class_dept`/`class_sec`; `Bin` remains a
   physical-bin filter. `shelf_counts` triggers now live on `items`
   (INSERT/DELETE/UPDATE OF class_dept,class_sec,qty), not on `item_locations`;
   splitting/moving physical stock does not move classification counters.
   `NextFreeBin` avoids bins used by either `items.bin` or `item_locations`.
4. **CLI and API.** `add ... [--dept 0-9] [--section 0-9] [@BIN]` sets explicit
   classification independently of the bin; when `@BIN` is omitted, a free bin in
   the requested/classified dept/section is chosen. `edit <C-ID> dept=<0-9>
   section=<0-9>` reclassifies without moving stock; `edit ... bin=` / `move`
   relocate physical stock without changing classification. Unique-name add
   dedupe stocks an exact same-name item only when the physical bin/section and
   classification (`dept`/`section`) both match; differing explicit classification
   creates a separate item (ADR 0032).
   CSV/XLSX export appends `dept,sec` and import reads them when present (older
   files default from bin). PATCH accepts `dept`/`section` (and `sec` alias)
   alongside internal `class_dept`/`class_sec`; POST/bulk item JSON accepts
   `dept`/`sec`.
5. **Undo/redo preserves classification.** Add, edit, delete, merge, bulk import
   and legacy import write/restore `class_dept`/`class_sec` (legacy undo payloads
   without the fields fall back to their bin digits). Search haystacks include
   the classified department/section labels.
6. **UI.** The embedded station/phone page reads `dept`/`sec` from item JSON for
   the department category column and inspector labels while still showing the
   physical bin number; department drill-in and home counts are classification
   based.

## Consequences

- One physical bin can hold items classified into different departments; home
  department counts and department tables reflect classification, while `bins`,
  `stats` bins and `locations` reflect physical stock.
- `move`/`edit bin` no longer implicitly change an item's department; use
  `edit <C-ID> dept=... section=...` to reclassify (documented in help/manual).
- Existing databases migrate automatically and idempotently to schema v6
  (`meta.schema_version = 6`); existing items keep their old department/section.
- Classification labels are indexed for search and reindexed on department or
  section rename (`SetDept`/`SetSection` now select by classification).
- This deliberately supersedes the original "no stored category" invariant in
  `deepseek.md`/ARCHITECTURE for dept/section only; physical bin numbering and
  Dewey drawer labels remain unchanged.
