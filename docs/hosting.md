# Hosting beside other apps

INVC does not assume it owns a hostname, a port, `/`, or an authenticated user. It
is designed to run next to other hosted apps on one machine:

```bash
invc -db /srv/invc/invc.db serve \
  --addr 127.0.0.1:8139 \
  --base-path /invc \
  --token "$(openssl rand -hex 32)" \
  --require-key
```

- **Own loopback port.** Default `127.0.0.1:8139`. Fails loudly if the port is
  taken; never kills an existing listener.
- **Configurable base path.** Routes mount at `<base>/api/v1/...` and `<base>/scan`.
  The handler also accepts unprefixed `/api/v1/...` so a reverse proxy that strips
  the prefix works too. Generated scan-page API calls are relative to the page path.
  Unrelated paths return 404.
- **No global state.** Everything is stored under the `-db` file and the per-user
  data dir (`INVC_DATA_DIR` if set). No system-wide config or port grab.
- **Loopback default.** Requests from public addresses are refused unless
  `--open-to-internet` is explicitly set. Private LAN, ULA, and Tailscale ranges are
  accepted; token rules still apply off loopback.

## Security posture for a shared host

| flag | recommendation |
| --- | --- |
| `--addr 127.0.0.1:<port>` | always, with Caddy/nginx/Tailscale in front for remote access |
| `--token <long random>` | required on any non-loopback bind; the server refuses without it |
| `--require-key` | on when a proxy/tunnel forwards to loopback, because every remote visitor then appears as 127.0.0.1 |
| `--cert/--key` | only if INVC itself terminates TLS; usually the proxy/Tailscale does |
| `--open-to-internet` | leave off; it removes the public-address refusal |
| token storage | environment/config file with restrictive permissions; never commit it |

`--token` stays the admin credential. For per-device/clients use scoped tokens
(v0.18.0): `invc token add laptop --role editor` (or `readonly` for dashboards,
`admin` for automation), shown once and stored only as SHA-256 hashes; revoke with
`invc token revoke <id>` (undoable). These are still shared door keys with a role,
not user accounts; `X-INVC-Operator`/`who` remains attribution. Use
`--require-key` plus the host proxy's auth/access rules for a multi-app box.
Update push (`POST /api/v1/update`) is admin-only and is the most powerful endpoint
(it installs a binary); the route always requires a credential even from loopback.
Take verified snapshots with `invc snapshot [name]` (stored under
`DataDir/snapshots/`); rollback is deliberately offline (`invc -db <db> rollback
<name> --yes` with the station stopped and no WAL/SHM sidecars; it writes a
verified safety backup first).

## Caddy example (path-preserving)

```caddyfile
inventory.example.com {
    handle /invc/* {
        reverse_proxy 127.0.0.1:8139
    }
    handle {
        # your other hosted app(s)
        reverse_proxy 127.0.0.1:8080
    }
}
```

## Caddy example (strip prefix)

```caddyfile
handle_path /invc/* {
    reverse_proxy 127.0.0.1:8139
}
```

Both work because the server strips the configured `--base-path` when present and
accepts already-stripped `/api/v1/...` requests.

## nginx example

```nginx
location /invc/ {
    proxy_pass http://127.0.0.1:8139;   # no trailing slash = preserve /invc/
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
# or strip it:  proxy_pass http://127.0.0.1:8139/;  (with --require-key + token)
```

Use HTTPS on the public side. The scan page needs a secure context for the camera
(`getUserMedia`/`BarcodeDetector`) and Tailscale is also a good way to provide it.

## Phone access over Tailscale

1. Install Tailscale on the shop box and phone, sign in on both.
2. Get a trusted certificate on the box: `tailscale cert <machine>.<tailnet>.ts.net`
   (enable HTTPS Certificates in Tailscale admin first).
3. Run INVC behind Tailscale only:
   ```bash
   invc -db /srv/invc/invc.db serve --addr 0.0.0.0:8139 \
     --base-path /invc --token "$(openssl rand -hex 32)" \
     --cert <name>.crt --key <name>.key
   ```
   or keep `--addr 127.0.0.1:8139` and proxy through Caddy/nginx on the Tailscale
   interface with `--require-key`.
4. Open `https://<machine>.<tailnet>.ts.net:8139/invc/scan` on the phone, enter the
   token once, and scan labels. Additions/actions go straight into the station DB.
