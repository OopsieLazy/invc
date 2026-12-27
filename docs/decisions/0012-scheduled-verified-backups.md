# ADR 0012 — Built-in scheduled verified backups for serve/station

- **Status:** Accepted / Implemented (2026-12-26, v0.1.8)
- **Deciders:** Owner ("Continue with roadmap"; deferred roadmap item: scheduled
  backups), Agent
- **Related:** `internal/cli/backup.go`, `internal/cli/serve.go`, `docs/hosting.md`

## Context

`invc backup [file]` existed as a manual verified `VACUUM INTO` copy, but the
roadmap deferred item noted users had to wire OS cron/systemd timers themselves.
The station/server process owns the SQLite database and already runs background
loops for updates; adding opt-in scheduled backups keeps operations inside the
single binary.

## Decision

1. **Opt-in flags on `serve` and `station`** (station passes serve options):
   - `--backup-dir <dir>` enables scheduled backups (off by default)
   - `--backup-interval <duration>` default `24h` (minimum `1s` for tests)
   - `--backup-keep <n>` default `7` (1–365)
2. **One backup at startup + every interval** using existing `Store.Backup`
   (`VACUUM INTO` + `PRAGMA integrity_check` verification; failed copy removed).
   Files are named `invc-backup-YYYYMMDD-HHMMSS.db` in UTC, with `-1`, `-2` suffix
   on same-second collision.
3. **Pruning is scoped:** only files matching `invc-backup-*.db` in the configured
   dir are candidates, sorted oldest-first by modtime then name; newest `keep` are
   retained. Manual or unrelated files are never touched.
4. **Lifecycle:** the backup loop starts inside `localServer` (shared by `serve`
   and `station`) and is cancelled on shutdown. Errors log via `slog` to stderr and
   never fail startup/requests.
5. Docs: `MANUAL.md`, `docs/hosting.md`, roadmap/BUILDPLAN status.

## Options considered

| Option | Chosen | Alternative | Why not |
| --- | --- | --- | --- |
| Scheduling | In-process timer in serve/station | External cron/systemd timer | Single binary owners already run the server; easiest setup, no extra units |
| Verification | Reuse `Store.Backup` integrity check | Copy file/raw SQLite backup | `VACUUM INTO` + integrity check is already safe while in use |
| Pruning | Only `invc-backup-*.db`, keep newest N by modtime | Delete all `.db` in dir | Never risk deleting manual backups/unrelated DBs |
| Defaults | Off unless `--backup-dir` set; 24h / keep 7 | Always on in data dir | No surprise files; explicit opt-in like the rest of server flags |

## Consequences

**Positive:** automatic daily-style backups with retention built into `invc serve`
and `invc station --no-window`/window too; verified copies; preserves manual files.

**Negative / limits:** process must be running; no off-machine sync; local disk
only; not encrypted; unit is duration, not wall-clock cron time.

## Verification

`internal/cli/backup_test.go`: loop creates a verified backup with the item,
unrelated `manual.db` preserved, pruning keeps newest N scheduled files, same-second
name collision suffix; `serve_test.go` parses/validates new flags; full `go test`
passes.
