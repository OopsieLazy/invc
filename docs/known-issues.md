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
- **Git auto-update needs Go + git on the host** and disk/time to build. It refuses
  to merge over a dirty working tree.
- **`serve` restart model:** default activation swaps the binary, shuts down the
  listener, spawns the new binary with the same arguments, and exits. Under systemd
  use `--exit-on-update` with `Restart=always` (see `deploy/invc.service`) so the
  service manager starts the new binary instead of a child in a stopping unit.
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
- **No offline remote mode.** Remote CLI mode requires reachability to the station.
  Local station mode works fully offline. There is deliberately no local replica
  merge (the old fingerprint-skip sync bug is documented in `docs/sync.md`).
- **Camera scanning needs HTTPS or localhost and `BarcodeDetector`** (Chrome / Edge
  / Android). Safari/Firefox fall back to typing the bin/C-ID. QR payload max 14
  bytes (`INV:1101` fits).
- **No native mobile app.** Phone use is the `/phone` PWA (search/detail/actions/
  attachments/reminders) plus `/scan` labels; no App Store app. iOS Web Push
  requires Home Screen install over trusted HTTPS (iOS 16.4+).
- **No browse/edit command completion or curses TUI.** Line input only; history/tab
  completion depend on the user's terminal shell, not INVC.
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
- **v0.12.0 limits:** attachments are managed by CLI/API (not yet in station UI or
  phone PWA), are not copied into CSV/xlsx export, and merge does not auto-transfer
  a dropped item's attachments; FTS/search does not index attachment names yet.
  M31 remainder: Code128/label templates/`scan --watch`; M32–M34 still queued.

- **v0.10.0 limits:** xlsx reads the first worksheet only (ODS not yet);
  legacy import handles items/C-IDs into an empty inventory and reports but does
  not import old projects/sections; phone PWA/auto self-signed TLS exist but the
  Ularis-style start/stop phone host toggle, word passphrase rotation and QR codes
  are still queued for M30; attachments, Code128 labels, multi-bin, recursive BOM,
  redo/rollback, roles, custom fields, metrics/committed CI remain M31–M34.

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
  for after M34. It still needs `station --attach`, niri Wayland kiosk/window-rule
  support (no xdotool assumption), systemd user service + Tailscale Serve HTTPS,
  migration runbook and a real Arch/niri cold-boot smoke test.
- **Platform scripts/CI:** Linux shell helpers (`install-linux.sh`,
  `invc-station.sh`) passed `sh -n` and `install-linux.sh --service` was run
  against a temporary HOME in Git's POSIX sh on Windows (binary/launcher/desktop/
  unit/env installed); the actual Linux desktop session, Chromium app window,
  xdotool fullscreen, systemd user service and phone scan/TLS still need a smoke
  test on the target Linux PC (no WSL distro/docker on this Windows host).
  PowerShell installer syntax was parsed, not run against a user profile.
  `.github/workflows/ci.yml` has not run on GitHub yet because the local repo has no
  remote/push.
- **ML Scan Identifier is not implemented.** Plan only in `docs/scanning.md`.
- **Windows service/signing deferred:** install helpers and the Task Scheduler
  wrapper exist (`scripts/install-windows.ps1`, `install-windows-service.ps1`,
  `install-linux.sh`, `deploy/` templates), but the optional native Windows service
  executable and code signing are deferred per owner until later.
- **Ularis sync fix** was verified by Rust tests against a real local Axum server,
  not on a physical iPhone + Tailscale network in this session.
- **No telemetry, ever.** There is no analytics; do not add any without owner
  approval.
