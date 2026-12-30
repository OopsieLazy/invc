# INVC build plan

This is the working build plan derived from the roadmap and the 2026-12-26 senior
audit. `docs/roadmap.md` records owner-approved milestones;
this file records the ordered engineering phases, acceptance gates, effort and
dependencies so another agent can pick up without chat history.

**Current release line:** v0.10.x (Go, command-first, single binary, SQLite).
**Language decision:** stay Go (ADR 0005); ML helper may be Python/Rust only with a
future ADR.

## Where we are now (updated 2026-12-29 · v0.10.0)

| Phase | Status | Notes |
| --- | --- | --- |
| 0 — Baseline | **Done** (v0.1.0) | CLI/store/server/updates/scanning/docs/skills |
| 1 — Audit hardening | **Done** (v0.1.1) | CID reuse, validation, undo fidelity, git updater safety, URL validation |
| 2 — Polish/hardening | **Done** (v0.1.2) | CSV formula guard, remote client caps/errors, exit-on-update coverage, backups, item labels, API docs |
| 2.5 — Station app | **Done** (v0.1.3) | `invc station` owns DB + in-process server; terminal TUI, Linux launcher, updater restart |
| 2.6 — Command window | **Done** (v0.1.4) | Embedded UI (`/` + `/app`) in Chromium/Edge app-mode `INVC` window; CLI bridge |
| 2.7 — Original shell UI | **Done** (v0.1.5) | Original INV.OS terminal-shell behaviours (home index, live search, `/` palette, ghost, block cursor, clickable rows, prompt-in-flow) |
| 2.8 — Black cmd palette | **Done** (v0.1.6) | No blue; pure `#000000` cmd background, square corners, crisp monospace, hidden cursor while typing; screenshot/ADR 0009 |
| 2.9 — Streamlined chrome | **Done** (v0.1.7) | Removed top stats banner and home intro/scan lines; no middle-dot separators; home starts at DEPARTMENTS; ADR 0010 |
| 2.10 — Keyboard list nav + scheduled backups | **Done** (v0.1.8) | Arrow-key row selection + Enter/Space activation + PageUp/PageDown scroll in window; `--backup-dir/--backup-interval/--backup-keep` verified scheduled backups; ADR 0011/0012 |
| 2.11 — Linux terminal window chrome | **Done** (v0.1.9) | GNOME-style dark titlebar (icon, invc, version, key, decorative min/max/close) + 13px black terminal pane; default 1024×640 window; ADR 0013 (titlebar later superseded by ADR 0014) |
| 2.12 — Fullscreen UX + codebase audit trim | **Done** (v0.2.0) | Real fullscreen hides OS bar; Esc returns to normal 1024×640 window via station window endpoint/F11; fake titlebar/controls removed; unused galaxy/bulk-update code trimmed; middle dots removed from CLI/scan output; stripped `/app` `/info` routing fixed; ADR 0014 |
| 2.13 — Taste-guided item inspector | **Done** (v0.3.0) | Quiet 310px item rail on wide screens: selection preview, pinned info, grouped location/stock/fields/recent activity, take 1/stock 1/count/edit actions, close; hidden <=900px; pure black terminal identity kept; ADR 0015 |
| 2.14 — Full-size-shop backend hardening | **Done** (v0.4.0) | Transactional bulk-import trigger fast path, sort/log/count indexes, 30s busy timeout + immediate write tx + capped pool, read snapshots for Items/Log/Stats, lightweight health, opt-in 100k scale probe; ADR 0016 |
| 2.15 — `/fullscreen` command + release archives | **Done** (v0.5.0) | Palette/prompt `/fullscreen` enters fullscreen via window endpoint (Esc returns); build scripts emit 6 binaries + 6 zip/tar.gz archives with docs/LICENSE + 12-entry SHA256SUMS; roadmap installer status corrected; ADR 0017 |
| 2.16 — `look` + `check` word-friendly commands | **Done** (v0.6.0) | Owner-requested; `look` context viewer (map/item/bin/scope/search/scan code; examine/inspect/x); `check` audit + optional count (verify), indexed per-item count history via `CountLogFor` + HTTP route; palette/help/docs/tests; ADR 0018 |
| 5 — Listing robustness & department navigation | **In progress** (v0.7.0) | Department click swaps to department view with 100-row pages + `more` row; keyset cursor (`Cursor`/`NextCursor`), stable `(bin,name,cid)` index/order, `count=0` skip-count, cursor-aware `allItems`; ADR 0019. Next candidates: SQL `Bins` aggregate, streaming export/labels, page-size setting/response gzip |
| 6 – Fallout department table + bibliography photos | **In progress** (v0.9.4) | v0.8.0: department table + ITEM BIBLIOGRAPHY HUD photo upload/remove + undoable DB photos/API/CLI `photo`; v0.9.0: centered banner/pieces, demo-parts fixture, `settings` tokens/menu + `/vim`/`/nano` editor, classic scrollbar; v0.9.1: single native OS bar (no in-page duplicate), clean grid lines (green header line + 2px white C-ID/BIN divider), `name@name>` prompt template; v0.9.3 fullscreen toggle/windowed/exit/Ctrl+C close; v0.9.4 Linux installer data-dir/launcher fixes + bundle; ADR 0020/0021/0022/0023/0024/0025 |
| 3 — ML Scan Identifier | **Gated** | Owner approval required; plan only in `docs/scanning.md` |
| 4 — Packaging/deploy | **In progress** | Done: CI workflow, Linux/Windows install helpers, Windows Task Scheduler service wrapper. Remaining: native Windows service binary, signing (blocked), GitHub release publish |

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