5. On a laptop CLI: `invc config server https://<name>:8139/invc`, `invc config token ...`.
   Every command then reads/writes the same store; phone additions appear immediately.

## Station application window

`invc station` is the station-PC app. It owns the local SQLite database, starts the
embedded HTTP/scan/update server in-process, and opens the embedded command window
(`<base>/app`) in Chromium/Edge app mode — a dedicated `INVC` window with the
original INV.OS terminal-shell interactions on a pure-black pane (no graph/browser
dashboard, no Qt or CGO dependency). There is one native OS window bar (no
duplicate in-page titlebar); its title follows `ui.title`/`shop_name`, the
terminal has a classic 16px grey/dark scrollbar, and the prompt defaults to
`{operator}@{shop}>` (`name@name>`), plus `/settings` token menu and
`/vim`/`/nano` `settings.cfg` editor (shop name, operator, department names,
prompt/title/page size and UI colours). The window has a department-index home with a COMMANDS row, scrolling
output with clickable C-ID rows, live search, `/` command palette, ghost examples,
block cursor, prompt in flow, Up/Down list navigation, Enter/Space activation,
PageUp/PageDown scrolling, history/Tab/Ctrl keys, and a `key` command/token bar.
Clicking a home department row (or Space/Enter) swaps the department index for a
Fallout-style terminal table: a `‹ DEPARTMENTS` back row (or Backspace on an empty
prompt), a centered department banner (department name + `N items | M pieces`
spelled out, large title), header row `C-ID BIN CATEGORY TYPE QTY MIN VALUE
STATE NAME`, the first `ui.page_size` (default 100) items in clean grid rows with
only the green header line and a 2px white C-ID/BIN divider (no grey grid lines),
and a clickable `more (shown of total)` row that uses keyset cursor paging. On wide screens a
310px **ITEM BIBLIOGRAPHY** panel beside the terminal previews the selected row
and pins on open, showing a HUD-framed stored component photo (upload/replace/
remove, downscaled to 640px JPEG), location, stock/minimum, fields, description,
recent activity and timestamps with `take 1`, `stock 1`, `count` and `edit`
actions; it is hidden at 900px and narrower. Images live in the SQLite `photos`
table (`GET /api/v1/items/{cid}/photo`), are capped at 8 MiB, and attach/replace/
remove are logged and undoable (`GET /api/v1/photos` lists C-IDs with images). Commands go to `POST <base>/api/v1/command` and execute through the
exact same Go CLI dispatcher. Default window size is 1024×640.

```
invc station                                   # loopback 127.0.0.1:8139 + app window
invc station --fullscreen                      # fullscreen hides OS bar; Esc returns to 1024x640 window
invc -db /srv/invc/invc.db station --base-path /invc --token <secret>
invc station --addr 0.0.0.0:8139 --token <secret> --base-path /invc   # LAN/phone
invc station --tui                             # native full-screen terminal UI (SSH/kiosk)
invc station --no-window                       # headless serve mode
```

- `--fullscreen` (aliases `kiosk`, `fullscreen` commands) passes
  `--start-fullscreen` (plus `--window-size=1024,640` so leaving fullscreen
  restores that size) to Chromium/Edge. In fullscreen the window covers the whole
  screen and hides the OS taskbar/title bar. Because Chromium ignores Esc for a
  browser-level fullscreen window, the page catches Esc when nothing is left to
  clear and calls `POST <base>/api/v1/window/fullscreen` `{fullscreen:false}`; the
  station sends its window's native fullscreen key (F11 on Windows; `xdotool` on
  Linux; System Events on macOS) and returns to the normal 1024x640 window.
  Native F11 / Ctrl+Cmd+F remains a fallback. Inside the window, typing
  `/fullscreen` (or `fullscreen`) toggles fullscreen/windowed via the same
  endpoint; `windowed`/`/windowed` forces windowed mode, and Esc leaves
  fullscreen. Typing `exit`/`quit` or pressing Ctrl+C at the prompt calls
  `POST <base>/api/v1/station/quit`, closing the window and shutting down the
  station process (headless serve returns 501).
  `scripts/invc-station.sh` is the Linux fullscreen launcher (`invc station --fullscreen`);
  `deploy/invc-station.desktop` is a desktop entry. **Chromium/Chrome/Edge must be
  installed for the dedicated app window**; if none is found the OS default
  browser opens the same UI URL (Esc fullscreen control then reports that it
  needs a dedicated window).
