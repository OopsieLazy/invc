# Review — `department(s)` + `clear` return to selector (v0.9.2)

- **Date:** 2026-12-29
- **Scope:** Station navigation aliases `department`/`departments` (and
  `dept`/`depts`/`home`/slash forms) and `clear`/`cls` return to the department
  selector menu instead of leaving a blank terminal.
- **Decision record:** `docs/decisions/0023-department-selector-commands.md`

## Changes

| Area | Change | Evidence |
| --- | --- | --- |
| Navigation | `run()` intercepts `department`, `departments`, `dept`, `depts`, `home`, `/department`, `/departments`, `clear`, `cls`; clears selection/live/search/menu/input and calls `loadHome()` | Seeded 155-item Playwright test: from department 4 view, each of `department`, `departments`, `/department`, `/departments`, `clear` returns to `DEPARTMENTS` + `COMMANDS`, removes `.deptbanner` and old `more (100 of 155)` rows, clears input |
| Palette/command words | Added `departments` palette entry with alias description; updated `clear` description; added command-word aliases so typing them does not trigger live search | Playwright slash forms run via palette/filter; no external/console errors |
| Docs | ADR 0023 + review; README/MANUAL/CHANGELOG/roadmap/BUILDPLAN/HANDOFF updated | Docs diff |

## Correctness / safety review

- Reuses `loadHome()` (the existing click/Backspace path), so viewSeq/dept loading
  guards, labels/counts refresh, inspector close and selection cleanup are
  identical; no duplicate DOM path. `clearLiveTimer` prevents a stale live fetch.
- Only station `app.html` changes; CLI `clear`/unknown-word search behaviour is
  untouched for one-shot/REPL/TUI.

## Limits

- Selector still needs at least one department in the database (seed/default
  schema always has 0–9); `clear` is no longer a pure blank-screen command in the
  station window.

## Verification gate

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass.
- Seeded 155-item department Playwright test PASS including new alias/clear
  checks; settings/chrome/grid suite, keys, inspector, look/check, fullscreen,
  scan, photo suites PASS; live station restarted v0.9.2.
- `scripts/build.ps1 -Version v0.9.2` 6 binaries + 6 zips + 12-entry SHA256SUMS.
