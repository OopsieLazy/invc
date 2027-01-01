# Senior audit pass — home scrollback/history nav + duplicate-classification guard (2027-01-01)

Scope: `internal/server/app.html` (`navBatch`/base batches, history browsing
state machine, Esc home command-scroll exit, `COMMANDS` nav skip, Tab/history
interaction); `internal/cli/items.go` add duplicate classification matching;
`internal/cli/cli_test.go`; ADR 0032; docs/manual/handoff updates.

## Correctness

- **Command output vs department rows:** `browseRows()` now filters by `navBatch`
  instead of `currentBatch`. `loadHome` resets `homeBatch`/`navBatch` to 0;
  `openDepartment`/settings set their base batch; `run()` sets `navBatch` to the
  command batch only when `.line.idx[data-batch=currentBatch]` exists, otherwise
  leaves the base view batch active. Esc on home with a command-output batch
  restores `navBatch=homeBatch`, clears selection/input/live and sets
  `deptNavPreferred=true`, so both arrows immediately select/move home
  departments. `COMMANDS` row is marked `data-nav-skip="1"` and excluded so
  ArrowUp does not land on the shortcut row instead of a department.
- **History state:** `historyBrowsing`/`histIdx`/`histDraft` handle Up older, Down
  newer, and Down past newest returning to the draft (empty when started empty).
  `clearInput()` and user `onInput` reset stale history state; programmatic
  history display does not invoke `onInput` so Up/Down continue within history.
  Esc while browsing clears to empty and arms department arrows. Typing after Esc
  or Tab completion resets `deptNavPreferred`. History remains capped at 300.
- **Duplicate classification:** `finalDept`/`finalSec` are computed before
  duplicate matching (explicit `--dept`/`--section` override bin digits). Existing
  candidates are matched only when `cand.Dept()`/`Section()` equal the final
  classification; same name/bin with differing classification inserts a new item.
  Matching classification still calls `AdjustQty` (one undoable stock entry).

## Security

- No new network calls, routes, HTML injection or data exposure; all new JS state
  is local DOM/keyboard logic. CLI matching compares normalized names and
  store-validated class digits 0-9 only.

## Performance

- One `out.querySelector` per command completion and linear `.line.idx` scan for
  keyboard rows (typically tens to low hundreds); history capped at 300; no
  polling/storage/schema change.

## Accessibility/UX

- Keyboard-only users can now use Up/Down for recent commands, see Down return
  to an empty editable line, press Esc to leave command history/output selection,
  and immediately arrow through home departments. No colour-only state; selection
  uses the existing `.sel` line class and plain text.

## Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass,
  including new `TestAddSameNameDifferentClassificationDoesNotMerge`.
- Built `invc.exe` `v1.0.6`; JS syntax OK.
- Playwright Edge all PASS: committed `test/ui/smoke.mjs`, classification UI,
  Esc/Backspace, live refresh/autocomplete/add-stock, and new navigation test
  (`PASS history arrows + Down-to-empty + Esc command-scroll exit -> department
  arrows`: Up older/Down newer, Down past newest empty, Esc history clears and
  arms departments, command-output row then Esc returns to department arrows).
- Isolated CLI/shared-store/update smokes and Linux hub deployment verified after
  commit/push (auto-update); exact outcomes recorded in `docs/HANDOFF.md`.
