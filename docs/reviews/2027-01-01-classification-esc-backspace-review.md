# Senior review — department Esc/Backspace + explicit classification (2027-01-01)

Scope: `internal/server/app.html` (Esc from department, Backspace focus rules,
classification labels), store schema v6/classification (`store.go`, `schema.sql`,
`sqlite.go`, `redo.go`, `legacy.go`, `maintenance.go`, `locations.go`), CLI
`add --dept/--section` / `edit dept=/section=` / export/import, frontend
dept/sec display, tests/docs.

## Correctness

- **Esc/Backspace:** department view Esc clears selection/live/menu/input and
  calls `loadHome()` unless a phone sheet/panel or settings editor is layered
  above (those still close first). Backspace while the prompt is focused only
  deletes text; on an empty focused prompt it `preventDefault`s and never exits.
  Backspace with focus off the input (document keydown, target not INPUT/
  TEXTAREA/contentEditable) returns from department/settings to home; editor and
  phone overlays are guarded.
- **Classification model:** `Item.ClassDept`/`ClassSec` are optional pointers so
  omitted JSON/internal callers default from `Bin`; scanned DB rows always carry
  both. `validateItem` rejects out-of-range values 400/CLI error. Add/edit/undo/
  redo/delete/merge/bulk/legacy import paths all read/write `class_dept`/
  `class_sec`; old undo payloads without fields fall back to bin digits.
- **Counters/queries:** `shelf_counts` triggers now fire on `items` class/qty
  changes; migration v6 backfills existing rows from bin and rebuilds counters.
  `Depts`/`Sections`/`Items(Dept,Sec)`/`SetSection` clear check/`reindexDept` use
  classification; `Bin` stays physical. `BulkAdd` fast path drops/recreates the
  classification `shelf_ai` trigger and merges counters from the inserted item
  block. `NextFreeBin` avoids both primary and secondary occupied bins.
- **CLI/UI:** `add` validates `--dept`/`--section` 0-9, chooses bin target from
  overrides, sets final classification after bin (bin digits unless overridden),
  and keeps same-name bin/section duplicate stock behavior. `cmdEdit` maps
  `dept`/`section` to store patch columns. Export appends `dept,sec`; import
  reads optional columns and preserves explicit classification. Station/phone
  item helpers use `item.dept`/`item.sec` with bin fallback for category and
  inspector labels while still showing physical bin.

## Security

- No new routes/permissions/CSP surface. Classification values are integer
  0-9 validated at store boundary; all SQL remains parameterized inside
  `internal/store`. API PATCH alias handling rejects duplicate contradictory
  aliases.

## Performance

- Classification indexes `(class_dept, bin, name COLLATE NOCASE, cid)` and
  `(class_dept, class_sec, bin, name COLLATE NOCASE, cid)` cover dept/section
  filtering. `shelf_counts` stays trigger-maintained per classification bucket
  (home counts O(1) read). Migration rebuild is one aggregate over `items` at
  open (same pattern as prior shelf rebuild). Bulk import still sets counters in
  one set-based statement.

## Accessibility/UX

- Department Esc/back behavior is explicit; Backspace no longer loses the view
  while editing/clearing a line. Physical BIN remains visible alongside
  classification CATEGORY in department rows and inspector so mixed-bin items
  are understandable in plain text without colour.

## Verification

- Added store `TestExplicitClassificationSeparateFromBinAndUndo`,
  `TestBulkAddExplicitClassificationCounter`,
  `TestClassificationMigrationFromV5BackfillsFromBin`; CLI
  `TestClassificationIndependentOfPhysicalBin`; server
  `TestRemoteClassificationIndependentOfBin`; updated legacy shelf/version test
  expectations.
- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- Rebuilt `invc.exe` `v1.0.5-dev`; Playwright Edge tests PASS:
  classification UI (dept 1/4 item in bin 3201, home/dept counts classification,
  category SENSORS, inspector classification labels, edit reclassify moves home
  counts), Esc/Backspace test, and earlier live refresh/autocomplete/add-stock
  test. Committed `test/ui/smoke.mjs` PASS.
