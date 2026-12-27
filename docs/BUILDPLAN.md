# INVC build plan

This is the working build plan derived from the roadmap and the 2026-12-26 senior
audit. `docs/roadmap.md` records owner-approved milestones;
this file records the ordered engineering phases, acceptance gates, effort and
dependencies so another agent can pick up without chat history.

**Current release line:** v0.1.x (Go, command-first, single binary, SQLite).
**Language decision:** stay Go (ADR 0005); ML helper may be Python/Rust only with a
future ADR.

## Where we are now (updated 2026-12-26 · v0.1.4)

| Phase | Status | Notes |
| --- | --- | --- |
| 0 — Baseline | **Done** (v0.1.0) | CLI/store/server/updates/scanning/docs/skills |
| 1 — Audit hardening | **Done** (v0.1.1) | CID reuse, validation, undo fidelity, git updater safety, URL validation |
| 2 — Polish/hardening | **Done** (v0.1.2) | CSV formula guard, remote client caps/errors, exit-on-update coverage, backups, item labels, API docs |
| 2.5 — Station app | **Done** (v0.1.3) | `invc station` owns DB + in-process server; full-screen terminal TUI, Linux launcher, updater restart |
| 2.6 — Command window frontend | **Done** (v0.1.4) | Embedded single-file cmd UI (`/` + `/app`), Chromium/Edge app-mode `INVC` window like original INV.OS, `/api/v1/command` runs CLI dispatcher, history/tab/token key bar, TUI kept as `--tui` |
| 3 — ML Scan Identifier | **Gated** | Owner approval required; plan only in `docs/scanning.md` |
| 4 — Packaging/deploy | **Next up** | Windows service wrapper, Linux install helper, CI cross-build workflow; signing blocked on owner certificate |

Full narrative roadmap: `docs/roadmap.md`.

## Phase 0 — Baseline (done, v0.1.0)

- [x] Command-first Go CLI + REPL; git-style commands; plain text output.
- [x] SQLite store with INV.OS CRUD invariants (transaction + log/undo, permanent
      C-IDs, Dewey bins, FTS trigram search, shelf counters, atomic build, bulk
      import undo, backup).
- [x] Projects/BOM, count log, attribution (`who`), doctor/merge, CSV import/export.
- [x] QR labels + `scan` CLI/stdin actions + bare hosted `/scan` phone page.
      ML Scan Identifier plan documented only (`docs/scanning.md`).
- [x] `serve` co-hosting with base path, token, private-network guard, CSP/security
      headers; `remote.Store` shared-store client (no local replica).
- [x] Auto-update: git fetch/ff-only/rebuild, authenticated push with SHA-256 +
      version validation, inbox manifests; atomic activation/restart; real v1→v2
      push and real git update smokes.
- [x] Docs + AGENTS/deepseek + ADRs 0001–0005 + skills + annotated tag `v0.1.0`.
- [x] Tailscale iPhone additions bug root-caused/fixed in Ularis desktop sync
      (`eaffd7d`).

## Phase 1 — Audit hardening (done, v0.1.1)

Acceptance: every high/medium audit finding fixed with regression tests; full gate
green; no API/CLI breakage.

- [x] **P1.1 CID reuse fix** in `BulkAdd` (reserve from `sqlite_sequence` too) +
      regression test (Effort S, Critical invariant).
- [x] **P1.2 Store-boundary validation**: item/project patches typed and range
      checked, invalid bins/quantities/names rejected before SQL; tests (Effort M).
- [x] **P1.3 Undo fidelity**: restore `counted_at` on delete/merge undo; exact BOM
      snapshot/restore on merge undo with legacy payload fallback; tests (Effort M).
- [x] **P1.4 Git updater safety**: clean-tree check before merge *or* rebuild;
      reject option-like remote/branch args; tests (Effort S).
- [x] **P1.5 URL validation**: `net/url` based server-URL checks (credentials,
      empty host, whitespace, query/fragment); config tests (Effort S).
- [x] **P1.6 Startup apply case-insensitivity** for serve aliases; audit note.
- [x] **P1.7 `internal/config` tests**.

## Phase 2 — Polish and hardening next (v0.1.x, next up)

Ordered by risk-reduction per hour; no new runtime dependencies.

- [x] **P2.1 CSV export formula-injection guard**: text cells beginning with
      `= + - @` (or tab/CR) are prefixed with `'`; a literal leading apostrophe is
      doubled; import reverses the guard losslessly. Round-trip/security test.
      (Security)
- [x] **P2.2 Remote client hardening**: response body cap (64 MiB), consistent JSON
      error surfacing including build paths, redirects still refused, tests with
      httptest. (Remote)
- [x] **P2.3 Service-manager update behaviour**: `parseServeOptions` option tests
      (exit-on-update, token/loopback/lan rules) plus real two-version smoke:
      `serve --exit-on-update` activated v2, exited, closed the listener, left no
      pending folder, and on-disk binary reported v2 (service manager owns restart).
- [x] **P2.4 Backup ergonomics**: `backup` with no argument writes a timestamped
      copy beside the database; `SQLite.Backup` runs `PRAGMA integrity_check` on
      the copy and removes a failed copy; tests cover default path + open/rows.
- [x] **P2.5 C-ID item label sheet**: `labels --items [scope] [-o file]` prints
      per-item labels with `C-###` QR payloads (scan action already resolves C-IDs);
      QR test includes C-001/C-1234.
- [x] **P2.6 API reference doc**: `docs/api.md` with route tables, headers, auth,
      curl examples, update push contract, scan-page endpoints.

## Phase 2.5 — Full-screen station application (done, v0.1.3)

