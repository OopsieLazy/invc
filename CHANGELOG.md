# Changelog

## Unreleased — activation fix + near-real-time device sync + phone mini terminal + GitHub auto-updates (2026-12-31)

- **Live home/dept refresh + stock-aware autocomplete + same-bin add stock
  (2027-01-01):** home counts and the current department table now refresh in
  place across devices and right after a device's own `add`/`stock`/`take`
  without typing `home`, while preserving command scrollback and half-typed input
  (`syncTick(true)` after commands; in-place home row updates; department table
  swapped before a comment sentinel). `add` with the exact same normalized name
  and same bin (or same classified section when no `@BIN`) now increases the
  existing item's qty via the normal undoable stock path instead of creating a
  duplicate; explicit different bins still create separate items. `stock` adds,
  `edit <C-ID> qty=<n>` sets an exact amount, and item refs now also accept a
  unique item name (ambiguous names list C-IDs). Inline ghost autofill completes
  command words, item names and C-IDs from current inventory as you type; Tab
  accepts the completion into the prompt without sending it so you can edit
  before Enter. New tests `TestAddSameNameBinStocksAndAmountCommands`, HTML marker
  assertions, Playwright live refresh/autocomplete/add-stock test; ADR 0030 and
  review note added.
- **Home command-scroll/history navigation + classification-aware add dedupe
  (2027-01-01 follow-up 2):** separated keyboard navigation batch (`navBatch`)
  from command-output batch so arrow keys can select command output rows after a
  command, then Esc restores home department rows; `COMMANDS` row is skipped by
  arrow navigation. Implemented full Up/Down command history (Up older, Down newer,
  Down past newest returns to an empty line; Esc exits history and arms department
  arrows; typing/Tab resets). `add` now computes final dept/section before duplicate
  matching and only stocks a same-name item when bin/section AND classification
  match; same name with differing `--dept`/`--section` creates a separate item.
  New CLI regression test `TestAddSameNameDifferentClassificationDoesNotMerge`,
  Playwright navigation/history test PASS; ADR 0032 + senior audit review added.
- **Department Esc/Backspace + explicit classification (2027-01-01 follow-up):**
  in a department view Esc now goes straight back to the department selector home;
  backspacing to an empty focused prompt only clears the line and never exits the
  department/settings view, while Backspace with focus clicked off the typing line
  still returns home. Schema v6 adds explicit `items.class_dept`/`class_sec`
  (default/backfilled from physical bin digits) so items can be classified in one
  department/section while physically living in another department's bin; home and
  department counts, tables, `dept`/`sec` filters, labels and search follow
  classification, while physical bins/locations stay as before. CLI `add
  --dept/--section` (with or without `@bin`), `edit C-ID dept=/section=`, CSV/XLSX
  `dept,sec` columns, JSON/API `dept`/`sec` fields and undo/redo preserve
  classification; `move`/`edit bin=` keep classification. New store/CLI/server
  tests + migration test; ADR 0031 + review note; Esc/Backspace/classification
  Playwright Edge tests pass.
- **Phone listener persistence:** `phoneHostManager` now writes
  `<DataDir>/phone-host.enabled` (0600, chosen port) when **Start** succeeds and
  removes it on explicit **Stop**; process shutdown uses `Close()` so the marker
  survives. `startLocalServer` calls `AutoStart()` to reopen the listener on the
  same port/passphrase after service restarts, reboots and GitHub auto-updates —
  fixing installed phone PWAs breaking after an update restart (cached page
  showed only `COMMANDS` because API calls failed). Home loading now fetches
  departments before clearing the view, keeps the last good view on transient
  refresh errors, and shows a clear connection error instead of a bare COMMANDS
  list. Test `TestPhoneHostAutoStartPersistsAcrossRestart` covers marker, same
  port, Close-keeps-marker and Stop-clears-marker.
- **GitHub update activation fix:** `deploy/invc.service` had
  `ReadWritePaths=%h/.config/invc` only, so `ProtectHome=read-only` blocked
  `Activate()` from creating `~/.local/bin/invc.new`/`.old`; updates fetched,
  built and staged (`pendingUpdate` in `/api/v1/health`) but every activation
  failed with `read-only file system`. Added `%h/.local/bin` to ReadWritePaths,
  updated tests/docs/runbook troubleshooting (including intermittent
  `Could not resolve host: github.com` guidance). Live Arch host unit patched and
  restarted; pending sync commit activated and subsequent pushes auto-update.
- **Update validation vs pending update:** `ValidateBinary` now runs the
  candidate `version` with `INVC_NO_AUTO_APPLY=1`. Previously, when an older
  pending update existed (e.g. after a failed activation), the candidate's
  startup auto-apply replaced itself and printed the activation notice, rejecting
  a valid build and delaying the next retry by one poll interval. Regression test
  `TestValidateBinaryIgnoresPendingAutoApply` added.

- **Near-real-time sync:** new SQLite `sync_state` one-row revision bumped by log
  insert/update triggers (all logged mutations + undo/redo) and `SetMeta`; new
  `Store.Revision`/remote method and `GET /api/v1/revision` O(1) endpoint. The
  shared station `/app` and phone `/phone` UIs poll once a second while idle and
  visible, refreshing home department counts, the current department table and
  pinned ITEM BIBLIOGRAPHY sheets within about a second across station + all
  phones without wiping command scrollback or half-typed input; pauses while
  busy/typing/editor/background and catches up on visibility/focus. Listener
  passphrase headers work for the revision poll; AbortController 5s timeout
  avoids stuck polls. Tests: `TestRevisionTracksMutationsUndoRedoAndSettings`,
  `TestRevisionMigratesExistingDatabase`, `TestRevisionEndpointAndRemoteStore`,
  live browser test with station + two phones + listener page.


- `/phone` now serves the same embedded station terminal (`app.html`) in phone
  mode instead of a separate search/detail page: vertical mini version with
  department selector home, `name@shop>` prompt running every server-side CLI
  command (`add`, `take`, `stock`, `info`, `find`, `count`, `undo`, settings,
  ...), `/` palette, live search, clickable department/item rows, PWA head tags
  and service-worker cache v3. Phone-only layers: passphrase/token gate, top bar
  with **QR** / **REM** (reminders + push) / **CONN** (loopback phone connection
  panel), QR modal and reminders sheet. `info C-###` / tapping an item opens the
  desktop **ITEM BIBLIOGRAPHY** panel as a full-screen phone sheet (photo upload/
  replace/remove, take/stock/count/edit, fields/tags/description, attachments
  add/get/remove, recent activity), while live typing previews stay off so no
  hidden item fetches run; the phone prompt stays out of the keyboard input until
  the gate is passed. Old separate phone page removed
  (`phone.go` shrinks ~420 lines); stripped-prefix `/phone`, manifest/sw/icons
  routes now pass co-hosted proxies.
- GitHub auto-updates for the Linux hub: `serve`/`station` read
  `INVC_GIT_DIR`/`INVC_GIT_REMOTE`/`INVC_GIT_BRANCH` env vars when CLI flags are
  omitted (flags still win). New `scripts/setup-github-updates.sh <repo-url>`
  clones/fast-forwards `~/.config/invc/src`, builds/installs `invc`, writes the
  env keys (and generates `INVC_TOKEN` if missing), installs `deploy/invc.service`
  and restarts it. `deploy/invc.service` now runs `--exit-on-update
  --update-interval 1m` without `--no-update`, supplies writable `GOCACHE`/
  `GOPATH`/`PATH` under the hardened home and documents GitHub mode; pushing a
  commit to the branch fetches, rebuilds, verifies and activates within a minute
  without SSH/scp. `INVC.env.example`, `deploy/README.md`,
  `docs/updates.md`, `docs/linux-niri-host.md`, hosting/manual/architecture/
  known-issues updated; ADR 0028 + review note added.

## v1.0.4 — 2026-12-31

Linux phone QR + simultaneous station fixes:

- The hardened systemd unit now allows `AF_NETLINK` so `net.Interfaces()` can
  list the LAN/Tailscale phone URLs (without them the `/phone` panel hides the
  QR). Address discovery also falls back to UDP routing-table probes when
  interface enumeration is unavailable, and the remote installer restarts
  `invc.service` so updated binaries/units take effect.
- The station **PHONE CONNECTION** panel is now a docked right-side panel that
  shrinks the terminal instead of a full-screen overlay; keep using INVC while
  the phone connection runs, toggle with `/phone`, and closing the panel leaves
  the listener up.
- `/phone` opened on the station host with `--require-key` now asks for the
  station access token and sends `X-INVC-Token` (auth headers added to phone host
  calls), instead of sticking on the passphrase gate without a working host
  panel. QR SVGs now include explicit width/height attributes.
- Phone QR always prefers the Tailscale URL when one is listed (both station
  panel and `/phone` page), and the docked panel header buttons use nowrap/flex
  wrapping so `new passphrase` stays inside its button box.
- Fixed phone page `ReferenceError: token is not defined` in `loadItems`; phone
  UI reskinned to mirror the Linux station terminal: same black/green mono
  palette, prompt-style search row, terminal tbtn controls, C-ID/BIN/QTY/NAME
  grid rows with LOW highlighting, inspector-style Item Bibliography detail and
  matching reminders/QR/host panels. Service-worker registration rejection is
  now caught silently.

## v1.0.3 — 2026-12-31

Windows desktop launcher polish and remote connection fix.

- Added `invc-desktop.exe`, a Windows GUI-subsystem build of the same Go binary
  with the embedded INVC icon. The portable client's Desktop shortcut and
  `Create Desktop Shortcut.cmd` now target it (`station --attach`), so launching
  opens only the app window — no cmd/console window. `Start INVC.cmd` was removed.
- The app window/shortcut now uses the actual INVC icon end to end: the hub was
  updated to v1.0.3 so `/app` serves the INVC favicon and `/icons/icon-192.png`,
  and Windows window icons were verified from the live attached window.
- Connection refused on the Arch hub was caused by Tailscale Serve not being
  configured (`tailscale serve status` = `No serve config`); enabled
  `tailscale serve --bg 8139` and verified HTTPS health from Windows. The remote
  deploy helper now starts Serve only when no Serve config exists; the runbook
  has a troubleshooting section.
