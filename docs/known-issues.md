# Known issues and deliberate limits

Honest limits are part of the contract. Nothing here is secretly "coming next
week" unless listed in `roadmap.md`.

- **`who`/operator is attribution, not authentication.** Anyone can claim any name;
  the log answers "who said they took it", not proof.
- **Scoped API tokens, still no user accounts/login.** `--token` is admin and
  `token add <name> --role readonly|editor|admin` creates hashed scoped tokens
  (secret shown once; revoke undoable). `who`/`X-INVC-Operator` remains
  attribution, not authentication; there are no per-user passwords/sessions,
  no token expiry, and a token holder can still claim any operator name via the
  header. Phone access uses its own passphrase on the separate phone listener.
- **Database not encrypted at rest.** Ordinary SQLite file; protect the file.
- **Update push is code execution for token holders.** The token must stay secret.
  Checksum/version checks prevent accidental/corrupt installs, not a malicious
  token holder. No cryptographic code signature is required yet.
- **Git auto-update needs Go 1.27+ + git on the host** and disk/time to build. It
  refuses to merge over a dirty working tree. On a Linux hub,
  `scripts/setup-github-updates.sh` requires the host to reach the repo (public repo
  or deploy key/HTTPS credential) and installs the unit/env keys; the service only
  updates after commits are pushed to the configured branch. The unit must include
  the binary directory in `ReadWritePaths` (the shipped unit has
  `%h/.config/invc %h/.local/bin`); otherwise the candidate stages but activation
  fails with `read-only file system` and health shows `pendingUpdate`.
- **`serve` restart model:** default activation swaps the binary, shuts down the
  listener, spawns the new binary with the same arguments, and exits. Under systemd
  use `--exit-on-update` with `Restart=always` (see `deploy/invc.service`) so the
  service manager starts the new binary instead of a child in a stopping unit.
- **M35 Linux host/attached desktop limits (v0.20.0 partial):** attach mode
  (`station --attach/--remote`) and kiosk locks are implemented and unit/UI smoke
  tested, but real Arch+niri host cold boot with systemd `--user` + `enable-linger`,
  niri `spawn-at-startup`/`window-rule`/Chromium Wayland app-id/fullscreen, and
  three-client write/read-back + backup/restore drill are still pending on the
  physical Linux PC. Tailscale Serve HTTPS (`tailscale serve --bg 8139`) from the
  Windows attached desktop was verified on the Arch host with v1.0.3; the remote
  installer now starts Serve only when no Serve config exists. `--attach` relies on
  entering
  the API token once in the dedicated `window-attach` profile; attached non-kiosk
  window fullscreen changes use F11 (remote server cannot control local window
  chrome); `--kiosk` locks fullscreen and disables exit/quit/windowed client-side.
  `invc-kiosk.sh` requires curl or wget for health checks; niri fullscreen IPC
  command/rule syntax is best-effort and must be verified on the installed niri
  version.
- **M34 customization/observability limits:** custom field definitions can be
  added/renamed but not deleted (keys stay for undo/history); tags are lowercase,
  single-token (no spaces), optional leading `#`; item delete/merge keeps field
  values/tags keyed by permanent CID but merge does not merge a dropped item's
  custom fields/tags into the survivor. Search includes field keys/labels/values
  and tags via reindexing. `/api/v1/metrics` counters are in-memory per process
  (reset on restart) and aggregate, not per-route; access log has no query/body/
  token by design, no rotation (use the service manager/journal or redirect), and
  is optional. `deploy/invc.service` hardening runs on the Arch hub; keep
  `AF_NETLINK` in `RestrictAddressFamilies` so phone LAN/Tailscale URL/QR
  discovery works, and `ReadWritePaths` must include any custom data dir. Committed
  Playwright `test/ui/smoke.mjs` passed locally via existing playwright-core; the
  public repo at https://github.com/OopsieLazy/invc runs the same `ui-smoke` job
  on GitHub Actions (see the Actions tab for current run status).
