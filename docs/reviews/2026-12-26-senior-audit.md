# Senior-developer audit — INVC v0.1.x

- **Date:** 2026-12-26
- **Auditor:** Senior software developer hat (agent review of current `main`)
- **Scope:** `cmd/invc`, `internal/store`, `internal/cli`, `internal/server`,
  `internal/remote`, `internal/update`, `internal/config`, docs and deploy
  templates. Read-only review followed by fixes for blocking/high findings.
- **Verdict:** Core architecture is sound and stays Go (ADR 0005). Two high
  correctness/security issues were found and fixed before release tagging v0.1.0
  remains valid for the initial feature set; this audit chunk ships as v0.1.1
  hardening.

## Findings

| # | Severity | Area | Finding | Resolution |
| --- | --- | --- | --- | --- |
| 1 | **High** | `store.BulkAdd` | CID block reservation used `MAX(cid)+1`, which reuses the highest deleted C-ID even though `AUTOINCREMENT`/`sqlite_sequence` forbids reuse. Violates the permanent-label invariant on the import path. | Reserve from `MAX(MAX(cid), sqlite_sequence.seq) + 1`. Regression test deletes highest CID, bulk-adds, asserts no reuse and post-undo `AddItem` stays above block. **Fixed** (`internal/store/sqlite.go`, `sqlite_test.go`). |
| 2 | **High** | Store boundary validation | `AddItem`/`UpdateItem`/`BulkUpdate` accepted invalid bins (negative/>9999), negative qty/min, empty names, non-string fields, fractional ints, and unknown columns when called outside CLI (direct API/remote patch). | Added `validateItem` on Add/BulkAdd; `normalizeItemPatch` (typed, range-checked, non-empty name, integral numbers, sorted output) used by UpdateItem and BulkUpdate; `validateProjectPatch`; `NextFreeBin` range check; `AddProject` non-blank. Tests cover rejected mutations leaving rows unchanged. **Fixed**. |
| 3 | **Medium** | Undo payloads | Deleting/merging lost `counted_at` on restored rows (insert omitted the column). | Delete and merge undo re-insert with original `counted_at`; regression test asserts preserved timestamp across both. **Fixed**. |
| 4 | **Medium** | Merge undo BOM | Undo restored only a lossy per-line mapping when a project referenced both merged items (survivor line was replaced instead of restoring exact before-state). | Snapshot both items' exact BOM rows (`mergeKeepBom`/`mergeDropBom`) before merge; undo deletes both CIDs' BOM rows and re-inserts exact originals. Legacy `mergeBom` payload path retained for older log rows. Test with two projects (both-items and drop-only) proves exact restore. **Fixed**. |
| 5 | **High** | Git auto-update | Dirty-tree check ran only when `HEAD != FETCH_HEAD`; retry path after a failed build could build from dirty/untracked edits. Remote/branch arguments could look like git options (`--upload-pack=...`). | Require clean `git status --porcelain` whenever merging **or** building; reject remote/branch starting `-` or containing whitespace. Tests cover dirty rebuild refusal (build callback not called) and option-like args. **Fixed**. |
| 6 | **Medium** | Config URL validation | Credential check compared `@` index to `IndexAny("/")`, which is `-1` when URL has no path, so `http://user:pass@host` was accepted. Weak host handling for `http://:8139`. | Rewrote with `net/url`: scheme/host/non-empty hostname, reject `u.User != nil`, query/fragment/whitespace, trim trailing slash. Table tests for valid/invalid URLs and config load/save/malformed file. **Fixed**. |
| 7 | **Low** | Startup update apply | Auto-apply exclusion for `serve`/`daemon`/`host`/`update` was case-sensitive while dispatch lowercases commands. | Compute lowercase first command and use it for exclusion and dispatch. **Fixed**. |
| 8 | **Low** | Test coverage | `internal/config` had no tests; many validation paths untested. | Added `config_test.go` and new store/update regression tests. **Fixed**. |

## Verified good (no change needed)

- SQL stays inside `internal/store`; `Store` interface implemented by SQLite and
  remote HTTP client; remote client rejects redirects and never falls back to a
  local DB on error.
- Every mutation runs in one transaction + log row with undo payload; unknown undo
  op errors hard.
- Schema/triggers/FTS5 and shelf counters behave under tests (CRUD, search
  normalization, section rename reindex, atomic build/partial/undo, bulk import
  undo, count log, backup opens).
- Server middleware order and checks: private-network guard (Tailscale v4/v6/LAN),
  constant-time token compare, require-key, same-origin write guard, CSP/security
  headers, no-store API, body caps, rate limiter mutex, update push always token
  gated with SHA-256 + candidate version check.
- Update staging: hash re-check at activation, `.old` backup, rollback on rename
  failure, service-manager `--exit-on-update`; real push/git smokes passed.
- Docs honesty: known limits explicit; ML scanning marked plan-only.

## Non-blocking follow-ups (tracked in `docs/BUILDPLAN.md`)

1. CSV formula-injection hardening for `export` (cells starting `= + - @`) while
   keeping round-trip behaviour documented.
2. Add a unit/integration test for `--exit-on-update` service-manager exit path.
3. Remote client response body size cap / clearer non-JSON error messages.
4. Windows service installer wrapper and Linux package guidance (deploy templates
   exist; one-command install not built).
5. ML Scan Identifier phases remain gated on owner approval.

## Verification for this audit chunk

- `gofmt -l .` empty
- `go vet ./...` clean
- `go test ./...` all packages pass (new tests in store, config, update)
- `scripts/build.ps1 -Version v0.1.1` cross-builds + checksums (to re-run if version bumped)
- Existing real-binary CLI/remote/update smokes remain the end-of-chunk app test.
