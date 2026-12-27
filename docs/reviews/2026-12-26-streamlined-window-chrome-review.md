# Senior-developer review — streamlined window chrome (v0.1.7)

- **Date:** 2026-12-26
- **Scope:** remove title-bar stats banner, home intro/scan lines, middle-dot
  separators; keep black cmd palette and original-shell interactions; refresh
  screenshot.
- **Verdict:** Approved.

## Checks

| Requested | Result | Evidence |
| --- | --- | --- |
| Remove items pcs low projects bins banner | `#stats` markup/CSS/JS removed; title bar shows only `INVC vX` + `key` | Playwright asserts no `#stats`, no stats words in `#bar` |
| Remove `type to search … / … ↑↓ history … Tab complete` and `phone scanner: /invc/scan` | Removed from `loadHome`; home now starts directly with `DEPARTMENTS` | Playwright asserts home starts `DEPARTMENTS`, intro strings absent |
| No dots between things; spacing or `/` | All visible `·` removed from app.html (menu/live hints and command descriptions use spacing/words); `html.includes('·')` false | Playwright HTML check + generated hints check |
| Keep black cmd sharp look | v0.1.6 palette/corners/crisp mono retained | Playwright computes body bg `rgb(0,0,0)` |
| Keep original shell interactions | live search/select/info, `/` palette fill, ghost, clickable rows, history, Ctrl+L, token bar | Full Playwright test PASS |
| No stale UI | app/scan HTML still `Cache-Control: no-store` | server tests unchanged |

## Verification (actual)

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- `scripts/build.ps1 -Version v0.1.7` 6 targets + SHA256SUMS.
- Live station PID **16176**, Edge window title `INVC` (PID **32716**), health
  v0.1.7; UI `/invc/app`, scan `/invc/scan`.
- Playwright v0.1.7 UI test all PASS (see ADR 0010); screenshot
  `%TEMP%\invc-app-black.png` and refreshed `docs/assets/app-window.png`; dev.db
  restored to C-001 qty 50, C-002 qty 2.
