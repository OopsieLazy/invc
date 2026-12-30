# ADR 0025 — Linux install consistency, desktop launcher resolution and install bundle

- **Status:** Accepted / Implemented (2026-12-29, v0.9.4)
- **Deciders:** Owner goal "get this on the linux pc tonight"; Agent audit of
  Linux install helpers
- **Related:** `scripts/install-linux.sh`, `scripts/invc-station.sh`,
  `deploy/INVC.env.example`, `deploy/invc.service`, `deploy/README.md`,
  `docs/hosting.md`, ADR 0006/0013/0022

## Context

Auditing the Linux path for an actual desktop deployment exposed three blockers:

1. `install-linux.sh` wrote `INVC_DATA_DIR=$HOME/.local/share/invc` into the
   systemd env file while the CLI/station default is `~/.config/invc`
   (`os.UserConfigDir()/invc`). Running `invc-station` and the service would use
   two different SQLite databases.
2. `invc-station.sh` executed bare `invc` from `PATH`; a Linux desktop session
   often does not include `~/.local/bin`, so clicking the desktop entry could fail
   even though the sibling binary was installed right beside the launcher.
3. `install-linux.sh` resolved binary/scripts relative to the caller's cwd and
   required the executable bit on the source binary, so extracting a zip made on
   Windows could fail. It also expanded `$USER` under `set -u` (unbound in some
   environments) and gave no Chromium/xdotool hints.

## Decision

- Use `~/.config/invc` as the single default data/config/env directory for the
  CLI, station and systemd service; installer writes `INVC_DATA_DIR` pointing
  there. Update `INVC.env.example`, `invc.service` comment and deploy README to
  match; document that setting `INVC_DATA_DIR` differently for the service creates
  a separate database.
- `invc-station.sh` resolves `INVC_BIN`, then sibling `$(dirname $0)/invc`, then
  `PATH`; installed alongside the binary it works from the desktop entry without
  relying on session PATH.
- `install-linux.sh` resolves `ROOT` from its own location, checks file existence
  rather than execute bit for source binary, installs mode 0755, uses POSIX-safe
  `${USER:-$(id -un ...)}`, and prints non-fatal warnings when Chromium-family
  browser or `xdotool` is missing. It can be run from the repo root or an extracted
  Linux install bundle (binary + scripts + deploy templates + docs).
- Add a Linux install bundle tar.gz produced from the cross-built binary; the
  ordinary release archives remain unchanged.

## Consequences

- One database by default on Linux; service, desktop window and CLI agree.
- Desktop launcher works without PATH setup; user can still set `INVC_BIN` or
  symlink `invc` as before.
- Fullscreen Esc/windowed/`/fullscreen` on Linux still needs `xdotool`
  (X11/XWayland); native F11 works without it, `exit`/Ctrl+C close works without
  it via the page. Chromium/Chrome/Edge is still required for the dedicated app
  window (fallback is default browser URL). Installer warns about both.
- `install-linux.sh` was exercised in Git's POSIX sh on Windows against a temp
  HOME (files/desktop/env created; service/desktop runtime still needs a real
  Linux smoke test on the target PC tonight).