- **M33 history/snapshot limits:** `redo` captures the post-mutation state before
  an undo and stores it in `log.redo` (large bulk imports can therefore make a
  large redo payload while undone); any new mutation (including token audit
  entries) clears remaining redo snapshots, and older undone entries with no
  captured redo cannot be redone. Snapshots are full unencrypted SQLite copies
  under `DataDir/snapshots/` with SHA-256/schema JSON sidecars; there is no
  automatic snapshot pruning/encryption, and `rollback` is offline-only: it
  refuses when `-wal`/`-shm`/`-journal` sidecars exist (station must be stopped),
  requires `--yes`, takes a verified `safety-*.db` backup and replaces the file
  atomically. The API deliberately returns 409 for rollback. A snapshot can
  restore an older schema (next open migrates forward). Scoped tokens have no
  expiry; `readonly` cannot use `POST /api/v1/command`, `editor` is blocked from
  admin routes and admin CLI commands, and invalid presented tokens are rejected
  even from loopback. Static `--token` remains admin.
- **Near-real-time sync is ~1s polling, not WebSocket push.** Open station/phone
  pages poll `/api/v1/revision` once per second while visible and idle; updates
  appear within roughly 1–2 seconds on a normal network, and a device refreshes
  its own home/department counts immediately after its own `add`/`stock`/`take`
  command. Home counts are updated in place and the open department table is
  swapped in place, so command scrollback and half-typed input are preserved even
  after an own command (no need to type `home`). Polling deliberately pauses while
  a command is running, a palette/live-search result is open, the settings editor
  is open, or the page is hidden/backgrounded (mobile PWA suspension), and catches
  up on visibility/focus. A pinned ITEM BIBLIOGRAPHY sheet also refreshes; older
  scrollback lines above it remain historical. A phone listener passphrase or
  station token is required for the revision call like any other API request. A
  phone listener left enabled persists in `DataDir/phone-host.enabled` and
  auto-starts on the same port across restarts/updates; **Stop** clears it. If a
  cached phone PWA can only show the old shell while the listener is down, the page
  now shows a clear `cannot load departments: ... check Tailscale/Wi-Fi` error
  instead of a bare COMMANDS screen; reopen it after the listener is back.
- **Autocomplete is prefix/contains from the current item list, not fuzzy.** The
  station/phone page asks the existing items API (20-row cap) as you type and
  suggests command words, item names and C-IDs as an inline ghost; Tab accepts the
  completion into the prompt without sending it (contacting the API on demand if
  the debounce has not fired yet), and ambiguous/middle matches fall back to the
  live-search rows. It does not learn synonyms, typos, or multi-word prefixes
  beyond item names currently matching the query. The plain CLI REPL remains line
  input with no in-app Tab completion.
- **Explicit classification vs physical bin (schema v6, ADR 0031).** Items store
  `class_dept`/`class_sec` separately from `items.bin`; home/department counts,
  tables and `dept`/`sec` filters use classification, while `bins`, `stats` bin
  count and `locations` reflect physical stock. `move`/`edit bin=` relocate stock
  without reclassifying; use `edit <C-ID> dept=… section=…` (or `add --dept
  --section`) to change classification. Existing databases migrate on open by
  copying bin digits into classification; CSV/XLSX export appends `dept,sec` and
  imports older files without those columns by deriving from the bin. Re-adding a
  duplicate name only stocks qty; it does not change the existing item's
  classification and only matches when the same name, bin/section and
  classification all line up (differing explicit `--dept`/`--section` creates a
  separate item). A physical bin can now mix classifications; `NextFreeBin` avoids
  bins already used by primary or secondary locations.
- **No offline remote mode.** Remote CLI mode requires reachability to the station.
  Local station mode works fully offline. There is deliberately no local replica
  merge (the old fingerprint-skip sync bug is documented in `docs/sync.md`).
- **Camera scanning needs HTTPS or localhost and `BarcodeDetector`** (Chrome / Edge
  / Android). Safari/Firefox fall back to typing the bin/C-ID. QR payload max 14
  bytes (`INV:1101` fits).
- **No native mobile app.** Phone use is the `/phone` PWA — now the station
  terminal shrunk into a vertical mobile page (departments, prompt/commands,
  `/` palette, live search, full-screen ITEM BIBLIOGRAPHY sheet with photo/
  attachments, QR/reminders/CONN bar, settings/editor) — plus `/scan` labels; no
  App Store app. The phone passphrase gates `/api/v1/command`, so it carries
  station command authority. iOS Web Push requires Home Screen install over
  trusted HTTPS (iOS 16.4+).
