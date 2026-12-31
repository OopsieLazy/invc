# Senior review — phone mini terminal + GitHub auto-updates (2026-12-31)

Scope: `/phone` serving the shared station terminal in phone mode; environment-
based git auto-update source and Linux GitHub setup script/unit changes.

## Correctness

- `/phone` renders the same `app.html` template with injected PWA head tags and
  `PHONE_MODE` detected from the path. `apiBase` strips `/phone` as well as `/app`;
  auth headers switch between `X-Invc-Phone` (listener) and `X-INVC-Token`
  (loopback). Phone gate boot handles loopback `--require-key` 401 by prompting for
  the station token; listener mode verifies the word passphrase via
  `/api/v1/phone/login` before showing the terminal.
- Phone saves (`invc.phone`, `invc.token`), service-worker registration, QR,
  reminders/push, the loopback connection panel (`#phonebox`) and the full-screen
  ITEM BIBLIOGRAPHY sheet (`inspector.open`, photo/attachments/actions) were
  exercised in Edge Playwright at 390×844 in both loopback and HTTPS
  phone-listener modes: gate → departments → `add`/`take` commands → department
  drill-in → item row → full-screen bibliography sheet → close → palette → live
  search/select → sheet → QR modal → reminder add → connection start/passphrase →
  listener passphrase login → `find` command; zero horizontal overflow, no page
  errors, no external requests.
- Variable collision caught during the live test (`phonePass` element vs auth
  credential) fixed by using `phoneCred` for the auth value; `renderPhoneHost`
  now works on loopback phone mode.
- Env git source: flags still override env; parsing test covers defaults, env and
  flag precedence. Real smoke with a temp bare remote, actual `go build`,
  `serve --exit-on-update --update-interval 500ms` and env-only config: pushed a
  new commit, service fetched/fast-forwarded, rebuilt, staged, validated,
  activated, exited 0; refreshed binary reported `invc git-<sha>` and restarted
  health matched. Existing dirty-tree and retry tests still pass.
- Setup script tested in Git sh against a local bare repo with temp HOME: cloned,
  built/installed `invc`, generated token, wrote env keys, installed unit, printed
  `GITHUB_UPDATES_READY=1`. `sh -n` passes for all touched shell scripts.

## Security

- Host controls stay loopback-only (`CONN` hidden on listener; wrapper returns 403
  for `/api/v1/phone/host/*`). No token in URLs/QR. Phone passphrase now reaches
  `/api/v1/command`; documented as full command authority in hosting/manual/
  known-issues/ADR. Gate copy never prints secrets.
- No new endpoints or unauthenticated data access; phone page remains public only
  for static shell/manifest/sw/icons/qr and status/health as before.
- Systemd unit keeps `NoNewPrivileges`, `ProtectHome=read-only`,
  `ReadWritePaths=%h/.config/invc`, restricted address families including
  `AF_NETLINK`; Go caches/checkout stay under the same writable data dir. Update
  still requires SHA-256 + `invc <version>` verification and `.old` backup.
- No secrets committed; setup script prints the generated token only in its
  summary like the existing remote installer (needed for client setup), env file
  chmod 600.

## Performance

- Phone mode skips live-preview inspector fetches (only `info`/pinned item opens
  the sheet and loads photo/attachments/log) and reuses the terminal's existing
  lightweight live search; mobile home rows are compacted to fit 390px without
  overflow. `/phone` payload is the shared
  embedded template (~80 KB, self-contained, no external assets) instead of two
  separate UIs; service worker v3 replaces the old cached shell.

## Architecture

- Single source of truth for terminal/UX in `internal/server/app.html`; phone
  behavior is a mode of the same terminal, not a second JS implementation.
- No SQL boundary changes; HTTP API unchanged except newly accepted stripped
  `/phone` app paths for co-hosted proxies.
- Auto-update source configuration stays in `internal/cli/serve.go` and the
  existing `internal/update` manager; systemd/env integration is config-only.

## UX / accessibility

- Mobile bar uses semantic buttons with aria-labels, large coarse-pointer touch
  targets (44px gate/panel controls; 36px bar buttons), black/green mono palette,
  no color-only information, classic prompt/command output wrapping pre-wrap.
  Gate/Tap targets work with keyboard Enter and click; reminders/QR overlays have
  accessible roles and close buttons. Phone gate removes initial `autofocus`
  keyboard pop before unlock.

## Maintainability / docs

- Deleted ~420 lines of duplicate phone HTML/JS; added focused phone mode code
  and setup script comments. Tests updated: `TestPhonePwaRoutes` asserts shared
  terminal markers/auth/gate/QR/reminders; `TestLinuxServiceGitAutoUpdateReady`
  asserts unit env/update readiness; stripped `/phone` routes tested.
- Docs updated: `docs/updates.md`, `docs/linux-niri-host.md`, `deploy/README.md`,
  `deploy/INVC.env.example`, `docs/hosting.md`, `docs/ARCHITECTURE.md`,
  `docs/known-issues.md`, `MANUAL.md`, `README.md`, `CHANGELOG.md`, roadmap,
  ADR 0028, this review, and `docs/HANDOFF.md`.

## Verification run

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- Playwright `/phone` 390×844 loopback + HTTPS listener suite PASS (script in
  session temp; results above).
- Committed `test/ui/smoke.mjs` PASS with Edge (`INVC_BIN` temp build).
- Real env git auto-update smoke PASS (temp bare remote + commit + actual build).
- `setup-github-updates.sh` temp-HOME test PASS; `sh -n` all touched scripts.
- Not run here: physical Arch/niri host service restart with systemd unit
  (`systemctl --user`/Go build under `MemoryDenyWriteExecute`). GitHub push was
  subsequently completed after sanitizing history and creating the public repo
  `https://github.com/OopsieLazy/invc` (see HANDOFF); CI was triggered there.