- The app keeps running until exited: `exit`/`quit`/Ctrl+C at the window prompt
  closes the dedicated window and stops the station server; closing the window
  with its OS close button still leaves the server running (stop it with Ctrl+C
  in the console or the process/service manager), matching the original launcher
  model. In headless `serve` there is no quit endpoint (501).
- `--tui` keeps the v0.1.3 native terminal UI (alternate screen, status header,
  wrapped scrollback, prompt) for SSH, kiosk TTYs, or hosts with no browser. **It
  accepts all `serve` flags** and shares the verified auto-update restart path.
- Non-TTY stdin/stdout with `--tui` runs the same station server and command loop
  without ANSI redraws (scripts/tests).
- While station runs, the same DB/API is reachable from phones/laptops:
  `<base>/scan`, `<base>/app`, and `<base>/api/v1/...` (see `docs/api.md`).

- **Scheduled backups (v0.1.8):** pass `--backup-dir /srv/invc/backups` to
  `serve`/`station` (optional `--backup-interval`, default `24h`, min `1s`;
  `--backup-keep`, default 7) for startup + interval verified backups named
  `invc-backup-YYYYMMDD-HHMMSS.db` (pruning touches only those files). Keep the
  directory private; copies are unencrypted SQLite.
- **Install helpers:** `scripts/install-linux.sh` installs the binary, launcher
  and desktop entry under `~/.local` (optional `--service` installs the systemd
  user unit and creates `~/.config/invc/invc.env` for the token); source binary
  detection checks `INVC_BIN`, repo/bundle `./invc`, then
  `dist/invc-linux-{amd64,arm64}` without requiring an executable bit; the
  launcher resolves the sibling `invc` so the desktop entry works without
  `~/.local/bin` on the session PATH. CLI, station and service share the default
  data dir `~/.config/invc`; the installer warns when Chromium/Chrome/Edge or
  `xdotool` is missing. A copyable bundle is built as
  `dist/invc-v0.9.4-linux-amd64-install.tar.gz`. `scripts/install-windows.ps1`
  installs to `%LOCALAPPDATA%\Programs\invc` and creates Desktop/Start Menu
  shortcuts for `invc station`; `scripts/install-windows-service.ps1` registers a
  Task Scheduler at-logon hidden restart loop for headless
  `serve --exit-on-update` (`-Start`, `-Uninstall`). `.github/workflows/ci.yml`
  runs gofmt/vet/tests and cross-build artifacts on Linux, plus Windows
  tests/build, and a committed Playwright `ui-smoke` job. The repo is public at
  <https://github.com/OopsieLazy/invc> with main branch protection, secret
  scanning/push protection and read-only default workflow permissions. Linux shell
  syntax + `install-linux.sh --service` were exercised in Git sh on Windows with a
  temp HOME; real Linux desktop/systemd smoke remains for the target PC.
- **Closing the command window** does not stop the station server; stop with
  `exit`/`quit` or Ctrl+C at the window prompt, or Ctrl+C / `Stop-Process` /
  service manager in its console.

## M35 partial: Linux Arch/niri database host

`invc station --attach [URL]` is now a pure client (v0.20.0): no local SQLite/
server/updater/backup/phone host, dedicated `DataDir/window-attach` profile,
validated URL from flag or `config server`. `--kiosk` locks fullscreen and
disables exit/quit/windowed; Linux adds Wayland Chromium flags, niri IPC
fullscreen fallback and `scripts/invc-kiosk.sh` + `deploy/niri-invc.kdl`; the
hardened `deploy/invc.service` runs the loopback hub with DB/backups. The full
Arch/Tailscale Serve/systemd/niri/Windows/phone runbook, migration and rollback
checklist is in [`docs/linux-niri-host.md`](linux-niri-host.md) (architecture
ADR 0027). **Still pending:** real Arch+niri cold-boot/kiosk/Tailscale/three-
client/backup smoke; M35 remains partial until that gate passes.

## Linux desktop PC checklist (tonight)

1. Copy `dist/invc-v0.9.4-linux-amd64-install.tar.gz` (or build on the Linux PC
   with `./scripts/build.sh v0.9.4`).
2. `tar -xzf invc-v0.9.4-linux-amd64-install.tar.gz && cd
   invc-v0.9.4-linux-amd64 && ./scripts/install-linux.sh`.
3. Ensure a Chromium-family browser (`chromium`, `google-chrome` or
   `microsoft-edge`) and `xdotool` are installed (`sudo apt install chromium
   xdotool` on Debian/Ubuntu families; package names vary).
