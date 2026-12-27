# Changelog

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