- Release archives include `invc-desktop.exe` in `windows-amd64`; portable
  folder/zip rebuilt and installed; server test asserts the app favicon link.

## v1.0.2 — 2026-12-30

Icon simplification: pure black rounded-square with a plain 5x5 grid of solid
white squares (no green, chest, shading, outline or highlights). Rebuilt
Windows embedded resource/PWA icons, portable app folder/shortcut and v1.0.2
release archives.

## v1.0.1 ? 2026-12-30
## v1.0.1 ? 2026-12-30

Icon correction: black rounded-square icon now shows the Minecraft-style square
grid/graph itself (5x5 pixel grid with rising green/white square blocks), with
no wooden chest. Rebuilt Windows executable/PWA icons, portable client/app
folder/shortcut and the v1.0.1 release archives.

- Asset/source change only (icon PNG/ICO + embedded Windows resource + mobile
  PWA icons + app favicon); no Go API or database changes.
- `scripts/build-portable-windows.ps1 -Version v1.0.1` refreshed
  `C:\Apps\INVC` (preserving the browser profile) and the Desktop
  shortcut; portable zip and 6 release zips rebuilt with `SHA256SUMS`.

## v1.0.0 ? 2026-12-30
## v1.0.0 ? 2026-12-30

Final v1.0 release build: new pixel-art chest/graph icon, portable Windows remote
client, embedded Windows icon, PWA icon update, and M35 install/kiosk polish.

### Added / changed

- **New icon:** original black rounded-square app icon with a pixel Minecraft-like
  chest whose front is a rising green square/candlestick graph
  (`assets/icon.png`, `icon-512.png`, `icon-192.png`, `icon.ico`). Embedded as the
  Windows amd64 executable icon via `cmd/invc/invc.rc` +
  `rsrc_windows_amd64.syso`; phone PWA `/icons/icon-192.png` and `icon-512.png`
  now serve the embedded PNGs (no longer the old programmatic `>_` glyph); app
  page favicon uses the icon.
- **Portable Windows remote client:** `invc.portable` marker makes
  `config.DataDir()` use `<exe dir>/data`; `scripts/build-portable-windows.ps1`
  builds a portable folder/zip with `invc.exe` + `invc.ico`, `data/config.json`
  (server URL + token + operator desktop, no local DB), `Start INVC.cmd`,
  `Create Desktop Shortcut.cmd`, README and checksums; installs to an app folder
  (`C:\Apps\INVC`) and creates a Desktop `INVC.lnk` whose target is
  `invc.exe station --attach` with the embedded icon.
- **M35 follow-ups:** `invc-kiosk.sh` now sends the service token on its loopback
  health probe (the hub runs `--require-key`, so the old probe looped forever);
  added Windows SSH deployment helper `scripts/deploy-linux-ssh.ps1` +
  `scripts/install-linux-remote.sh` and one-command Arch runbook section.
- **Release archives:** build scripts include `invc.ico` and `invc.png` beside
  the binary/docs in every release zip/tarball. Final cross-build: 6 binaries +
  6 archives + SHA256SUMS v1.0.0; portable folder/zip built; live local station
  restarted on v1.0.0.
- Known limits unchanged: M35 real Arch/niri host cold-boot/Tailscale/three-
  client/backup smoke still pending; portable clients need Tailscale Serve (or a
  reachable HTTPS hub URL) and enter the token once per browser profile.

## v0.20.0 ? 2026-12-30
## v0.20.0 — 2026-12-30

M35 partial: Linux Arch/niri hub client mode, attached desktop/kiosk, kiosk
launcher, niri/Wayland hooks and cutover runbook. Real Arch+niri host smoke
still pending.

### Added / changed

- **`invc station --attach [URL]` / `--remote`:** pure client mode. Resolves
  URL from flag or `config server`, validates it, never opens/creates local
  SQLite, never starts a local server/updater/backup/phone host; opens the
  dedicated Chromium-family app window at `<server>/app?attach=1` using
  `DataDir/window-attach/`. Main resolves attach target before store selection
  so no local DB is touched. Invalid/missing URL errors clearly. `exit`/`quit`/
  Ctrl+C close the client window only (never calls remote station/quit).
- **Attached/kiosk page behavior:** `/app?attach=1` handles exit via
  `window.close()`, explains F11 for fullscreen, and hides/implements phone-host
  controls on non-loopback attached clients; `/app?kiosk=1` locks fullscreen and
  blocks windowed/fullscreen/exit/quit/Esc locally. `station --kiosk` and `kiosk`
  alias use locked fullscreen; `--kiosk` cannot combine with `--tui`.
- **Linux Wayland/niri + launcher:** Chromium app window adds `--class=invc` and
  `--ozone-platform=wayland` when `WAYLAND_DISPLAY` is set; fullscreen toggling
  uses `niri msg action fullscreen` when niri is available, xdotool only as X11
  fallback. `scripts/invc-kiosk.sh` waits for `/api/v1/health` and keeps
  `invc station --attach ... --kiosk --fullscreen` alive; installer installs
  `invc-kiosk`, `deploy/niri-invc.kdl` provides spawn + fullscreen window-rule
  snippet; hardened `deploy/invc.service` now ships the hub command with DB,
  backups and `--no-update` default.
- **Runbook/docs:** `docs/linux-niri-host.md` covers Arch/Tailscale Serve/
  systemd/niri setup, Windows/phone clients, migration/rollback checklist and
  what is verified vs pending. README/MANUAL/hosting/roadmap/BUILDPLAN/HANDOFF/
  known-issues/API updated. M35 remains open until real-host cold-boot/kiosk/
  three-client/backup-drill smoke passes.
- **Tests:** CLI `TestM35ParseStationAttachAndKiosk` and
  `TestM35AttachResolvesURLAndNeverOpensStoreOrServer` (nil Store, no local DB,
  URL/profile/kiosk assertions); `cmd/invc` attach flag detection test; committed
  Playwright smoke extended with `/app?attach=1&kiosk=1` locking windowed/exit
  without touching the server; `sh -n` for kiosk/station/install scripts. Full
  Go gate PASS; build v0.20.0; live station restarted.

## v0.19.0 — 2026-12-30
## v0.19.0 — 2026-12-30

M34 customization + observability/release (completes the v1.0 M29–M34 roadmap).

### Added / changed

- **Custom fields (searchable, undoable):** schema v5 `custom_fields(key,label,
  created_at)`, `item_fields(cid,key,value)`; CLI `field [list] | field add
  <key> <label> | field set <C-ID> <key> <value> | field show <C-ID> | field rm
  <C-ID> <key>`; API `GET/PUT /api/v1/fields`, `GET/PUT/DELETE
  /api/v1/items/{cid}/fields[/{key}]`; remote Store parity. Field keys,
  labels and values fold into the item search haystack (renames/clears reindex);
  station inspector shows custom fields and `info` prints them.
- **Tags (searchable, undoable):** schema v5 `item_tags(cid,tag)`; normalized
  lowercase `#`-optional tags; CLI `tag <C-ID> [add|rm <tag>]`; API
  `GET/POST /api/v1/items/{cid}/tags`, `DELETE .../tags/{tag}`; station
  inspector shows tags; redo/undo cover `field.def`, `field.set`, `tag.add`,
  `tag.del`; item delete undo keeps values/tags.
- **Observability:** `/api/v1/metrics` reports atomic request/error/latency/
  in-flight counters, status buckets, uptime + live DB/item/piece/bin/low/
  project/log/db-size stats. Optional structured JSON access log via
  `--access-log` or `INVC_ACCESS_LOG=1` (stderr; method, path, status, bytes,
  duration_ms, remote, ts only — never tokens, bodies or query strings).
- **Systemd hardening:** `deploy/invc.service` adds ProtectSystem=strict,
  ProtectHome=read-only + ReadWritePaths=%h/.config/invc, NoNewPrivileges,
  PrivateTmp/PrivateDevices, restricted address families/namespaces,
  empty capability sets, MemoryDenyWriteExecute, UMask=0077 and boot ordering.
- **Committed Playwright smoke + CI:** `test/ui/smoke.mjs` + `package.json`
  spins a throwaway `invc serve` binary/DB, drives `/app` (fields/tags/inspector/
  search), checks metrics counters and JSON access-log redaction; GitHub Actions
  `ui-smoke` job builds, installs Playwright/Chromium and runs it. Local run
  passed with the existing playwright-core; GitHub run still awaits first push.
- **Tests:** store `TestM34CustomFieldsTagsSearchAndRedo` (normalization,
  search/reindex, undo/redo, delete undo), CLI `TestM34CLIFieldsTagsAndSearch`,
  server `TestM34MetricsAccessLogFieldsAndTags` (counters, JSON log redaction,
  API/remote parity, readonly enforcement). Full Go gate PASS; build v0.19.0;
  live station restarted.

## v0.18.0 — 2026-12-30

M33 redo/rollback + scoped API tokens/roles; audit cleanup of stale docs and
small code fixes.

### Added / changed

- **Redo stack:** schema v4 adds `log.redo`; `Undo` captures the post-mutation
  state per op before reversing, and `redo` reapplies the oldest undone entry
  in reverse undo order. New mutations clear stale redo snapshots (branching
  history). Covers every undoable op (add/delete/edit/take/stock/split/move,
  build/count/merge/import/legacy, projects/BOM/components, attachments/photos,
  reminders, alternates, tokens). CLI `redo`, API `POST /api/v1/redo`, remote
  Store parity, help/palette entry.
- **Verified snapshots + offline rollback:** `store.SnapshotCreate/List/Resolve/
  Verify` write `DataDir/snapshots/snap-YYYYMMDD-HHMMSS[-name].db` with a JSON
  sidecar (`sha256`, bytes, schema version, name); `snapshot [name]`,
  `snapshots`, `snapshot verify <name|file>` CLI; admin API `GET/POST
  /api/v1/snapshots`, `POST /api/v1/snapshots/verify`. Offline
  `invc -db <db> rollback <snapshot> --yes` runs before SQLite opens, refuses
  when WAL/SHM/journal sidecars exist (station must be stopped), verifies the
  snapshot, takes a mandatory verified safety backup in `DataDir/snapshots/
  safety-*.db`, atomically replaces the live DB, and verifies the result (auto-
  restores safety backup on failure). API `POST /api/v1/rollback` returns 409
  with offline instructions.
