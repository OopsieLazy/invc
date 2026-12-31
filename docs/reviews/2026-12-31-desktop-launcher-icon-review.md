# Review — Windows desktop launcher, app icon, and remote connection fix (v1.0.3)

## Scope

Owner report: launching the Windows desktop app showed connection refused, a cmd
window popped up, and the running app used the wrong icon. Deliver a small,
verified fix without adding runtime dependencies or a second writer.

## Root causes and fixes

1. **Connection refused** — the Arch hub's `invc.service` was healthy on
   `127.0.0.1:8139`, but `tailscale serve status` reported `No serve config`, so
   HTTPS 443 on the tailnet name had nothing listening. Ran
   `tailscale serve --bg 8139` on the host, verified remote `/api/v1/health`
   returns v1.0.3. Updated `scripts/install-linux-remote.sh` to start Serve only
   when no Serve config exists (does not overwrite co-hosted rules), and added a
   troubleshooting section to `docs/linux-niri-host.md`.
2. **Cmd/console popup** — `invc.exe` is intentionally a console-subsystem Go
   binary for CLI use, so a shortcut to it always creates a console window.
   Added a Windows GUI-subsystem build of the same `cmd/invc` package
   (`-H=windowsgui`, embedded icon resource) shipped by the portable script as
   `invc-desktop.exe`; shortcut and `Create Desktop Shortcut.cmd` target it, and
   the obsolete `Start INVC.cmd` is removed from the portable folder/install.
   `invc.exe` stays for terminal commands.
3. **Wrong icon** — the hub was still v0.20.0, whose `/app` page used
   `rel="icon" href="data:,"`, so the Edge app window fell back to Edge's icon.
   Upgraded the hub to v1.0.3 (no schema change) so `/app` serves the INVC
   favicon and updated icons. Added a server test asserting the app favicon link.

## Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- PowerShell parser checks pass for `scripts/build.ps1` and
  `scripts/build-portable-windows.ps1`; Git `sh -n` passes for `scripts/build.sh`
  and `scripts/install-linux-remote.sh`.
- `scripts/build.ps1 -Version v1.0.3` built 6 targets + Windows GUI launcher + 6
  archives with SHA256SUMS. Portable folder/zip built and installed with the
  Desktop shortcut retargeted to `invc-desktop.exe`.
- PE subsystem check: `invc-desktop.exe` = 2 (GUI), `invc.exe` = 3 (console).
- Live launch from `C:\Apps\INVC`: no visible launcher window; Edge
  attached window opened the server URL; extracted live window icon (32×32)
  matches the INVC grid icon; closing the window exited the launcher.
- Remote HTTPS health from Windows returns `{"ok":true,"version":"v1.0.3"}`;
  `/app` contains the INVC favicon and `/icons/icon-192.png` matches repo asset.

## Senior review

- Correctness: no Go runtime/DB changes; GUI build is the same entrypoint so
  attach URL/config/profile behavior is unchanged. Closing the app window still
  only closes the client window; the hub service is untouched.
- Security: no token in URL or shortcut; portable config remains in `data/`
  (gitignored, not committed). Serve helper only modifies Tailscale when no
  Serve config exists and warns instead of overwriting existing config.
- Performance: GUI binary identical size (~14 MB) and startup path; no new
  dependency or process added (same single process as console build).
- Architecture: single Go binary family; CLI remains console-subsystem, desktop
  launcher is a build variant; docs/CHANGELOG/HANDOFF updated. The only live host
  change is enabling Tailscale Serve and replacing the hub binary with verified
  v1.0.3.

## Residual limits

- First run still requires entering the API token once in the attached window
  profile (existing ADR 0027 design; not changed).
- The real Arch/niri cold-boot/kiosk/fullscreen/phone three-client drill remains
  pending as recorded in M35.