## Phase 2.7 — Foot-minimal terminal UI refresh (done, v0.1.5)

Acceptance: station app window looks/acts like original INV.OS terminal shell in a
minimal foot-like flat style; live search/menu/ghost/home all work; no external
assets; responsive; cache-safe HTML.

- [x] **P2.7.1 Original shell layout**: `#bar`, `#term` (`#out`, `#live`,
      `#promptrow` with `#ps1 ›`, `#idle` block cursor, `#ghost`, `#cmd`) — prompt
      in flow with `margin-top:auto`.
- [x] **P2.7.2 Home department index + COMMANDS row** loaded from depts/stats.
- [x] **P2.7.3 Live item search** (debounced `/api/v1/items`, selectable/clickable
      rows, ArrowDown/Enter info), **`/` command palette** (filter/fill/run).
- [x] **P2.7.4 Original interactions**: ghost examples, block cursor, clickable
      C-ID rows, line classes, history, Tab completion, Ctrl+L/U/W/A/E, Esc.
- [x] **P2.7.5 Foot-minimal styling**: flat solarized-dark palette, no
      glow/gradient/shadow/cards, compact bar, thin scrollbar, mobile wrap, 16 px
      mobile input. `Cache-Control: no-store` on app/scan HTML.
- [x] **P2.7.6 Tests + screenshot**: Playwright full UI pass; doc screenshot
      `docs/assets/app-window.png`.

## Phase 2.8 — Streamlined chrome (done, v0.1.7)

- [x] Remove title-bar stats banner (`#stats`, CSS, JS, stats fetching)
- [x] Remove home intro lines (`type to search…`, `phone scanner…`) and duplicate
      title; home starts with `DEPARTMENTS`
- [x] Remove middle-dot separators from all visible window text/hints
- [x] Playwright verification + refreshed screenshot/ADR 0010/review

## Phase 2.9 — Keyboard list navigation + scheduled backups (done, v0.1.8)

- [x] Arrow-key selection across home departments, COMMANDS row, command output
      lists; `.sel` inverse; selected row scrolls into view; batch-scoped to the
      latest command; typing/Esc clears selection.
- [x] Enter/Space activates selected row (Space still types when nothing selected);
      live search/menu rows accept Space; PageUp/PageDown scroll terminal.
- [x] Tests: `backup_test.go` loop/verify/prune/collision; `serve_test.go` flags;
      Playwright keyboard test all pass.
- [x] Opt-in scheduled verified backups on `serve`/`station` (`--backup-dir`,
      `--backup-interval`, `--backup-keep`) using `Store.Backup`; prune only
      `invc-backup-*.db`; docs.
- [x] ADR 0011/0012 + review + refreshed screenshot.

## Phase 2.10 — Linux terminal window chrome (done, v0.1.9)

- [x] GNOME/Adwaita-style 34px titlebar (app icon >_, invc, version, key button,
      three circular decorative min/max/close glyphs), flat dark #2f3033
- [x] Terminal pane sizing for terminal window: 13px/1.38 mono, tighter padding,
      1.38em lines, inset outline; narrow breakpoint 32px bar/20px controls/16px input