- **Scoped API tokens / roles:** `api_tokens` table stores SHA-256 hashes only
  (plaintext `invc_...` secret shown once); roles `readonly` (GET/scan only),
  `editor` (writes except admin ops), `admin`; `--token` stays admin. Auth
  middleware resolves static or scoped tokens (invalid/revoked returns 401),
  enforces role restrictions including admin CLI commands through `/command`,
  and records the token name as operator attribution when no `X-INVC-Operator`
  is sent. Admin CLI `token [list] | token add <name> [--role ...] | token
  revoke <id>` (revoke undoable), admin API `GET/POST /api/v1/tokens`,
  `DELETE /api/v1/tokens/<built-in function id>`, remote parity.
- **Audit cleanup:** fixed duplicate v0.16 CHANGELOG heading and literal `?`
  separators, stale roadmap/BUILDPLAN/ARCHITECTURE/hosting status, stale Stats
  comment, dead `os` guard in items.go, and made phone passphrase comparison
  constant-time. Full findings in `docs/reviews/2026-12-30-v017-audit-m33.md`.
- **Tests:** store `TestM33*` (redo basics/branching, every mutation family,
  delete branches, legacy import; snapshot create/verify/offline rollback with
  safety backup and tamper refusal), server `TestM33ScopedTokensRolesAndAudit`
  (readonly/editor/admin matrix, attribution, revoked 401, snapshot API,
  rollback 409, remote redo), CLI `TestM33CLIRedoTokenSnapshotAndRollback`.
  Full Go gate PASS; build v0.18.0; live station restarted.
- **Next:** M34 customization/observability/release; M35 Linux/niri host plan
  remains in ADR 0027.

## v0.17.0 — 2026-12-30
## v0.17.0 — 2026-12-30

M32 multi-location stock + BOM depth + project docs/alternates (completes M32).
Linux Arch/niri host + Windows attached desktop plan recorded in ADR 0027.

### Added / changed

- **Multi-location stock:** `item_locations(cid,bin,qty)` schema v3 migration
  seeds every existing item from its one bin/qty; `items.bin/qty` mirror the
  primary/total and shelf counters now derive from physical locations. Stock
  take consumes primary bin then overflow and promotes the lowest remaining bin;
  builds/counts/edits/merge/delete/undo all restore exact splits. CLI
  `locations <C-ID>`, `split <C-ID> <bin> <qty>`, `move <C-ID> <bin> [qty]`;
  API `GET /items/{cid}/locations`, `POST .../locations/move|split`; remote
  Store parity. `stats` items/pieces count items, bins count placements.
- **Recursive subassemblies (BOM depth):** `project_components(parent,child,qty)`
  with recursive expansion, duplicate leaf summing, depth cap 12, self/cycle
  rejection (including DAG-shared subassemblies), cycle-safe build and exact
  one-step build undo; CLI `project component "<parent>" "<child>" [qty]` and
  `project unlink`; API components routes; remote parity. Project delete undo
  snapshots and restores component links and BOM.
- **Alternates/substitutes:** `item_alternates` with CLI `alternate [add|rm]
  <C-ID> [<alt>]`, API `GET/PUT/DELETE /api/v1/items/{cid}/alternates[/{alt}]`,
  remote parity, undo; deleting an item keeps links for undo.
- **Project docs/gallery storage:** project attachments reuse the attachment
  allowlist/8 MiB limits/undo via `attachments.pid`; CLI
  `project doc "<name>" [file|rm <id>]`; API `GET/POST
  /api/v1/projects/{pid}/docs`; download/delete via `/api/v1/attachments/{id}`;
  no graph UI.
- **Tests:** `TestM32MultiLocationSplitMoveUndo` (split/move/take/edit/count/
  build/delete/merge/split undo + trigger/shelf invariant helper),
  `TestM32RecursiveBOMCycleAndDeleteUndo`, `TestM32AlternatesProjectDocsAndMigration`
  (v2?v3 migration), CLI M32 test, server remote M32 parity test. Full Go gate
  passed; build v0.17.0; live station restarted.
- **Post-M34 Linux goal documented:** `docs/decisions/0027-linux-niri-host-multi-client.md`
  plans Arch/niri as canonical DB host + fullscreen kiosk, Windows `invc.exe`
  attached desktop (`station --attach`), Tailscale HTTPS, systemd user service,
  and niri startup/window rules. Not implemented yet; M32 remains the current
  milestone and M33/M34 follow.

## v0.16.0 — 2026-12-30

Station `/phone` phone-connection overlay + attachment UI (M31 finish).

### Added / changed

- **Station `/phone` command overlay:** typing `phone` or `/phone` in the
  station window now opens a full-screen **PHONE CONNECTION** dialog (not just
  URL text) showing running/stopped state, **Start/Stop phone connection**,
  **New passphrase**, **Refresh**, live passed URLs, 8-word passphrase and the
  scannable QR image for the first phone-reachable HTTPS URL; Esc/close returns
  to terminal. QR URL fixed to `/invc/phone/qr.svg`.
- **Station attachment UI:** inspector now lists item attachments with
  `get`/`rm` buttons and `add file`; file chooser uploads via
  `POST /items/{cid}/attachments` (base64, 8 MiB check), download fetches raw
  bytes with auth and saves, remove deletes and refreshes; hidden
  `#attachinput`.
- **Phone attachment UI:** `/phone` item detail lists attachments with get/rm,
  Add file picker uploads base64, download/remove refresh detail.
- Tests/evidence: live Playwright `/phone` overlay PASS (open via `/phone`,
  start/stop toggle, passphrase, HTTPS URLs, QR src, Escape close); station
  inspector attachment upload/list/remove via file chooser PASS; existing Go
  gate PASS; build v0.16.0; live station restarted.
- **M31 complete** (attachments backend/CLI/UI/phone, Code128/templates/scan
  watch). Remaining: M32 multi-bin/BOM, M33 redo/rollback/roles, M34 custom
  fields/metrics/CI.

## v0.15.0 — 2026-12-30

M30 phone connection finish: toggleable HTTPS listener, phone passphrase auth,
QR-to-connect flow; iPhone notifications already in v0.11.0.

### Added / changed

- **Toggleable phone listener:** station/serve start loopback-only; `/phone`
  gains a **PHONE CONNECTION** panel with **Start/Stop phone connection**,
  **New passphrase**, **Show QR**, status, URLs and passphrase. Starting opens
  a separate HTTPS listener on the first free port 8140–8149 on `0.0.0.0`
  with the generated self-signed cert; stopping closes it; station shutdown
  closes it too. No phone port runs unless toggled on.
- **Phone-specific auth:** generated 8-word passphrase (64-word list ×8 ~48 bits)
  persisted 0600 at `DataDir/phone-passphrase.txt`; phone listener requires
  `X-Invc-Phone` passphrase on every non-public API call (constant-time) and
  bridges to the station token internally so browser/device credentials stay
  separate. Wrong/rotated passphrase returns 401 and the phone page shows the
  passphrase gate; station token never enters phone URLs/QR codes.
- **QR-to-connect:** QR modal on station `/phone` encodes the running phone URL
  (Tailscale/Wi-Fi first non-loopback); scanning opens `/phone`, user enters the
  passphrase once (stored per browser in `localStorage` as `invc.phone`).
  Public phone listener blocks `/api/v1/phone/host/*` controls; host controls
  are loopback-only. Passphrase rotation stops/restarts listener and invalidates
  old phones; `/api/v1/phone/login` validates passphrase.
- Tests: `TestPhoneHostTogglePassphraseAndListener` covers start range/TLS cert/
  passphrase file, phone page public, API 401 without/wrong passphrase, space/
  hyphen normalization, login, host-control 403 on phone listener, stop,
  rotate. Live Playwright `/phone` toggle test passed start/stop/QR/passphrase.
- Build v0.15.0; live station restarted.

## v0.14.0 — 2026-12-30

Phone-access QR code inside `/phone`.

### Added / changed

- `GET /phone/qr.svg?url=<http(s) URL>` renders a QR code (byte mode, EC M,
  versions 1–6 up to 106 bytes, SVG) using a new stdlib-only server encoder;
  validates http(s) URL length, no token is ever embedded.
- `/phone` adds **QR** button in header and **Show QR to open on phone** on the
  token gate; modal shows the QR image for the current page URL, URL text, Copy
  URL and Close (backdrop closes). Works on desktop to hand the URL to a phone
  or between devices.
- Tests: `TestPhonePwaRoutes` checks `/phone/qr.svg` SVG output and rejects
  `javascript:` URLs plus UI markers; `gofmt`/`vet`/`go test ./...` pass.
- Build v0.14.0; live station restarted.

## v0.13.0 — 2026-12-30

M31 label/scanning depth: Code128 barcodes, label sizing, scanner watch loop.

### Added / changed

- **Labels:** `labels` now accepts `--barcode qr|code128|both`, `--code128`,
  `--both`, and `--size WxH` (millimetres, 30-150 × 18-120). Bundled stdlib
  Code128B encoder (start B, mod-103 checksum, stop) emits crisp SVG alongside
  optional QR in the printable label HTML; default remains QR; `.lbl` uses
  `min-height` so larger templates fit. Item labels use `C-###`; bin labels use
  `INV:####`.
- **Scanning:** `scan --watch` (`-w`) keeps reading scanner lines from stdin as a
  continuous loop (also non-TTY pipe), applying `--action info|take|stock|count`
  and `--qty`/`--actual` per line; clear usage message documents it. Palette/help
  updated.
- Tests: `TestCode128LabelsAndScanWatch` verifies both barcode SVGs, template
  width, code128-only mode, bad mode rejection, and piped watch loop resolving
  two scans. `gofmt`/`vet`/`go test ./...` pass.
- Docs: README/MANUAL/CHANGELOG/roadmap/BUILDPLAN/HANDOFF/known-issues updated.
- Build `scripts/build.ps1 -Version v0.13.0`; live station restarted.
- Still open M31: station UI/phone attachment upload/download panels; M32-M34
  queued.

## v0.12.0 — 2026-12-30

M31 first slice: multiple datasheet/file attachments per item.

### Added / changed

- `attachments` table/store methods `Attachments`, `Attachment`, `AddAttachment`,
  `DeleteAttachment`; blobs excluded from list queries; no FK cascade so item
  delete/undo keeps attachments by permanent CID; undoable `attach.add`/`attach.del`.
