# Review — `/fullscreen` command + release archives (v0.5.0)

- **Date:** 2026-12-29
- **Scope:** typing `/fullscreen` in the station window enters fullscreen; continue
  Phase 4 plan with packaged release archives; fix stale roadmap status.
- **Decision record:** `docs/decisions/0017-fullscreen-command-and-release-archives.md`

## Changes

| Area | Change | Evidence |
| --- | --- | --- |
| Palette command | Added `fullscreen` to `COMMANDS` (`enter fullscreen (Esc returns to window)`) and intercept in `run()` before `/api/v1/command`, calling `window/fullscreen {fullscreen:true}` | Playwright `invc-fullscreen-cmd.cjs`: typing `/fullscreen` + Enter, clicking palette row, and plain `fullscreen` each sent exactly one `{"fullscreen":true}` call; prompt cleared; palette closed; no error line |
| Server HTML guard | Server test asserts palette text and `low==='fullscreen'` are embedded | `go test ./internal/server` |
| Release archives | `scripts/build.ps1` emits 6 binaries + 6 `.zip` archives (binary named `invc.exe`/`invc` + README/LICENSE/MANUAL), sorted current-version `SHA256SUMS`; `scripts/build.sh` emits `.tar.gz` equivalents | Ran PowerShell build v0.5.0; 12 files in SHA256SUMS; extracted windows zip lists 4 files and runs `invc v0.5.0`; all 12 checksums matched; `sh -n scripts/build.sh` clean |
| Docs/roadmap honesty | Marked release archives done, signing/GitHub release still pending, fixed stale "install helpers not built" roadmap line; docs/README/MANUAL/hosting updated | Diff review |

## Risks / limits

- The `/fullscreen` network test fulfills the route in Playwright, while the
  endpoint callback and native window toggle were verified in v0.2.0/v0.4.0
  (fullscreen start and Esc exit e2e on Edge); a new real desktop focus test of
  typing `/fullscreen` was limited by this non-interactive session's foreground
  lock (synthetic `SendKeys` could not keep the Edge window foreground), so the
  real typing path is covered by the JS network test + existing window controller
  e2e rather than a fresh real-SendKeys run. The endpoint returns an error if the
  window is not focused and F11 cannot be delivered, which the UI shows as a dim
  `window:` message.
- `.zip` vs `.tar.gz` archive format depends on build host script; both contain
  the same four files and are checksummed. Archives remain unsigned.
- POSIX build script was syntax-checked only (Windows host, no WSL distro); CI
  will run it on Ubuntu once pushed. Native Windows service executable remains
  optional/pending.

## Verification gate

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass.
- `scripts/build.ps1 -Version v0.5.0`: 6 binaries + 6 zips + 12-entry
  `SHA256SUMS`; extracted zip runs and checksums verify.
- Playwright: fullscreen-command suite PASS; keyboard nav, `/scan`, inspector
  suites PASS on live v0.5.0; dev.db C-001 qty 50, C-002 qty 2.
- ADR 0017; CHANGELOG/BUILDPLAN/roadmap/HANDOFF updated; tag `v0.5.0`.
