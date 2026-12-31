# Review — M35 partial: attach/kiosk client + Linux/niri runbook (v0.20.0)

## Scope

Owner goal: Linux Arch/niri hosts the canonical DB/fullscreen station; Windows
`invc.exe` and phone attach to it; kiosk starts on boot. This slice ships the
client/kiosk/launcher/runbook code; the real Arch+niri machine smoke remains
pending, so roadmap M35 stays open.

## What landed

- `station --attach/--remote`: pure client, target from flag/config, validated,
  no local SQLite/server/updater/backups/phone host, dedicated
  `DataDir/window-attach` profile, `?attach=1` URL. Main detects attach before
  store selection.
- Kiosk locks: `--kiosk` (and `kiosk` alias) locked fullscreen; page params block
  windowed/fullscreen/exit/quit/Esc client-side; exit only closes client window;
  non-loopback attach disables phone-host controls with explanation.
- Linux hooks: Chromium `--class=invc`, `--ozone-platform=wayland` when Wayland;
  niri IPC fullscreen fallback before xdotool; `scripts/invc-kiosk.sh` health
  wait/restart loop; installer installs `invc-kiosk`; `deploy/niri-invc.kdl`;
  systemd hub ExecStart adds DB/backups/`--no-update`.
- Docs: `docs/linux-niri-host.md` full runbook/cutover/rollback; ADR 0027 marked
  partial; README/MANUAL/hosting/API/roadmap/BUILDPLAN/HANDOFF/known-issues updated.

## Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- CLI attach tests use nil Store + hooked window opener, assert no `invc.db`
  created and URL/profile/kiosk flags; invalid/missing URL errors; `station
  --attach` main detection tested in cmd/invc.
- Playwright UI smoke extended with `/app?attach=1&kiosk=1`: `windowed`/`exit`
  show kiosk lock messages and server health remains OK; fields/tags/metrics/
  access-log checks still pass.
- `sh -n` passes on `invc-kiosk.sh`, `invc-station.sh`, `install-linux.sh`.
- `scripts/build.ps1 -Version v0.20.0`: 6 binaries + 6 zips; live station
  restarted on v0.20.0.

## Residual limits / pending gate

- No physical Arch+niri host in this environment: systemd `--user` + linger,
  niri spawn/window-rule/app-id/fullscreen, Chromium Wayland behavior, Tailscale
  Serve TLS phone/desktop, three-client write/read-back and backup/restore drill
  remain unverified; M35 is intentionally partial and docs say so.
- Token entry in attached profile is one-time browser `key` entry (no URL token,
  no zero-touch provisioning); attached non-kiosk window fullscreen uses F11.
- Kiosk script requires curl or wget; niri IPC command is best-effort and may
  need adjustment for the installed niri version.
