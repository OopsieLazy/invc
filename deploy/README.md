# deploy/ — hosting beside other apps

Small copy-ready templates; edit placeholders before use. Nothing here is installed
automatically.

- `invc.service` — systemd user unit running loopback on 8139 with `--base-path
  /invc`, `--require-key`, `--exit-on-update` + `Restart=always`, and hardening
  (`ProtectSystem=strict`, `ProtectHome=read-only`, `ReadWritePaths=%h/.config/invc`,
  `NoNewPrivileges`, private tmp/devices, restricted address families, empty
  capability sets, `MemoryDenyWriteExecute`, `UMask=0077`). Add your data path to
  `ReadWritePaths` if it is not under `~/.config/invc`.
- `INVC.env.example` – copy to `~/.config/invc/invc.env`, `chmod 600`, set
  `INVC_DATA_DIR` to the same data dir as the CLI/station (`/home/you/.config/invc`
  by default) and a long random `INVC_TOKEN` (`openssl rand -hex 32`).
- `Caddyfile.example` — path-preserving `/invc/*` reverse proxy beside another app.
- `nginx-invc.conf` — nginx snippet (preserving or stripped prefix; server accepts
  both).

- `invc-station.desktop` — desktop entry for `invc-station.sh`; copy to
  `~/.local/share/applications/` after installing `invc-station.sh` in PATH
  (launches `invc station --fullscreen`, the embedded INVC command window; install
  Chromium/Chrome/Edge for the dedicated fullscreen window).
- `scripts/install-windows-service.ps1` — optional Windows Task Scheduler service
  wrapper for hidden headless `invc serve --exit-on-update` at user logon
  (`-Start`, `-Uninstall`); run after `install-windows.ps1`.
- Quick checklist:

1. `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=v0.9.4" -o invc ./cmd/invc`
2. Put `invc` in `~/.local/bin` (service account) and create
   `~/.config/invc/invc.env` from the example with a real token; keep
   `INVC_DATA_DIR=~/.config/invc` so service/station/CLI share one database
   (`./scripts/install-linux.sh --service` does this).
3. Copy `invc.service` to `~/.config/systemd/user/invc.service`; optionally add
   `--git-dir <checkout>` for git auto-update or point `INVC_DB` to a data path.
4. `systemctl --user daemon-reload && systemctl --user enable --now invc`.
5. Put Caddy/nginx in front; for phone camera scanning over Tailscale use
   `tailscale cert` and either pass `--cert/--key` to `serve` (removing the proxy
   hop) or let the proxy terminate HTTPS with a real certificate.
6. On the phone open `https://<host>/invc/scan`, enter the token once.
7. On laptops: `invc config server https://<host>/invc`, `invc config token ...`.