- Allowlist (`image/jpeg||png||webp||gif`, `application/pdf`, `text/plain|csv`,
  `application/json`, `application/zip`, `application/octet-stream`), 8 MiB cap,
  sanitized filename; HTML/SVG/XML/JS sniffing rejected at both CLI and HTTP API.
- HTTP: `GET/POST /api/v1/items/{cid}/attachments`, `GET/DELETE /api/v1/attachments/{id}`
  (base64 upload / raw download + Content-Disposition); remote Store parity.
- CLI `attach <C-ID>` list, `attach <C-ID> <file>` add, `attach <C-ID> rm <id>`
  remove; help/palette entries. UI panel upload/list not in this slice.
- Docs: README/MANUAL/API/CHANGELOG/roadmap/BUILDPLAN/HANDOFF/known-issues updated.
- Verification: `TestAttachmentsAddListUndo` (add/list/undo/delete/undo bytes
  restored, active HTML rejected); `gofmt`/`vet`/`go test ./...` pass; build
  `scripts/build.ps1 -Version v0.12.0`; live station restart recorded in HANDOFF.
- Still queued M31: Code128 barcode labels/templates/batch reprint and
  `scan --watch` continuous loop; UI/phone attachment upload/download.

## v0.11.0 — 2026-12-29

iPhone-friendly reminders + Web Push notifications on the phone PWA.

### Added / changed

- **Reminders:** `reminders` table/Store+remote methods (`Reminders`,
  `DueReminders`, `AddReminder`, `DoneReminder`, `MarkReminderNotified`,
  undoable `remind.add`/`remind.done` log ops); CLI `remind [list]`,
  `remind add <text> [--in 2h | --due 2026-12-30T09:00]`, `remind done <id>`;
  HTTP routes `GET/POST /api/v1/reminders`, `POST /api/v1/reminders/{id}/done`.
- **Phone reminders UI:** bell button/modal in `/phone` with add/done list,
  due highlighting, polling while open.
- **Web Push / iPhone:** VAPID P-256 key persisted under DataDir
  (`vapid-private.key` 0600), `/api/v1/push/key`, `/subscribe`, `/unsubscribe`,
  `/push/test`; background `PushLoop` (30s) ticks due reminders once to all
  subscriptions using empty-payload VAPID pushes; service worker `push` shows
  notification and `notificationclick` focuses/opens `/phone`; manifest/apple
  meta icons. Phone page “Enable phone notifications” requests permission +
  subscribes. iPhone requires installing the HTTPS PWA to Home Screen (iOS 16.4+);
  in-app reminders work over plain LAN HTTP. Physical iPhone push is not tested
  on this Windows host.

### Verification

- `gofmt`/`vet`/`go test ./...` pass; `TestRemindersAndPush` covers add/due/
  done/undo, VAPID key/subscribe vs mock push endpoint (Authorization
  `vapid t=..., k=...`, sent=1), `TestPhonePwaRoutes` checks sw push handler;
  CLI remind add/list/done/undo smoke PASS.
- `scripts/build.ps1 -Version v0.11.0` (see HANDOFF); live station restarted.

## v0.10.0 — 2026-12-29

v1.0 workshop platform slice 1 (M29) + first half of M30: data interchange,
valuation reports, tutorial, phone PWA and automatic self-signed LAN TLS.

### Added / changed

- **Import/export:** xlsx/xlsm import and export (stdlib zip+xml, size caps,
  inline strings/shared strings, first worksheet), `import paste` from stdin
  TSV/CSV, CSV `cost` column; CSV/TSV remains canonical backup format.
- **Legacy import:** `import legacy <file.json> [confirm]` unwraps old INVOS
  state/envelope JSON shapes, dry-run preview, preserves original C-IDs into an
  empty inventory, skips bad rows with reasons, one undoable log entry; projects
  are reported but not imported yet.
- **Cost/report/tutorial:** `cost_cents` integer item field (schema v2 migration
  adds column to existing DBs), `--cost` on add, `edit C-XXX cost=12.50`,
  CSV/API/UI JSON field; `report [dept|section|bin]` totals pieces/low/valuation
  grouped by department and supplier with low-stock list; `tutorial` guided tour.
- **Phone PWA + auto TLS:** `/phone` mobile web app with token gate, search,
  browse, detail, take/stock/count, photo loading, PWA manifest/service worker/
  icons; `/api/v1/phone/info` returns LAN/Tailscale/localhost URLs without token;
  station `phone` command lists them. Non-loopback binds without `--cert/--key`
  generate a persisted self-signed P-256 cert/key under DataDir (key 0600) and
  serve HTTPS automatically (`--lan` + `--token` still required to bind LAN).
- Docs: ADR 0026 roadmap + senior methodology audit; README/MANUAL/API/
  ARCHITECTURE/known-issues/roadmap/BUILDPLAN/HANDOFF updated; M30 passphrase/QR/
  station toggle and M31–M34 remain queued honestly.

### Verification

- `gofmt`/`vet`/`go test ./...` pass; new `TestM29XLSXReportLegacyTutorial`
  covers cost add/report, xlsx roundtrip, legacy preview/confirm/undo;
  `TestSelfSignedCertGeneration`; `TestPhonePwaRoutes` covers phone/manifest/sw/
  icon/info routes. Manual smoke: xlsx export/import valuation `$27.50`, legacy
  C-042 preserved + undo, `--lan --token` served HTTPS with generated cert and
  all `/phone` assets returned 200.
- `scripts/build.ps1 -Version v0.10.0`: 6 binaries + 6 release zips + 12-entry
  `SHA256SUMS`; root `invc.exe` v0.10.0.

## v0.9.4 — 2026-12-29

Linux deployment readiness: single data dir, desktop launcher fix, installer
portability and install bundle.

### Added / changed

- **Single Linux data dir:** `install-linux.sh` and `deploy/INVC.env.example`
  now use `~/.config/invc` for CLI, station and systemd service
  (`INVC_DATA_DIR` aligned) so they open the same SQLite database instead of
  `~/.config/invc` vs `~/.local/share/invc`.
- **Desktop launcher:** `invc-station.sh` resolves `INVC_BIN`, then sibling
  `$(dirname $0)/invc`, then PATH; installed launcher works from desktop entry
  even when `~/.local/bin` is absent from the session PATH.
- **Installer:** resolves repo root from script location, accepts source binary
  by file existence (extracted zip without +x still installs 0755), POSIX-safe
  `${USER:-$(id -un ...)}`, warns when Chromium/Chrome/Edge or `xdotool` is
  missing, prints shared data dir and install paths.
- **Bundle:** `dist/invc-v0.9.4-linux-amd64-install.tar.gz` contains Linux amd64
  binary, installer/launcher, desktop/unit/env templates and README/MANUAL/LICENSE.
- Docs: ADR 0025 + review; README/MANUAL/hosting/known-issues/deploy README/
  BUILDPLAN/roadmap/CHANGELOG/HANDOFF updated.

### Verification

- `sh -n scripts/install-linux.sh`, `sh -n scripts/invc-station.sh`, `sh -n
  scripts/build.sh` clean in Git sh.
- `install-linux.sh --service` run with temp `HOME` in Git sh: binary, sibling
  launcher, desktop entry, systemd unit and env file created, exit 0 (temp dir
  removed). Real Linux desktop/Chromium/xdotool/systemd smoke remains for the
  target PC.
- `gofmt`/`vet`/`go test ./...` pass; `scripts/build.ps1 -Version v0.9.4`
  produces 6 binaries + 6 zips + 12-entry SHA256SUMS; bundle tar listing shows
  0755 modes for `invc`/scripts.

## v0.9.3 — 2026-12-29

Station window lifecycle commands: toggle fullscreen/windowed, exit/quit, Ctrl+C.

### Added / changed

- **Fullscreen toggle + windowed:** `/fullscreen` or `fullscreen` now toggles
  (sends `false` when already fullscreen); `windowed`/`/windowed`/`window`/
  `/window` always request windowed mode. Esc still leaves fullscreen. Palette
  descriptions updated (`toggle fullscreen`, new `windowed`).
- **Exit/quit:** typing `exit` or `quit` (or `/exit`, `/quit`) closes the
  dedicated station window and shuts down its local server/process via new
  `POST /api/v1/station/quit` and `Server.SetQuit`/station `quitCh` loop path
  (headless `serve` returns 501 so remote clients cannot stop a shared server).
- **Ctrl+C closes:** Ctrl+C at the station prompt triggers the same quit path;
  inside the settings text editor Ctrl+C still copies. Escape/other shortcuts
  unchanged.
- Docs: ADR 0024 + review; README/MANUAL/hosting/ARCHITECTURE/known-issues/API/
  roadmap/BUILDPLAN/CHANGELOG/HANDOFF updated.

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass
  (`TestStationQuitEndpoint` 501/200/callback; HTML assertions updated).
- Playwright fullscreen toggle/windowed test PASS (true from windowed page, false
  from fullscreen-sized page and all `windowed` forms); quit UI test PASS
  (`exit`/`quit`/slash forms + prompt Ctrl+C call `/api/v1/station/quit` without
  hitting `/command`; Ctrl+C inside `/vim` editor ignored); real temp station
  window quit endpoint closed both the Edge window and station process.
- `scripts/build.ps1 -Version v0.9.3`: 6 binaries + 6 release zips + 12-entry
  `SHA256SUMS`; live station restarted v0.9.3.

## v0.9.2 — 2026-12-29

Station navigation fix: department selector aliases + clear returns home.

### Added / changed

- Typing `department` or `departments` (aliases `dept`, `depts`, `home`,
  `/department`, `/departments`) in the station window now clears the current
  view and returns to the **department area selector menu** (`DEPARTMENTS` +
  `COMMANDS`), same as the back row/Backspace.
- `clear` (and `cls`) now clears output/live/menu/selection/input and redraws that
  department selector instead of leaving a blank terminal.
- Palette adds `departments` with alias description; `clear` description updated;
  aliases are command words so typing them does not open live search.
- Docs: ADR 0023 + review; README/MANUAL/CHANGELOG/roadmap/BUILDPLAN/HANDOFF
  updated.

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass.
- Seeded 155-item department Playwright test PASS including every alias/slash
  form and `clear` returning home with no stale rows/banner/input; existing
  station suites PASS.