- [x] Default Chromium app window 1024×640 (fullscreen unchanged); test updated
- [x] Playwright titlebar/sizing + existing UI/keyboard suites all pass; refreshed
      screenshot; ADR 0013 + review

## Phase 2.12 — Fullscreen UX + codebase audit trim (done, v0.2.0)

- [x] Remove the in-page Linux-style titlebar and decorative min/max/close glyphs;
      terminal pane fills the window; `key` command opens the token bar; default
      window remains 1024×640.
- [x] `--fullscreen` passes `--start-fullscreen` + `--window-size=1024,640` (covers
      screen, hides OS bar). Esc clears selection/menu/input first, then calls
      `POST /api/v1/window/fullscreen {fullscreen:false}`; station switches its
      Chromium/Edge window with native F11 (Windows verified end-to-end; Linux
      `xdotool`, macOS System Events best effort; native F11/Ctrl+Cmd+F fallback).
- [x] Audit trim: removed unused `SharedParts`/`/shared-parts` and
      `BulkUpdate`/`ItemPatch`/`/items/bulk-update`, unused `App.UpdatedExe`,
      placeholder `var _`, stale comments; replaced remaining middle dots in CLI
      and scan-page output; fixed stripped-prefix `/app` and `/info` routing;
      corrected station stop message.
- [x] Documented why single-shop INVC stays on SQLite/does not need Postgres
      (`docs/ARCHITECTURE.md`); `Store` seam keeps optional Postgres for future SaaS.
- [x] Unit tests (window endpoint, stripped paths, window args), real fullscreen/Esc
      e2e, Playwright UI/keyboard/scan suites, refreshed screenshot, ADR 0014 +
      review, docs/changelog, cross-build 6 targets.

## Phase 2.13 — Taste-guided item inspector (done, v0.3.0)

- [x] Preserve v0.2.0 UI baseline at tag `v0.2.0` and branch `ui-baseline-v0.2.0`.
- [x] Add 310px inspector rail beside terminal (hidden <=900px) with task-first
      layout from `design-taste-frontend`: item name/C-ID, bin + dept/section,
      stock + minimum/low/out state, value/package/part/supplier/source/link/notes,
      recent activity, timestamps; pure black mono palette, no cards/badges/
      shadows/rounded/uppercase labels/middle dots/blue.
- [x] Selection preview (scrollback list + live search) via existing
      `items/{cid}`/`log`/`sections` endpoints; pin on row click/`info`/action;
      close button; `clear` closes; Esc layer order unchanged.
- [x] Actions `take 1`/`stock 1` run CLI command + refresh panel; `count`/`edit`
      fill prompt; real buttons with aria-labels; 44px coarse pointer height.
- [x] Server HTML test, Playwright inspector test, existing keyboard/scan suites,
      refreshed screenshot, ADR 0015 + review, docs/changelog, cross-build 6 targets.

## Phase 2.14 — Full-size-shop backend hardening (done, v0.4.0)

- [x] Add idempotent schema indexes for shelf order `(bin,name)`, `qty`,
  `updated_at`, log `(cid,id)`, log `(operator NOCASE,id)`, countlog `(cid,ts)`.
- [x] `BulkAdd` transactional bulk fast path: drop INSERT triggers inside tx,
  insert rows, set-based FTS insert + shelf counter merge over CID block, recreate
  triggers before commit (DDL rollback safe); ~2.2-2.5x faster at 100k.
- [x] DSN hardening: `busy_timeout(30000)`, `_txlock=immediate`, pool cap 16;
  read snapshots (`view` with raw `BEGIN DEFERRED`) for `Items`/`Log`/`Stats`.
- [x] Lightweight `/api/v1/health` (meta lookup; no full Stats aggregate).
- [x] Tests: bulk fast-path trigger/search/shelf/undo/rollback, concurrent
  writers+readers exact qty, lightweight health, opt-in 100k scale probe.
- [x] ADR 0016 + review; architecture/development/known-issues/docs/changelog;
  cross-build 6 targets; live station + Playwright suites.

## Phase 2.15 — `/fullscreen` command + release archives (done, v0.5.0)

- [x] Add `fullscreen` palette command (`enter fullscreen (Esc returns to window)`)
      and intercept in the window UI before `/api/v1/command`; typing
      `/fullscreen`, clicking the palette row, or plain `fullscreen` calls
      `POST /api/v1/window/fullscreen {fullscreen:true}`; Esc still exits via
      native F11. Server HTML test + Playwright tests.
