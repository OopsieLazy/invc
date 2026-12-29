# Review — full-size-shop backend hardening (v0.4.0)

- **Date:** 2026-12-29
- **Scope:** make the SQLite backend comfortable at full-shop inventory scale
  (100k+ items) without changing the Store contract or adding Postgres.
- **Decision record:** `docs/decisions/0016-full-size-shop-backend.md`

## What changed

| Area | Change | Evidence |
| --- | --- | --- |
| Bulk import | `BulkAdd` drops the two INSERT triggers inside its transaction, inserts rows, then bulk-fills FTS + merges shelf counters from the new CID block and recreates triggers before commit | 100k import 57.4s -> 23.3–26.6s; rollback trigger restoration, FTS search, shelf sums, undo and post-import add/edit/delete/undo tested in `robust_test.go` |
| List sorting | Added `(bin, name)` shelf-order, `qty`, and `updated_at` indexes via idempotent schema | 100k `sort qty` 110.7ms -> 5–8ms; `sort updated` 110.4ms -> 5ms |
| Log filters | Added `(cid, id DESC)`, `(operator COLLATE NOCASE, id DESC)` and countlog cid indexes | `Log cid=42` 0–0.6ms; operator lookup indexed |
| Reads | `Items`, `Log`, `Stats` use one explicit `BEGIN DEFERRED` read snapshot via `SQLite.view`; totals can't disagree with rows during concurrent writes | Existing tests + concurrent reader/writer test pass; `_txlock=immediate` stays for writes |
| Writers | DSN `_txlock=immediate`, `busy_timeout(30000)`, pool capped at 16 | 8 concurrent writers x 25 stock updates alongside readers: exact final qty 200, log 201 entries, zero errors |
| Health | `/api/v1/health` does one `meta` read instead of full `Stats` | New `TestHealthIsLightweight` wraps the Store and fails if health calls `Stats`; 100k `Stats` itself 13–16ms |
| Atomic backups | `Backup` writes to a hidden temp sibling, verifies `integrity_check`, then renames; refuses existing destination; cleans temp on failure | New `TestBackupPublishesOnlyVerifiedFile` (existing dest preserved, canceled backup leaves no final/temp file, good backup opens); scheduled backup test no longer races a partial file |
| Scale probe | Env-gated `TestFullSizeShopScale` (`INVC_SCALE_TEST=1`, `INVC_SCALE_N`) with 100k items and conservative ceilings | Ran with final code: passed; metrics recorded in ADR 0016 |

## Correctness / risk review

- **Trigger DDL in a transaction:** SQLite supports transactional
  `DROP/CREATE TRIGGER`; the `tx` helper starts an immediate transaction so no
  other writer can insert while triggers are absent, and a forced-failure test
  confirms rollback restores the trigger. `shelf_ai` was the only insert-time shelf
  trigger dropped; `shelf_au`/FTS update/delete triggers stay active. Set-based
  shelf merge only touches CIDs in the reserved import block.
- **`_txlock=immediate` vs reads:** `view` issues raw `BEGIN DEFERRED` on a pinned
  `*sql.Conn`; tests/probe confirm read-heavy operations and concurrent readers do
  not block or error. No transaction helper is nested inside `view`.
- **SQL safety:** new index/aggregate statements are static; all values remain
  parameters; no SQL leaks outside `internal/store`.
- **Schema upgrade:** new indexes are `CREATE INDEX IF NOT EXISTS`, applied by
  the existing schema exec on open; no data rewrite, no schema_version change
  required. Existing DBs remain readable and undo payloads unchanged.
- **Health semantics:** still returns 503 if the store is unreadable (meta query
  fails); `/api/v1/stats` remains for full totals. Health no longer exercises
  aggregate tables; the scheduler/backup loop already reports its own failures.

## Honest limits

- 100k import still holds the write lock ~25s; other writers queue up to 30s,
  readers continue in WAL. 1M-item scale was not tested.
- Exact broad search matching all 100k rows remains ~0.6s (live search uses
  approximate cap, 2–4ms); sort qty/updated fixed.
- Export/labels still page all matching rows into memory; HTTP bulk import stays
  capped at 64 MiB; SQLite remains single-writer (no HA/replication).

## Verification gate

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass.
- `INVC_SCALE_TEST=1 go test ./internal/store -run TestFullSizeShopScale -v
  -timeout 5m` PASS (100k items; metrics in ADR 0016).
- Cross-build `scripts/build.ps1 -Version v0.4.0` 6 targets + `SHA256SUMS`;
  root `invc.exe` v0.4.0; live station restart + Playwright UI/keyboard/inspector/
  scan suites pass; dev.db back to C-001 qty 50, C-002 qty 2.
