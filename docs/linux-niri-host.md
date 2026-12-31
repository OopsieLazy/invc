# Linux Arch/niri host + attached desktop/kiosk runbook (M35)

Status: **implemented client/scripts/docs in v0.20.0; real Arch+niri host smoke
still pending**. See ADR 0027 for the architecture rationale.

## Topology

```
                 Tailscale Serve HTTPS (trusted cert)
 Windows invc.exe  ????????????????
 Phone /phone PWA  ??????????????????>  Linux Arch+niri host:
 Linux kiosk UI    ????????????????       invc serve (systemd --user)
   (attached client window)              127.0.0.1:8139/invc  ?? SQLite WAL + backups
```

- **One writer/host:** `invc.service` runs `invc -db ~/.config/invc/invc.db
  serve --addr 127.0.0.1:8139 --base-path /invc --require-key --backup-dir
  ~/.config/invc/backups --exit-on-update --no-update`.
- **Linux display:** niri `spawn-at-startup "invc-kiosk"`; the script waits for
  `/api/v1/health`, then loops:
  `invc station --attach http://127.0.0.1:8139/invc --kiosk --fullscreen`.
  `--attach` opens only a client window (no local SQLite/server/updater/backup/
  phone host); `--kiosk` locks fullscreen and disables exit/quit/windowed.
- **Windows desktop:** release `invc.exe`; configure server/token once:
  ```powershell
  invc config server https://<host>.<tailnet>.ts.net/invc
  invc config token <scoped-editor-or-admin-token>
  invc station --attach
  ```
  Dedicated profile lives under the local DataDir `window-attach/`; first run
  enter the API token once in the window (`key <token>`). No local `invc.db` is
  created/opened by attach mode. Bare `invc` CLI commands use the same config.
- **Phone:** `https://<host>.<tailnet>.ts.net/invc/phone`, install to Home Screen
  (iOS 16.4+ for push), unlock once with the phone passphrase. Phone host
  controls remain loopback-only (visible on the Linux host's kiosk at
  `http://127.0.0.1:8139/invc`; hidden/explained on remote desktop attach).

## One-command deploy from Windows (SSH)

From Windows PowerShell in the repo root (requires the built Linux binary in
`dist/` and OpenSSH `ssh`/`scp`):

```powershell
.\scripts\deploy-linux-ssh.ps1 -Target youruser@arch-niri -ConfigureNiri
```

Optional flags: `-IdentityFile $HOME\.ssh\id_ed25519`, `-Port 22`,
`-Binary <path>`. The helper copies `scripts/`, `deploy/`, docs and
`dist/invc-linux-amd64` to `~/invc-deploy`, then runs
`scripts/install-linux-remote.sh` over SSH. That installs the binary/launchers/
unit, generates a real token into `~/.config/invc/invc.env` if it is still the
placeholder (or reuses an existing one), enables/starts/lingers
`invc.service`, waits for `/api/v1/health`, prints `INVC_TOKEN=...` and
`DEPLOY_OK`, and with `-ConfigureNiri` appends the kiosk spawn + fullscreen rule
to `~/.config/niri/config.kdl` if not already present. The user only needs to
paste the printed token into the Windows/phone clients.

Verified locally: PowerShell parser clean, remote shell script passes `sh -n`;
the helper itself has not been run end-to-end against a physical Arch host yet.

## Arch install + service (user-level)

1. Install Tailscale and a Chromium-family browser (`chromium` package) plus
   `curl`. `xdotool` is only an X11 fallback; niri uses `niri msg action
   fullscreen`.
2. Extract the Linux release archive and run `scripts/install-linux.sh --service`
   (installs `invc`, `invc-station`, `invc-kiosk`, desktop entry, systemd unit,
   `~/.config/invc/invc.env`; edit the env token).
3. `deploy/invc.service` runs the loopback server with hardening
   (`ProtectSystem=strict`, `ProtectHome=read-only`, `ReadWritePaths=%h/.config/invc`,
   etc.) and backups. `systemctl --user daemon-reload && systemctl --user enable
   --now invc.service`; `loginctl enable-linger "$USER"` for boot without login.
