# ADR 0027 — Linux Arch/niri host, Windows desktop client, and fullscreen kiosk (post-M34 plan)

- **Status:** Partially implemented in v0.20.0 (client mode, kiosk/attach launcher, niri/Wayland hooks, systemd/Tailscale runbook); real Arch+niri host smoke still pending. See `docs/linux-niri-host.md`.
- **Supersedes/extends:** ADR 0003 (shared store, no replica), ADR 0026 (M30–M34)
- **Target host:** Arch Linux + niri (Wayland), with a Windows desktop `invc.exe`
  and the `/phone` PWA as the three synced clients.

## Goal

One canonical INVC database lives on the Linux PC. The Linux PC also shows the
INVC terminal UI fullscreen from session start, and a regular Windows `invc.exe`
stays attached to that same Linux instance. All three clients (Linux screen,
Windows desktop, phone) read and write the single SQLite database on Linux; there
is no replica, merge, or offline fork.

## Current assets (verified before planning)

- `internal/remote` already implements `store.Store` over HTTP; `invc -server URL`
  (or `invc config server`/`token`) gives a Windows/Linux CLI full remote CRUD with
  no local database. See `docs/api.md`.
- `invc serve` is a single binary with `--base-path`, token/`--require-key`,
  private-network guard, backups, systemd template (`deploy/invc.service`) and
  in-process update/restart.
- `/app` is the embedded command-window page; `/phone` is the PWA with passphrase
  gate, QR and optional toggleable HTTPS listener.
- **Gap:** `invc station` is currently local-only (`cmd/invc/main.go` forces
  `station` to open local SQLite and start a local server). It cannot attach its
  app window to a remote Linux server. On Linux, fullscreen toggling calls
  `xdotool` (X11/XWayland); niri is native Wayland, so that path is not reliable.

## Topology

```
                 Tailscale / LAN HTTPS (trusted cert via Tailscale Serve)
 Windows invc.exe  ????????????????
 Phone /phone PWA  ??????????????????>  Linux Arch+niri: invc serve (systemd --user)
 Linux kiosk UI    ????????????????       127.0.0.1:8139/invc  ?? SQLite WAL + backups
   (local app window, same server)        (single writer; loopback bind; token required)
```

- **One server process owns the DB.** `invc serve` runs as a systemd user service
  bound to `127.0.0.1:8139` with `--base-path /invc --require-key --token ...`,
  `--backup-dir` and `--exit-on-update` + `Restart=always`. No `invc station`
  process runs a second database or port. The Linux display UI is a client of this
  service, so closing/restarting the UI never interrupts phones or the desktop.
- **Remote exposure:** Tailscale Serve (HTTPS with a trusted Tailscale
  certificate) proxies `https://<host>.<tailnet>.ts.net/invc` to the loopback
  server. `--require-key` is mandatory when a proxy makes all peers look like
  loopback. LAN-only fallback uses the existing toggleable HTTPS phone listener
  from the host display; Tailscale is the recommended path for PWA/Push.
- **Sync semantics:** every client hits the same HTTP API and SQLite store
  immediately; no local replicas and no deferred merge. If the Linux host is
  unreachable, clients show a clear error and stop; they do not queue divergent
  writes. Phone writes appear on the next desktop/Linux read and vice versa.

## Client changes (M35 implementation status v0.20.0)

1. **`invc station --attach [URL]` / `--remote` mode** (implemented v0.20.0)
   - Resolve URL from the flag or configured client `server` (validated HTTP(S),
     no credentials in URL); token from config/`INVC_TOKEN` as today.
   - Do **not** open local SQLite, start a local HTTP server, updater, phone host
     or backup loop. Open the dedicated Chromium-family app window at
     `<server>/app` using a separate persistent profile under the local DataDir.
   - First run: enter the server token once in the app's token control; the
     dedicated profile keeps it. The token is never placed in a URL. A future
     optional loopback token-injecting bridge is out of scope unless the owner
     asks for zero-touch provisioning.
   - `exit`/`quit`/Ctrl+C closes only the client window (never calls remote
     `/api/v1/station/quit`, which is loopback-station-only and 501 on headless
     `serve`). `fullscreen`/`windowed` stay local window controls.
   - On remote non-loopback pages, hide/disable phone-host controls (they are
     already loopback-only and return 403) so the single operator surface is the
     Linux host display or a loopback browser there.
2. **Wayland/niri fullscreen and kiosk mode** (implemented client hooks + scripts; real-host verification pending)
   - Add `--kiosk` (or make `--fullscreen` kiosk-aware): ignore Esc-to-windowed and
     reload/restart into fullscreen; no xdotool dependency. On Linux prefer niri
     IPC (`niri msg`) or the niri `window-rule` fullscreen rule; keep xdotool only
     as legacy X11 fallback. Use `--ozone-platform=wayland` when available and a
     stable app-id (verify with `niri msg windows`, e.g. `invc`).
   - Kiosk launcher waits for health, opens the app window, and restarts the
     browser if it closes/crashes. It must not start a second server.
3. **Scoped tokens (available from M33/v0.18.0) + phone auth**
   - Linux kiosk and desktop use an admin/editor API token (dedicated scoped
     token per client, managed with `invc token`); phone continues to use the separate
     phone-listener passphrase (`X-Invc-Phone`) and never receives the station
     token. Operator attribution (`who`) remains free attribution, not login.
