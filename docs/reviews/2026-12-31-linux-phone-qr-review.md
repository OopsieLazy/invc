# Senior review — Linux phone QR fix (2026-12-31)

Issue: on the hardened Arch hub the station `/phone` panel showed no QR code.

## Root cause

`deploy/invc.service` restricted socket families to `AF_INET AF_INET6 AF_UNIX`.
Go's `net.Interfaces()` on Linux opens an `AF_NETLINK` route socket, so
enumeration failed, the code ignored the error, no LAN/Tailscale IPv4 addresses
were found, and `app.html` hides the QR image when `urls` is empty.

## Changes reviewed

- `deploy/invc.service`: allow `AF_NETLINK` with an explanatory comment.
- `internal/server/phone.go`: shared exported `PhoneReachableURLs` used by both
  `phoneInfo` and the CLI phone-host manager; adds connected-UDP routing-table
  probes for Tailscale (`100.100.100.100:41641`) and LAN (`8.8.8.8:53`) when
  interface enumeration is blocked or lacks an address. UDP dials send no packets.
- `internal/cli/phonehost.go`: removed the duplicate interface-discovery helper
  and calls the shared function.
- `scripts/install-linux-remote.sh`: restart `invc.service` after install so the
  new unit/binary is actually loaded (previously `enable --now` left an active
  old process running).
- Regression test `TestLinuxServiceAllowsNetlinkForPhoneURLs` checks the unit
  keeps `AF_NETLINK`; docs/changelog/handoff/runbook updated.

## Review checklist

1. Correctness: loopback and non-private addresses remain filtered; Tailscale is
   sorted first; fallback only adds routed private/Tailscale addresses and still
   appends localhost in `phoneInfo`. Existing phone host toggle tests pass.
2. Security: `AF_NETLINK` is read-only interface enumeration; capabilities stay
   empty and socket families are still restricted. No new endpoints or token
   exposure; QR payload still URL-only.
3. Performance: address discovery runs only on phone panel status/start and
   `phone info`, not hot paths; UDP probes are a few local route lookups.
4. Architecture: single shared helper in `server` (already owned `PhoneURL`);
   CLI imports server as before; no SQL boundary change.
5. UX/accessibility: restores the QR and address list in the station panel;
   fallback prevents silently hiding the QR under restrictive sandboxes.
6. Maintainability: duplicate helper removed, routed fallback commented,
   regression test added.
7. Docs: `deploy/README.md`, `docs/linux-niri-host.md`, `docs/known-issues.md`,
   `CHANGELOG.md`, `docs/HANDOFF.md` updated.

## Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- `GOOS=linux go build ./...` passes.
- Versioned binary build (`-X main.version=v1.0.3-linuxqr`) prints version.
- Isolated serve smoke on spare port 18153: token health ok; phone host start
  reports running with 3 URLs (Tailscale first); `/api/v1/phone/info` reports 4
  URLs (including localhost); `/invc/phone/qr.svg?url=...` returned HTTP 200
  `image/svg+xml` 17,661 bytes; phone host stopped and temp dir removed.
- Git `sh -n` passed for `scripts/install-linux-remote.sh`,
  `scripts/install-linux.sh`, `scripts/invc-kiosk.sh`.
- Not run here: live Arch host SSH was unavailable from this session, so the
  updated unit/binary still needs to be deployed/restarted there (or run
  `scripts/deploy-linux-ssh.ps1` from Windows).

## Follow-up review — simultaneous use + `/phone` auth

- `app.html`: phone panel changed from full-screen modal to docked 380px right
  panel (`body.phone-open #stage` margin), non-modal, `/phone` toggles, closing
  leaves listener running, command prompt keeps focus. Mobile <=760px uses full
  width. No API/security change.
- `phone.go` `/phone` page: distinguishes phone-listener passphrase mode
  (`X-Invc-Phone`) from station loopback mode (`X-INVC-Token`); gate text/field
  switches between passphrase and access token; `loadHost`/`hostAction` now send
  auth headers and re-login loads the host panel immediately. Verified with
  `--require-key`: fresh context shows access-token gate, accepts token, shows
  `running on HTTPS port 8140`, URLs and QR modal.
- QR SVG root gains explicit `width`/`height` in server and CLI encoders.
- Edge Playwright verification: docked panel width 380 / stage margin 380,
  command prompt stays focused, `stats` runs while phone panel open, close hides
  panel with host still running (3 URLs), `/phone` token gate works. Go gate
  `gofmt`/`vet`/`go test ./...` + `GOOS=linux go build ./...` pass.
- Follow-up polish: QR selection always prefers `Tailscale` labelled URL in both
  `app.html` (`tailscalePhoneURL`) and `/phone` (`currentQRUrl`); header buttons
  got `white-space:nowrap` + flex wrapping/tighter gap. Rechecked in Edge at
  1024x640: 380px panel, QR src Tailscale 100.x URL, all three header buttons
  scrollWidth<=clientWidth (no clipping). Rebuilt v1.0.4 artifacts after edits.
- Phone page follow-up: removed undefined `token` check in `loadItems`; reskinned
  `/phone` CSS/markup to use the same station variables, black/green mono
  palette, prompt row search, C-ID/BIN/QTY/NAME `.depthead`+`.deptrow` grid,
  ITEM BIBLIOGRAPHY detail header, terminal `.tbtn` controls and matching host/
  reminder/QR panels; caught service-worker registration rejection. Edge
  Playwright at 390x844 passed loopback + phone-listener login: 2 rows, detail
  opens with C-001 10k resistor, no JS errors, scrollWidth=390=innerWidth.
  `gofmt`/`vet`/`go test ./...` pass; v1.0.4 artifacts rebuilt into `dist/`.