4. Put real data in the shared DB (`~/.config/invc/invc.db` default):
   `invc template`, `invc import items.csv`, `invc settings set operator ...`,
   `invc settings set shop_name ...`, `invc backup`.
5. Smoke test `invc version`, `invc health`, then `invc station` (windowed) or
   `invc-station` (fullscreen launcher/desktop entry); check department view,
   take/stock, settings, `exit` and Ctrl+C.
6. For phone `/scan`, either run `invc station --addr 0.0.0.0:8139 --token
   <long-random>` (LAN HTTP; typing works, camera needs HTTPS) or use the
   systemd `serve` behind Caddy/nginx or Tailscale with `tailscale cert` as
   described above. Do not run a separate `serve` on 8139 while `station` owns
   that port.

### Phone PWA and automatic LAN TLS

**Near-real-time updates:** station and phone pages share the same store, and the
UI polls the lightweight `GET /api/v1/revision` counter once a second while idle
and visible. Adding a resistor on one phone updates the station and other phones'
home department counts, open department tables, and pinned item bibliography
sheets within about a second (no manual reload; command scrollback and half-typed
prompts are preserved). Set the phone/PWA aside and it pauses; returning to it
catches up immediately.

`invc station` / `invc serve` serve the phone PWA at `<base>/phone`. It is now
the **same embedded station terminal shrunk into a vertical mobile page**
(shared `app.html` template in phone mode): department selector home, `name@shop>`
prompt with every server-side CLI command via `POST /api/v1/command` (`add`,
`take`, `stock`, `info`, `find`, `count`, `undo`, `/` palette, live search,
history/Tab, clickable department/item rows, settings/editor), PWA manifest
(`manifest.webmanifest`), v3 service-worker shell (`sw.js`) and local icons. Tapping
an item or running `info C-###` opens the desktop **ITEM BIBLIOGRAPHY** (photo
upload/replace/remove, take/stock/count/edit, fields/tags/description,
attachments add/get/remove, recent activity) as a full-screen phone sheet. A slim
top bar holds **QR**, **REM** (reminders + Enable phone notifications) and
**CONN** (loopback-only **PHONE CONNECTION** panel). The station `phone` command
prints phone-reachable Tailscale/Wi-Fi/localhost URLs (the token is never placed
in the URL). `/phone` on the station has a **PHONE CONNECTION** panel; typing
`phone` or `/phone` in the station terminal opens the same controls as a docked
right-side panel so the terminal stays usable while the phone connection runs
(typing `/phone` again or Close hides the panel; closing does not stop the
listener).
On the station host, `/phone` itself asks for the station access token when
`--require-key` is set (sending `X-INVC-Token`) instead of looping on the phone
passphrase gate; without `--require-key` loopback opens straight into the
terminal. **Start phone
connection** opens a separate HTTPS listener on `0.0.0.0` using the first free
port in `8140–8149` (self-signed cert generated under DataDir), shows
Tailscale/Wi-Fi URLs, an 8-word **passphrase** and a **Show QR** button; **Stop**
closes the listener. Phones scan the QR (address only), open `/phone`, enter the
passphrase once (stored per browser) and then use `X-Invc-Phone` auth; station
token never appears in URLs/QR. **New passphrase** rotates the words and restarts
the listener if running. Host controls are loopback-only and blocked on the
phone listener (CONN is hidden there). `phone` command prints URLs. Start LAN
access manually with a station token and `invc serve --lan --token ...`; with no
`--cert/--key`, a P-256 self-signed certificate/key is generated under DataDir
(`tls-selfsigned.crt` / `tls-selfsigned.key` 0600) and HTTPS is used. The
toggleable phone listener is the normal way to share from the desktop station;
starting it while `serve --lan` is already listening works on its own port
8140–8149. The enabled state and port persist in `<DataDir>/phone-host.enabled`
(mode 0600): `serve`/`station` reopens the listener on the same port with the same
passphrase at startup, so installed phone PWAs keep their origin and stay
connected across service restarts, reboots and GitHub auto-updates. **Stop**
removes the marker; closing the process/update temporarily does not. Because the
phone terminal exposes `/api/v1/command`, the phone passphrase grants the same
command authority as the station token; keep it private and rotate it if a device
is lost.

