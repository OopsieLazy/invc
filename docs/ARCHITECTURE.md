# INVC architecture

INVC is a command-first inventory application. One Go binary owns one SQLite
database; an optional loopback HTTP server exposes the same store for a phone scan
page, other CLI devices, and verified software updates.

```
                       ┌──────────────────────────────┐
  terminal one-shot ──▶│ cmd/invc  (flags, store pick)│
  interactive prompt ─▶│   └─ internal/cli            │
                       └──────────┬───────────────────┘
                                  │ store.Store interface
              ┌───────────────────┴────────────────────┐
              ▼                                        ▼
   internal/store (SQLite)                   internal/remote (HTTP client)
   schema.sql, FTS5, triggers,                same route shapes; refuses
   transactions + log/undo                    redirects, sends token header
              ▲                                        │
              │                                        ▼
   internal/server  ◀──────────── /api/v1/...  ◀──────┘
   handlers · scan page · auth · private-network guard · rate limit
        │
        ├── internal/update: stage git build or pushed binary, verify SHA-256
        │   and `invc <version>`, activate with .old backup; git fetch/ff-only,
        │   inbox manifest drop
        └── internal/config: per-user config.json, data dir, server URL checks
```

## Packages

| package | job |
| --- | --- |
| `cmd/invc` | process entry, global flags, choosing local SQLite vs remote store, REPL vs one-shot, startup pending-update activation |
| `internal/cli` | command parser, REPL, formatting, command implementations (items, projects, data import/export, labels/QR, scan, config, updates, `serve`) |
| `internal/store` | models + `Store` interface + the only SQL implementation (SQLite, pure Go). Includes build/import/count/maintenance and undo payload replay |
| `internal/server` | HTTP API, base-path mounting, security middleware, `/scan` page, scan-code resolution, update push endpoint |
| `internal/remote` | implements `Store` over the HTTP API so any CLI can attach to a shared station with no local replica |
| `internal/update` | staged update manager: checksum, candidate `version` check, atomic activation/rollback, git fast-forward + build, inbox manifests |
| `internal/config` | user config file, data dir, URL validation |

## Invariants (do not break)

1. **SQL lives only in `internal/store`.** Everything else uses `Store`; SQLite and
   `remote.Store` satisfy the same interface.
2. **One mutation = one transaction + one log entry + undo payload.** All reversible
   entries replay through `SQLite.Undo`; unknown ops return a hard error rather than
   silently losing data.
3. **C-IDs are permanent.** `items.cid INTEGER PRIMARY KEY AUTOINCREMENT` prevents
   reuse after delete/undo. `BulkAdd` reserves a block up front.
4. **Classification is explicit; bin is physical.** Items store `class_dept`/
   `class_sec` (schema v6, defaulting to `bin/1000` and `(bin/100)%10` for legacy
   callers and data), so an item can be classified in one department/section while
   physically sitting in another department's bin (ADR 0031). Home/department
   counts and filters use classification; `items.bin`/`item_locations` remain the
   physical bin/stock. Department/section labels live in `depts`/`sections` rows
   and are folded into the search haystack using classification.
5. **Search index + counters are derived.** `items_fts` (trigram tokenizer) and
   `shelf_counts` are maintained by triggers; search normalization folds µ→u, Ω→ohm.
6. **Projects build atomically.** `BuildProject` takes all BOM lines (or available
   quantities with `--partial`) in one transaction and one undoable log entry;
   refusal writes nothing.
7. **Shared store, no replica.** Remote CLI commands call the station; phone scan
   actions call the same endpoints on the same SQLite DB. There is no "only sync
   when local changed" gate to miss remote additions.
8. **Co-hosting safe.** All routes are unprefixed in the mux; the handler strips an
   optional `--base-path` prefix before routing and also accepts unprefixed paths for
   reverse proxies that strip the prefix. Generated pages use relative API paths.
   Unrelated paths return 404. The server binds loopback by default.
9. **Updates verify before replacing the binary.** Stage → SHA-256 + `invc <version>`
   first-line check → re-verify hash at activation → copy beside target → rename old
   to `.old` → rename new in place (rollback if second rename fails) → restart.
10. **No telemetry, no external assets, no CDN.** Scan page CSP is
    `default-src 'none'` with inline style/script only and `connect-src 'self'`.

## Request flow

- **Local CLI:** open `SQLite` at `cfg.DBPath` (WAL, busy timeout, foreign keys,
    pool bounded to CPU count), dispatch command, close.
- **Remote CLI:** `remote.Store` sends JSON to `<server>/api/v1/...` with
  `X-INVC-Token` and `X-INVC-Operator`. Redirects are never followed so a token
  cannot be forwarded elsewhere. Errors are surfaced, never used as a fallback to a
  local file.
