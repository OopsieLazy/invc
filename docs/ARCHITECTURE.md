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
4. **Bins encode category.** `dept = bin/1000`, `section = (bin/100)%10`. No category
   column exists. Department/section labels live in `depts`/`sections` rows and are
   folded into the search haystack.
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
  channel from the push handler. A verified pending update signals the main loop,
  which swaps the binary, shuts the listener down, spawns the new binary with the
  same arguments, and exits. The new process cleans `.old` on startup.

## Data flow and storage

- SQLite file is the source of truth; WAL gives concurrent readers plus one writer
  and `busy_timeout` waits out contention.
- `log` is unbounded and doubles as the audit trail and undo stack. `undo` finds the
  newest reversible un-undone entry and replays its JSON payload in one transaction.
- `backup` runs `VACUUM INTO` on the station to produce a consistent copy.
- Config and update staging live under `DataDir` (`INVC_DATA_DIR` override):
  `config.json`, default `invc.db`, `updates/pending/` and `updates/stage-*`.

## Out of scope by design

Node graph, 3D/2D visualisation, themes, browser dashboard, photos, legacy HTML
import, per-user account system, ERP purchasing/accounting/shipping, offline mobile
write queue, machine-learning inference (planned in `docs/scanning.md` only).
