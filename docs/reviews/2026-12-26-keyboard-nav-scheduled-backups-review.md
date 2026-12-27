# Senior-developer review — keyboard list navigation + scheduled backups (v0.1.8)

- **Date:** 2026-12-26
- **Scope:** keyboard navigation/selection for departments/list rows/live results/
  palette in `app.html`; built-in scheduled verified backups flags/loop; docs.
- **Verdict:** Approved.

## Checks

| Area | Check | Evidence |
| --- | --- | --- |
| Department/list arrows | Home department rows and command output list rows selectable with ArrowUp/Down; selection `.sel` styled inverse; scrollIntoView keeps highlighted row visible | Playwright keyboard test: dept 0 → ELECTRICAL; list C-001/C-002; selected row visible |
| Enter/Space select | Enter/Space activates selected row; Space still types space with no selection | Playwright: Space on dept runs list 1; Enter/Space on list row opens info; Space live result opens info; Space palette picks `/add`; typing `10k resistor` preserves space |
| Batch scoping | After running a list, arrows navigate that command's rows rather than old home rows above; typing/Esc clears selection | `data-batch` per run; test confirms list rows selected after dept run |
| Scrollback scrolling | PageUp/PageDown scroll `#term`; selection scrolls into view | Playwright scrollTop 419 → 75 → 419; selected row bounds inside term |
| Live/menu | ArrowUp/Down selection, Enter/Space activation, scroll selected after re-render; no middle dots | Playwright checks + existing v0.1.7 tests rerun |
| Scheduled backups | Opt-in `--backup-dir`, `--backup-interval`, `--backup-keep` on serve/station; startup + interval `Store.Backup` verified copy; prune only `invc-backup-*.db`; unrelated files untouched; loop stops on shutdown | `backup_test.go` (loop creates/open backup with item, manual.db preserved, prune keep 2, collision suffix); `serve_test.go` parse/validation |
| Existing behaviour | Black cmd palette, no stats banner/intro/dots, original shell interactions unchanged | Regression checks in Playwright keyboard/UI tests; go tests all pass |

## Verification (actual)

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- `scripts/build.ps1 -Version v0.1.8` cross-built 6 targets + SHA256SUMS.
- Live station PID **31876** (health v0.1.8; Edge window title `INVC` PID recorded
  in handoff), dev.db restored to C-001 qty 50 / C-002 qty 2.
- Playwright keyboard test all PASS (home arrows/Space, list arrows/Enter, live
  Space, normal-space typing, palette Space, PageUp/PageDown, scroll-into-view, no
  console errors).

## Remaining limits / next

- Scheduled backups local/plain/not off-machine; process must run. Native Windows
  service executable optional; signing blocked; GitHub release publish owner ops;
  Phase 3 ML gated on owner approval.
