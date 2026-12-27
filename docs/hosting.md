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

`--token` is a door lock, not a user system. It decides whether a caller enters,
never who they are. Use `--require-key` plus the host proxy's own auth/access rules
for a multi-app box. Update push (`POST /api/v1/update`) is token-only and is the
most powerful endpoint (it installs a binary); the route always requires the token
even from loopback.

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

## Full-screen station application (v0.1.3)

`invc station` is the station-PC app. It owns the local SQLite database, starts the
embedded HTTP/scan/update server in-process, and fills the terminal with a
command-line UI: fixed status header (version, counts, server URL, DB file),
scrollback output, `invc> ` prompt, and hint line. It uses the terminal alternate
screen (fullscreen on a TTY, no browser/graph UI), accepts all `serve` flags, and
supports auto-update with the same verified activation path as `serve`.

```
invc station                                   # loopback 127.0.0.1:8139, /invc optional
invc -db /srv/invc/invc.db station --base-path /invc --token <secret>
invc station --addr 0.0.0.0:8139 --token <secret> --base-path /invc   # LAN/phone
```

- Type any normal command (`add`, `take`, `find`, `project`, `build`, `scan`,
  `help`, ...). `clear`/`cls` clears scrollback; `exit`/`quit` or Ctrl+C restores
  the terminal and shuts the server down. The prompt keeps the terminal's own line
  editing; outputs are captured into scrollback.
- Non-interactive stdin/stdout (pipes/scripts/tests) runs the same station server
  and command loop without ANSI redraws.
- On Linux, `scripts/invc-station.sh` launches `invc station` directly in a TTY or
  opens the first available fullscreen terminal emulator (kitty, alacritty, foot,
  gnome-terminal, xfce4-terminal, xterm). `deploy/invc-station.desktop` is a
  desktop entry. For a dedicated kiosk box, autostart the script on the console;
  `invc serve` remains the headless service mode with `--exit-on-update`.
- While station runs, the same DB/API is reachable from phones/laptops:
  `<base>/scan` and `<base>/api/v1/...` (see `docs/api.md`).

## Full-screen Linux station (launcher and kiosk)

```bash
# from a terminal/tty: takes over that terminal's alternate screen
invc -db /srv/invc/invc.db station --base-path /invc

# from a desktop/autostart without a terminal: picks a fullscreen terminal emulator
scripts/invc-station.sh --base-path /invc
# install deploy/invc-station.desktop into ~/.local/share/applications if wanted
```

For a kiosk/dedicated box, start `invc-station.sh` (or directly `invc station`)
from the console autostart/display manager; no browser, Chromium, Node, or Python
is required on the station. Keep the data directory and `-db` file private.
`invc station --exit-on-update` exits 0 after verified update activation if a
service/supervisor restarts the command.

## systemd user unit

A ready template is in `deploy/invc.service` and `deploy/INVC.env.example`. Copy to
`~/.config/systemd/user/`, edit paths/env file, then
`systemctl --user daemon-reload && systemctl --user enable --now invc`.
Use `systemctl --user enable-linger <user>` if it must start before login.
The template pairs `--exit-on-update` with `Restart=always`: after a verified update
is activated, `serve` closes its listener and exits 0, and systemd starts the new
binary (avoiding a spawned child inside a unit systemd is stopping). When running
`serve` by hand (no service manager), omit `--exit-on-update` and it spawns the new
process itself. `deploy/README.md` has the short install checklist.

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
