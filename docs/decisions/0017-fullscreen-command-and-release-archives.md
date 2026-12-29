# ADR 0017 — In-window `/fullscreen` command and packaged release archives

- **Status:** Accepted / Implemented (2026-12-29, v0.5.0)
- **Deciders:** Owner ("typing /fullscreen should fulsscren. Continue with current
  plan for build. go"), Agent
- **Related:** `internal/server/app.html`, `scripts/build.ps1`, `scripts/build.sh`,
  `docs/BUILDPLAN.md`, `docs/roadmap.md`, ADR 0014/0016

## Context

The station window could start fullscreen with `invc station --fullscreen` and
leave fullscreen with Esc, but there was no in-window way to enter fullscreen:
typing `/fullscreen` in the command palette matched nothing because `fullscreen`
was only a CLI/station-start alias and the command endpoint rejected it as a
nested server command.

The Phase 4 release plan produced six raw cross-compiled binaries and
`SHA256SUMS`, but no user-facing release archives, and `docs/roadmap.md` still
claimed one-command install helpers did not exist even though
`scripts/install-linux.sh`, `scripts/install-windows.ps1`,
`scripts/install-windows-service.ps1` and the `deploy/` templates had shipped in
earlier versions.

## Decision

1. **In-window fullscreen command:** add `fullscreen` to the command palette
   descriptions (`enter fullscreen (Esc returns to window)`) and intercept
   `fullscreen` in the embedded UI before `/api/v1/command`, calling the existing
   `POST <base>/api/v1/window/fullscreen` with `{"fullscreen":true}`. Typing
   `/fullscreen` filters the palette to that command and Enter runs it; clicking
   the palette row or typing plain `fullscreen` works too. It uses the same
   station window controller as Esc (native F11 on Windows, best effort on
   Linux/macOS, error message on headless/fallback). The CLI/HTTP command
   endpoint keeps rejecting nested `fullscreen`; this is a window-control action,
   not a server command.
2. **Packaged release archives:** both build scripts now produce, for each of the
   six targets, a release archive beside the raw binary:
   - PowerShell (`scripts/build.ps1`): `invc-<version>-<os>-<arch>.zip` containing
     `invc.exe` (or `invc`), `README.md`, `LICENSE`, `MANUAL.md`;
   - POSIX sh (`scripts/build.sh`): `invc-<version>-<os>-<arch>.tar.gz` with the
     same contents.
   `SHA256SUMS` lists the current version's six binaries and six archives, sorted
   by filename, so stale archives from older versions are not silently mixed in.
   Scripts use deterministic temp staging dirs under `dist/` and clean them up;
   archives are still unsigned (Windows code signing remains blocked on an owner
   certificate, and GitHub publishing remains owner/remote ops).
3. **Docs honesty:** update roadmap/BUILDPLAN to mark packaging archives done and
   fix the stale "install helpers not built" line; keep signing, GitHub release
   publishing, and the optional native Windows service executable explicitly
   pending.

## Consequences

**Positive:** `/fullscreen` works from the prompt/palette and pairs with Esc to
return to the 1024x640 window; release consumers get a self-describing archive
with licence/readme/manual and checksums instead of a bare binary; build scripts
stay zero-dependency per platform; roadmap reflects shipped installers.

**Negative / limits:** archive format differs by build host (`.zip` from
PowerShell, `.tar.gz` from POSIX sh); archives are unsigned; the command is
UI-only (not available through `/api/v1/command`); headless `serve` returns 501
for the window mode call and the UI shows the existing hint. Native Windows
service executable is still an optional future alternative to the Task
Scheduler wrapper.

## Verification

- Go gates: `gofmt -l .` empty, `go vet ./...`, `go test ./...` pass; server HTML
  test asserts the fullscreen command/palette text and handler tests cover the
  window endpoint.
- Playwright: typing `/fullscreen` + Enter, clicking the palette row, and plain
  `fullscreen` each call `window/fullscreen` with `{"fullscreen":true}` and leave
  no error line/console/external request; existing keyboard, `/scan`, and
  inspector suites pass.
- `scripts/build.ps1 -Version v0.5.0`: 6 binaries + 6 zips + `SHA256SUMS`;
  extracted `invc-v0.5.0-windows-amd64.zip` contains `invc.exe`, `README.md`,
  `LICENSE`, `MANUAL.md`, and the extracted binary prints `invc v0.5.0`; all 12
  checksums verify. `sh -n scripts/build.sh` clean (Linux script not executed on
  this Windows-only host).
