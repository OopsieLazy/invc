# Roadmap

> **WHERE WE ARE (updated 2026-12-29 · v0.10.0):**
> **Done:** v0.1.0 baseline, v0.1.1 audit hardening, v0.1.2 Phase-2 polish,
> v0.1.3 station app, v0.1.4 embedded command window, v0.1.5 original-shell UI,
> v0.1.6 black cmd palette + Windows wrapper, v0.1.7 streamlined chrome, v0.1.8
> keyboard list nav + scheduled backups, v0.1.9 Linux terminal window chrome,
> v0.2.0 real fullscreen (hides OS bar) + Esc returns to normal 1024×640 window;
> fake in-page titlebar/controls removed; codebase audit trimmed galaxy/bulk-edit
> leftovers, middle dots from CLI/scan output, stripped `/app` `/info` routing;
> SQLite-vs-Postgres decision documented; v0.3.0 taste-guided item inspector rail
> (selection preview, grouped item evidence/recent activity, take 1/stock 1/
> count/edit actions, close; hidden on narrow screens; v0.2.0 preserved as
> `ui-baseline-v0.2.0`); **v0.4.0 full-size-shop backend hardening (bulk import
> fast path ~2.2-2.5x faster, sort/log/index fixes, 30s busy timeout + immediate
> writes + capped pool, read snapshots, lightweight health, opt-in 100k scale
> probe); **v0.5.0 `/fullscreen` palette/prompt command + packaged release
> archives (6 zip/tar.gz with docs/LICENSE + 12-entry SHA256SUMS; roadmap
> install-helper status corrected); **v0.6.0 owner-requested `look` context
> viewer and `check` stock audit + optional count word-friendly commands
> (examine/inspect/x/verify aliases; indexed per-item count history endpoint);
> **v0.7.0 new Phase 5 opening slice: department click swaps the index for that
> department's paged view (`more` loads 100-row pages), keyset cursor listing
> (`Cursor`/`NextCursor`), stable `(bin,name,cid)` shelf order/index,
> `count=0` skip-count, cursor-aware allItems; **v0.8.0 Phase 6 Fallout-style
> department table with labelled BIN/CATEGORY/TYPE/QTY/MIN/VALUE/STATE/NAME
> headers + ITEM BIBLIOGRAPHY panel with HUD-framed stored component image
> (upload/replace/remove), undoable SQLite photo storage, `/api/v1/photos` and
> photo endpoints, CLI `photo`; **v0.9.0 Phase 6 refinement: centered/large
> department banner with spelled-out `pieces`, aligned Excel-like grid columns,
> tracked `scripts/demo-parts.csv` dummy-parts fixture, classic Command Prompt
> `#winbar` titlebar (min/max/close via window control endpoint) and classic
> scrollbar; `settings` token command/menu (`shop_name`, `operator`, `dept.0..9`,
> prompt/page size/title/colours) and `/vim`/`/nano` `settings.cfg` editor;
> **v0.9.1 follow-up: single native OS bar (duplicate in-page `#winbar` and
> `window/control` removed, native title follows `ui.title`/`shop_name`), clean
> department grid lines (green header line + 2px white C-ID/BIN divider, no grey
> Excel borders), `name@name>` prompt template `{operator}@{shop}>` with fallback
> `invc@shop>` and echoed-line prompt; **v0.9.2 selector navigation:
> `department`/`departments` (aliases `dept`/`depts`/`home` + slash forms) and
> `clear`/`cls` clear the view and return to the department selector menu (no
> blank terminal; stale rows/banner removed); **v0.9.3 window lifecycle:
> `/fullscreen`/`fullscreen` toggles fullscreen/windowed, `windowed`/`/windowed`
> forces windowed, `exit`/`quit` (+ slash) and Ctrl+C at the prompt close the
> window and stop the local station via `/api/v1/station/quit` (headless serve
> 501); **v0.9.4 Linux deployment readiness: installer/station/service share
> `~/.config/invc`, launcher resolves sibling binary without PATH, portable
> installer with Chromium/xdotool warnings, Linux install bundle tar.gz.** Node
> graph still excluded.** Native Windows
> service/code signing deferred by owner.
> **Gated:** Phase 3 ML Scan Identifier (plan only; owner approval needed).
> **Next up:** Phase 6 optional polish (merge photo transfer, photo export/
> indicator, mobile bibliography, SQL aggregate Bins/streaming export, response
> gzip) only if a real dataset needs it; Phase 4 owner ops later. Detailed
> ordered phases, acceptance gates and non-goals: [`BUILDPLAN.md`](BUILDPLAN.md).

