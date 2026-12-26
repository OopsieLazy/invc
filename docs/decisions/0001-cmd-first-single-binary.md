# ADR 0001 — Command-first single-binary architecture (branch-out from INV.OS)

- **Status:** Accepted / Implemented (2026-12-26)
- **Deciders:** Owner (branch-out request), Agent
- **Related:** `cmd/invc`, `internal/store`, `internal/cli`, `docs/ARCHITECTURE.md`

## Context

INV.OS is a Go binary that owns SQLite and serves an embedded single-file web UI
with a 3D/2D inventory graph, themes, and a terminal-look browser screen. The owner
asked to branch out from the graph program and return to a purely cmd-style tool,
"as small and streamlined as possible", no glitter, keeping git-style commands, the
same CRUD principles, scanning, and Dewey-like library organization.

## Decision

1. **Go binary `invc`; no web UI, graph, themes, or JS bundle.** Interface is plain
   subcommands (`invc add ...`) plus a line-oriented interactive prompt. Unknown
   first words are search, preserving the "typing is never punished" behaviour.
2. **Reuse the proven store contract, trimmed.** Copy INV.OS's SQLite schema and
   transaction/log/undo discipline into `internal/store`; drop photos, legacy HTML
   import, tidy/remap, and graph-specific reads (shared-parts kept for project
   completeness). `internal/store` stays the only SQL package.
3. **Invariants preserved:** one transaction + one undoable log entry per mutation;
   AUTOINCREMENT C-IDs never reused; 4-digit Dewey bins derive category; FTS5
   trigram search with µ/Ω normalization; trigger counters; atomic BOM build;
   `VACUUM INTO` backup.
4. **Bins auto-file from `xx01`** for fresh databases (drawer 01–99), matching the
   self-describing Dewey model; explicit `@bin` always wins.
5. **Data directory** defaults to OS config dir `invc/` (DB, config.json, update
   staging) with `INVC_DATA_DIR` override for tests/service accounts.

## Options considered

| Topic | Chosen | Alternative | Why not |
| --- | --- | --- | --- |
| UI | Pure CLI + REPL | Keep embedded web UI | Contradicts owner request; graph/JS is the bulk of INV.OS size |
| Language | Go (pure-Go SQLite) | Rust/Tauri | Existing store logic is Go; Tauri adds runtime/bundle weight |
| Store | Same `Store` interface + SQLite impl | Fresh schema from scratch | Preserves verified CRUD/undo invariants and SQLite tuning |
| TUI | Line-oriented REPL | Full-screen TUI framework | Extra dependency/complexity; no need for graph-like chrome |
| Scan page | Tiny self-contained HTML only | Full PWA/browser app | Phone camera needs a page; keep it one bare file, no framework |

## Consequences

**Positive:** tiny production surface; one binary; fast startup; easy to audit;
all CRUD invariants tested; no Node/Python/Rust runtime.

**Negative / limits:** no interactive full-screen navigation or mouse UI; no photos
or legacy import; scanning camera only via the minimal hosted page (and
BarcodeDetector support); users needing a visual dashboard stay on INV.OS.

## Verification

`go vet ./...`, `go test ./...` (store/cli/server/update), real binary smoke of all
core commands + REPL; see `docs/HANDOFF.md`.