- `scripts/build.ps1 -Version v0.9.2`: 6 binaries + 6 release zips + 12-entry
  `SHA256SUMS`; live health v0.9.2.

## v0.9.1 — 2026-12-29

v0.9.0 follow-up after real-window review: one OS bar, `name@name>` prompt,
clean department grid lines.

### Added / changed

- **Single OS bar:** removed the duplicate in-page `#winbar` markup/CSS/JS and the
  `POST /api/v1/window/control` endpoint/platform window-control helpers. The
  native Chromium/Edge app window bar is the only titlebar; its title updates live
  from `ui.title` (default `Command Prompt - INVC`, prefixed with `shop_name`).
  Classic 16px terminal scrollbar remains.
- **Department grid:** removed grey cell/row grid lines and header band; kept the
  green header underline; added a prominent 2px white vertical divider between
  C-ID and BIN running down the rows below the green line, with text padding kept
  aligned.
- **Prompt:** `ui.prompt` now defaults to the template `{operator}@{shop}>`
  (max 80 runes) and expands placeholders `{operator}/{user}/{name}` and
  `{shop}/{station}/{host}`; blank names fall back to `invc`/`shop`
  (`invc@shop>`), and the prompt is used for both the input row and echoed
  command lines. Custom literal prompts (`$`, `->`) still work.
- Docs: ADR 0022 + review; ADR 0021 marked partially superseded; README/MANUAL/
  hosting/ARCHITECTURE/known-issues/roadmap/BUILDPLAN/CHANGELOG/HANDOFF/api
  updated.

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass
  (`TestSettingsListGetSet` includes 81-char prompt rejection).
- Playwright settings/chrome/grid suite PASS: no `#winbar`, native title updates,
  default/updated prompt, removed grey borders, green header line, 2px white
  C-ID/BIN divider, settings menu/editor, 390px no overflow. Existing suites
  (keys, inspector, look/check, fullscreen, scan, photo/biblio) PASS; live
  station window `PrintWindow` shows a single native titlebar.
- `scripts/build.ps1 -Version v0.9.1`: 6 binaries + 6 release zips + 12-entry
  `SHA256SUMS`; dev.db 74 items / 2054 pieces; live health v0.9.1.

## v0.9.0 — 2026-12-29

Phase 6 refinement: Excel-style department grid + classic cmd chrome + settings
tokens, menu and editor.

### Added / changed

- **Department view:** centered banner with `DEPARTMENT n` kicker, large
  department name and `N items | M pieces` (spelled out); header and rows now share
  a 13px base so `ch` grid tracks align exactly, with 1px cell borders (Excel-like
  grid), wider category/state columns and STATE no longer clipped. Responsive
  <=760px keeps C-ID/BIN/QTY/NAME. `scripts/demo-parts.csv` adds 72 tracked dummy
  parts across every department; `dev.db` seeded from it in one undoable import
  (C-001/C-002 preserved).
- **Classic cmd window bar + scrollbar:** in-page `#winbar` (26px dark bar, bordered
  `C:\_` icon, title `Command Prompt - INVC`, real minimize/maximize/close
  buttons), hidden in fullscreen; `#term` classic 16px track/thumb scrollbar via
  CSS variables. New `POST /api/v1/window/control {action:"minimize"|"close"}`
  drives the dedicated window (Win32 ShowWindow/PostMessage; Linux xdotool;
  headless/fallback 501); maximize toggles fullscreen/restore via the existing
  endpoint.
- **Settings tokens:** new CLI `settings [list|show]`, `settings get <key>`,
  `settings set <key> <value>` for `shop_name`, `operator`, `dept.0..9`,
  `ui.prompt`, `ui.page_size`, `ui.title` and hex colour tokens
  `ui.color.bg/fg/dim/bright/accent/green/yellow/red/title_bg/title_fg/title_border/scroll_track/scroll_thumb`.
  UI tokens live in meta `settings.<key>`; departments use `SetDept`; operator
  uses the local `who` config. Validation is centralized in the CLI.
- **Settings menu + editor:** `/settings` opens a selectable token menu; rows fill
  `settings set <key> `; Backspace returns home; palette ranks prefix matches
  first. `/vim`, `/nano` (or `vim`/`nano`, `settings edit`) open a full-screen
  `settings.cfg` editor (line-number gutter, status bar); Ctrl+S saves changed keys
  and applies CSS variables/prompt/title/page size, Esc warns on unsaved changes
  and discards/closes, home refreshes after save.
- Docs: ADR 0021 + review; README/MANUAL/hosting/ARCHITECTURE/known-issues/roadmap/
  BUILDPLAN/CHANGELOG/HANDOFF/api updated.

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass. New
  `TestSettingsListGetSet` covers list/get/set and validation for every token kind;
  server tests cover `/api/v1/window/control` validation/501/callback order and new
  page elements (`winbar`, `editor`, `settings.cfg`, `deptbanner`).
- Playwright v0.9.0 settings/titlebar/dept-grid test PASS: cmd bar + mocked
  min/max/close calls + scrollbar style, centered banner/pieces, aligned grid
  columns, `/settings` menu edits shop name/titlebar, vim editor changes
  operator/dept/page size/colour/prompt/title and Ctrl+S persists/applies, Esc
  refresh/nano/vim open; 390px no overflow.
- Existing Playwright suites PASS on a clean C-001/C-002 database (keys, inspector,
  look/check, fullscreen command, `/scan`, bibliography/photo); seeded 155-item
  dept paging test updated for `pieces` PASS.
- `scripts/build.ps1 -Version v0.9.0`: 6 binaries + 6 zips + 12-entry
  `SHA256SUMS`; dev.db C-001 qty 50, C-002 qty 2, 74 items / 2054 pieces.

## v0.8.0 — 2026-12-29

Phase 6: Fallout-style department table + item bibliography with stored component
images (original INVOS style mirrored in cmd form; node graph still excluded).

### Added / changed

- **Department computer layout:** department view now renders a sharp green
  letter-spaced header row `C-ID  BIN  CATEGORY  TYPE  QTY  MIN  VALUE  STATE  NAME`
  and CSS-grid rows (section-category label, package/type, value, LOW state/yellow
  accents, clickable/selectable with inspector preview); nonessential columns
  collapse at <=760px.
- **Item bibliography panel:** the wide-screen inspector rail is now `ITEM
  BIBLIOGRAPHY` with C-ID/name, HUD corner-bracket frame (1px green, no glow),
  stored component image or `no stored image` placeholder, `add image` / `replace
  image` / `remove image`, grouped stock/location/fields, `description` (notes),
  recent activity, timestamps and actions. Browser upload downsizes via canvas
  (max 640px JPEG q0.72) and sends a data URL; CSP stays `img-src 'self' data:`.
- **Photo storage backend + CLI + API:** new `photos` table (no cascade so
  delete/merge undo restores item + photo); `Store.SetPhoto/Photo/DeletePhoto/
  PhotoIDs`; jpeg/png/webp/gif allowlist (no SVG), 8 MiB decoded cap; transactional
  log/undo `photo.set`/`photo.del` with prior/removed bytes in undo payload;
  `GET /api/v1/photos`, `GET/PUT/DELETE /api/v1/items/{cid}/photo`; remote client
  methods; CLI `photo <C-ID> [file|rm]`; palette command `photo`; `/photos` index
  avoids missing-image 404 probes in the window.
- Docs: ADR 0020 + review; README/MANUAL/hosting/ARCHITECTURE/known-issues/
  roadmap/BUILDPLAN updated; ADR 0015/0019 marked extended/refined. Original INVOS
  audit: implemented terminal table headers/green accents/HUD photo frame/
  bibliography card with image; still omitted: node graph, glow/scanlines/themes/
  PWA/legacy import wizard.

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass. New
  `TestPhotoAttachReplaceRemoveUndo` covers attach/status/PhotoIDs/undo, replace+
  undo, remove+undo, item delete+undo keeps photo, via-remote attach/status/remove,
  invalid type and missing item errors.
- Playwright v0.8.0: department table headers/grid/CATEGORY; bibliography panel
  HUD corners + `add image` file upload (JPEG data URL shown, `/photos` lists
  C-001, screenshot refreshed), remove clears `/photos`; existing keys, inspector,
  look/check, fullscreen-command, `/scan` suites PASS.
- `scripts/build.ps1 -Version v0.8.0`: 6 binaries + 6 zips + 12-entry
  `SHA256SUMS`; dev.db C-001 qty 50, C-002 qty 2, no leftover photo.

## v0.7.0 — 2026-12-29

New Phase 5 opening slice: department drill-in swap + cursor-based listing.
(Owner deferred native Windows service/signing for later.)

### Changed / added

- **Department click swaps the view:** home department rows no longer run/echo
  `list N`; clicking or Space/Enter on a department fetches
  `GET /api/v1/items?dept=N&sort=bin&limit=100` and swaps the department index
  for that department's view: clickable `‹ DEPARTMENTS` back row (or Backspace
  on empty prompt), department header + item/piece counts, up to 100 item rows
  in CLI list format (clickable/selectable, inspector preview), and a
  clickable/selectable `more (shown of total)` row when more items exist.
- **Cursor-based list paging backend:** stable shelf order
  `bin, name COLLATE NOCASE, cid` + schema index
  `idx_items_bin_name_cid`; `ItemQuery.Cursor` / `Page.NextCursor` keyset
  condition `(bin,name,cid) > (?,?,?)`; row query fetches `limit+1` to detect
  next page; total count remains full-filter total (cursor filter excluded).
  Supported for shelf order (`sort` empty/`bin`, not `desc`/`approx`); API
  returns 400 otherwise.
- **Count skip:** `ItemQuery.SkipCount` / HTTP `count=0` omits totals on
  continuation pages; station `more` request uses `count=0`; remote client
  passes `cursor` and `count=0`; `docs/api.md` updated.
- **Whole-set consumers:** `allItems` (labels/export/bins/doctor) continues
  shelf-order pages with cursor + skip-count instead of deep OFFSET; offset
  fallback retained for other sorts.