> **Status:** Approved v0.1 scope by the owner on 2026-12-26 (branch-out request
> from the INV.OS graph program). Only the owner can approve, reorder, remove, or
> add milestones; the agent may propose changes.

## Current: v0.1 — command-first branch-out (implemented 2026-12-26)

Exit criteria: a small Go CLI with the same CRUD principles as INV.OS, no graph/web
glitter, git-style commands, scanning + Dewey-like bins, co-hosting safe, automatic
updates from git or verified push, shared multi-device store, docs + AGENTS.md +
skills, and the Tailscale phone-additions issue diagnosed/fixed.

- [x] **M1 — Streamlined command core** (ADR 0001)
  - one Go binary + pure-Go SQLite; no Node/Python/Rust/CGO runtime
  - git-style subcommands + interactive prompt; unknown word = search; plain text
  - `Store` seam; transaction + log/undo on every mutation; permanent C-IDs;
    self-describing Dewey bins (`dept*1000 + section*100 + drawer`); FTS trigram
    search; renameable departments/sections
  - items CRUD, take/stock, move/edit/del, undo, recent, who attribution, map, bins,
    stats, health, doctor/merge, count/countlog
  - projects/BOM + atomic build (partial option), one undo
  - CSV/TSV import with auto-filing, CSV export, template, backup, db
- [x] **M2 — Scanning kept, minimal** (ADR 0004)
  - QR label sheet (`labels [-scope] [-o file]`) with minimal V1-M QR SVG,
    payload `INV:<bin>`
  - `scan` resolves `INV:1101`, `1101`, C-IDs; stdin line loop for wedge scanners;
    `--action take|stock|count` with quantity/actual
  - bare `/scan` phone page with token field, same-origin API, optional
    `BarcodeDetector` camera
  - ML Scan Identifier plan documented in `docs/scanning.md` (not built)
- [x] **M3 — Co-hosting and shared store** (ADR 0003)
  - `serve` with `--addr`, optional `--lan`, `--base-path`, `--token`,
    `--require-key`, `--open-to-internet`, `--cert/--key`
  - private-network guard (loopback, RFC1918/ULA, Tailscale v4/v6), token auth,
    same-origin writes, security headers/CSP, rate limit
  - `remote.Store` lets another CLI attach over HTTP with no local replica; phone
    additions are immediately visible to every device on the same station
  - co-hosting tests prove prefixed, stripped-prefix, and unrelated-path behavior
- [x] **M4 — Automatic updates** (ADR 0002)
  - git source: fetch + ff-only merge (refuses dirty tree) + build with version
    stamp + stage; retries build if HEAD target not yet staged
  - push source: authenticated `POST /api/v1/update` (always token-gated) with
    SHA-256 header, size cap, staged validation; `push-update` CLI helper
  - inbox drop manifests; manual `update status/check/stage/apply`
  - activation: re-check hash, copy beside exe, `.old` backup, atomic rename,
    rollback; `serve` shuts down, spawns new binary with same args; CLI applies
    pending update at startup
- [x] **M5 — Documentation, operating rules, skills**
  - `AGENTS.md` + `deepseek.md`, handoff, roadmap, architecture, ADRs, review,
    known issues, hosting/updates/sync/scanning/development docs
  - repo skills `verify-invc` and `update-invc`
- [x] **M6 — Fix reported Tailscale phone → desktop additions bug**
  - root cause in Ularis desktop sync: `auto_sync` skipped the server when local
    snapshot fingerprint matched last-synced, so remote-only phone additions were
    never pulled; fixed in Ularis (`apps/desktop/src-tauri/src/sync.rs`) with a
    regression test, and avoided by design in INVC's shared-store model
    (`docs/sync.md`)