4. Serve it to the tailnet with Tailscale Serve (HTTPS trusted cert):
   `sudo tailscale serve --bg 8139` (root path on
   `https://<host>.<tailnet>.ts.net` maps to `http://127.0.0.1:8139`; INVC's
   `/invc` routes work through it). Confirm with `tailscale serve status`. The
   `--require-key` in the unit means every request (even through the proxy/
   loopback) needs a token.
5. Verify:
   ```bash
   curl -fsS -H "X-INVC-Token: $TOKEN" http://127.0.0.1:8139/invc/api/v1/health
   curl -fsS -H "X-INVC-Token: $TOKEN" https://<host>.<tailnet>.ts.net/invc/api/v1/health
   ```

## niri config

Copy `deploy/niri-invc.kdl` into `~/.config/niri/config.kdl`:

```kdl
spawn-at-startup "invc-kiosk"

window-rule {
    match app-id=r#"^invc$"#
    open-fullscreen true
}
```

Chromium Wayland app-id/rule syntax must be checked on the real host: after first
launch run `niri msg windows` and adjust `match app-id` if needed; `--kiosk`
starts Chromium `--start-fullscreen` and the page also blocks Esc/windowed, so
the kiosk stays fullscreen even if the rule does not match. To switch modes on
an attached non-kiosk window use F11 (the remote page cannot control local
window chrome).

## Desktop + phone clients

- Windows: `invc config server https://<host>.<tailnet>.ts.net/invc`,
  `invc config token <token>` (create a scoped token on the host with
  `invc token add laptop --role editor`; admin for setup/update), then
  `invc station --attach`. `exit`/`quit`/Ctrl+C closes only the client window;
  the Linux service and other clients keep running.
- Phone: open `/phone` over Tailscale HTTPS and install to Home Screen.
- CLI on any laptop: same server/token config; `invc find`, `take`, `undo`,
  `redo`, `snapshot` etc. use the shared server (no replica).

## Migration/cutover checklist

1. Tag/build release and verify `dist/SHA256SUMS`.
2. Quiesce writes on the old Windows station; run `invc backup`; checksum and
   copy the verified backup to the Arch host (e.g. over Tailscale `scp`).
3. Place it as `~/.config/invc/invc.db` on Linux; run `invc health`, `invc
   doctor`, `invc stats` there and read back sample items/projects.
4. Enable/start `invc.service`, verify loopback health; open the kiosk or
   `invc station --attach http://127.0.0.1:8139/invc`; perform a write and read
   it back from a second client.
5. Configure Tailscale Serve/ACL; on Windows configure server/token and
   `invc station --attach`; read back its writes from the Linux kiosk and phone.
6. Optional browser window check: `/app?attach=1` and `/app?attach=1&kiosk=1`
   must not show phone-host controls from non-loopback hosts.
7. Reboot the Linux host: service up (`enable-linger`), kiosk fullscreen,
   desktop/phone still reach it. Keep the old Windows DB as a read-only archive;
   never run a second local station against it.
8. Rollback: stop Linux service, restore the last verified backup
   (`invc rollback` offline or copy snapshot), or revert Windows station to the
   archived DB and announce the single active host.

## What is verified vs pending

Verified locally on Windows: Go tests for attach URL parsing, nil-store/no
local DB attach path, kiosk URL flags; Playwright UI smoke including
`/app?attach=1&kiosk=1` blocking `windowed`/`exit` without touching the server;
`sh -n` on `invc-kiosk.sh`, `invc-station.sh`, `install-linux.sh`; release build
v0.20.0.

Pending on the real Arch+niri host: cold boot with systemd user service +
`enable-linger`, actual niri spawn/window-rule/app-id/fullscreen behavior with
Chromium Wayland, Tailscale Serve TLS from phone/desktop, visual kiosk screen,
and Windows attached desktop + phone + kiosk three-way read/write smoke +
backup/restore drill.