- [x] `scripts/build.ps1` emits 6 binaries + 6 `.zip` archives; `scripts/build.sh`
      emits 6 binaries + 6 `.tar.gz` archives, each with binary + README/LICENSE/
      MANUAL; current-version sorted `SHA256SUMS` (12 entries).
- [x] Verify extracted Windows archive runs v0.5.0 and all checksums match;
      `sh -n scripts/build.sh` clean.
- [x] Roadmap/BUILDPLAN docs honesty: packaged archives done, install helpers
      marked shipped, signing/GitHub release/native Windows service still pending;
      ADR 0017 + review.

## Phase 2.16 — `look` + `check` word-friendly commands (done, v0.6.0)

- [x] Clarify owner semantics before coding: look = context viewer; check =
  audit + optional count; phrasing kept close to existing cmd/foot grammar.
- [x] `look`/`examine`/`inspect`/`x`: map (`look`/around/about/map), info for
  C-ID/`look at`, bin contents for 4-digit bin/`in bin|drawer`, department/section
  list for 1/2-digit scope/`shelf`, search for text/`for`/`up`, scan resolution
  for `look up INV:...`; optional articles/locator nouns before real refs.
- [x] `check`/`verify`: read-only audit (bin/labels, stock/min/ok|LOW, counted,
  up to 5 recent count entries with expected/actual/delta); `check [on] <ref>
  <actual>` records count via same RecordCount/undo path; unique name resolution
  with ambiguity candidates; `check`/`low`/`all` low list; `check health`.
- [x] `Store.CountLogFor` (indexed SQLite query), remote client method, HTTP
  `GET /api/v1/items/{cid}/countlog?limit=20`; docs/api.
- [x] Station palette entries/COMMAND_WORDS/ghost examples, CLI help,
  README/MANUAL, ADR 0018 + review, roadmap/BUILDPLAN/HANDOFF/CHANGELOG.
- [x] Unit tests (local + remote), Playwright look/check + existing UI suites,
  cross-build 6 binaries + 6 release archives v0.6.0.

## Phase 5 — Listing robustness & department navigation (v0.7.0 slice done)

Owner direction (2026-12-29): start a new phase; native Windows service and code
signing come later ("as long as it works does not need to have native or cert").
Focus: make department/list navigation a real swap and backend listing robust at
full-shop size.

- [x] **P5.1 Department drill-in swap:** home dept click/Enter/Space calls
  `openDepartment`; fetches `items?dept=N&sort=bin&limit=100`; swaps output with
  back row (`‹ DEPARTMENTS` / Backspace), header/counts, item rows, `more` row;
  no `list N` echo; row click/selection/inspector preview preserved.
- [x] **P5.2 Cursor list paging backend:** stable shelf order `(bin, name
  COLLATE NOCASE, cid)` + index `idx_items_bin_name_cid`; `ItemQuery.Cursor`,
  `Page.NextCursor`; keyset condition `(bin,name,cid) > (?,?,?)`; limit+1
  detection; cursor excluded from total count; server/remote/docs.
- [x] **P5.3 Skip count on continuation:** `ItemQuery.SkipCount` / HTTP
  `count=0`; UI `more` uses it; total from first page.
- [x] **P5.4 Cursor-aware allItems:** labels/export/bins/doctor follow NextCursor
  with SkipCount (offset fallback for non-shelf sorts).
- [ ] **P5.5 Optional next backend listing items (only if dataset needs):**
  SQL aggregate `Store.Bins`, streaming export/labels, configurable page size,
  response gzip.
- [x] Tests: `TestItemCursorPagingIsStable`; seeded 155-item dept Playwright
  swap/paging/back/Backspace; existing suites; ADR 0019 + review; cross-build
  v0.7.0 (6 binaries + 6 release zips + SHA256SUMS).

## Phase 6 – Fallout department table + item bibliography photos (v0.9.0 refinement done)

Owner direction (2026-12-29): department drill-in should read as a Fallout-like
computer layout of cmd with distinct headers for bins/categories/qty/type; restore
the original INVOS item bibliography popup with description/name/etc and a stored
component image in the same cmd style (node graph definitely excluded).

- [x] **P6.1 Department table:** green letter-spaced header row `C-ID BIN CATEGORY
  TYPE QTY MIN VALUE STATE NAME`; CSS grid rows with section category, package
  type, value, LOW state/colors; clickable/selectable/inspector preview; mobile
  <=760px collapses secondary columns.