- [x] **M8 — Senior audit hardening (v0.1.1)**
  - audit recorded in `docs/reviews/2026-12-26-senior-audit.md`
  - fixed BulkAdd permanent-CID reuse, store-boundary validation, undo
    counted_at/exact BOM restore, git updater clean-tree retry + arg validation,
    server URL validation, case-insensitive startup apply
  - `docs/BUILDPLAN.md` created with ordered phases and release gates

- [x] **M9 — Phase 2 polish (v0.1.2)**
  - CSV export formula-injection guard with lossless import round-trip
  - remote client response cap + consistent API error surfacing + tests
  - `serve --exit-on-update` option tests and real two-version service-mode smoke
  - `backup` default timestamped path + post-write `PRAGMA integrity_check`
  - `labels --items` per-item C-ID QR label sheet
  - `docs/api.md` HTTP route reference

- [x] **M10 — Full-screen station application (v0.1.3)**
  - `invc station` (aliases `app`, `kiosk`, `fullscreen`) owns local SQLite +
    in-process HTTP/scan/update server + full-screen terminal UI (alternate screen,
    status header, scrollback, prompt, hint)
  - shared `startLocalServer` runtime with `serve`; serve flags/update/restart;
    non-TTY plain fallback; `scripts/invc-station.sh` Linux fullscreen launcher;
    `deploy/invc-station.desktop`; ADR 0006
  - terminal sizing via existing `golang.org/x/sys` dependency; cross-compiled
    Linux/Windows/Darwin; unit tests + live station process + `/scan` frontend test

- [x] **M11 — Embedded command window frontend (v0.1.4)**
  - embedded single-file cmd UI at `/` and `/app` with header stats, structured
    output blocks, welcome/scan link, prompt, history, Tab completion, clear,
    token key bar
  - `POST /api/v1/command` runs the existing Go CLI dispatcher (no duplicate JS
    logic), refuses nested server commands, returns stats for live header
  - Chromium/Edge app-mode window launcher (ported from original INV.OS) with
    `--fullscreen`, default-browser fallback; station default opens window;
    `--tui` keeps v0.1.3 terminal UI; `--no-window` headless
  - live Edge `INVC` window verification + Playwright app UI and `/scan` tests

- [x] **M12 — Foot-minimal terminal UI refresh + build helpers (v0.1.5)**
  - copied original INV.OS terminal shell behaviours into app window (in-flow
    prompt, department home, live search, `/` palette, ghost examples, block
    cursor, clickable C-ID rows, history/Tab/Ctrl keys, line classes)
  - flat foot-like solarized-dark palette, no glow/gradients/shadows; no-store
    HTML caching; mobile wrapping; doc screenshot `docs/assets/app-window.png`
  - CI workflow, Linux/Windows install helpers, env template absolute paths
  - ADR 0008 + review; Playwright full UI test pass

- [x] **M13 — Pure black cmd palette + Windows service wrapper (v0.1.6)**
  - removed foot/solarized blue palette; pure `#000000` cmd background, neutral
    grey/white text, yellow/red warnings/errors, square corners, crisp monospace
    (ligatures/synthesis off), hidden cursor while typing
  - refreshed screenshot `docs/assets/app-window.png`, ADR 0009 + review
  - `scripts/install-windows-service.ps1`: Task Scheduler at-logon hidden restart
    loop around `serve --exit-on-update` (`-Start`, `-Uninstall`)

- [x] **M14 — Streamlined window chrome (v0.1.7)**
  - removed title-bar stats banner and home intro/scan lines; home starts at
    DEPARTMENTS; removed middle-dot separators from visible text/hints
  - ADR 0010 + review; refreshed screenshot; Playwright full UI test pass

- [x] **M15 — Keyboard list navigation + scheduled backups (v0.1.8)**
  - arrows select/scroll department/list/live/menu rows, Enter/Space activates,
    PageUp/PageDown scrolls, selection batch-scoped, Space types when unselected
  - `serve`/`station` `--backup-dir`, `--backup-interval`, `--backup-keep` verified
    scheduled backups with scoped pruning
  - ADR 0011/0012 + review; unit tests + Playwright keyboard test pass

