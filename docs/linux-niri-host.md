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
  ~/.config/invc/backups --exit-on-update --update-interval 1m`. Its env file
  (`~/.config/invc/invc.env`) can set `INVC_GIT_DIR`, `INVC_GIT_REMOTE`,
  `INVC_GIT_BRANCH` to poll GitHub directly. Explicit `--no-update` in an old
  hand-edited unit or env would disable checks; the shipped unit no longer uses it.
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
  (iOS 16.4+ for push), unlock once with the phone passphrase. The phone page is
  the same command terminal shrunk into a vertical mobile layout: department
  selector, prompt with all server-side commands (`add`, `take`, `stock`, `info`,
  `find`, `/` palette, live search, history), plus a compact bar with **QR**,
  **REM** (reminders/notifications) and **CONN** (loopback-only phone connection
  controls; hidden over the phone listener). Phone host controls remain
  loopback-only (visible on the Linux host's kiosk at
  `http://127.0.0.1:8139/invc`; hidden/explained on remote desktop attach).

## GitHub auto-updates (recommended after bootstrap)

Run once on the Arch host as the service user (`git` and Go 1.27+ required):

```bash
sh scripts/setup-github-updates.sh https://github.com/OopsieLazy/invc.git
```

The setup script clones/fast-forwards `~/.config/invc/src`, builds and installs
`~/.local/bin/invc` (`git-<sha>`), writes `INVC_GIT_DIR`/`INVC_GIT_REMOTE`/
`INVC_GIT_BRANCH` into `~/.config/invc/invc.env`, installs `deploy/invc.service`
and restarts it. Pushing a commit to the branch is then all that is needed: the
service fetches within 1 minute, rebuilds, verifies SHA-256 + `invc git-<sha>`,
activates with `.old` rollback and exits 0 so systemd starts the new binary.
`journalctl --user -u invc.service -f` shows `update git: staged ...` and the
restart. Public repos need no credentials; private repos need a deploy key or
HTTPS credential readable by the service user. The unit keeps
`ProtectHome=read-only` and only writes under `~/.config/invc` (checkout, Go
caches, DB/backups), so no other hardening exception is needed.

## One-command deploy from Windows (SSH, initial bootstrap)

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
   Then run `sh scripts/setup-github-updates.sh https://github.com/<owner>/invc.git`
   once to enable GitHub auto-updates (or set `INVC_GIT_DIR`/`INVC_GIT_REMOTE`/
   `INVC_GIT_BRANCH` in `invc.env` manually).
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

## Troubleshooting remote clients

- **Desktop app shows `ERR_CONNECTION_REFUSED`:** the service may be healthy on
  loopback while Tailscale Serve is not enabled, so port 443 on the tailnet name
  refuses connections. On the Linux host run `tailscale serve status`; if it says
  `No serve config`, run `tailscale serve --bg 8139` (use `sudo` if needed) and
  confirm `curl -H "X-INVC-Token: $TOKEN"
  https://<host>.<tailnet>.ts.net/invc/api/v1/health` from Windows. The remote
  deploy helper now starts Serve only when no Serve config exists.
- **Desktop shortcut opens a console/cmd window or shows the Edge icon:** rebuild
  the portable client with `scripts/build-portable-windows.ps1`; the shortcut
  targets `invc-desktop.exe` (GUI subsystem, embedded INVC icon, no console), and
  the hub must run v1.0.0+ so `/app` declares the INVC favicon used by the app
  window/taskbar.
- **Station `/phone` panel shows no QR code (or "No Wi-Fi/Tailscale address
  found"):** the hardened systemd unit must allow `AF_NETLINK`; interface
  enumeration (`net.Interfaces()`) needs it to find the LAN/Tailscale address
  that goes into the QR URL. An old unit with only
  `RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX` blocks that lookup. Update
  the unit from `deploy/invc.service` (or rerun
  `scripts/deploy-linux-ssh.ps1`, which now restarts the service), then
  `systemctl --user daemon-reload && systemctl --user restart invc.service` and
  reopen the `/phone` panel. Current binaries also fall back to routing-table
  probes, but the unit should still include `AF_NETLINK`.
- **GitHub push did not refresh the hub:** check `journalctl --user -u
  invc.service -n 80 --no-pager` for `update git:` lines. Confirm the service
  env has `INVC_GIT_DIR=/home/<you>/.config/invc/src` (absolute path, not `~`),
  the checkout is clean (`git -C ~/.config/invc/src status --porcelain` empty),
  the branch/remote match `INVC_GIT_BRANCH`/`INVC_GIT_REMOTE`, and the host can
  run `go` and `git` from the unit PATH. `invc update status` shows any pending
  verified build. `update activation failed: stage beside executable: open
  /home/.../.local/bin/invc.new: read-only file system` means the unit's
  `ReadWritePaths=` does not include the binary directory; the updated unit has
  `ReadWritePaths=%h/.config/invc %h/.local/bin`. Re-copy
  `deploy/invc.service` and `systemctl --user daemon-reload && systemctl --user
  restart invc.service`; the already-staged pending update activates on restart.
  If `git fetch` intermittently says `Could not resolve host: github.com`, check
  host DNS/network after boot; `Wants=network-online.target` alone cannot force a
  broken resolver. If the build fails with `operation not permitted` under the
  unit hardening, verify `Go` is a current pure-Go toolchain and the caches
  under `~/.config/invc/go-cache` / `go` are writable; on exotic distros where
  the Go linker needs writable+executable mappings, remove
  `MemoryDenyWriteExecute=true` from the unit and note the change.

## What is verified vs pending

Verified locally on Windows: Go tests for attach URL parsing, nil-store/no
local DB attach path, kiosk URL flags; Playwright UI smoke including
`/app?attach=1&kiosk=1` blocking `windowed`/`exit` without touching the server;
`sh -n` on `invc-kiosk.sh`, `invc-station.sh`, `install-linux.sh`; release build
v0.20.0. Verified v1.0.3 on the Arch host + Windows desktop: hub service v1.0.3,
Tailscale Serve HTTPS health/app/favicon from Windows, portable
`invc-desktop.exe` GUI launcher opens only the attached app window with the INVC
icon and no console.

Pending on the real Arch+niri host: cold boot with systemd user service +
`enable-linger`, actual niri spawn/window-rule/app-id/fullscreen behavior with
Chromium Wayland, phone PWA three-way write/read smoke and backup/restore drill.