- [x] **P6.2 Bibliography panel:** inspector becomes `ITEM BIBLIOGRAPHY` with HUD
  corner-bracket frame, stored component image/placeholder, add/replace/remove
  image buttons, description label, fields, stock, recent activity, timestamps,
  actions; browser canvas downscale 640px JPEG q0.72; CSP unchanged (data URLs).
- [x] **P6.3 Photo backend + CLI/API:** `photos` table (no FK cascade so undo
  preserves item+photo); `Store.SetPhoto/Photo/DeletePhoto/PhotoIDs`; jpeg/png/
  webp/gif only, 8 MiB cap; transactional log/undo `photo.set`/`photo.del` with
  prior/removed bytes; routes `GET /api/v1/photos`, `GET/PUT/DELETE
  /api/v1/items/{cid}/photo`; remote client; CLI `photo <C-ID> [file|rm]`;
  palette/help.
- [x] **P6.4 INVOS style audit:** implemented terminal table headers/green
  accents/HUD photo frame/bibliography card + stored image; deliberately omitted
  node graph, glow/scanlines/themes/PWA/legacy import wizard.
- [x] Tests: `TestPhotoAttachReplaceRemoveUndo`, remote photo flow, server HTML
  assertions; Playwright biblio/table test + existing suites; ADR 0020 + review;
  cross-build v0.8.0 6 binaries + 6 zips + 12-entry SHA256SUMS.
- [x] **P6.6 Department grid polish + dummy data:** centered banner (`DEPARTMENT
  n`, large name, `N items | M pieces`); shared-font grid tracks (header 11px
  spans/13px grid; the 1px grey cell borders added in v0.9.0 were removed in
  v0.9.1 in favor of the green line + white C-ID/BIN divider) so headers align
  with rows; wider category and STATE columns; `scripts/demo-parts.csv` (72
  parts, tracked) imported into `dev.db` as one undoable step preserving
  C-001/C-002.
- [x] **P6.7 Classic scrollbar + single OS bar (v0.9.1 corrected):** classic 16px
  scrollbar via CSS vars; the native Chromium/Edge app window bar is the only OS
  titlebar (in-page `#winbar`/`window/control` removed in v0.9.1) and its title
  follows `ui.title`/`shop_name` via `document.title`.
- [x] **P6.8 Settings tokens, menu, vim/nano editor:** `settings [list|get|set]`
  for `shop_name`, `operator`, `dept.0..9`, `ui.prompt`, `ui.page_size` (10–500),
  `ui.title`, 13 hex colour tokens; `/settings` selectable menu fills prompt,
  Backspace returns home; `/vim`/`/nano` full-screen `settings.cfg` editor
  (gutter/status, Ctrl+S saves changed keys + applies CSS/prompt/title/page size,
  Esc discard, home refresh); palette ranks prefix matches first.
- [x] **P6.9 v0.9.1 UI correction:** removed duplicate in-page titlebar and
  window-control endpoint; department grid drops grey Excel cell/row lines, keeps
  green header line and adds 2px white C-ID/BIN divider; prompt template
  `{operator}@{shop}>` (max 80, placeholders, fallback `invc@shop>`, echoed lines).
- [x] **P6.10 v0.9.2 selector navigation:** `department`/`departments` (aliases
  `dept`/`depts`/`home`, `/department`, `/departments`) and `clear`/`cls` clear the
  view and return to the department selector menu via `loadHome()`; palette
  `departments` entry + command-word aliases prevent live search on typing.
- [x] **P6.11 v0.9.3 window lifecycle:** `/fullscreen`/`fullscreen` toggles using
  `!isFullscreen()`; `windowed`/`/windowed`/`window`/`/window` request windowed;
  `exit`/`quit` (+ slash) and prompt Ctrl+C (outside settings editor) call
  `POST /api/v1/station/quit`; `Server.SetQuit` + station `quitCh` closes window,
  stops updater/server/process (headless `serve` returns 501).
- [x] Tests: `TestSettingsListGetSet`, server HTML assertions; Playwright
  settings/chrome/grid test (single bar/title, prompt, aligned columns, no grey
  lines, white divider, green line, scrollbar, menu edit, editor save/apply,
  390px); existing suites on clean C-001/C-002 DB; ADR 0021/0022 + reviews;
  cross-build v0.9.1.