- [x] **M16 — Linux terminal window chrome and sizing (v0.1.9)**
  - GNOME/Adwaita-style dark titlebar: app icon, `invc` + version, key button,
    three circular decorative window-control glyphs
  - 13px/1.38 terminal typography, tighter padding, inset outline, 32px mobile bar
  - default Chromium app window 1024×640; tests and screenshot refreshed
  - ADR 0013 + review; existing UI and keyboard Playwright suites still pass

- [x] **M17 — Fullscreen UX + full codebase audit trim (v0.2.0)**
  - removed in-page Linux titlebar + decorative window controls; terminal fills
    the whole window; `key` command opens token bar; default 1024×640
  - `--fullscreen` hides OS taskbar/titlebar; Esc returns to normal 1024×640 window
    through `POST /api/v1/window/fullscreen` -> station sends native F11 (Windows
    verified end-to-end; Linux/macOS best effort; native F11/Ctrl+Cmd+F fallback)
  - trimmed dead galaxy `SharedParts`/`/shared-parts` and unused
    `BulkUpdate`/`ItemPatch`/`/items/bulk-update`; unused `UpdatedExe`/`var _`;
    stale comments; remaining middle dots in CLI/scan output; stripped `/app`
    `/info` routing; honest stop message
  - SQLite-vs-Postgres decision documented (no Postgres needed for one shop;
    `Store` seam leaves it optional for a future multi-tenant SaaS)
  - ADR 0014 + review; unit tests, real fullscreen/Esc e2e, Playwright suites,
    refreshed screenshot, cross-build 6 targets

- [x] **M18 — Taste-guided item inspector (v0.3.0)**
  - preserve v0.2.0 UI baseline at tag `v0.2.0` + branch `ui-baseline-v0.2.0`
  - quiet 310px inspector rail on wide screens (hidden <=900px): preview selected
    item, pin on click/`info`/action, grouped location/stock/fields/recent
    activity/timestamps, pure black monospace (no cards/badges/shadows/rounded/
    uppercase labels/dots/blue)
  - actions `take 1`/`stock 1` run CLI and refresh; `count`/`edit` fill prompt;
    real buttons with aria-labels and 44px coarse target
  - ADR 0015 + review; server test, Playwright inspector + existing keyboard/scan
    suites, refreshed screenshot, cross-build 6 targets

- [x] **M19 — Full-size-shop backend hardening (v0.4.0)**
  - BulkAdd transactional trigger fast path (set-based FTS + shelf merge, triggers
    recreated before commit); 100k import ~57s -> ~23-27s
  - schema indexes for shelf sort / qty / updated / log cid / log operator /
    countlog cid; 100k sort qty/updated ~110ms -> ~5-8ms
  - busy_timeout 30s + `_txlock=immediate` + pool cap 16; read snapshots for
    Items/Log/Stats; `/api/v1/health` single meta lookup
  - robust bulk/concurrency/health tests + opt-in `INVC_SCALE_TEST=1` 100k probe
  - ADR 0016 + review; docs; cross-build; live v0.4.0 + Playwright suites

- [x] **M20 — `/fullscreen` command + packaged release archives (v0.5.0)**
  - palette/prompt `/fullscreen` (and plain `fullscreen`) enters fullscreen via
    `POST /api/v1/window/fullscreen {fullscreen:true}`; Esc still returns to
    1024×640; Playwright test + server HTML test
  - build scripts emit 6 raw binaries + 6 versioned archives (binary + README/
    LICENSE/MANUAL) with sorted 12-entry SHA256SUMS; verified extraction/checksums
  - roadmap stale installer line fixed; packaged archives done, signing/GitHub
    release/native Windows service remain pending/owner ops
  - ADR 0017 + review; docs; live v0.5.0 + Playwright suites

- [x] **M21 — `look` + `check` word-friendly commands (v0.6.0, owner-requested)**
  - look context viewer: map / item info / bin / dept-section scope / search /
    scan code; aliases examine/inspect/x; optional Zork-like articles/nouns/preps
  - check audit + optional count: read-only stock/count history; actual records
    count through existing transaction/undo; verify alias; low/health summaries;
    name resolution with ambiguity errors
  - `Store.CountLogFor` + remote HTTP `GET /api/v1/items/{cid}/countlog`
  - palette/ghost/help/docs + ADR 0018 + review; local/remote tests + Playwright;
    cross-build 6 binaries + 6 archives