Phones click through the one-time self-signed warning (or use Tailscale/Caddy
for a trusted cert). PWA install/service worker needs HTTPS or localhost. The
phone page writes to the same SQLite store as the station; there is no offline
replica. The built-in phone host toggle, 8-word passphrase rotation and QR codes
shipped in v0.15.0–v0.16.0.

### Reminders and iPhone notifications

`/phone` includes a **QR** top-bar button (and **Show QR to open on phone** on
the gate) that displays a scannable QR for the current phone URL — address only,
never the token — with Copy URL. Useful when handing the link from the station
desktop to a phone.

`remind` lists open reminders; `remind add "reorder solder" --in 2h` (or
`--due 2026-12-30T09:00`) creates one; `remind done <id>` completes it (undo
reverts). On `/phone`, the **REM** button (or `/reminders` in the prompt) opens
reminders and **Enable phone notifications** subscribes the device to Web Push
(VAPID key stored once in DataDir). The station push loop checks every 30s and
wakes due reminders once; the service worker shows the notification and opens
`/phone` on tap. iPhones need iOS 16.4+ and `/phone` installed to the Home
Screen from a trusted HTTPS origin (Tailscale/Caddy or a trusted self-signed
cert); in-app reminder lists work over plain LAN HTTP.

## Observability and UI smoke

Set `--access-log` (or `INVC_ACCESS_LOG=1`) on `serve`/`station` to emit one
structured JSON line per request to stderr with `ts`, `method`, `path`, `status`,
`bytes`, `duration_ms` and `remote`. Tokens, request bodies and query strings
are never logged. `GET <base>/api/v1/metrics` returns request/error/latency/
status counters plus live DB/item counts and DB bytes (readonly token GET is
allowed); counters reset on process restart.

The committed Playwright smoke is `test/ui/smoke.mjs` (`test/ui/package.json`).
It builds nothing itself: point `INVC_BIN` at a built binary (or use root
`invc`/`invc.exe`), then run `node test/ui/smoke.mjs` with Playwright available
(`npm install` in `test/ui`, `npx playwright install chromium`, or set
`PLAYWRIGHT_CORE`/`CHROME_PATH`). It spawns a throwaway `serve` + temp DB,
exercises `/app` fields/tags/inspector/search, metrics and JSON access-log
redaction. GitHub Actions runs the same script in the `ui-smoke` job on pushes and
pull requests (https://github.com/OopsieLazy/invc/actions).

## systemd user unit

A ready template is in `deploy/invc.service` and `deploy/INVC.env.example`. It
includes systemd hardening (`ProtectSystem=strict`, `ProtectHome=read-only` +
`ReadWritePaths=%h/.config/invc`, `NoNewPrivileges`, private tmp/devices,
restricted address families/namespaces, empty capability sets,
`MemoryDenyWriteExecute`, `UMask=0077`); add any custom data path to
`ReadWritePaths=`. Copy to `~/.config/systemd/user/`, edit paths/env file, then
`systemctl --user daemon-reload && systemctl --user enable --now invc`.
Use `systemctl --user enable-linger <user>` if it must start before login.
The template pairs `--exit-on-update` with `Restart=always`: after a verified update
is activated, `serve` closes its listener and exits 0, and systemd starts the new
binary (avoiding a spawned child inside a unit systemd is stopping). When running
`serve` by hand (no service manager), omit `--exit-on-update` and it spawns the new
process itself. For GitHub auto-updates, run
`sh scripts/setup-github-updates.sh https://github.com/<owner>/invc.git` once on the
host: it clones `~/.config/invc/src`, builds the installed binary, writes
`INVC_GIT_DIR`/`INVC_GIT_REMOTE`/`INVC_GIT_BRANCH` into `invc.env`, installs the
unit and restarts the service; later commits to the branch are picked up within a
minute (see `docs/updates.md`). `deploy/README.md` has the short install checklist.

## Windows / other hosts

Run `invc serve ...` under a Windows Service wrapper (NSSM / Task Scheduler with
restart on failure) or on a Linux/Raspberry Pi box beside your other apps. Logs from
`serve` go to stderr/stdout; redirect them to a file or the service manager.

## Files / permissions

- Database and its `-wal`/`-shm` sidecars: readable/writable only by the service
  account. `backup` writes a copy you can take off-machine.
- Config (`config.json`) and update staging (`updates/`) live under the same data
  dir; keep it private (contains token if configured via `config token`).
- `--cert`/`--key` are read at startup; protect the key file permissions.