- **CLI REPL has no in-app Tab completion or curses TUI.** Line input only;
  history/tab completion in the plain CLI depend on the user's terminal shell,
  not INVC. The embedded station/phone page does provide stock-aware ghost
  completion and non-submitting Tab as described above.
- **`import` expects a header row** with recognized column names (synonyms table in
  `internal/cli/data.go`); malformed rows reject the whole import (nothing partial).
- **`labels` scans up to item query limits** for default all-bin mode (`allItems`
  pages in 1000-row chunks); very large shops should pass a scope. `export`/`labels`
  still hold matching rows in memory.
- **Full-size scale limits:** 100k-item probe passes (bulk import ~23-27s, live
  approx search 2-4ms, sort qty/updated ~5-8ms, health O(1)), but a bulk import
  holds the single SQLite writer ~25s at 100k (other writers queue up to the 30s
  `busy_timeout` while WAL readers proceed); an exact search whose term matches all
  100k rows still sorts/counts ~0.6s (live search uses `Approx`); HTTP bulk import
  stays capped at 64 MiB; scale above 100k and multi-writer HA are not tested or
  supported (SQLite is one station).
- **`doctor` only finds exact normalized duplicate names and messy names/bins** —
  no fuzzy merge suggestions beyond duplicates (unlike INV.OS's fuzzy pair report).
- **`station` window lifecycle:** `invc station` opens a dedicated Chromium/Edge app
  window, but closing that window does not stop the station server process (stop
  with Ctrl+C / Stop-Process / service manager, matching the original INV.OS
  launcher). A dedicated window requires Chromium/Chrome/Edge installed; fallback is
  the default browser URL. `--tui` remains terminal-only with canonical line input
  (no in-app arrow history/tab completion/resize live redraw until next command).
- **Window UI scope:** the embedded terminal copies original INV.OS shell/card
  behaviours in a pure-black cmd palette (no blue, square corners, crisp
  monospace, restrained green headers/HUD brackets): Fallout-style department
  table/grid, item bibliography with stored component photos, inspector, live
  search, palette, ghosts, keyboard nav, classic scrollbar, `/settings` token
  menu and `/vim`/`/nano` `settings.cfg` editor. It still deliberately omits the
  node graph, glow/scanline effects, a multi-theme picker, PWA/service worker and
  legacy import wizard. Settings are validated `key = value` tokens (`shop_name`,
  `operator`, `dept.0..9`, `ui.*`): the editor saves changed keys sequentially (no
  multi-key transaction; a bad value stops at that key), `ui.page_size` only
  affects department paging, and `ui.prompt` is a template (`{operator}@{shop}>`
  default) whose blank name placeholders fall back to `invc`/`shop` until
  `operator`/`shop_name` are set.
- **Photos:** stored as blobs in SQLite (jpeg/png/webp/gif, max 8 MiB; browser
  upload downscales to 640px JPEG), not in CSV export; SVG/external URLs refused;
  photo set/replace/remove are logged/undoable with prior bytes kept in undo
  payloads (log grows with images); deleting/merging an item keeps its blob keyed
  by the permanent CID so undo restores it, and merge does not auto-transfer a
  dropped item's image to the survivor; photo controls are hidden <=900px.
- **Windows background wrapper:** `install-windows-service.ps1` is a Task Scheduler
  at-logon wrapper, not a native Windows service executable; it was syntax-checked
  but not executed on a real Task Scheduler here.
- **Station window chrome and fullscreen:** the app has exactly one OS title bar,
  supplied by the native Chromium/Edge app window (default 1024×640); the page
  draws no duplicate in-page titlebar. `document.title` follows
  `ui.title`/`shop_name`, but native window-bar colours/controls stay OS/browser
  themed (not custom-painted). `--fullscreen` hides the OS taskbar/title bar, and
  the terminal keeps its classic scrollbar. Leaving fullscreen with Esc uses a
  synthetic F11 to the station window on Windows; on Linux it requires `xdotool`
  (X11/XWayland; native Wayland may refuse it) and on macOS Accessibility
  permission for System Events. The browser's own F11 (Linux/Windows) or
  Ctrl+Cmd+F (macOS) always works. Without a dedicated Chromium/Edge window
  (default-browser fallback) or in headless `serve`, fullscreen control returns an
  error message and native fullscreen keys must be used. `fullscreen`/`/fullscreen`
  toggles fullscreen/windowed and `windowed`/`/windowed` forces windowed mode. The
  dedicated station window exposes `POST /api/v1/station/quit` (`exit`/`quit` or
  Ctrl+C at the prompt closes the window and shuts down the station process);
  headless `serve` returns 501 there, and the OS window close button still leaves
  the server running.
- **Attachments/project docs limits (v0.19.0):** attachments are managed by
  CLI/API, station inspector and `/phone` detail (list/add/get/remove); project
  docs reuse the same table via `pid` (CLI/API only, no dedicated gallery UI).
  Attachments are not copied into CSV/xlsx export, merge does not auto-transfer
  a dropped item's attachments, and FTS/search does not index attachment names.
- **Import limits:** xlsx reads the first worksheet only (ODS not yet); legacy
  import handles items/C-IDs into an empty inventory and reports but does not
  import old projects/sections. Label printing still labels the primary bin and
  `labels` scans up to item query limits (very large shops should pass a scope);
  `export`/`labels` hold matching rows in memory.

- **Phone PWA/iPhone limits (v0.11.0):** Web Push uses empty-payload VAPID
  wakeups + service-worker notifications; iPhone requires installing `/phone` to
  Home Screen over trusted HTTPS (iOS 16.4+); self-signed cert must be trusted on
  the phone or use Tailscale/Caddy. Physical iPhone notification delivery was
  not tested on this Windows host (mock push endpoint verified VAPID headers and
  subscription flow); in-app reminders work on plain LAN HTTP.

- **Linux host/desktop topology not built yet:** remote CLI and the web `/app`
  already share one server, but `invc station` still forces a local database and
  server, so the owner goal of Linux Arch/niri hosting the DB with a Windows
  `invc.exe` attached desktop and always-fullscreen kiosk is planned in ADR 0027
  for M35 (next; M29–M34 are complete). It still needs `station --attach`, niri Wayland kiosk/window-rule
  support (no xdotool assumption), systemd user service + Tailscale Serve HTTPS,
  migration runbook and a real Arch/niri cold-boot smoke test.
- **Platform scripts/CI:** Linux shell helpers (`install-linux.sh`,
  `invc-station.sh`) passed `sh -n` and `install-linux.sh --service` was run
  against a temporary HOME in Git's POSIX sh on Windows (binary/launcher/desktop/
  unit/env installed); the actual Linux desktop session, Chromium app window,
  xdotool fullscreen, hardened systemd unit and phone scan/TLS still need a smoke
  test on the target Linux PC (no WSL distro/docker on this Windows host).
  PowerShell installer syntax was parsed, not run against a user profile.
  `.github/workflows/ci.yml` (including the M34 `ui-smoke` Playwright job) is
  active on GitHub at https://github.com/OopsieLazy/invc/actions; the committed
  `test/ui/smoke.mjs` passed locally with playwright-core/Chromium. Branch
  protection on `main` requires `verify-linux`, `verify-windows` and `ui-smoke`
  (admin bypass allowed so the owner can push directly), linear history, no force
  pushes/deletions, and conversation resolution; default workflow permissions are
  read-only and secret scanning + push protection are enabled.
- **ML Scan Identifier is not implemented.** Plan only in `docs/scanning.md`.
- **Windows service/signing deferred:** install helpers and the Task Scheduler
  wrapper exist (`scripts/install-windows.ps1`, `install-windows-service.ps1`,
  `install-linux.sh`, `deploy/` templates), but the optional native Windows service
  executable and code signing are deferred per owner until later.
- **Ularis sync fix** was verified by Rust tests against a real local Axum server,
  not on a physical iPhone + Tailscale network in this session.
- **No telemetry, ever.** There is no analytics; do not add any without owner
  approval.