- [x] **M22 — Department drill-in swap + cursor listing (v0.7.0; opens Phase 5)**
  - home department click/Enter/Space swaps index for department view (back row
    / Backspace, header/counts, 100-row pages via JSON items API, `more` row,
    no `list N` echo; row selection/inspector preview preserved)
  - backend stable shelf order `(bin,name,cid)` + index, keyset
    `ItemQuery.Cursor`/`Page.NextCursor`, limit+1 next detection, cursor
    excluded from total; `SkipCount`/`count=0`; remote/API validation
  - `allItems` uses cursor + skip-count for shelf-order labels/export/bins/doctor
  - ADR 0019 + review; store cursor test; 155-item seeded Playwright department
    swap/paging test; existing suites; cross-build v0.7.0

- [x] **M23 — Fallout department table + item bibliography photos (v0.8.0; opens Phase 6)**
  - department table headers C-ID/BIN/CATEGORY/TYPE/QTY/MIN/VALUE/STATE/NAME in
    grid rows with section category/type/value/LOW states; responsive collapse
  - ITEM BIBLIOGRAPHY panel with HUD corner brackets, stored component image or
    placeholder, browser downscale/upload/replace/remove, description fields,
    activity, timestamps, actions
  - SQLite photos table + undoable SetPhoto/DeletePhoto/PhotoIDs, API routes,
    remote client, CLI `photo <C-ID> [file|rm]`, palette; no cascade so undo
    restores item+photo
  - INVOS style audit: table/HUD/green accent/bibliography photo implemented;
    node graph/glow/scanlines/themes/PWA/legacy import still omitted
  - ADR 0020 + review; photo/undo/remote tests; Playwright table/biblio/upload
    suite + existing suites; cross-build v0.8.0

- [x] **M24 — Excel department grid, classic cmd chrome, settings menu/editor (v0.9.0)**
  - centered department banner with `DEPARTMENT n` kicker, large name, `N items |
    M pieces`; aligned shared-font grid tracks with 1px cell borders and wider
    category/state columns; responsive collapse; 72-part `scripts/demo-parts.csv`
    fixture imported into `dev.db` as one undoable step
  - classic Command Prompt `#winbar` (icon, title, real minimize/maximize/close
    buttons; hidden in fullscreen) + classic 16px scrollbar; window/control
    endpoint (Win32 ShowWindow/PostMessage; Linux xdotool; 501 headless)
  - `settings [list|get|set]` tokens for shop_name, operator, dept.0..9, prompt,
    page size, title and hex UI colours; central validation; `/settings` cmd menu
    with prompt fill/back-space return and prefix-ranked palette search
  - `/vim`/`/nano`/`vim`/`nano` full-screen `settings.cfg` editor (line gutter,
    status bar, Ctrl+S changed-key save + CSS/prompt/title/page-size apply, Esc
    unsaved guard/discard, home refresh)
  - ADR 0021 + review; Go tests + Playwright settings/chrome/grid test, existing
    suites, 390px no overflow; cross-build v0.9.0

- [x] **M25 — single native OS bar, clean dept grid lines, `name@name>` prompt (v0.9.1)**
  - removed duplicate in-page `#winbar` HTML/CSS/JS and `/api/v1/window/control`
    endpoint/platform helpers; native app window bar is the single OS bar and
    `document.title` follows `ui.title`/`shop_name`; classic scrollbar retained
  - department grid removes grey cell/row borders and header band; keeps green
    header underline and adds 2px white C-ID/BIN divider with aligned padding
  - `ui.prompt` default `{operator}@{shop}>` (max 80 runes; placeholders
    `{operator}/{user}/{name}`, `{shop}/{station}/{host}`; fallback `invc@shop>`)
    used for prompt and echoed commands
  - ADR 0022 + review; Go + Playwright tests (single bar/title, prompt, computed
    grid line styles, editor/menu, 390px); existing suites; live station window
    capture one bar; cross-build v0.9.1

