# deploy/ — hosting beside other apps

Small copy-ready templates; edit placeholders before use. Nothing here is installed
automatically.

- `invc.service` — systemd user unit running loopback on 8139 with `--base-path
  /invc`, `--require-key`, `--exit-on-update --update-interval 1m` +
  `Restart=always`, Go cache/path env and hardening (`ProtectSystem=strict`,
  `ProtectHome=read-only`, `ReadWritePaths=%h/.config/invc %h/.local/bin`, `NoNewPrivileges`,
  private tmp/devices, restricted address families, empty capability sets,
  `MemoryDenyWriteExecute`, `UMask=0077`). Keep `AF_NETLINK` in
  `RestrictAddressFamilies`: Go's `net.Interfaces()` needs it to find LAN/
  Tailscale addresses for the phone URL/QR panel. Add your data path to
  `ReadWritePaths` if it is not under `~/.config/invc`.
- `scripts/setup-github-updates.sh` — one-time Linux host setup for GitHub
  auto-updates (public repo `https://github.com/OopsieLazy/invc.git`):
  clones/fast-forwards `~/.config/invc/src`, builds
  `~/.local/bin/invc`, writes `INVC_GIT_DIR`/`INVC_GIT_REMOTE`/`INVC_GIT_BRANCH`
  (and generates `INVC_TOKEN` if needed) into `~/.config/invc/invc.env`, installs
  `invc.service`, and restarts it. Push to the branch and the service rebuilds
  and restarts itself; no SSH copy for later changes.
- `INVC.env.example` – copy to `~/.config/invc/invc.env`, `chmod 600`, set
  `INVC_DATA_DIR` to the same data dir as the CLI/station (`/home/you/.config/invc`
  by default) and a long random `INVC_TOKEN` (`openssl rand -hex 32`). Optionally
  uncomment `INVC_GIT_DIR`/`INVC_GIT_REMOTE`/`INVC_GIT_BRANCH` (absolute paths);
  `setup-github-updates.sh` writes these for you.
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
3. Copy `invc.service` to `~/.config/systemd/user/invc.service`; enable GitHub
   updates with `sh scripts/setup-github-updates.sh <repo-url>` (clones
   `~/.config/invc/src` and writes the `INVC_GIT_*` env keys) or add
   `--git-dir <checkout>` to ExecStart. Point `INVC_DB` at a data path if needed.
4. `systemctl --user daemon-reload && systemctl --user enable --now invc`.
5. Put Caddy/nginx in front; for phone camera scanning over Tailscale use
   `tailscale cert` and either pass `--cert/--key` to `serve` (removing the proxy
   hop) or let the proxy terminate HTTPS with a real certificate.
6. On the phone open `https://<host>/invc/scan`, enter the token once.
7. On laptops: `invc config server https://<host>/invc`, `invc config token ...`.
