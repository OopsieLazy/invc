# Senior-developer review — black cmd palette + Windows service wrapper (v0.1.6)

- **Date:** 2026-12-26
- **Scope:** app window palette changed from foot/solarized blue-green to pure
  black cmd (no blue), square corners/sharp text; idle block cursor visibility
  fix; Windows Task Scheduler service wrapper script; docs/screenshot refresh.
- **Verdict:** Approved. UI is now black cmd-style and still behaves like the
  original terminal shell; build tooling progressed.

## Findings / changes

| Area | Check | Evidence |
| --- | --- | --- |
| No blue / black like cmd | Replaced `#002b36` solarized palette/cyan accents with `#000000` bg, `#cccccc` text, white accent, cmd yellow/red, grey borders. No blue variables or references remain. | `rg cyan|blue|002b36 app.html` clean; Playwright asserts body bg `rgb(0, 0, 0)`. |
| Sharp script / command-line feel | Removed all border-radius (buttons/inputs/lines 0), flat borders only, no shadows/gradients/glow; monospace stack Cascadia Mono/Consolas/Lucida Console; ligatures/synthesis disabled, optimizeSpeed. | CSS review; screenshot `docs/assets/app-window.png` refreshed. |
| Prompt/cursor polish | Idle block cursor was still rendered behind typed text (only `.on` toggled colour). CSS now hides `#idle` unless `.on` (empty input), showing inverse block only when empty. | Visual/Playwright empty/typed checks pass. |
| Original shell behaviours | Kept all v0.1.5 interactions (home dept index + COMMANDS, prompt in flow, live search, `/` palette, ghost, clickable C-ID rows, history/Tab/Ctrl keys, no-store HTML). | Full Playwright UI test all PASS after palette change; dev.db restored. |
| Windows background wrapper | Phase 4.6: added `scripts/install-windows-service.ps1` (Task Scheduler at user logon, hidden PowerShell restart loop around `invc serve --exit-on-update`, `-Start`, `-Uninstall`). Not a native service executable; honest note in docs. | PowerShell parser check 0 errors; not executed against user task scheduler here (documented). |
| Docs honesty | ADR 0008 amended, ADR 0009 added, README/MANUAL/hosting/known issues/BUILDPLAN/roadmap updated for black cmd look and service wrapper; CI/Linux scripts still not executed on this Windows host. | Docs diff reviewed; statuses honest. |

## Verification (actual)

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- `scripts/build.ps1 -Version v0.1.6` cross-built 6 targets + `SHA256SUMS`.
- Live station PID **28740**, Edge window title `INVC` (PID **34072**), health
  v0.1.6, UI at `http://127.0.0.1:8139/invc/app`, scan at `/invc/scan`.
- Playwright full UI test all PASS (black background, home, live search,
  selection/info, ghost, `/` palette, add/take/undo/stats, error red, clickable
  row, key bar, history, Ctrl+L, 1280/390 no overflow, no external requests, no
  console/page errors); screenshot `%TEMP%\invc-app-foot.png` and refreshed
  `docs/assets/app-window.png`.
- `dev.db`: C-001 qty 50, C-002 qty 2 (restored).

## Remaining limits / next

- Native Windows service executable still not built (Task Scheduler wrapper is
  provided); code signing blocked on owner certificate; GitHub release/publish
  owner ops; CI workflow runs on push; Phase 3 ML gated on owner approval.
- Closing the app window does not stop the station process (Ctrl+C/Stop-Process).