Acceptance: `invc station` runs the real server and database in-process, renders
a full-screen command-line UI on a terminal (Linux fullscreen launcher), keeps the
phone `/scan`/API reachable, supports auto-update restart, and passes tests/app run.

- [x] **P2.5.1 Shared local server runtime**: extracted `startLocalServer` from
      `serve` for HTTP + auth/base-path/TLS/update wiring; both `serve` and
      `station` use it (no duplicated security/update setup).
- [x] **P2.5.2 Station TUI**: alternate-screen fullscreen app with status header
      (version, counts, server URL, DB), wrapping scrollback, `invc> ` prompt,
      hint line; all normal commands execute in-process; `clear`, `exit`/Ctrl+C;
      nested `serve`/`station` refused; non-TTY plain fallback for scripts.
- [x] **P2.5.3 Terminal sizing**: Linux ioctl + Windows console size via the
      already-transitive `golang.org/x/sys`; fallback env/80×24 on other targets;
      cross-build verified.
- [x] **P2.5.4 Linux fullscreen launch**: `scripts/invc-station.sh` (TTY direct or
      fullscreen kitty/alacritty/foot/gnome-terminal/xfce4-terminal/xterm) and
      `deploy/invc-station.desktop`; docs/ADR 0006.
- [x] **P2.5.5 Auto-update in station**: same verified stage/activate/restart flow
      as `serve`, terminal restored before spawn/exit; station parser tests.
- [x] **P2.5.6 Tests + live run**: unit tests for local server health/scan page,
      non-interactive station command persistence, frame rendering/wrapping;
      live station process verified with health endpoint and `/scan` frontend test.

## Phase 2.6 — Embedded command window frontend (done, v0.1.4)

Acceptance: station opens its own dedicated command window like original INV.OS,
with a clean cmd-style UI, full command language, and no Qt/CGO/runtime dependency.

- [x] **P2.6.1 Embedded single-file UI** `internal/server/app.html`: dark cmd
      palette, header stats, structured command blocks, welcome/scan link, fixed
      prompt, ↑/↓ history, Tab completion, clear, key/token bar, accessible log.
- [x] **P2.6.2 Command bridge**: `POST /api/v1/command` -> `App.ExecuteCommand`
      (mutex-serialized, captured output, request ctx attribution, nested server
      commands refused) returning `{ok,output,error,stats}` so JS has no duplicate
      CLI logic. `/` and `/app` serve UI; `/info` keeps plain text.
- [x] **P2.6.3 Window launcher** `window.go` ported from original INV.OS
      `cmd/invos/window.go`: Chromium/Edge/Chrome `--app=` with profile dir,
      fullscreen arg, default-browser fallback; station default opens window,
      `--fullscreen` alias kiosk/fullscreen, `--tui` keeps terminal UI,
      `--no-window` headless serve.
- [x] **P2.6.4 Linux launcher** simplified to `invc station --fullscreen`.
- [x] **P2.6.5 Tests + live app** server/CLI tests; real Edge window title `INVC`
      via live station; Playwright app UI test (all PASS) + `/scan` test against
      same station; dev.db restored.

## Phase 3 — ML Scan Identifier (gated; owner approval required)

Follow `docs/scanning.md`; no model/runtime in the core binary. Each phase exits
with an ADR and metrics before the next starts.

- [ ] **P3.0 Data/eval harness** (local consented calibration images, metrics for
      top-1/top-5/unknown/latency/size). Effort M, no product dependency.
- [ ] **P3.1 Deterministic improvements**: OCR/text part-number extraction into
      existing search; more label payloads; lighting hints. Effort M.
- [ ] **P3.2 Optional local embedding helper** (Rust or Python helper process under
      `identify` adapter contract; opt-in, no telemetry, human-confirmed actions).
      Effort L; needs ADR for dependency/runtime.
- [ ] **P3.3 On-device small classifier** / user-trained variant if metrics justify.
      Effort L.

## Phase 4 — Packaging, deployment, release (owner ops + wrap-up)

- [ ] **P4.1 Windows service wrapper/installer script** (NSSM/Task Scheduler or
      native service) using `deploy/invc.service` as behavior reference. Effort M.
- [ ] **P4.2 Linux package/install helper** (binary + systemd user unit + env file;
      optional `.deb`/tarball). Effort M.
- [ ] **P4.3 CI workflow** (GitHub Actions or local script): gofmt/vet/test, cross
      build, checksum artifact, annotated tag release on verified main. Effort M.
- [ ] **P4.4 Signed Windows binaries** (owner certificate purchase; build script
      already prints unsigned). Effort external; blocked on owner.
- [ ] **P4.5 Register/update `INVC_SOURCE_URL`** and publish repository release per
      AGPL §13 when the owner chooses a hosting target.

## Release gates (every version)

1. `gofmt -l .` empty.
2. `go vet ./...` clean.
3. `go test ./...` all pass.
4. `scripts/build.ps1 -Version vX.Y.Z` or `scripts/build.sh vX.Y.Z` cross-builds +
   `SHA256SUMS`.
5. Real binary smoke: CLI workflow, serve/phone/remote visibility, and if
   update/activation touched, push v1→v2 restart proof.
6. `CHANGELOG.md`, `docs/HANDOFF.md`, `docs/known-issues.md` (and ADR if decision)
   updated honestly; annotated SemVer tag on verified `main`.

## Non-goals (do not pull into this plan without a new owner decision)

- Node graph/3D UI, web dashboard, themes, browser PWA product.
- Accounts/permissions beyond shared-token door lock and free `who` attribution.
- Offline multi-master replica merge (shared store is deliberate).
- ERP purchasing/accounting/shipping, lot/serial/expiry tracking.
- Rewriting the core in Rust/Python (ADR 0005 unless superseded).
