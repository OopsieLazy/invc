# ADR 0028 — Phone mini terminal shares the station UI; GitHub auto-updates via service env

- **Status:** Accepted (owner request 2026-12-31)
- **Deciders:** Owner, Agent
- **Related:** ADR 0002 (auto-update), ADR 0007 (embedded command window), ADR 0027
  (Linux/niri host + phone PWA), `docs/updates.md`, `docs/linux-niri-host.md`.

## Context

The phone `/phone` page had drifted into a separate search/detail form with its
own JS/API code, while the desktop/Linux station already had the command-first
interface the owner wants everywhere: department selector home, prompt, `/`
command palette, live search and every CLI command via `/api/v1/command`. The
owner asked for the phone to be a mini vertical version of the desktop/Linux
station (departments + cmdline for adding etc.), not a different app.

Separately, deploying the Linux hub required copying a binary/script over SSH.
The owner asked whether the Linux machine can auto-update from GitHub so that a
commit refreshes it automatically.

## Decision

1. **One UI source for `/app` and `/phone`.** `phonePage` serves the embedded
   `app.html` terminal with PWA head tags injected and a phone-mode marker
   detected from the `/phone` path. Phone mode reuses the exact department home,
   prompt, palette, live search, history and `/api/v1/command` execution; it
   turns the desktop **ITEM BIBLIOGRAPHY** into a full-screen sheet opened by
   `info`/row tap (preserving photo upload and attachment get/add/remove plus
   take/stock/count/edit), skips live-preview fetches while typing, shows a
   compact top bar (`QR`, `REM`, `CONN`), and adds the phone gate, QR modal and
   reminders/push sheet. `CONN` opens the existing loopback phone-connection
   panel and is hidden on the phone listener (controls stay loopback-only).
   Phone auth stays `X-Invc-Phone` (passphrase on the listener) or
   `X-INVC-Token` on loopback. Because the terminal exposes the command
   dispatcher, the passphrase carries station command authority; this is
   documented in hosting/manual/known-issues. Service-worker cache bumped to v3.
2. **Env-based git source for services.** `parseServeOptions` reads
   `INVC_GIT_DIR`, `INVC_GIT_REMOTE` (default `origin`) and `INVC_GIT_BRANCH`
   (default `main`) when explicit flags are absent. `deploy/invc.service` keeps
   `--exit-on-update` with `Restart=always`, runs `--update-interval 1m` and no
   longer passes `--no-update`; it supplies `GOCACHE`/`GOPATH`/`PATH` under the
   existing `ReadWritePaths=%h/.config/invc` hardening so `go build` works from
   `~/.config/invc/src`. `scripts/setup-github-updates.sh <repo-url>` performs
   the one-time clone/build/env/unit/restart setup. Pushing a commit to the
   configured branch is then sufficient; no SSH copy is needed for later changes.
3. **Co-hosting fix:** `isAppPath` also accepts stripped `/phone`,
   `/phone/qr.svg`, `/manifest.webmanifest`, `/sw.js` and `/icons/` paths.

## Consequences

- Phone UI changes now automatically track the station terminal (departments,
  commands, palette, settings), and the separate phone page code is deleted.
- The phone listener passphrase is a full command credential; treating it like
  the station token (keep private, rotate if lost) is required.
- GitHub auto-updates need Go 1.27+ and git on the Linux host, plus read access
  to the repo (public repo or deploy key/HTTPS credential). Initial host bootstrap
  can still use the SSH helper; later updates are pulled by the service.
- Systemd hardening remains `ProtectHome=read-only` + `ReadWritePaths=%h/.config/invc`
  because checkout and Go caches live under that data dir. If a distro's Go
  linker conflicts with `MemoryDenyWriteExecute`, the runbook documents removing
  that one hardening line.