- [ ] **P6.5 Optional later:** merge photo transfer, CSV/archive photo export,
  photo indicator in department rows, mobile bibliography access, multi-theme
  picker.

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

- [x] **P4.1 Windows installer script** (`scripts/install-windows.ps1`): copies
      `invc.exe` to `%LOCALAPPDATA%\Programs\invc`, creates Desktop/Start Menu
      shortcuts launching `invc station`, prints PATH guidance. (Native Windows
      service wrapper via NSSM/Task Scheduler still a follow-up.)
- [x] **P4.2 Linux install helper** (`scripts/install-linux.sh`): installs binary
      + `invc-station` launcher + desktop entry into `~/.local`, optional
      `--service` installs systemd user unit and creates `~/.config/invc/invc.env`
      (absolute paths; user edits token). v0.9.4: single `~/.config/invc` data dir,
      sibling-binary launcher resolution, repo-root-relative source detection,
      POSIX-safe `$USER`, Chromium/xdotool warnings, Linux install bundle
      `dist/invc-v0.9.4-linux-amd64-install.tar.gz`; Git-sh temp-HOME run passes,
      real Linux desktop/systemd smoke remains for target PC.
- [x] **P4.3 CI workflow** (`.github/workflows/ci.yml`): Ubuntu gofmt/vet/test +
      cross-build artifact upload; Windows vet/test/build. Needs push to GitHub to
      execute.
- [x] **P4.7 Packaged release archives** (`scripts/build.ps1` / `build.sh`):
      raw 6 binaries + 6 versioned zip/tar.gz archives containing binary, README,
      LICENSE, MANUAL; sorted current-version `SHA256SUMS` (12 entries).
- [ ] **P4.4 Signed Windows binaries** (owner certificate purchase; build script
      already prints unsigned). Effort external; blocked on owner.
- [ ] **P4.5 Register/update `INVC_SOURCE_URL`** and publish repository release per
      AGPL §13 when the owner chooses a hosting target.
- [x] **P4.6 Windows background service wrapper**
      (`scripts/install-windows-service.ps1`): Task Scheduler at-logon hidden
      restart loop around `invc serve --exit-on-update` (`-Start`, `-Uninstall`).
      Task Scheduler wrapper rather than a native service executable; syntax
      checked, not executed against the user task scheduler in this environment.
- [ ] Native Windows service executable (optional future alternative to Task
      Scheduler wrapper).

## Phase 7 — v1.0 workshop platform (owner-directed 2026-12-29, ADR 0026)

Ordered slices, each with its own migration/API/tests/docs gate. No node graph,
no new runtime/CDN, no offline replica. See ADR 0026 and senior audit before
touching code.

- [x] **P7.1 M29 Data:** xlsx read/write via stdlib zip/xml, `import paste`,
  legacy INVOS JSON importer dry-run/confirm (items + C-IDs; projects report
  only), report/valuation + `cost_cents`, xlsx export, `tutorial`.
- [x] **P7.2 M30 Phone/LAN (done v0.15.0?v0.16.0):** `/phone` PWA +
  manifest/sw/icons + token gate, `phone` command URL list/info, automatic
  self-signed TLS, phone start/stop HTTPS listener, 8-word passphrase rotation,
  QR codes/modal/overlay, reminders + Web Push; authenticated token
  expiry/roles move to M33. Physical iPhone push smoke still pending.
- [x] **P7.3 M31 Attachments/labels (done v0.16.0):** attachments
  table/API/CLI/station inspector/phone detail, allowlist/8 MiB/active-content
  rejection, undo; Code128 + label sizes/templates, `scan --watch`. Optional
  printer presets/merge transfer remain future polish.
- [x] **P7.4 M32 Multi-bin/BOM (done v0.17.0):** item_locations split/move
  atomic semantics + schema v3 migration + exact undo; recursive
  project_components with cycle rejection/shared DAG/build undo; alternates/
  substitute parts; project docs/gallery attachments (allowlist/undo; no graph).
- [ ] **P7.5 M33 Versioning/roles:** redo payloads, snapshots + offline rollback
  with safety backup; hashed scoped API tokens + revocation + role guard.
- [ ] **P7.6 M34 Customization/observability/release:** custom_fields/item_fields/
  item_tags + search; metrics/access log + systemd hardening; committed UI tests
  + CI; release packaging + docs.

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