- ADR 0019 + review; README/MANUAL/hosting/ARCHITECTURE/BUILDPLAN/roadmap/
  HANDOFF updated. Backend improvement options recorded for later: SQL `Bins`
  aggregate, streaming export/labels, configurable page size, response gzip.

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass, including
  `TestItemCursorPagingIsStable` (37 duplicate-name/bin rows paged 7 at a time
  equals full order; skip-count continuation total 0 + next cursor; invalid/
  desc/approx/other-sort cursor rejected).
- Seeded 155-item department Playwright test PASS: click dept swaps view with
  no `› list 4` echo, 100 rows + `more (100 of 155)`, click more loads 155
  unique rows, back row restores home, Space swaps, Backspace returns home.
- Existing live suites (`look`/`check`, fullscreen command, keyboard nav,
  `/scan`, inspector) PASS on v0.7.0; `scripts/build.ps1 -Version v0.7.0`
  6 binaries + 6 zips + 12-entry `SHA256SUMS`; dev.db C-001 qty 50, C-002 qty 2.

## v0.6.0 — 2026-12-29

Word-friendly `look` and `check` commands (owner-requested, roadmap addition).

### Added

- **`look` context viewer** (aliases `examine`, `inspect`, `x`):
  - `look`, `look around`, `look about`, `look map` show the shelf map;
    `look <C-ID>`, `look at [the] <C-ID>`, `examine/inspect/x <C-ID>` show the
    item card;
  - `look <bin>`, `look in [bin|drawer] <bin>` show bin contents;
    `look <dept|section>` / `look shelf <scope>` list that shelf scope;
  - `look <text>`, `look for <text>`, `look up <text>` search inventory;
    `look up <C-ID|bin|INV:...>` resolves item/bin/scan code.
- **`check` stock audit + optional count** (alias `verify`):
  - `check [on|at|in] <C-ID|bin|text>` is read-only: C-ID/name, bin +
    department/section labels, `stock N pcs min M ok|LOW`, last counted
    timestamp/never, and up to 5 recent count entries with expected/actual/delta.
  - `check <ref> <actual>` records a cycle count through the same transactional
    `RecordCount` + log + undo path as `count`, printing the same
    `counted ... (was ...)` line. Multi-item bins require a C-ID, like `count`.
  - Text targets resolve by unique search match; ambiguous names return candidate
    C-IDs instead of guessing.
  - `check` / `check low [scope]` / `check all` audit low stock;
    `check health` checks store health.
- **Count history API/store:** `Store.CountLogFor(ctx, cid, limit)` using the
  existing `(cid, ts)` countlog index, HTTP route
  `GET /api/v1/items/{cid}/countlog?limit=20`, remote client method.
- `look`/`check` palette entries, aliases in COMMAND_WORDS, ghost examples,
  CLI help, README/MANUAL tables, docs/api route, ADR 0018 + review.
- Zork-like phrases stay close to the existing cmd/foot grammar: optional
  leading articles and locator nouns (`the`, `a`, `an`, `bin`, `drawer`, `shelf`,
  `section`, `department`, `dept`, `item`) plus `at/in/on/for/up`; existing
  `take`/`stock`/`count` forms unchanged.

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass. New
  `TestLookAndCheckZorkWords` covers look/check aliases, audit/read-only,
  optional count persistence/undo, history deltas, ambiguity/error cases;
  remote CLI flow exercises `check`/`look` + new countlog route.
- `scripts/build.ps1 -Version v0.6.0` 6 binaries + 6 zips + 12-entry
  `SHA256SUMS`; extraction/checksum verified.
- Playwright look/check UI test + existing fullscreen-command, keyboard,
  `/scan`, inspector suites PASS on live v0.6.0; dev.db C-001 qty 50, C-002 qty 2.

## v0.5.0 — 2026-12-29

In-window `/fullscreen` command and packaged release archives.

### Added / changed

- **`/fullscreen` command in the station palette:** `fullscreen` appears as
  `enter fullscreen (Esc returns to window)`; typing `/fullscreen` + Enter,
  clicking the palette row, or typing plain `fullscreen` calls
  `POST <base>/api/v1/window/fullscreen {"fullscreen":true}` and leaves the
  prompt/palette clean. Esc still returns to the normal 1024×640 window via the
  existing native-F11 window controller. Server HTML test asserts the palette
  command and interception.
- **Packaged release archives:** `scripts/build.ps1` now emits six `.zip`
  archives alongside the six raw binaries; `scripts/build.sh` emits six
  `.tar.gz` archives. Each archive contains the target binary as `invc.exe`
  (Windows) or `invc` (Unix) plus `README.md`, `LICENSE`, and `MANUAL.md`.
  `SHA256SUMS` lists the current version's 12 outputs sorted by name, excluding
  stale archives from older versions.
- **Docs honesty:** roadmap/BUILDPLAN mark packaged archives done and correct the
  stale "install helpers not built" line (install scripts and deploy templates
  shipped earlier). Signing, GitHub release publishing, and the optional native
  Windows service executable remain explicitly pending/owner ops.
- ADR 0017 + review; README/MANUAL/hosting/development/HANDOFF updated.

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass.
- `scripts/build.ps1 -Version v0.5.0`: 6 binaries + 6 zips + 12-entry
  `SHA256SUMS`; extracted `invc-v0.5.0-windows-amd64.zip` contains `invc.exe`,
  `README.md`, `LICENSE`, `MANUAL.md` and runs `invc v0.5.0`; all checksums match;
  `sh -n scripts/build.sh` clean.
- Playwright fullscreen-command test PASS (typing `/fullscreen` + Enter, palette
  click, plain command each POST `{"fullscreen":true}`; no prompt/palette residue,
  no errors); keyboard-nav, `/scan`, and inspector suites PASS on live v0.5.0;
  dev.db C-001 qty 50, C-002 qty 2.

## v0.4.0 — 2026-12-29

Full-size-shop SQLite backend hardening.

### Changed

- **Bulk import fast path:** `BulkAdd` now drops only the two INSERT triggers
  inside its single transaction, bulk-inserts rows, fills FTS and merges shelf
  counters with set-based statements over the reserved CID block, then recreates
  the triggers before commit (transactional DDL). 100k-row import falls from
  ~57s to ~23-27s; search, shelf totals, undo, rollback and later writes verified.
- **Indexes (auto-applied to existing DBs):** `items(bin, name)`, `items(qty)`,
  `items(updated_at)`, `log(cid, id DESC)`, `log(operator COLLATE NOCASE, id
  DESC)`, `countlog(cid, ts DESC)`. At 100k items `sort qty`/`sort updated` fall
  from ~110ms to ~5-8ms; item history/operator log lookups become index reads.
- **Connection/write hardening:** `busy_timeout` raised to 30s; DSN
  `_txlock=immediate` so writers queue at BEGIN instead of failing on deferred
  read-to-write upgrades; connection pool capped at 16 (min 4).
- **Consistent read snapshots:** `Items`, `Log` and `Stats` run count + rows/
  aggregates in one explicit `BEGIN DEFERRED` transaction on a pinned connection
  (`SQLite.view`), so page totals can't disagree with rows while phones write.
- **Lightweight health:** `GET /api/v1/health` does one meta lookup instead of
  computing full `Stats` on every poll.
- **Atomic verified backups:** `Backup` writes `VACUUM INTO` to a hidden temp
  sibling, verifies `integrity_check`, then renames to the destination; existing
  destinations are refused and failed/canceled backups leave no final or temp file.
  Fixes the race where a watcher saw a partial `invc-backup-*.db` before
  verification finished.
- Added opt-in scale probe `TestFullSizeShopScale` (`INVC_SCALE_TEST=1`,
  `INVC_SCALE_N`), bulk-trigger/undo regression and concurrent writer/reader
  tests, plus lightweight health test. ADR 0016 + review; docs updated
  (architecture/storage, development scale command, known limits).

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass.
- `INVC_SCALE_TEST=1 go test ./internal/store -run TestFullSizeShopScale -v
  -timeout 5m` PASS at 100,000 items: BulkAdd 26.6s; approx search 2.0-4.0ms;
  sort qty 6.0ms; sort updated 5.0ms; list 7.0ms; Stats 13.0ms; exact broad
  search 641ms (worst case all 100k matches, unchanged); Log cid 0s.
- Cross-build `scripts/build.ps1 -Version v0.4.0` -> 6 targets + `SHA256SUMS`;
  live station of v0.4.0 with all Playwright UI/keyboard/inspector/scan suites
  passing; dev.db C-001 qty 50, C-002 qty 2.

## v0.3.0 — 2026-12-29

Taste-guided item inspector beside the station terminal; baseline v0.2.0 preserved.

### Added

- **Item inspector rail** (`#inspector`, 310px on wide screens, hidden <=900px):
  selecting an inventory row (scrollback list or live search) previews the item;
  clicking a row / `info C-###` or using an inspector action pins it. Shows bin
  plus department/section labels, stock (`pcs in stock`, `minimum N`, low/out
  state), value/package/part/supplier/source/link/notes, recent activity and
  added/updated/counted timestamps, using only existing JSON endpoints.
- Real `<button>` actions next to the stock answer: `take 1` and `stock 1` run
  the existing CLI commands and refresh the panel; `count` and `edit` fill the
  prompt with the command and C-ID. 44px minimum on coarse pointers, aria-labels,
  text labels not colour alone; `close` button restores full terminal width.
- Follows `design-taste-frontend` guidance within INVC identity: task/evidence/
  action grouping, space-and-type hierarchy, no cards/badges/shadows/rounded
  corners/uppercase mono labels/middle dots/blue; command prompt stays canonical.
