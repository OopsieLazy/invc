# Senior-developer review — INVC v0.1 initial build

- **Date:** 2026-12-26
- **Scope:** new command-first INVC repository branched from INV.OS; store CRUD
  preservation, CLI/REPL, scanning/labels, shared-store HTTP server + remote client,
  co-hosting base path, auto-update (git/push/inbox), docs/AGENTS/deepseek/skills,
  and the Ularis Tailscale desktop sync fix.
- **Verdict:** Approved for owner review; blocking findings fixed during the chunk.

## Findings and resolutions

| Area | Finding/risk | Resolution |
| --- | --- | --- |
| CRUD invariants | Copying INV.OS store could drop transaction/undo/ID guarantees. | Store tests cover take/edit/delete undo, same-CID restore, no ID reuse, operator filter, atomic build refusal/partial/undo, bulk import undo, count undo, merge undo, backup open. |
| Bin numbering | INV.OS port started free bins at `xx10`, leaving drawers 01–09 unused and contradicting "Dewey drawer 01–99" docs. | Fresh INVC `NextFreeBin` and import auto-file start at `base+1` (`1101`); tests assert. |
| SQL boundaries | Remote/CLI could accidentally touch SQLite directly. | `internal/remote` implements the same `store.Store`; only `internal/store` imports database/sql. Remote client rejects redirects and never falls back to a local DB on server error. |
| Remote mode test gap | Token test initially hit loopback exemption; would not have proven rejection. | Server test enables `RequireKey` for wrong-token case and asserts correct token still works. |
| Tailscale phone additions | Reported bug root cause: Ularis desktop `auto_sync` skipped server when local fingerprint unchanged; remote-only additions never pulled. | Removed `only_if_pending` gate from Ularis `run_sync`; added regression test creating a server-only task, asserting auto sync pulls it (cargo tests pass). INVC avoids replicas via shared store; test proves laptop command sees phone POST immediately. |
| Update push security | Endpoint installs binaries; tokenless/loopback bypass would be dangerous. | Update route requires configured token even from loopback (403 when unset, 401 when missing/wrong); SHA-256 header verified against streamed body; 128 MiB cap; candidate must answer `invc <version>` exact first line; staged only after checks; tests cover. |
| Candidate version check | Substring check could accept unrelated output containing short version strings. | Changed validation to exact first line `invc <version>`; tightened parser; docs updated. |
| Activation safety | Replacing a running exe on Windows can fail or lose the old binary. | Verified running-exe rename works on this Windows host; implementation copies new beside target, re-verifies hash, renames old to `.old`, rolls back on failure; real v1→v2 push smoke proved auto restart and health version flip. |
| Service-host restart | Default spawn-self can conflict with systemd cgroup killing spawned child when main exits; docs initially hand-waved. | Added `--exit-on-update` flag: serve exits 0 after activation so a service manager with `Restart=always` (template in `deploy/invc.service`) starts the new binary. Docs/known issues updated. |
| Co-hosting | Serving root routes or claiming unrelated paths would collide with other apps. | Configurable base path; handler accepts prefixed and stripped-prefix API forms, returns 404 for unrelated paths; tests assert `/other-app/...` 404; bind loopback default, 8139 port, fails on clash. |
| Security headers/CSRF | Scan page is HTML with inline JS; cross-site writes to inventory must be refused. | Strict CSP (`default-src 'none'`, inline style/script only, `connect-src 'self'`), nosniff/frame-deny/no-referrer, API no-store; same-origin Origin check for writes; tests for evil/null origin rejection and same/no-origin acceptance. |
| Public network guard | A station behind accidental port-forward should not answer public addresses. | Middleware refuses non-private IPs unless `--open-to-internet`; tests for 8.8.8.8 403, Tailscale v4/v6 and RFC1918 accepted with auth requirements, flag override verified. |
| Rate limiter concurrency | Initial map limiter was not synchronized -> data race under concurrent requests. | Added mutex around map/timestamps; tests and server race-free in normal use (go test). |
| Scan page JS bug | Port of camera code had a typo creating detector variable; would throw in camera path. | Fixed to `var det=new BarcodeDetector(...)`; page still self-contained, tests inspect content/CSP. |
| QR correctness | Go port of QR encoder could subtly diverge. | Ported verified V1-M mask-0 algorithm line-for-line; tests check 21×21 shape, finder pattern, separator/format set, payload cap, determinism; labels test checks SVG output. |
| Unused/broken serve stub | Early draft had leftover always-false store type check and malformed condition. | Removed during build; serve explicitly rejects remote store mode so it always owns local SQLite. |
| Data safety tests | `import`/`export`/`labels` could silently mis-handle CSV or HTML escaping. | CSV header/synonym import test with auto-bin; export re-read; labels HTML escaping via `html.EscapeString`; import failure aborts whole batch. |
| Docs honesty | README/MANUAL could claim ML scanning built or overstate sync fix. | ML is explicitly plan-only (`docs/scanning.md`, ADR 0004); Ularis fix verification clearly states Rust tests only, not physical phone; known issues lists every deliberate limit. |
| Ularis worktree hygiene | Ularis had unrelated pre-existing uncommitted owner changes (updater work etc.). | Only touched `sync.rs`/`lib.rs` sync paths and added a review note; `cargo fmt --all` produced no unrelated Rust diffs beyond those files (checked status/diff). Did not revert or commit owner's other changes. |

## Verification run (actual)

- INVC: `go vet ./...` clean; `go test ./...` all packages pass.
- INVC real binary: CLI smoke; serve/health/phone POST/remote CLI; v1→v2 push
  auto-update restart (health `v2`, old PID exited, new listener); real git
  remote-commit check → default `go build` → staged `git-<sha>` → apply → binary
  printed `invc git-<sha>`.
- Ularis: `cargo fmt --all -- --check` exit 0;
  `cargo test -p ularis-desktop --lib sync` 4 passed including remote-only pull test.

## Remaining honest gaps

See `docs/known-issues.md`: no ML implementation, no native app, no code signing,
no per-device keys/accounts, no offline remote queue, camera Safari/Firefox limits,
Ularis fix not physically phone-tested this session, `serve` auto-restart under
service managers requires the documented `--exit-on-update` flag.
