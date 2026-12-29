# ADR 0016 — Full-size-shop SQLite backend hardening

- **Status:** Accepted / Implemented (2026-12-29, v0.4.0)
- **Deciders:** Owner ("Then we go to build a far more robust backend that can
  handle a full size shop"), Agent
- **Related:** `internal/store/sqlite.go`, `internal/store/schema.sql`,
  `internal/store/robust_test.go`, `internal/store/scale_test.go`,
  `internal/server/handlers.go`, `internal/server/server_test.go`,
  `docs/ARCHITECTURE.md`, ADR 0014

## Context

INVC's single-shop SQLite backend already had WAL, FTS5 trigram search,
trigger-maintained shelf counters, pagination and `busy_timeout`, but a
100,000-item probe (`INVC_SCALE_TEST=1`, Windows host, pure-Go modernc SQLite)
showed several full-size-shop weaknesses:

- **Import:** `BulkAdd` took **57.4s** for 100k items because per-row FTS/shelf
  triggers fire on every insert.
- **Sorts:** `sort qty` and `sort updated` took **110ms** each at 100k (temp
  B-tree over every row) because those columns had no index.
- **Log filters:** item history (`log?cid=...`) and `recent by <name>` had no
  supporting indexes, so they scanned the audit log as it grew.
- **Health:** `GET /api/v1/health` called full `Stats` on every poll (~19ms at
  100k, scanning shelf/log aggregates) just to verify the store was readable.
- **Read consistency:** `Items` and `Log` ran their count and row queries on
  separate pooled connections, so a concurrent phone write could make `total`
  disagree with the returned page.
- **Writer contention:** transactions used SQLite's default `BEGIN DEFERRED`;
  a read-then-write transaction can fail with busy when upgrading under another
  writer, and `busy_timeout` was only 5s.
- **Pool:** connections were capped only by CPU count, so a many-core host could
  keep a large number of pure-Go SQLite connections warm for a shop's handful of
  clients.

## Decision

1. **Indexes added to `schema.sql`** (idempotent, applied on next open to existing
   databases too):
   - `idx_items_bin_name (bin, name COLLATE NOCASE)` for default shelf order;
   - `idx_items_qty (qty)` and `idx_items_updated (updated_at)` for sorted lists;
   - `idx_log_cid_id (cid, id DESC)` for item history/inspector;
   - `idx_log_operator_id (operator COLLATE NOCASE, id DESC)` for `recent by`;
   - `idx_countlog_cid_ts (cid, ts DESC)` for per-item counts.
2. **Connection/pragma hardening** in `OpenSQLite`:
   - `busy_timeout(30000)` so a phone write waits out a long import/backup writer
     instead of failing;
   - DSN `_txlock=immediate` so write transactions queue at `BEGIN` rather than
     failing on a deferred read-to-write upgrade;
   - pool capped at 16 connections (minimum 4) to keep idle RSS bounded.
3. **Read snapshots** (`SQLite.view`): multi-statement reads (`Items`, `Log`,
   `Stats`) run count + rows/aggregates in one explicit `BEGIN DEFERRED` read
   transaction on a pinned connection. This keeps page totals and stats coherent
   under concurrent writes without taking a write lock (the raw `DEFERRED` avoids
   the DSN `immediate` mode that `BeginTx` would use).
4. **Bulk import fast path** in `BulkAdd`: inside the existing single transaction
   it drops only the two INSERT triggers (`items_fts_ai`, `shelf_ai`), inserts rows
   with the prepared statement, then fills FTS and merges `shelf_counts` with two
   set-based statements over the new CID block, and recreates both triggers before
   commit. SQLite DDL is transactional, so rollback restores triggers; the write
   lock blocks concurrent inserts while they are absent. Search, shelf counters,
   undo, and post-import triggers are covered by `robust_test.go`.
5. **Lightweight health:** `GET /api/v1/health` reads `meta.schema_version` (O(1))
   instead of computing full `Stats`; `GET /api/v1/stats` remains the explicit
   stats endpoint.
6. **Opt-in scale probe** `TestFullSizeShopScale` (skipped by default;
   `INVC_SCALE_TEST=1 go test ./internal/store -run TestFullSizeShopScale -v
   -timeout 5m`, `INVC_SCALE_N` override) verifies bulk import, query shapes and
   conservative timing ceilings at 100k items.
7. **Atomic verified backups:** `Backup` writes `VACUUM INTO` to a hidden sibling
   temp file, runs `PRAGMA integrity_check` on it, then renames it into the final
   path; an existing destination is refused and failures remove the temp without
   ever publishing the final path. This closes the race where a backup watcher saw
   a half-written/unverified `invc-backup-*.db` (which surfaced as a scheduled
   backup test flake when cancellation raced verification).
8. **Storage decision unchanged:** stay on SQLite; this work makes a single-shop
   database comfortably handle 100k+ items without adding Postgres (ADR 0014).

## Measurements (100,000 generated items, Windows host)

| Operation | Before | After |
| --- | --- | --- |
| `BulkAdd` 100k items | 57.4s | 23.3–26.6s |
| `approx` live search (`10k`) | 5.0ms | 2.0ms |
| `approx` common term | 4.0ms | 3.2–4.0ms |
| `short 2char` approx | 2.0ms | 1.0ms |
| `list` default | 7.0ms | 7.0ms |
| `dept` list | 6.0ms | 4.5–5.0ms |
| `low` list | 3.4ms | 2.8–3.0ms |
| `sort name` | 5.7ms | 5.2–7.0ms |
| `sort qty` | 110.7ms | 5.0–8.0ms |
| `sort updated` | 110.4ms | 4.9–5.0ms |
| `scan bin` | 1.0ms | 0.5–1.0ms |
| `Stats` | 19.0ms | 13.0–16.3ms |
| `Log cid=42` | 3.0ms (5k log rows) | 0–0.6ms (indexed) |
| exact broad search matching all 100k | 671ms | 566–641ms (unchanged worst case) |
| concurrent `AdjustQty` | no errors, deferred upgrade risk | no errors, immediate queueing, exact final qty verified |

`TestFullSizeShopScale` was run with the final settings and passed all ceilings.

## Consequences

**Positive:** imports are ~2.2–2.5x faster; full-size sorted lists and log
filters are index lookups (10–20x faster for qty/updated sort); health polls are
O(1); readers/writers get snapshot-consistent pages and queued writes; existing
databases pick up indexes automatically; no new dependencies or API breakage.

**Negative / limits:** a 100k-row import still takes ~25s and holds the SQLite
write lock (other writers wait up to 30s; WAL readers continue); an exact search
matching all 100k rows still sorts/counts ~0.6s (live search uses `Approx` and
stays ~2–4ms); SQLite remains one writer, so multi-machine HA would need a
different backend; export/labels still page whole matching sets into memory;
HTTP bulk import stays capped at 64 MiB; scale verification above 100k was not
run in this session.

## Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass
  (including new bulk fast-path trigger/undo/search/shelf test, concurrent writer
  and reader test, lightweight health test).
- `INVC_SCALE_TEST=1 go test ./internal/store -run TestFullSizeShopScale -v
  -timeout 5m` passed with the measurements above.
- Cross-build 6 targets + `SHA256SUMS` for `v0.4.0`; live station restart and
  Playwright UI/keyboard/inspector/scan suites re-run.
