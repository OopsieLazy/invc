# Senior-developer review — Linux terminal window chrome + sizing (v0.1.9)

- **Date:** 2026-12-28
- **Scope:** Linux-style terminal titlebar (app icon, `invc` title, version, `key`,
  circular window control glyphs), 13px terminal typography/padding, default
  window size 1024×640, refreshed screenshot; docs/ADR 0013.
- **Verdict:** Approved.

## Checks

| Area | Check | Evidence |
| --- | --- | --- |
| Linux terminal window look | 34px flat `#2f3033` headerbar with bottom rule, square `>_` app icon, `invc` + version, `key`, three circular controls (min/max/close) | Playwright styles/controls assertions; screenshot `docs/assets/app-window.png` |
| Decorative controls honesty | Window glyphs are `aria-hidden` spans, not fake buttons; real OS controls come from Chromium app mode; `key` remains a real `<button>` | CSS `pointer-events:none`; docs/known-issues/ADR 0013 note |
| Sizing | Body font 13px/1.38, term padding 8/12/10, line min-height 1.38em; default Chromium app window 1024×640; narrow media bar 32px/controls 20px/input 16px | Playwright at 1024×640: bar 34px, term 1024×606, overflow 0; station test checks `--window-size=1024,640` |
| No regressions | Black pure palette, no blue, no stats banner/intro/dots, prompt in flow, live search, palette, ghost, block cursor, clickable rows, keyboard arrows/Enter/Space/PageUp/Down/Ctrl keys all retained | Reran both existing Playwright suites (v0.1.7 UI and v0.1.8 keyboard): all PASS; `go test ./...` passes |
| Docs | ADR 0013, ADR 0007/0010 amendments, MANUAL/README/known-issues/changelog/roadmap/BUILDPLAN/HANDOFF updated | diff reviewed |

## Verification (actual)

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- Live station PID **27532**, Edge window title `INVC` (PID **21796**), health
  v0.1.9; UI `/invc/app`, scan `/invc/scan`; dev.db restored C-001 qty 50 /
  C-002 qty 2.
- Playwright v0.1.9 titlebar test PASS; `invc-app-v017.cjs` (streamlined UI) PASS;
  `invc-keys.cjs` (keyboard navigation) PASS; no console/page errors.
- `scripts/build.ps1 -Version v0.1.9` cross-built 6 targets + SHA256SUMS; refreshed
  doc screenshot.

## Remaining limits / next

- Decorative window controls do not minimise/maximise/close the OS window; a
  native shell (Qt/WebView) would be needed for functional custom chrome (future
  ADR if desired). Closing window still leaves server running.
- Phase 4 remaining: native Windows service executable optional, signing blocked
  on owner certificate, GitHub release publish owner ops; Phase 3 ML gated.
