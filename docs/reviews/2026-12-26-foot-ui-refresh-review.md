# Senior-developer review — foot-minimal terminal UI refresh + build scripts (v0.1.5)

- **Date:** 2026-12-26
- **Scope:** copy original INV.OS terminal-shell structure/interactions into
  `app.html`, foot-minimal flat palette, no-store HTML caching; Phase 4 progress
  (CI workflow, Linux/Windows install helpers, env template path fix).
- **Verdict:** Approved. App window now looks/acts like the original command
  terminal in a minimal foot-like theme; build tooling added.

## Findings / resolutions

| Area | Check | Evidence |
| --- | --- | --- |
| Original UI fidelity | Copy the terminal shell, not just colours: home department index + COMMANDS, prompt in flow (`#promptrow` in `#term`), block cursor, ghost examples, `/` palette, live search with clickable/selectable rows, output C-ID links, history/Tab/Ctrl keys, `.g/.d/.a/.w/.c` classes. | New `app.html`; Playwright foot UI test covers each behaviour. |
| Foot-minimal styling | Flat solarized-dark defaults, no gradients/glow/shadows/fancy cards, compact bar, thin scrollbar, wrap at narrow widths, 16 px mobile input. | Computed background checked `rgb(0, 43, 54)`; no external URLs/assets; screenshot `docs/assets/app-window.png`. |
| Single command source | Live search uses `/api/v1/items` for preview only; execution still `POST /api/v1/command` → Go CLI dispatcher. No JS CRUD logic. | Existing command endpoint tests; Playwright add/take/undo persisted to dev.db then restored to 2 sample items. |
| Stale window cache | Long-lived Edge profile could cache old app.html across updates. | Added `Cache-Control: no-store` on `/`, `/app`, `/scan` HTML; tests still pass. |
| Layout/responsive | Prompt in flow; no horizontal overflow 1280/390; list wrapping on mobile; accessible log/input labels. | Playwright checks 0 overflow at 1280×800 and 390×844; `role=log`, `aria-label`. |
| CI workflow | Need automated gate and cross-build artifact. | `.github/workflows/ci.yml`: Ubuntu gofmt/vet/test/build.sh + artifact, Windows vet/test/build. Not yet executed on GitHub (needs push); local commands run. |
| Install helpers | Phase 4.2/4.3: Linux/Windows user-local install scripts. | `scripts/install-linux.sh` (binary, station launcher, desktop entry, optional `--service` systemd user unit + env file), `scripts/install-windows.ps1` (copies exe + Desktop/Start Menu shortcuts, PATH note). Shell scripts not executed on Linux here (no WSL distro); PowerShell 5 syntax parse checked; env template fixed to absolute paths because EnvironmentFile does not expand `%h`. |
| Docs/roadmap honesty | Update ADR/roadmap/buildplan/handoff/known issues; note untested CI and Linux scripts. | ADR 0008, review note, CHANGELOG v0.1.5, BUILDPLAN Phase 2.7 + Phase 4 progress, roadmap/handoff/known-issues updated. |

## Verification (actual)

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- `scripts/build.ps1 -Version v0.1.5` cross-built 6 targets + `SHA256SUMS`.
- Live station PID **35252** / Edge window title `INVC` (PID 5916 at last check),
  health v0.1.5; running
  `invc.exe -db dev.db station --addr 127.0.0.1:8139 --base-path /invc --no-update`.
- Playwright foot UI test (Chromium 1280×800 + 390×844): all PASS (listed in
  ADR 0008); screenshot `%TEMP%\invc-app-foot.png` and committed doc screenshot
  `docs/assets/app-window.png`.
- dev.db restored: C-001 qty 50, C-002 qty 2.

## Remaining limits / next

- Closing the command window still does not stop the station process (Ctrl+C /
  stop PID/service); offsets/cache handled.
- Native Windows service wrapper (Task Scheduler/NSSM) not built — current
  installer creates shortcuts; Linux systemd user service via `--service`.
- CI workflow needs a push to GitHub to actually run.
- Signing/notarisation blocked on owner certificate.
- Phase 3 ML Scan Identifier remains gated on owner approval.