- Preserved pre-inspector UI at tag `v0.2.0` and branch `ui-baseline-v0.2.0`.
- Refreshed `docs/assets/app-window.png` showing the inspector open on C-001;
  ADR 0015 + review; README/MANUAL/hosting/api/architecture docs updated.

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` passes (embedded page
  test asserts inspector markup plus existing no-dot/no-titlebar checks).
- Playwright inspector test PASS: keyboard preview, grouped fields/labels,
  take/stock qty 49->50 read back via API, count/edit prompt fill, close width,
  row click pin, live preview/Esc revert, 390px hidden + no overflow, no external
  requests/console errors. Existing keyboard-nav and `/scan` suites PASS.
- Cross-build `scripts/build.ps1 -Version v0.3.0` -> 6 targets + `SHA256SUMS`.

## v0.2.0 — 2026-12-28

Real fullscreen window with Esc-to-windowed, removal of in-page fake window chrome,
and a full codebase audit/trim.

### Changed

- **Real fullscreen + Esc returns to normal mode:** `--fullscreen` still passes
  `--start-fullscreen` (window covers the screen and hides the OS taskbar/title
  bar), and now always passes `--window-size=1024,640` too so leaving fullscreen
  restores the normal footprint. Pressing Esc with nothing left to clear
  (selection/menu/input are cleared first) calls
  `POST /api/v1/window/fullscreen {"fullscreen":false}`; the station sends its own
  Chromium/Edge window's fullscreen key (F11 on Windows via `user32`, `xdotool` on
  Linux, System Events on macOS; no-op if already windowed). Native F11 /
  Ctrl+Cmd+F remain fallbacks.
- **Removed the in-page Linux-style titlebar and decorative window controls**
  (`#bar`, app icon, version, `key` button, `.wbtn` glyphs). The terminal pane now
  fills the whole window; `key` remains a command that opens the token bar. The
  README screenshot `docs/assets/app-window.png` was regenerated without the bar.
- Replaced remaining visible middle-dot (`·`) separators in CLI output (`stats`,
  `health`, `map`, help/usage, `serve` update summary) and the `/scan` page with
  ` | `.
- Station startup now says "press ctrl+c in this terminal to stop" (closing the
  browser window still leaves the server running).

### Removed / trimmed (audit)

- Removed unused galaxy-view leftovers: `Store.SharedParts`, `SharedPart`,
  `GET /api/v1/shared-parts`, and their SQLite/remote implementations.