- **Hosted server middleware:**
  `recoverer → security headers → private-network guard → rate limit → same-origin
  (writes) → auth → operator → mux`.
  Auth is skipped only for loopback unless `--require-key`; the update push route
  always requires token when one is configured (and refuses when not).
- **Scan:** `GET <base>/scan` → username-free page asks for token once → `fetch`
  relative `api/v1/scan?code=...` → JSON resolved rows → buttons call qty/count
  endpoints (same-origin, token header).
- **Auto-update:** `serve` runs an updater loop on `--update-interval` plus a wake
  channel from the push handler. The systemd unit allows writes to both the data
  dir and `~/.local/bin` so `Activate()` can create `<exe>.new`/`.old` beside the
  running binary. Git source settings can come from
  `INVC_GIT_DIR`/`INVC_GIT_REMOTE`/`INVC_GIT_BRANCH` (read by `serve` and used by
  `deploy/invc.service`'s env file) or explicit flags. A verified pending update
  signals the main loop, which swaps the binary, shuts the listener down, spawns
  the new binary with the same arguments, and exits (or exits 0 under
  `--exit-on-update` for systemd). The new process cleans `.old` on startup.
- **Station window:** `invc station` starts the same local server in-process and
  opens `<base>/app` in a dedicated Chromium/Edge `--app` window. The page talks
  to the same `POST /api/v1/command` dispatcher. Fullscreen mode starts with
  `--start-fullscreen` (hides the OS bar) and leaves fullscreen via
  `POST /api/v1/window/fullscreen {fullscreen:false}`, which asks the launcher's
  platform helper (`window_windows.go` / `window_other.go`) to send the browser's
  own fullscreen key (F11) to the window; the page only calls it from Esc when no
  selection/menu/input remains to clear, and `/fullscreen` toggles based on the
  current state. There is deliberately no in-page
  titlebar or duplicate window chrome: the native Chromium/Edge app window bar is
  the single OS bar, and the page updates its title (`document.title`) from
  `ui.title` prefixed by `shop_name`. `#term` uses a classic 16px scrollbar driven
  by CSS variables. The station sets `Server.SetQuit` so the page's `exit`/`quit`
  command and Ctrl+C shortcut (outside the settings editor) call
  `POST /api/v1/station/quit`, which closes the dedicated window and shuts down
  the local server/process; headless `serve` leaves the callback unset and returns
  501.

## Data flow and storage

- SQLite file is the source of truth; WAL gives concurrent readers plus one writer,
  `busy_timeout` (30s) queues writers through long imports/backups, and write
  transactions use `BEGIN IMMEDIATE` (`_txlock=immediate`) so a deferred read never
  fails when upgrading under another writer. The pool is capped at 16 connections.
  FTS5 search is indexed, list queries paginate (`DefaultLimit` 200, `MaxLimit`
  1000), and `Approx` live search stops at `CountCap` (200) instead of counting
  every match. Multi-statement reads (`Items`, `Log`, `Stats`) use one explicit
  `BEGIN DEFERRED` snapshot (`SQLite.view`) so totals and rows stay consistent while
  phones write.
- **List paging:** default shelf order is `bin, name COLLATE NOCASE, cid`
  (indexed), and shelf-order item queries support keyset continuation
  (`ItemQuery.Cursor` / `Page.NextCursor`) instead of deep OFFSET; total counts
  exclude the cursor filter, continuation pages may pass `SkipCount`/`count=0`,
  and `allItems` (labels/export/bins/doctor) follows the cursor. The station
  department view swaps the home index for the clicked department and loads
  100-row pages via the same API.
- **Settings tokens:** `internal/cli/settings.go` exposes
  `settings [list|get|set]` over existing store/config seams: `shop_name` and
  `ui.*` tokens live in meta (`settings.<key>` for UI tokens), `operator` is the
  local `who` config value, and `dept.0..9` calls `Store.SetDept` (logged
  transaction). UI colour tokens are `#rgb`/`#rrggbb`; `ui.page_size` (10–500)
  controls department-view paging. The station `/settings` menu and the
  `/vim`/`/nano` `settings.cfg` editor are thin front ends that send
  `POST /api/v1/command` `settings set` lines, then reload tokens and apply CSS
  variables, prompt, title and page size. `ui.prompt` defaults to the template
  `{operator}@{shop}>` (placeholders `{operator}`/`{user}`/`{name}` and
  `{shop}`/`{station}`/`{host}`; blank names fall back to `invc`/`shop`).
- **SQLite schema v6 (v0.19.0 + ADR 0031):** v2 added
  `items.cost_cents INTEGER NOT NULL DEFAULT 0` for reports (component `value`
  remains the electrical text); v3 adds `item_locations(cid,bin,qty)` seeded
  from each legacy single bin, adds `attachments.pid` for project docs and
  `item_alternates`, and adds `project_components` subassembly links; v4 adds
  `log.redo` for the redo stack and
  `api_tokens(id,name,role,token_hash,created_at,revoked_at)` (SHA-256 hashes
  only); v5 adds `custom_fields(key,label,created_at)`,
  `item_fields(cid,key,value)` and `item_tags(cid,tag)` (no FK cascade so item
  delete/undo preserves them); v6 adds `items.class_dept`/`items.class_sec`
  (0-9, backfilled from `bin` on migration), classification indexes, and moves
  `shelf_counts` triggers onto `items` classification/qty so home counts follow
  classification while `item_locations` stays the physical stock distribution.
  Startup migrations are idempotent and transactional; `meta.schema_version`
  is 6. Legacy import (`import legacy`) parses old INVOS JSON envelopes
  client-side into `Store.ImportLegacyItems`, which preserves explicit C-IDs
  only into an empty inventory in one transaction/log/undo entry.
- **Phone PWA + auto TLS:** `/phone` serves the same embedded `app.html` terminal
  template in phone mode (detected from `/phone` path; PWA head tags injected by
  `phonePage`): the vertical mobile mini station with departments, prompt, `/`
  palette, live search and server-side commands through `/api/v1/command`. Phone
  mode adds a passphrase/token gate, top bar (QR, REM reminders, CONN loopback
  connection panel), QR/reminders sheets, and shows the desktop ITEM BIBLIOGRAPHY
  inspector as a full-screen sheet on `info`/row tap (photo, actions, fields,
  attachments, activity) while skipping live-preview fetches; `manifest.webmanifest`,
  `sw.js` (cache v3) and two PNG icons are served locally
  (CSP gained `manifest-src` and `worker-src 'self'`). Phone auth uses
  `X-Invc-Phone` on the phone listener (passphrase stored in `invc.phone`) or
  `X-INVC-Token` on loopback; the passphrase therefore carries full command
  authority exposed by the terminal. The phone listener persists its enabled
  state + port in `DataDir/phone-host.enabled` (0600); `startLocalServer` calls
  `phoneMgr.AutoStart()` on startup to reopen it on the same port (falling back
  to 8140–8149) with the same passphrase, while process shutdown calls `Close()`
  without clearing the marker; explicit **Stop** clears it. This keeps phone PWAs
  on the same origin across service restarts and GitHub auto-updates.
  Non-loopback listens without `--cert/--key`
  generate a persisted self-signed P-256 certificate/key (`tls-selfsigned.crt`,
  key 0600) in DataDir and serve HTTPS; token is never included in URLs/QR/phone
  info.
- **Component photos:** `photos(cid PK, mime, data BLOB, added_at)` keeps image
  bytes out of item rows, with no FK cascade so item delete/merge undo restores the
  photo by permanent CID. `SetPhoto`/`DeletePhoto` are transactional and logged
  (`photo.set`/`photo.del`) with prior/removed bytes in the undo payload; jpeg/
  png/webp/gif only, 8 MiB decoded cap. The station fetches `GET /api/v1/photos`
  IDs, loads raw images with auth headers as data URLs, and shows them in the
  HUD-framed ITEM BIBLIOGRAPHY panel.
- **Full-size import and indexes:** `BulkAdd` runs in one write transaction that
  temporarily drops only the two INSERT triggers, bulk-inserts rows, fills FTS and
  merges `shelf_counts` over the reserved CID block in set-based statements, and
  recreates triggers before commit (transactional DDL). Schema indexes cover shelf
  order `(bin, name)`, `qty`, `updated_at`, item history `(cid, id)`, operator
  history, and count history. The server's `/api/v1/health` reads one `meta` row
  instead of computing full stats. `TestFullSizeShopScale` (opt-in) probes 100k
  items.
- **Scale and Postgres:** a single-shop inventory of this size does **not** need
  Postgres. Even tens of thousands of items with a large search index fit
  comfortably in SQLite; the shop has one writer (the station) and a handful of
  readers (scanner phones, laptop CLI), which is exactly WAL's sweet spot.
  Postgres would add a server daemon, credentials/backup/upgrade operations and
  break the one-binary/no-runtime invariant while buying nothing for one shop.
  The `Store` seam keeps a Postgres backend possible if INVC ever becomes a
  multi-tenant SaaS (separate databases per tenant, not a rewrite of callers),
  but that is not planned for the shop product. Prefer SQLite until measurements
  on a real multi-writer/high-availability workload justify the new failure mode.
- `log` is unbounded and doubles as the audit trail and undo/redo stack. `undo`
  finds the newest reversible un-undone entry, captures the current post-mutation
  state into `log.redo`, and replays the undo payload in one transaction. `redo`
  finds the oldest undone entry carrying a redo snapshot and reapplies it; any
  new mutation clears stale redo snapshots. `appendLog` is still the only write
  path to history, so replay coverage is enforced by the undo/redo switches.
- **Snapshots/rollback:** `store/snapshots.go` writes verified copies using
  `Store.Backup` into `DataDir/snapshots/` with JSON sidecars (SHA-256, bytes,
  schema version). Offline rollback is intercepted by `cmd/invc/main.go` before
  SQLite opens: it refuses `-wal`/`-shm`/`-journal` sidecars, verifies the
  snapshot, writes a verified `safety-*.db`, swaps the file atomically, and
  verifies the restored database (auto-restoring the safety copy on failure).
- **Custom fields/tags:** `store/custom.go` validates keys/labels/values/tags,
  logs undoable `field.def`/`field.set`/`tag.add`/`tag.del`, reindexes the
  affected item(s), and folds field keys/labels/values/tags into the same FTS
  haystack. Station inspector fetches `/items/{cid}/fields` and `/tags` and
  shows them; CLI `field`/`tag` and `info` expose them.
- **Observability:** `server/metrics.go` wraps the whole handler chain in a
  status-recording observer updating atomic/mutex-protected counters (requests,
  4xx/5xx errors, latency sum/max, in-flight, status buckets). `/api/v1/metrics`
  combines those with live `Store.Stats`. Optional `--access-log` /
  `INVC_ACCESS_LOG=1` writes one JSON line per request to stderr with method,
  path, status, bytes, duration, remote, ts only (never tokens, bodies or query
  strings).
- **Near-real-time sync:** SQLite `sync_state(id=1, revision)` is a one-row
  monotonic counter. Triggers `sync_log_ai`/`sync_log_au` bump it on every log
  insert/update (covering all logged mutations plus undo/redo), and `SetMeta`
  bumps it in the same transaction for settings/theme changes. `Store.Revision`
  reads it O(1); `GET /api/v1/revision` exposes `{revision}` (auth/phone-listener
  rules apply like any API call). The shared `app.html` station and phone pages
  poll it once per second while visible/idle with an AbortController timeout; on
  change they refresh the current home/department view and any pinned ITEM
  BIBLIOGRAPHY sheet/inspector. Home rows update their counts in place and the
  department table swaps only its nodes before a comment sentinel, so command
  scrollback and typed input are never wiped (ADR 0030). A device also calls the
  sync tick right after its own command completes so its own add/stock/take is
  reflected without typing `home`. Polling pauses while busy, a palette/live
  result or editor is open, or hidden, and resumes immediately on visibility/focus.
- **Stock-aware autocomplete + add dedupe:** `add` normalizes the name; an exact
  normalized name in the same explicit `@BIN` (or in the keyword-classified
  section when no bin is given) calls `AdjustQty(+qty)` instead of inserting a
  duplicate item (logged, undoable stock). `resolveItem` falls back to a unique
  name search after C-ID/numeric/bin refs, so `stock "10k resistor" 5` and
  `edit "10k resistor" qty=50` work alongside `stock C-001 5` / `edit C-001
  qty=50`. The station/phone page debounces the existing `GET /api/v1/items`
  query to render command, item-name and C-ID ghost completions from current
  stock; Tab accepts the completion into the prompt without submitting it.
- **Roles:** HTTP auth accepts static `--token` as admin or scoped `invc_...`
  tokens looked up by SHA-256 hash (revoked/unknown -> 401). `readonly` allows
  GET/HEAD only, `editor` allows data writes except admin routes/commands, and
  `admin` allows everything; token names provide operator attribution fallback.
  Phone listener passphrase auth remains separate and injects the station token
  internally only for the phone proxy.
- `backup` runs `VACUUM INTO` into a hidden temp sibling, verifies
  `integrity_check`, and atomically renames to the final path so a watcher never
  sees a partial or unverified backup.
- Config and update staging live under `DataDir` (`INVC_DATA_DIR` override):
  `config.json`, default `invc.db`, `updates/pending/` and `updates/stage-*`.

## Out of scope by design

Node graph, 3D/2D visualisation, themes, glow/scanlines, browser dashboard, legacy
HTML import wizard, per-user account system, ERP purchasing/accounting/shipping,
offline mobile write queue, machine-learning inference (planned in
`docs/scanning.md` only). Component photos are stored in SQLite for the item
bibliography; they are not used for ML training and not embedded in CSV export.
