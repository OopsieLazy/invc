# Review — Linux install consistency + deploy bundle (v0.9.4)

- **Date:** 2026-12-29
- **Scope:** Fix blockers for deploying INVC on a Linux PC: data-dir agreement,
  launcher binary resolution, installer portability/warnings, deploy templates,
  and a copyable Linux install bundle.
- **Decision record:** `docs/decisions/0025-linux-install-consistency.md`

## Changes

| Area | Change | Evidence |
| --- | --- | --- |
| Data dir | Installer now uses `~/.config/invc` for CLI/station/service env; `INVC.env.example` and `invc.service` comment updated; deploy README explains keeping one path | Installer temp-HOME run created `~/.config/invc/invc.env` with `INVC_DATA_DIR` matching default; existing config.DataDir behavior unchanged |
| Launcher | `invc-station.sh` resolves `INVC_BIN` -> sibling `invc` -> PATH | `sh -n` OK; installed copy is next to `invc` so desktop `Exec` works without `~/.local/bin` on the session PATH |
| Installer | ROOT from script location; file-existence source detection (`./invc`, `dist/invc-linux-{amd64,arm64}`); POSIX `${USER:-...}`; Chromium/xdotool/PATH warnings; `--service` installs unit/env | `sh -n` OK; ran `install-linux.sh --service` with temp HOME in Git sh: binary, launcher, desktop entry, systemd unit, env created, exit 0 |
| Bundle | Built `dist/invc-v0.9.4-linux-amd64-install.tar.gz` with `invc`, installer, launcher, deploy templates, README/MANUAL/LICENSE/hosting doc; modes 0755 for binary/scripts | `tar -tzvf` listing shows modes; extracted bundle + temp-HOME installer run in Git sh created expected files with matching binary hash; real Linux run pending tonight |
| Docs | ADR 0025 + review; README/MANUAL/hosting/known-issues/BUILDPLAN/roadmap/CHANGELOG/HANDOFF/deploy README updated | Docs diff |

## Correctness / safety review

- Scripts remain POSIX `sh` with `set -eu`; no unbound variables in temp-HOME run.
- Installer still requires no root, writes only under `~/.local`, `~/.config/invc`
  and `~/.config/systemd/user` (with `--service`); env file mode 0600.
- Desktop launcher still defaults to `invc station --fullscreen`; fullscreen Esc
  on Linux needs xdotool (installer warns); native F11 and `exit`/Ctrl+C work.
- No Go application behavior changed; version bump only for the release bundle.

## Limits

- Real Linux execution (desktop session, Chromium app window, xdotool fullscreen,
  systemd user service, phone scan/TLS) still needs to be smoke-tested on the
  target Linux PC tonight; this Windows host has no WSL distro/docker.
- Install bundle includes Linux amd64 binary; arm64 users build/use dist binary.
- Systemd unit default remains loopback-only for reverse proxy/Tailscale; LAN
  access requires proxy/TLS or editing `--addr`/token flags as documented.

## Verification gate

- `sh -n scripts/install-linux.sh`, `sh -n scripts/invc-station.sh`, `sh -n
  scripts/build.sh` clean.
- Temp-HOME Git-sh installer run PASS; temp files removed.
- `gofmt`/`vet`/`go test ./...` pass; `build.ps1 -Version v0.9.4` produces 6
  binaries + 6 zip archives + 12-entry SHA256SUMS; Linux install bundle tar.gz
  includes executable bit checks.