4. **Bootstrap/config**
   - `invc config server URL` + `invc config token TOKEN` already persist remote
     CLI settings; `--attach` uses the same for the desktop window. Linux kiosk
     can also use a local config file owned by the service user.

## Arch + niri runbook (target state)

Expected layout after cutover (user-level service keeps permissions simple):

- Binary: `~/.local/bin/invc` (from the release `invc-linux-amd64` archive).
- DB + data: `~/.config/invc/invc.db` (the shared Linux data dir default; or
  `~/.local/share/invc/invc.db` if preferred — one path, also in the unit).
- Env file: `~/.config/invc/invc.env` mode 0600 with `INVC_TOKEN=...`,
  `INVC_SERVER=...` optional client URL; never committed.
- systemd user unit: `~/.config/systemd/user/invc.service` from hardened
  `deploy/invc.service`:
  `ExecStart=%h/.local/bin/invc -db %h/.config/invc/invc.db serve --addr
  127.0.0.1:8139 --base-path /invc --require-key --backup-dir
  %h/.config/invc/backups --exit-on-update --no-update`
  (enable update checks only if the host is allowed to reach the update source),
  `Restart=always`, `EnvironmentFile=%h/.config/invc/invc.env`.
- `systemctl --user enable --now invc.service`; `loginctl enable-linger "$USER"`
  so the database server is up before/without graphical login.
- Tailscale: install/authenticate Tailscale; expose the loopback server with
  Tailscale Serve HTTPS under `/invc` (confirm the exact current `tailscale serve`
  flag syntax with `tailscale serve status`). Use ACLs to limit which devices can
  reach it. Verify `curl -H "X-INVC-Token: ..." https://<host>/invc/api/v1/health`.
- niri (`~/.config/niri/config.kdl`):
  - `spawn-at-startup "invc-kiosk.sh"` (new script from M35) which waits for
    `http://127.0.0.1:8139/invc/api/v1/health` then runs
    `invc station --attach http://127.0.0.1:8139/invc --fullscreen --kiosk`.
  - `window-rule { match app-id="invc"; open-fullscreen true; }` (verify the
    actual Wayland app-id; if Chromium ignores `--class` on Wayland, match the
    observed title/app-id or call `niri msg action fullscreen` from the launcher).
  - Keep the kiosk on its own niri workspace/output if needed; do not bind `exit`
    to quit the server.
- Windows desktop `invc.exe`: install/copy the release exe; run
  `invc config server https://<host>.<tailnet>.ts.net/invc`, `invc config token
  <token>`; launch `invc station --attach`. No local `invc.db` is created or used
  by the desktop in attach mode. Existing remote CLI commands keep working.
- Phone: open `https://<host>.<tailnet>.ts.net/invc/phone` on the phone, install to
  Home Screen (iOS 16.4+ for push), enter the phone passphrase once. Trusted
  Tailscale cert avoids the self-signed warning. Host controls stay loopback-only.

## Cutover checklist (after M34 and M35 are verified)

1. Tag/build M35 and produce the Linux archive; verify SHA256SUMS.
2. Quiesce writes on the current Windows station, take a fresh verified backup
   (`invc backup`), checksum it, copy the SQLite backup to the Linux host (scp over
   Tailscale) and place it as the Linux DB path; open/check with `invc health`,
   `invc doctor`, `invc stats`, and read back sample items/projects.
3. Install the Linux unit/env/launcher, start the service, verify loopback health
   and a write/read-back from the Linux display UI.
4. Configure Tailscale Serve/ACL, verify remote CLI from Windows (`find`, `take`,
   `undo` read-back) and phone PWA read/write.
5. Configure niri spawn/fullscreen rule, reboot/cold-login test: service up,
   kiosk fullscreen, desktop and phone see the same writes, window restart does not
   drop the service, no second local DB exists on Windows.
6. Keep the old Windows DB as a read-only archive; do not run a local station
   against it. Rollback: stop Linux service, restore the verified backup (or revert
   Windows station to the archived DB) and announce the single active host.

## Tests / acceptance gates for M35

- Unit: `--attach` refuses invalid URL, never opens SQLite/starts a server,
  uses configured token, exit only closes the window; kiosk flag disables
  fullscreen leave and server-quit calls.
- HTTP/Playwright: remote `/app` token entry persists in the dedicated profile;
  a write from the attached window is read back by a second client; phone host
  controls are absent/403 over non-loopback remote access.
- Script/config checks: `invc-kiosk.sh` `sh -n`; systemd unit verify (`systemd-analyze
  verify` on Linux); niri config parse/actual window-rule smoke on the Arch host;
  Tailscale Serve TLS health from a second device.
- Real-device smoke gate: Arch+niri machine with cold boot, kiosk fullscreen,
  Windows attached desktop, phone PWA all writing the same item; Linux service
  restart does not lose data; backup/restore drill succeeds. Until that real-host
  smoke exists, roadmap status stays partial and docs say so.

## Non-goals / risks

- No CRDT/offline multi-master sync, no local replica on desktop, no Postgres or
  second writer. Linux host availability is the single point of failure; use
  verified scheduled backups and a documented restore path.
- Tailscale outage blocks remote desktop/phone, but the local kiosk on loopback
  keeps working; LAN HTTPS toggle is the fallback for phones.
- Chromium Wayland app-id/fullscreen behavior and niri rule syntax must be
  verified on the actual host rather than assumed; xdotool is not an Arch/niri
  dependency in kiosk mode.