- [x] **M26 — department selector nav aliases + clear returns home (v0.9.2)**
  - `department`/`departments` (`dept`/`depts`/`home`, `/department`,
    `/departments`) and `clear`/`cls` intercept in station `run()` to clear
    live/menu/selection/input and call `loadHome()`; palette `departments` entry
    and command-word aliases avoid live search on typing
  - ADR 0023 + review; seeded 155-item Playwright test covers all aliases and
    `clear` returning to selector with no stale rows/banner/input; existing
    suites; cross-build v0.9.2

- [x] **M27 — fullscreen toggle/windowed + exit/quit/Ctrl+C close (v0.9.3)**
  - `/fullscreen`/`fullscreen` toggles `!isFullscreen()`; `windowed` (and slash/
    `window` forms) requests windowed mode; palette descriptions updated
  - `exit`/`quit` (+ slash) and prompt Ctrl+C (editor copy preserved) call
    `POST /api/v1/station/quit`; `Server.SetQuit` + station `quitCh` closes the
    dedicated window and shuts down the local process (headless serve 501)
  - ADR 0024 + review; Go endpoint test, Playwright toggle + quit UI tests, real
    temp station window quit closes window/process; existing suites; cross-build
    v0.9.3

- [x] **M28 — Linux deployment readiness (v0.9.4)**
  - single `~/.config/invc` data dir across CLI/station/systemd env; `invc.service`
    comment + `INVC.env.example` + deploy README aligned
  - `invc-station.sh` sibling-binary resolution (desktop without PATH);
    `install-linux.sh` repo-root/relative source detection (no +x needed),
    POSIX-safe `$USER`, Chromium/xdotool warnings; Git-sh temp-HOME install PASS
  - `dist/invc-v0.9.4-linux-amd64-install.tar.gz` bundle with binary, scripts,
    deploy templates and docs; ADR 0025 + review; cross-build v0.9.4

## v1.0 workshop platform — owner-directed 2026-12-29 (ADR 0026)

Owner direction: address items 3–13 from the workshop-tracker gap review plus
xlsx/legacy import, rollback, tutorial and automatic self-signed LAN setup; no
node graph/visual fluff. Methodology + senior audit:
[`decisions/0026-v1-workshop-platform-roadmap.md`](decisions/0026-v1-workshop-platform-roadmap.md),
[`reviews/2026-12-29-v1-methodology-senior-audit.md`](reviews/2026-12-29-v1-methodology-senior-audit.md).

- [x] **M29 — Data interchange, reports, tutorial (v1.0 slice 1, done v0.10.0)**
  - xlsx/xlsm + tsv/csv + `import paste`; legacy INVOS JSON import dry-run/
    confirm preserving C-IDs (items; projects reported only); xlsx export;
    `cost_cents` schema v2 migration + `--cost`/`edit cost=`; `report [scope]`
    stock/valuation/dept/supplier/low; `tutorial`; ADR 0026.
- [x] **M30 — Phone PWA + automatic LAN/TLS (slice 2, done v0.15.0)**
  - `/phone` PWA page/token gate/search/detail/actions/photo, manifest,
    service worker, icons, `/api/v1/phone/info`, station `phone` command, auto
    self-signed TLS, QR modal/`/phone/qr.svg`, reminders + Web Push, and
    toggleable phone HTTPS listener (8140–8149) with 8-word passphrase gate,
    `X-Invc-Phone` auth, rotate passphrase, loopback-only host controls.
  - Remaining verification: physical iPhone HTTPS PWA/push delivery on a real
    phone; local mock/HTTP tests cover subscription and VAPID flow.
- [x] **M31 — Attachments + labels/scanning depth (done v0.16.0)**
  - Multi attachments/datasheets per item (store/remote/API/CLI/station
    inspector/phone detail, allowlist/caps/active-content rejection, undo);
    Code128B SVG barcodes + QR/both modes + `--size WxH` templates; `scan --watch`
    continuous scanner loop. Tests `TestAttachmentsAddListUndo`,
    `TestCode128LabelsAndScanWatch`, live Playwright inspector upload/remove.
  - Optional later: label printer presets/batch reprint UI beyond CLI scope.