- Removed unused bulk-edit path: `Store.BulkUpdate`, `ItemPatch`,
  `POST /api/v1/items/bulk-update`, remote implementation and dead validation
  assertion (old databases' `bulkBefore` undo logs still replay).
- Removed unused `App.UpdatedExe`, placeholder `var _ = context.Background`, and
  fixed stale package/comments (`internal/cli`, `internal/store`).

### Fixed

- Stripped-prefix reverse-proxy requests for `/app` and `/info` now route when a
  `--base-path` is configured (previously 404; `/` `/scan` `/api/...` worked).
- `docs/api.md`, README, MANUAL, `docs/hosting.md`, `docs/known-issues.md`,
  `docs/ARCHITECTURE.md` updated; added ADR 0014 and review. Documented why a
  single-shop INVC does not need Postgres (Store seam keeps it optional for a
  future multi-tenant SaaS only).

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass (new
  tests for window fullscreen endpoint 400/501/200/500, stripped `/app` `/info`
  `/scan`, and fullscreen args carrying both `--start-fullscreen` and
  `--window-size=1024,640`).
- Real Edge e2e on Windows: station fullscreen window `0,0..1920,1080` (taskbar
  hidden; work area 1920x1040) -> Esc -> `10,10..1034,650` (1024x640) -> Esc
  unchanged -> F11 -> `0,0..1920,1080` -> Esc -> `10,10..1034,650`.
- Playwright v0.2.0 UI check, keyboard-nav suite and `/scan` frontend suite all
  PASS; no fake titlebar/controls, pure-black term fills 1024x640, no middle dots,
  no external requests/console errors.
- Cross-build 6 targets into `dist/` with `SHA256SUMS` (`v0.2.0`).

## v0.1.9 — 2026-12-28

Linux terminal window chrome and sizing for the station app window.

### Changed

- Titlebar now looks like a Linux (GNOME/Adwaita-style) terminal window header:
  34px flat dark `#2f3033` bar with bottom rule, square `>_` terminal app icon,
  lowercase `invc` + version on the left, functional `key` button and three
  circular window-control glyphs (min/max/close, decorative/`aria-hidden`) on the
  right. No stats banner, intro text or middle dots (v0.1.7–v0.1.8 preserved).
- Terminal typography/padding tuned for a terminal window: 13px/1.38 monospace,
  `#term` padding 8px 12px 10px, 1.38em min line height, 1px inset outline; narrow
  layout 32px bar, 20px controls, 16px input.
- Default Chromium app window size adjusted from 1180×780 to **1024×640**
  (fullscreen unchanged); window args test updated.
- Refreshed `docs/assets/app-window.png`; ADR 0013 + review.

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass; cross-build
  v0.1.9 produced 6 targets + SHA256SUMS.
- Playwright titlebar test (bg `rgb(47,48,51)`, 34px bar, app icon, 3 controls,
  13px font, term 1024×606, no overflow) plus existing v0.1.7 UI and v0.1.8
  keyboard suites all PASS; no console/page errors; dev.db restored.

## v0.1.8 — 2026-12-26

Keyboard navigation for lists/departments and built-in scheduled verified backups.

### Added / changed

- **Keyboard list navigation** in the station window:
  - home department rows, COMMANDS row and command output list rows are selected
    with ArrowUp/ArrowDown, highlighted inverse, and scrolled into view
  - Enter or Space activates the selected row (Space still types normally when
    nothing is selected)
  - live search rows and `/` palette rows also accept Space as select; selected
    rows scroll into view
  - PageUp/PageDown scroll the terminal scrollback; Escape clears selection first;
    typing clears selection; selection is scoped to the latest command's rows
- **Scheduled verified backups** for `serve` and `station`:
  - `--backup-dir <dir>` enables startup + interval backups using `Store.Backup`
    (`VACUUM INTO` + `PRAGMA integrity_check`; failed copy removed)
  - `--backup-interval` default `24h` (min `1s`), `--backup-keep` default `7`
    (1–365); files named `invc-backup-YYYYMMDD-HHMMSS.db` (UTC, collision suffix)
  - pruning only touches `invc-backup-*.db`, oldest-first by modtime/name; manual
    or unrelated files untouched; loop stops with server shutdown
- ADR 0011 (keyboard nav), ADR 0012 (scheduled backups), review, docs updated.

### Verification

- New `internal/cli/backup_test.go` (loop/verified copy/manual file survival/
  prune/newest kept/collision suffix) and serve option flag tests; full
  `go test ./...` passes; `gofmt`/`go vet` clean; cross-build v0.1.8 6 targets.
- Playwright keyboard test against live station v0.1.8 all PASS (home arrows +
  Space list, list arrows + Enter info, live Space info, normal-space typing,
  palette Space, PageUp/PageDown scroll, selected-row scroll into view, no console
  errors); dev.db restored.

## v0.1.7 — 2026-12-26

Streamlined window chrome on the black cmd UI.

### Changed

- Removed the title-bar stats banner (`N items · N pcs · N low · N projects ·
  N bins`); title bar now shows only `INVC`, version and the `key` button.
- Removed home intro lines (`type to search …` and `phone scanner: /invc/scan`) and
  the duplicate title line; home starts directly with `DEPARTMENTS` then
  `COMMANDS`.
- Removed all middle-dot (`·`) separators from visible UI text/hints; menu/live
  hints and command descriptions use plain spacing or words instead.
- Kept the pure-black cmd palette, sharp corners, crisp monospace and all original
  terminal-shell interactions; refreshed `docs/assets/app-window.png`; ADR 0010 +
  review.

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass; cross-build
  v0.1.7 produced 6 targets + SHA256SUMS.
- Playwright UI test: no `#stats`, no stats words in bar, no `·` in HTML, home
  starts with `DEPARTMENTS`, removed intro strings absent, all interactions pass;
  dev.db restored.

## v0.1.6 — 2026-12-26

Black cmd look (no blue) + sharp command-line feel; Windows background service
wrapper. No backend command changes.

### Changed

- App window palette changed from solarized-dark/blue to pure black cmd:
  `#000000` background, `#0a0a0a` panel, `#333333` rules, `#cccccc` text,
  `#ffffff`/`#f2f2f2` accents, `#f9f1a5` yellow warnings, `#f14c4c` red errors;
  removed all cyan/blue variables and references.
- Sharp corners everywhere (border-radius 0 on buttons/inputs/lines), no
  shadows/gradients/glow; crisp monospace stack (Cascadia Mono/Consolas/Lucida
  Console) with ligatures/font synthesis disabled and optimizeSpeed rendering.
- Empty-prompt block cursor now hidden while typing (shown inverse only when
  empty); selected rows remain inverse.
- Refreshed `docs/assets/app-window.png` to the black UI; ADR 0009 + review.

### Added

- `scripts/install-windows-service.ps1`: registers a Task Scheduler at-logon
  hidden restart loop for headless `invc serve --exit-on-update`
  (`-Start`, `-Uninstall`), complementing the Linux `--service` installer.
  Not a native Windows service executable (documented).

### Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass; cross-build
  v0.1.6 produced 6 targets + SHA256SUMS; PowerShell wrapper script parses clean.
- Playwright full UI test rerun against live station v0.1.6: body background
  `rgb(0,0,0)`, all original-shell interactions PASS; `/scan` unchanged.

## v0.1.5 — 2026-12-26

Foot-minimal terminal UI refresh (copying the original INV.OS terminal shell) and
Phase 4 installation/CI build progress. No backend command changes.

### Added / changed

- Embedded command window UI (`internal/server/app.html`) now follows the original
  INV.OS terminal shell layout and interactions:
  - one scrolling `#term` with `#out`, `#live`, and the prompt row **in flow**
    (prompt is the last line of output, not a pinned bar)
  - department-index home screen from live depts/stats plus clickable `COMMANDS`
    row
  - live item search for non-command fragments (debounced REST preview,
    clickable/selectable rows, Enter opens `info C-###`)
  - `/` command palette with filter, arrows/Tab, clickable rows, fill vs run
  - ghost example remainder behind the cursor, empty-prompt block cursor
  - clickable C-ID output rows, coloured line classes (error red, LOW/SHORT
    yellow, meta dim, C-IDs cyan), history ↑/↓, Tab completion, Ctrl+L/U/W/A/E
  - flat foot-like solarized-dark palette (`#002b36` background, restrained
    accents, no glow/gradients/shadows), compact 28 px bar, thin scrollbar,
    mobile wrapping at ≤760 px
- `Cache-Control: no-store` on `/`, `/app`, `/scan` HTML so long-lived window
  profiles cannot keep an old embedded UI.
- **Build/deploy progress:** `.github/workflows/ci.yml` (Linux gofmt/vet/test +
  cross-build artifact; Windows vet/test/build), `scripts/install-linux.sh`
  (user-local binary/launcher/desktop entry, optional `--service` systemd unit),
  `scripts/install-windows.ps1` (user-local install + Desktop/Start Menu
  shortcuts), absolute-path `deploy/INVC.env.example`.
- Docs screenshot `docs/assets/app-window.png`; ADR 0008 and review note.

### Verification

- Playwright foot-UI test passed all checks (home/departments, prompt-in-flow,
  live search, selection, info, ghost, `/` palette fill, add/take/undo, red error,
  clickable row, token bar, history, Ctrl+L, 1280/390 no overflow, no external
  requests, no console/page errors); `/scan` test remains green.
- `gofmt -l .` empty, `go vet ./...` clean, `go test ./...` all pass; cross-build
  v0.1.5 produced 6 targets + SHA256SUMS.

## v0.1.4 — 2026-12-26

Dedicated command window frontend for the station app, modelled on the original
INV.OS window approach: one embedded single-file cmd-style UI opened in Chromium/Edge
app mode, with no Qt/WebView/CGO dependency and no graph.

### Added

- Embedded single-file app UI (`internal/server/app.html`) served at `<base>/` and
  `<base>/app`: dark terminal palette, fixed header (brand, version, live stats),
  structured command blocks with warning/error styling, welcome panel + phone scan
  link, fixed `invc> ` prompt, command history (↑/↓), first-word Tab completion,
  `clear`, and a `key` token bar stored only in that window profile's localStorage.
- `POST <base>/api/v1/command` calls the existing Go CLI dispatcher
  (`App.ExecuteCommand`, mutex-serialized, captured output, request attribution,
  stats included); refuses nested server commands. One source of truth for both
  window and terminal.
- `window.go` Chromium/Edge/Chrome app-mode launcher (ported from original INV.OS
  `cmd/invos/window.go`) with dedicated profile directory, `--start-fullscreen`
  for fullscreen, and default-browser fallback. `invc station` now opens this
  window by default; `--fullscreen`/`kiosk`/`fullscreen` starts fullscreen;
  `--tui`/`tui` keeps the v0.1.3 terminal UI; `--no-window` is headless serve.
- Plain server info moved to `<base>/info`; root serves the app UI.
- `scripts/invc-station.sh` simplified to `invc station --fullscreen`.

### Tests / verification

- Server tests assert `/`, `/app` serve embedded UI with no external URLs;
  `/info` serves plain info.
- Station tests assert `/api/v1/command` executes `add`/`list`, persists to
  SQLite, refuses nested `serve`, and parse station flags/window args.
- Live station process (PID 32368) + Edge window title `INVC` (PID 14728), health
  v0.1.4; Playwright app UI checks (header/stats, list, add/take/undo, error red
  line, search fallback, ArrowUp history, token bar, clear, 1280/390 no overflow,
  no external requests/console errors) and `/scan` checks all passed.

## v0.1.3 — 2026-12-26

Full-screen station application: the station PC now has a real command-line app
that owns the DB and server, not just the phone scan frontend. No graph/browser UI.

### Added

- `invc station` (aliases `app`, `kiosk`, `fullscreen`): starts the local SQLite
  store and embedded HTTP/scan/update server in-process, then takes over the
  terminal alternate screen with a status header (version, counts, server URL, DB),
  wrapping scrollback, `invc> ` prompt and hint line. Any normal command runs
  inside; `clear` clears scrollback; `exit`/Ctrl+C restores the terminal and shuts
  the server down. Same serve flags (addr/port/base path/token/LAN/TLS/update
  sources/exit-on-update) and same verified auto-update restart path.
- Non-TTY fallback prints a plain banner and runs the station command loop without
  ANSI redraws (pipes/scripts/tests).
- Linux launcher `scripts/invc-station.sh` (TTY direct or fullscreen kitty /
  alacritty / foot / gnome-terminal / xfce4-terminal / xterm) and desktop entry
  `deploy/invc-station.desktop`; hosting docs + ADR 0006.
- Terminal size detection: Linux `TIOCGWINSZ` and Windows console window via
  `golang.org/x/sys` (already a transitive dependency; promoted to direct; no new
  module download, no CGO).
- Shared `startLocalServer` runtime extracted from `serve` and reused by `station`.

### Tests / verification

- New station tests: local server health + `/scan`, non-interactive station
  commands persisting to SQLite, frame wrapping/header/prompt/ANSI assertions.
- Cross-build 6 targets; live station process on station PC verified with health
  and phone `/scan` Playwright test.

## v0.1.2 — 2026-12-26

Phase 2 polish / hardening from `docs/BUILDPLAN.md`.

### Added

- `backup` with no argument writes a timestamped copy beside the database; backups
  are verified with SQLite `PRAGMA integrity_check` after writing and a failed
  copy is removed.
- `labels --items [scope] [-o file.html]` prints one label per item with a C-ID QR
  payload (`C-001`), alongside the existing bin `INV:<bin>` label sheet.
- `docs/api.md` HTTP API reference (routes, auth headers, curl examples, update
  push contract, scan endpoints).
- `internal/remote/remote_test.go` and `internal/cli/serve_test.go`.

### Fixed / hardened

- CSV export prefixes formula-trigger text cells (`= + - @`, tab/CR) with `'` and
  doubles a literal leading apostrophe; import reverses the guard exactly.
- Remote client caps response bodies (64 MiB) and consistently surfaces server
  JSON error messages on regular and build endpoints.
- `serve --exit-on-update` activation log now states service-manager exit instead
  of printing both restart messages; option parsing covered by tests.
- Scan page includes an inline empty favicon (`<link rel="icon" href="data:,">`)
  so a browser no longer logs a 404 console error on load.

## v0.1.1 — 2026-12-26

Senior-developer audit hardening; no CLI/API feature removals.

### Fixed

- **Permanent C-ID reuse on import**: `BulkAdd` now reserves from
  `sqlite_sequence` as well as `MAX(cid)`, so deleting the highest C-ID and then
  importing can never reuse its printed label. Regression test added.
- **Store-boundary validation**: item add/bulk-add/update/bulk-update now reject
  empty names, bins outside 0–9999, negative/ fractional quantities, non-string
  text fields and unknown columns even when called directly or over the HTTP API.
  Project patches validate name/status/types; `AddProject` rejects blank names;
  `NextFreeBin` rejects department/section digits outside 0–9.
- **Undo fidelity**: delete and merge undo now restore the original `counted_at`
  timestamp; merge undo snapshots and restores exact BOM rows for both items
  (including a project that referenced both), with legacy payload fallback.
- **Git auto-update safety**: refuses a dirty working tree before rebuilding as
  well as before merging (retry after failed build), and rejects option-like or
  whitespace-containing remote/branch names.
- **Server URL validation**: rewritten with `net/url`; rejects embedded
  credentials even without a path, empty hostnames like `http://:8139`, query/
  fragment, whitespace and non-http(s) schemes. Config load/save tests added.
- **Startup update apply**: `serve`/`daemon`/`host`/`update` exclusion is
  case-insensitive to match command dispatch.

### Added

- `docs/BUILDPLAN.md` ordered build plan and release gates.
- `docs/reviews/2026-12-26-senior-audit.md` audit findings/resolutions.
- `internal/config/config_test.go`, new store/update regression tests.

## v0.1.0 — 2026-12-26

Initial command-first branch-out from INV.OS, documented with the Ularis doc
structure. No graph, browser dashboard, themes, or web UI framework.

### Added

- Single Go binary `invc` with git-style commands and an interactive line prompt;
  unknown first word falls back to search.
- Pure-Go SQLite store preserving INV.OS CRUD invariants: one transaction + one log
  entry with undo payload per mutation, AUTOINCREMENT C-IDs never reused, 4-digit
  Dewey bins (`dept*1000 + section*100 + drawer`) with derived category, renameable
  departments/sections, FTS5 trigram search with µ/Ω normalization, trigger shelf
  counters, `VACUUM INTO` backup.
- Items CRUD (`add`, `take`, `stock`, `move`, `edit`, `del`), `find`/`list`/`low`/
  `info`/`map`/`bins`/`stats`/`health`, `undo`, `recent`, `who` attribution,
  `doctor`/`merge`, `count`/`countlog`.
- Projects/BOM (`project ...`, `build [--partial]`) with atomic consumption and one
  undo restoring all pieces plus project status.
- CSV/TSV import (header synonyms, auto-filing missing bins as one undoable batch),
  CSV export, template, backup.
- Scanning kept: printable QR label sheets with inline SVG (minimal V1-M QR,
  `INV:<bin>` payload), `scan` resolution/actions/stdin line loop for wedge
  scanners, bare hosted `/scan` phone page with optional `BarcodeDetector` camera.
- Shared-store HTTP server (`serve`) with configurable `--addr`, `--base-path`,
  `--token`, `--require-key`, optional TLS `--cert/--key`, private-network guard
  (loopback/RFC1918/ULA/Tailscale v4+v6), constant-time token check, same-origin
  write guard, per-IP rate limit, strict CSP/security headers, `/scan`, `/api/v1/...`.
- `internal/remote` HTTP `Store` so another CLI attaches to the station with no
  local replica; phone additions are immediately visible on the next command.
- Auto-updates from git (fetch, ff-only merge, rebuild, stage) and verified external
  push (`POST /api/v1/update` with version + SHA-256 headers, token mandatory even
  on loopback) plus inbox manifest drops; activation with `.old` backup, hash
  re-check, rollback, and automatic `serve` restart (`--exit-on-update` for service
  managers).
- Docs and operating rules modeled on the owner's Ularis structure: `AGENTS.md`,
  `deepseek.md`, README, MANUAL, architecture, roadmap, handoff, known issues,
  hosting/updates/sync/scanning/development/skills docs, ADRs 0001–0004, initial
  senior review, and repo skills `verify-invc` + `update-invc`.
- ML Scan Identifier plan (`docs/scanning.md`) — plan only, no model/runtime added.

### Fixed (existing Ularis desktop app)

- Tailscale-connected iPhone additions were not reaching the Windows/Linux Ularis
  desktop app automatically. Root cause: `auto_sync` skipped the server whenever the
  local snapshot fingerprint was unchanged, so remote-only changes were never
  pulled. Removed the skip gate; added regression test that pulls a server-only task
  during auto sync.