- [x] **M32 ? Multi-location stock + BOM depth (done v0.17.0)**
  - `item_locations(cid,bin,qty)` + schema v3 seed migration; atomic
    split/move/take/build/count/edit/merge/delete undo exact distribution;
    shelf counters derive from locations; CLI `locations`/`split`/`move [qty]`,
    API/remote parity.
  - Recursive `project_components` subassemblies (cycles/self rejected, depth
    cap 12, shared DAGs, recursive build/undo, link/delete undo); CLI
    `project component`/`unlink`; API/remote parity.
  - Alternate/substitute parts (`alternate` CLI/API/store/undo); project docs/
    gallery attachments (`project doc`, `/projects/{pid}/docs`, allowlist/8 MiB,
    undo; no graph UI).
  - Tests `TestM32*` in store/CLI/server; full gate + build v0.17.0.
- [ ] **M33 — Redo/rollback + users/roles (slice 5)**
  - Redo stack; verified snapshots + safe offline rollback; scoped API tokens
    (read-only/editor/admin), revocation, audit attribution.
- [ ] **M34 — Customization + observability/release (slice 6)**
  - Custom fields/tags, tokens; metrics/structured access log; systemd hardening;
    committed Playwright tests + CI; release artifacts/docs.
- [ ] **M35 ? Linux Arch/niri host + Windows attached desktop + fullscreen kiosk (post-M34, planned)**
  - Owner goal: Linux PC hosts the canonical SQLite store; regular Windows
    `invc.exe` attaches like Ularis; Linux display shows fullscreen INVC from
    session launch; phone joins via Tailscale HTTPS. Current CLI remote mode and
    phone PWA are the base; planned additions are `invc station --attach` (no
    local DB/server), niri/Wayland fullscreen kiosk launcher, systemd user unit +
    Tailscale Serve HTTPS, migration/cutover runbook and real-host tests. Plan:
    `decisions/0027-linux-niri-host-multi-client.md`. Not started yet.

## Deferred / proposed next (owner decides)

- [ ] **ML Scan Identifier** — phased plan in `docs/scanning.md`; needs owner
  approval for any model/runtime dependency and data-collection policy.

- [x] **M7 — Language evaluation and commit/release standard** (ADR 0005)
  - evaluated rewriting to Rust or Python vs staying Go; decided to keep Go for
    the core binary, with Python/Rust allowed only as optional ML/data helpers
    under a future ADR
  - added `CONTRIBUTING.md` Conventional Commit/branch/release timeline standard
- [x] **Local component photo attachments (done v0.8.0)** — one stored image per
  item in SQLite for the ITEM BIBLIOGRAPHY, undoable, CLI `photo` + web upload;
  ML training/reference use still requires explicit owner approval and policy.
- [ ] **Per-device keys / read-only keys** — the current single token is a door
  lock, not an account system.
- [x] **Scheduled backups (done v0.1.8):** `serve`/`station --backup-dir`
  startup + interval verified backups with `--backup-interval`/`--backup-keep`,
  scoped pruning, tests/docs.
- [x] **Packaged release archives (done v0.5.0)** — `scripts/build.ps1` /
  `scripts/build.sh` produce 6 binaries + 6 versioned archives with README/
  LICENSE/MANUAL and checksummed `SHA256SUMS`; unsigned Windows code signing
  remains owner ops.
- [ ] **Native/offline remote mode** — remote CLI requires connectivity by design;
  if truly offline multi-master sync is ever wanted, it needs an ADR with
  tombstones/merge semantics (do not resurrect the old skip-if-unchanged shortcut).
- [x] **Linux/Windows install helpers and service templates (done v0.1.4–v0.1.6)** —
  `scripts/install-linux.sh` (binary, launcher, desktop entry, optional systemd
  user unit), `scripts/install-windows.ps1` (user-local install + shortcuts),
  `scripts/install-windows-service.ps1` (Task Scheduler wrapper for headless
  `serve --exit-on-update`), and templates in `deploy/` (systemd, Caddy, nginx,
  env example, desktop entry). Optional native Windows service executable still
  pending in `BUILDPLAN.md` Phase 4.
