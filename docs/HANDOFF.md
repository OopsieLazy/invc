# Handoff — current project state

> **Every agent/session must read this after `docs/roadmap.md`.**
> Update this file at the end of every work chunk so the next agent can continue
> without chat history.

**Last updated:** 2027-01-01 (home command-history/scrollback navigation fixed; Esc exits command scroll and arms department arrows; Down returns history to empty; classification-aware duplicate add guard; plus department Esc/Backspace, schema v6 classification, live refresh, stock autocomplete, same-bin add stock)

## What exists and works

- New repository/branch-out at `C:\Users\<you>\Code\invc` (module `invc`), separate
  from `../invos` as the owner allowed when git branching is awkward.
- Command-first Go binary `cmd/invc` with packages:
  - `internal/store` — SQLite Store copied/adapted from INV.OS CRUD principles
    (transactions, log/undo payloads, permanent CIDs, Dewey bins, FTS trigram
    search, projects/BOM atomic build, count log, bulk import/maintenance, backup).
  - `internal/cli` — git-style commands and REPL, output formatting, QR label
    encoder, import/export, projects, scan actions, config, update commands, serve.
  - `internal/server` — HTTP API under a configurable base path, bare `/scan`
    page, private-network guard, token auth (constant-time), same-origin write
    guard, CSP/security headers, per-IP rate limit, update push/status routes.
  - `internal/remote` — HTTP implementation of `store.Store` (no local replica).
  - `internal/update` — staged update manager (SHA-256 + `version` validation,
    atomic activation with `.old` rollback), git fast-forward/rebuild source,
    inbox manifests.
  - `internal/config` — per-user config, data dir (`INVC_DATA_DIR`), URL checks.
- Scanning kept: QR labels (`INV:<bin>`), `scan` codes/actions/stdin loop, `/scan`
  phone page with optional BarcodeDetector; ML Scan Identifier plan in
  `docs/scanning.md` (not implemented).
- Auto-updates implemented for both git and external push; `serve` auto-restarts
  itself into the new binary.
- Co-hosting ready: loopback default, own port, `--base-path`, token, reverse proxy
  and systemd/Caddy/nginx templates in `deploy/`.
- Docs + operating rules modeled on Ularis: `AGENTS.md`, `deepseek.md`, README,
  MANUAL, architecture, roadmap, handoff, known issues, ADRs 0001–0014, review
  notes, development/hosting/updates/sync/scanning/skills docs, and `.opencode`
  skills `verify-invc` + `update-invc`.
- Ularis bug fixed: desktop `auto_sync` no longer skips the server when local data
  is unchanged (root cause of Tailscale phone additions not reaching the
  Windows/Linux app); regression test pulls a remote-only task. See
  `C:\Users\<you>\Desktop\Ularis\docs\reviews\2026-12-26-sync-remote-pull-fix.md`.

## Verification evidence (run this session)

INVC (`C:\Users\<you>\Code\invc`):

- `go vet ./...` — clean.
- `go test ./...` — all packages pass:
  - `internal/store`: CRUD/undo/permanent IDs/attribution/operator filter, Dewey
    bins + normalization + layout rename, atomic project build shortage/partial/
    undo, bulk import undo, count log undo, merge undo, backup opens.
  - `internal/cli`: command workflow CRUD/projects/scan/labels/import/export/undo,
    doctor, REPL pipe, config save/load, invalid input errors, QR matrix/svg.
  - `internal/server`: prefixed + stripped-prefix routes, unrelated path 404, scan
    page self-contained/CSP, private/Tailscale/LAN/public guards, token auth and
    require-key, CSRF Origin, remote CLI + phone addition visibility, scan API
    resolution, push-update auth/checksum/version/staging/status.
  - `internal/update`: stage/validate/tamper-reject/activate/cleanup, inbox
    manifests (good + rejected checksum), real git remote ff + version build +
    dirty-tree refusal, build-failure retry.
- Real binary smoke (v1):
  - built `invc.exe` version `v1`; `serve --addr 127.0.0.1:18139 --base-path /invc --token ...`
  - health returned `{"ok":true,"service":"invc","version":"v1","basePath":"/invc"}`
  - phone-style POST `/invc/api/v1/items` with operator `iphone` added a part;
    remote CLI (`INVC_SERVER=http://127.0.0.1:18139/invc`) `find ESP32` saw it and
    `recent` showed operator `iphone`.
- Real auto-update smoke (v1 → v2):
  - built v1 and v2 binaries; started `serve` v1; `push-update invc-v2.exe --to
    http://127.0.0.1:18140/invc --version v2 --token ...` returned staged;
    server validated/activated/restarted; health then reported `"version":"v2"`,
    old PID exited, new PID listened on the same port, pending folder consumed.
- Real git auto-update smoke (v0.1.0 binary, real `go build`):
  - created a temporary bare remote, cloned this repo, pushed a new remote commit;
  - `invc update check --git <clone> --remote origin --branch main` fast-forwarded
    the clone, built the candidate with the default `./cmd/invc` Go build and
    staged `git-4fb87ce21179`; `update status` showed pending source/sha256;
  - `invc update apply` activated it; invoking the binary printed
    `invc git-4fb87ce21179` and the pending folder was consumed.
- `scripts/build.ps1 -Version v0.1.0` cross-built 6 targets (windows/linux/darwin,
  amd64/arm64) into `dist/` with `SHA256SUMS` (Windows amd64 binary 12,990,464
  bytes; pure Go, no CGO).
- `go test`/`go vet` pass after final docs/code edits (re-run in verify skill).

Ularis (`C:\Users\<you>\Desktop\Ularis`):

- `cargo fmt --all -- --check` — exit 0.
- `cargo test -p ularis-desktop --lib sync` — 4 passed, including new regression
  test: remote-only phone task created on server DB is pulled by auto sync when
  local fingerprint is unchanged.
- Note: Ularis working tree had pre-existing uncommitted owner work (v1.1 updater
  files etc.); this session only changed sync auto-pull behaviour in `sync.rs` /
  `lib.rs` plus added review note. Do not discard those other changes.

## Language and history notes (2026-12-26 follow-up)

- **Language decision:** owner asked about swapping to Rust or keeping Python;
  evaluated in `docs/decisions/0005-language-choice-go-vs-rust-vs-python.md`.
  Decision: stay Go for the single cross-compiled binary; Python/Rust only for
  optional offline ML helper/training roles with a future ADR.
- **Commit/release standard:** `CONTRIBUTING.md` records Conventional Commits,
  atomic changes, short-lived branches, annotated SemVer tags and the release
  checklist. Existing INVC commits are chronological on `main`; release tagged
  annotated `v0.1.0`.
- Ularis sync fix was committed by the Ularis session as
  `fix(sync): always merge remote snapshots so phone additions pull automatically`
  (`eaffd7d`); working tree clean.

## Audit and build plan (2026-12-26 follow-up)

- **Senior audit** completed with fixes before release: BulkAdd honored
  `sqlite_sequence` (no CID reuse after delete), store-boundary validation
  (bins/qty/min/name/types), undo restores `counted_at` and exact merge BOM rows,
  git updater refuses dirty tree before rebuild and validates remote/branch,
  `net/url` server URL validation with credentials/empty-host rejection,
  case-insensitive serve alias startup exclusion, config tests added. Details:
  `docs/reviews/2026-12-26-senior-audit.md`.
- **Build plan** created at `docs/BUILDPLAN.md` (Phases 0–4, release gates,
  non-goals). Phase 1 complete; next Phase 2 polish items listed there.
- **Release:** v0.1.1 changelog entry added; annotated tag placed on verified
  `main` after this chunk. Verification: `gofmt -l .` empty, `go vet ./...`,
  `go test ./...` all pass, cross-build script + real-binary app test at end of
  chunk.

## v0.1.1 verification and live app test (2026-12-26)

- `gofmt -l .` empty; `go vet ./...` exit 0; `go test ./...` all packages pass
  (including new config tests, CID-reuse/validation/undo regression tests, git
  dirty-rebuild/arg tests).
- `scripts/build.ps1 -Version v0.1.1` cross-built 6 targets into `dist/` with
  `SHA256SUMS`.
- Real CLI smoke v0.1.1 passed (add/take/undo/find/project/build/scan/stats).
- **App left running for testing:** `invc.exe -db dev.db serve --addr
  127.0.0.1:8139 --base-path /invc` (loopback only, no token) — PID 17996 at the
  time of launch; health returned
  `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.1.1"}`; `/invc/scan`
  returned HTTP 200 (6,268 bytes); `/invc/api/v1/scan?code=INV:1101` resolved the
  sample `10k resistor` in bin 1101. `dev.db` is gitignored and holds two sample
  items (`C-001 10k resistor`, `C-002 ESP32 DevKit`). Stop with
  `Stop-Process -Id 17996` (or find the listener on port 8139).
- Tags: annotated `v0.1.0` (baseline) and `v0.1.1` (audit hardening).

## v0.1.2 verification and station frontend test (2026-12-26)

- `gofmt -l .` empty; `go vet ./...` exit 0; `go test ./...` all packages pass
  (new remote client tests, serve option tests, CSV guard/item-labels/default
  backup test, scan page favicon assertion).
- `scripts/build.ps1 -Version v0.1.2` cross-built 6 targets + `SHA256SUMS`.
- Real `serve --exit-on-update` two-version smoke: v1 health before; pushed v2
  staged; v1 exited cleanly, port released with no spawned child, on-disk binary
  reported `invc v2`, pending folder gone (service manager owns restart).
- **Station frontend tested live** with headless Chromium (Playwright) at 390×844
  against `http://127.0.0.1:8139/invc/scan`:
  - page load/title/controls present; `INV:1101` lookup showed `C-001 10k resistor
    qty 50`; take 1 → qty 49; stock 1 → qty 50 restored; `C-002` via Enter showed
    `ESP32 DevKit`; `INV:9999` showed empty-bin add hint; overflow 0 px;
  - zero external requests; zero console/page errors after adding inline empty
    favicon; screenshot saved to `%TEMP%\invc-scan-page.png`.
- **Station app left running for testing:** PID 10824 (verify with port lookup),
  `invc.exe -db dev.db serve --addr 127.0.0.1:8139 --base-path /invc`, version
  v0.1.2, loopback/no token. `dev.db` still has `C-001` qty 50 and `C-002` qty 2.
  URL: `http://127.0.0.1:8139/invc/scan`.
- Tag: annotated `v0.1.2`.

## v0.1.3 verification and live station app (2026-12-26)

- `gofmt -l .` empty; `go vet ./...` exit 0; `go test ./...` all packages pass
  (new station tests: shared local server health+scan page, non-TTY station
  commands persisting to SQLite, ANSI frame/wrap/header/prompt/cursor assertions;
  serve parsing tests still pass).
- Cross-build: `scripts/build.ps1 -Version v0.1.3` produced 6 targets +
  `SHA256SUMS`; Linux/Darwin compile checks passed with platform terminal sizing.
- Non-TTY station pipe run: banner + server/scan URLs printed; `list` and `stats`
  ran and exited cleanly with `station-pipe-exit=0`.
- **Live station application launched** (full-screen command UI + in-process
  server + DB): PID **32816**,
  `invc.exe -db dev.db station --addr 127.0.0.1:8139 --base-path /invc --no-update`.
  Health: `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.1.3"}`.
  Station process alive awaiting terminal input; port 8139 owned by 32816.
- Phone `/scan` frontend re-tested via Playwright against the live station
  server: all checks PASS (lookup INV:1101, take 1 qty 49, stock 1 qty 50, C-002
  via Enter, empty bin hint, overflow 0, no external requests, no console/page
  errors); C-001 qty 50 and C-002 qty 2 restored.
- Station app details: `docs/decisions/0006-fullscreen-station-app.md`,
  `docs/reviews/2026-12-26-station-app-review.md`; Linux launcher
  `scripts/invc-station.sh` (TTY direct or fullscreen terminal emulator) +
  `deploy/invc-station.desktop`.
- Tag: annotated `v0.1.3`.
- Note: station TUI uses canonical terminal line input (no in-app arrow history /
  tab completion / live resize redraw until next command); fullscreen on Linux is
  the terminal emulator or TTY alternate screen, not a browser window.

## v0.1.4 verification — embedded command window app (2026-12-26)

- `gofmt -l .` empty; `go vet ./...` exit 0; `go test ./...` all packages pass
  (server app page routes, app.html no-external check, `/api/v1/command` real CLI
  add/list/refusal and `--tui` station tests, window args/station option parsing).
- Cross-build `scripts/build.ps1 -Version v0.1.4` produced 6 targets + SHA256SUMS.
- **Station app with embedded command window launched:** PID **32368**,
  `invc.exe -db dev.db station --addr 127.0.0.1:8139 --base-path /invc --no-update`;
  Edge app window PID **14728** title `INVC`; health
  `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.1.4"}`.
  Window UI: `http://127.0.0.1:8139/invc/app`; phone scan:
  `http://127.0.0.1:8139/invc/scan`. `dev.db` restored to C-001 qty 50,
  C-002 qty 2.
- Playwright app window UI test (Chromium 1280×800 + 390×844): title/header/stats/
  welcome, `list`, `add`→stats 3 items, `take` + two `undo`→stats 2 items, error
  red line, unknown-word search, ArrowUp history, token key bar toggle, `clear`,
  overflow 0, no external requests, no console/page errors — all PASS; screenshot
  `%TEMP%\invc-app-window.png`.
- `/scan` frontend Playwright test against the same station server — all PASS.
- Closing the app window does not stop the station server (Ctrl+C/Stop-Process PID
  32368); TUI remains available via `--tui`.
- ADR 0007 + review `docs/reviews/2026-12-26-app-window-frontend-review.md`;
  annotated tag `v0.1.4`.

## v0.1.5 verification — foot-minimal original-shell UI + build helpers (2026-12-26)

- `gofmt -l .` empty; `go vet ./...` exit 0; `go test ./...` all packages pass.
- Cross-build `scripts/build.ps1 -Version v0.1.5` produced 6 targets + SHA256SUMS.
- **Live station app** rebuilt/launched: PID **35252**, Edge window title `INVC`
  (PID 5916 at last check), health
  `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.1.5"}`;
  app UI `http://127.0.0.1:8139/invc/app`, scan `http://127.0.0.1:8139/invc/scan`.
- Playwright foot-UI test against live station (Chromium 1280×800 + 390×844):
  - original-like home departments + COMMANDS, prompt inside `#term`, foot
    background `rgb(0, 43, 54)`, idle block cursor
  - click department row → `list 1`; clear; live search `10k` + ArrowDown +
    Enter → `info C-001`; ghost remainder for `ta`; `/` palette filter + fill
  - `/` fill add, add → stats 3 items, take + two undo → stats 2 items; red error
    line; clickable output row → info; token bar toggle; ArrowUp history;
    Ctrl+L clear; 0 overflow at 1280/390; no external requests; no console/page
    errors — all PASS; screenshot `%TEMP%\invc-app-foot.png` and
    `docs/assets/app-window.png`.
- `/scan` frontend remains working against the same station server (previous test;
  cache headers now no-store on app/scan HTML).
- Build helpers added: `.github/workflows/ci.yml` (not yet run on GitHub — no
  remote push), `scripts/install-linux.sh` (shell reviewed; no WSL distro),
  `scripts/install-windows.ps1` (PowerShell syntax checked), env template fixed to
  absolute paths for systemd `EnvironmentFile`.
- ADR 0008 + review `docs/reviews/2026-12-26-foot-ui-refresh-review.md`; annotated
  tag `v0.1.5`.

## v0.1.6 verification — pure black cmd palette + Windows background wrapper (2026-12-26)

- `gofmt -l .` empty; `go vet ./...` exit 0; `go test ./...` all packages pass.
- Cross-build `scripts/build.ps1 -Version v0.1.6` produced 6 targets + SHA256SUMS.
- **Live station app** PID **28740**, Edge window title `INVC` (PID **34072**),
  health `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.1.6"}`;
  UI `http://127.0.0.1:8139/invc/app`, scan `/invc/scan`.
- Playwright full UI test rerun against v0.1.6: body background
  `rgb(0, 0, 0)` (no blue), all original-shell interactions still PASS (home,
  click dept, clear, live search/selection/info, ghost, `/` palette, add/take/undo
  stats, red error, clickable row, key bar, history, Ctrl+L, 1280/390 overflow 0,
  no external requests, no console/page errors); refreshed screenshot
  `docs/assets/app-window.png` and `%TEMP%\invc-app-foot.png`; dev.db restored to
  C-001 qty 50, C-002 qty 2.
- `scripts/install-windows-service.ps1` added (Task Scheduler wrapper; PowerShell
  parser check 0 errors; not run against user Task Scheduler here).
- ADR 0009 + review `docs/reviews/2026-12-26-black-cmd-palette-review.md`;
  annotated tag `v0.1.6`.

## v0.1.7 verification — streamlined chrome (2026-12-26)

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass; cross-build
  `scripts/build.ps1 -Version v0.1.7` 6 targets + SHA256SUMS.
- **Live station app** PID **16176**, Edge window title `INVC` (PID **32716**),
  health v0.1.7; UI `/invc/app`, scan `/invc/scan`; dev.db C-001 qty 50, C-002 qty 2.
- Playwright v0.1.7 UI test all PASS: no `#stats`; bar has no items/pcs/low/
  projects/bins words; HTML contains no `·`; home starts with `DEPARTMENTS`;
  removed intro/scan strings absent; black background `rgb(0,0,0)`; dept click,
  clear, live search/select/info, ghost, `/` palette, add/take/two undo, red error,
  clickable row, key bar, history, Ctrl+L, 1280/390 overflow 0, no external
  requests, no console/page errors; screenshots refreshed
  (`%TEMP%\invc-app-black.png`, `docs/assets/app-window.png`).
- ADR 0010 + review
  `docs/reviews/2026-12-26-streamlined-window-chrome-review.md`; annotated tag
  `v0.1.7`.

## v0.1.8 verification — keyboard list navigation + scheduled backups (2026-12-26)

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass (new
  `backup_test.go` loop/verified backup/manual-file survival/prune/collision and
  serve backup flag parsing tests).
- `scripts/build.ps1 -Version v0.1.8` 6 targets + SHA256SUMS.
- **Live station app** PID **31876**, Edge window title `INVC` (PID **13464**),
  health v0.1.8; UI `/invc/app`, scan `/invc/scan`; dev.db restored
  to C-001 qty 50, C-002 qty 2.
- Playwright keyboard test all PASS: home ArrowDown selects dept 0 then
  ELECTRICAL, Space runs list 1; list ArrowUp/Down selects C-001/C-002, Enter
  opens info; live ArrowDown + Space opens info; Space types normally when nothing
  selected; Space picks `/add` palette fill; PageUp/PageDown scrolls terminal
  (419→75→419); selected row scrolls into view; no console/page errors.
- Scheduled backup flags live in `serve`/`station` and shared `localServer` loop;
  docs/manual/hosting updated. ADR 0011/0012 + review
  `docs/reviews/2026-12-26-keyboard-nav-scheduled-backups-review.md`; annotated
  tag `v0.1.8`.

## v0.1.9 verification — Linux terminal window chrome + sizing (2026-12-28)

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass (window args
  test expects `--window-size=1024,640`).
- `scripts/build.ps1 -Version v0.1.9` cross-built 6 targets + SHA256SUMS.
- **Live station app** PID **27532**, Edge window title `INVC` (PID **21796**),
  health v0.1.9; UI `/invc/app`, scan `/invc/scan`; dev.db restored C-001 qty 50,
  C-002 qty 2.
- Playwright titlebar test PASS: bg `rgb(47,48,51)`, bar height 34px, app icon
  `>_`, 3 `.wbtn` controls incl close, body font 13px, `#term` 1024×606 at
  1024×640, outline solid, overflow 0, no console errors; screenshots refreshed
  (`%TEMP%\invc-term-window.png`, docs/assets/app-window.png).
- Reran v0.1.7 streamlined UI test and v0.1.8 keyboard navigation test: all PASS.
- ADR 0013 + review `docs/reviews/2026-12-28-linux-terminal-window-review.md`;
  annotated tag `v0.1.9`.

## v0.2.0 verification — fullscreen UX + codebase audit trim (2026-12-28)

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
  New tests: fullscreen window args include both `--start-fullscreen` and
  `--window-size=1024,640`; window endpoint 400 missing field / 501 no window /
  200 exit / 500 callback error; stripped-prefix `/app`, `/info`, `/scan` routes
  200; app/scan HTML contain no middle-dot separators and app has no fake
  `#bar`/`wbtn`.
- Audit trims: removed unused `SharedParts`/`SharedPart`/`/api/v1/shared-parts`,
  `BulkUpdate`/`ItemPatch`/`/api/v1/items/bulk-update` (SQLite+remote+handlers+
  docs), unused `App.UpdatedExe`, placeholder `var _`, stale comments; replaced
  remaining visible `·` in CLI (`map`/`stats`/`health`/usage/help/`serve`) and
  `/scan` output with ` | `; stripped-prefix routing fixed; station stop message
  made honest.
- `scripts/build.ps1 -Version v0.2.0` cross-built 6 targets + `SHA256SUMS`.
- Real Edge e2e (fresh temp profile/DB, `invc.exe` v0.2.0 `station --fullscreen`
  on 127.0.0.1:8140): start rect `0,0..1920,1080` size 1920x1080 (screen
  1920x1080, work area 1920x1040 -> taskbar hidden); Esc -> `10,10..1034,650`
  size 1024x640; second Esc unchanged; F11 -> `0,0..1920,1080`; Esc ->
  `10,10..1034,650`.
- **Live station app** PID **36328**, Edge window title `INVC` (PID **31428**),
  health `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.2.0"}`;
  UI `/invc/app`, scan `/invc/scan`; dev.db C-001 qty 50 bin 1101, C-002 qty 2
  bin 1601 (2 items, 52 pcs, 1 low).
- Playwright final suites against live v0.2.0 all PASS: no fake titlebar/window
  chrome, term fills 1024x640 starting y=0, `key` opens token bar, windowed Esc
  clears menu/input without calling window endpoint, no middle dots/external
  requests/console errors; existing keyboard nav suite; `/scan` take/stock/count
  suite. `docs/assets/app-window.png` refreshed (1024x640, no bar).
- ADR 0014 + review `docs/reviews/2026-12-28-fullscreen-audit-review.md`; ADR 0013
  marked superseded in part; README/MANUAL/hosting/known-issues/api/architecture/
  BUILDPLAN/roadmap updated. Added `docs/ARCHITECTURE.md` storage-scale note: no
  Postgres needed for single-shop inventory; `Store` seam leaves it optional for
  future multi-tenant SaaS only.

## v0.3.0 verification — taste-guided item inspector (2026-12-29)

- Baseline preserved: annotated tag `v0.2.0` (commit `ef7010d`) and branch
  `ui-baseline-v0.2.0` point at the pre-inspector UI.
- `internal/server/app.html`: added `#stage` wrapper and `#inspector` aside
  (310px rail, hidden <=900px) with pure black mono hierarchy, preview on
  selection (`.line.idx[data-cid]`), pin on row click/`info`/action, close
  button, existing-endpoint fetches (`items/{cid}`, `sections`, `log?cid=...`),
  real action buttons (`take 1`, `stock 1` run via `/api/v1/command`; `count`,
  `edit` fill prompt), refresh after every `run`, 44px coarse pointer `.tbtn`,
  no cards/badges/dots/blue; server HTML test asserts inspector markup.
- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass.
- `scripts/build.ps1 -Version v0.3.0` 6 targets + `SHA256SUMS`; root `invc.exe`
  built v0.3.0.
- **Live station app** PID **24184**, Edge window title `INVC` (PID **1992**),
  health `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.3.0"}`;
  UI `/invc/app`, scan `/invc/scan`; dev.db C-001 qty 50 bin 1101, C-002 qty 2
  bin 1601.
- Playwright final suites PASS: inspector (keyboard preview shows C-001 10k
  resistor, bin 1101 (ELECTRICAL / RESISTORS), 50 pcs in stock/min, buttons,
  recent activity; 310px rail shrinks term without overflow; take 1/stock 1
  persist 49/50 and refresh recent activity; count/edit fill prompt; close
  restores 1024px; row click pins C-002; live preview/Esc hides; 390px hidden and
  no overflow; no external/console errors), keyboard navigation, `/scan`.
- Screenshot `docs/assets/app-window.png` refreshed with inspector open; ADR 0015
  + review `docs/reviews/2026-12-29-item-inspector-review.md`; README/MANUAL/
  hosting/api/BUILDPLAN/roadmap updated.
- Next phase per owner: full-size-shop backend robustness (scale tests,
  query/index/concurrency hardening, maintenance/observability).

## v0.4.0 verification — full-size-shop backend hardening (2026-12-29)

- `internal/store/sqlite.go`: DSN `busy_timeout(30000)`, `_txlock=immediate`,
  pool capped 16; `view` helper runs `Items`/`Log`/`Stats` count+rows in one
  `BEGIN DEFERRED` snapshot on a pinned conn; `BulkAdd` transactional fast path
  drops only `items_fts_ai`/`shelf_ai`, inserts, batch-fills FTS + shelf_counts
  over the CID block, recreates triggers before commit.
- `internal/store/schema.sql`: new idempotent indexes `idx_items_bin_name`,
  `idx_items_qty`, `idx_items_updated`, `idx_log_cid_id`, `idx_log_operator_id`,
  `idx_countlog_cid_ts` (auto-created on existing DBs at open).
- `internal/store/maintenance.go`: `Backup` writes VACUUM INTO to hidden temp
  sibling, verifies integrity_check, renames to destination; refuses existing
  dest; failed/canceled leaves no final/temp (fixes partial-backup watcher race).
- `internal/server/handlers.go`: `/api/v1/health` reads `meta.schema_version`
  instead of computing full `Stats`.
- New tests: `robust_test.go` (bulk fast path FTS/shelf/undo/triggers/rollback,
  atomic backup, concurrent writers+readers exact qty/log), `scale_test.go`
  (opt-in `INVC_SCALE_TEST=1` 100k probe), lightweight health test.
- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass.
- `INVC_SCALE_TEST=1 go test ./internal/store -run TestFullSizeShopScale -v
  -timeout 5m` PASS at 100k: BulkAdd 26.6s (was 57.4s), approx search 2-4ms,
  sort qty 6ms (was 110.7ms), sort updated 5ms (was 110.4ms), list 7ms, Stats
  13ms, exact all-match search 641ms (unchanged worst case), Log cid 0s.
- `scripts/build.ps1 -Version v0.4.0` 6 targets + `SHA256SUMS`; root `invc.exe`
  v0.4.0.
- **Live station app** PID **36676**, Edge window title `INVC` (PID **33352**),
  health `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.4.0"}`;
  UI `/invc/app`, scan `/invc/scan`; dev.db C-001 qty 50 bin 1101, C-002 qty 2
  bin 1601 (2 items, 52 pcs, 1 low).
- Playwright final suites PASS on v0.4.0: keyboard nav, `/scan`, inspector
  (take/stock 49->50 restored; screenshot refreshed); no external/console errors.
- ADR 0016 + review; ARCHITECTURE/development/known-issues/docs/changelog updated.

## v0.5.0 verification — `/fullscreen` command + release archives (2026-12-29)

- `internal/server/app.html`: palette entry `fullscreen` ("enter fullscreen (Esc
  returns to window)") and `run()` intercept calling
  `POST <base>/api/v1/window/fullscreen {"fullscreen":true}`; typing
  `/fullscreen`, clicking the palette row, or plain `fullscreen` enters
  fullscreen; Esc still exits via the F11 window controller. Server HTML test
  asserts palette text and interception.
- `scripts/build.ps1` emits 6 cross-built binaries + 6 versioned `.zip` archives
  (binary as `invc.exe`/`invc` + README/LICENSE/MANUAL) and sorted current-version
  12-entry `SHA256SUMS`; `scripts/build.sh` emits `.tar.gz` equivalents.
  `scripts/build.ps1 -Version v0.5.0` ran: 6 binaries + 6 zips; extracted
  `invc-v0.5.0-windows-amd64.zip` contains 4 files and its `invc.exe` prints
  `invc v0.5.0`; all 12 checksums verified; `sh -n scripts/build.sh` clean.
- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass.
- **Live station app** PID **33612**, Edge window title `INVC` (PID **26712**),
  health `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.5.0"}`;
  UI `/invc/app`, scan `/invc/scan`; dev.db C-001 qty 50 bin 1101, C-002 qty 2
  bin 1601.
- Playwright final suites PASS on v0.5.0: fullscreen-command test (typing
  `/fullscreen`+Enter, palette click, plain command each POST
  `{"fullscreen":true}`, prompt/palette clean, no errors), keyboard nav, `/scan`,
  inspector (take/stock 49->50 restored; screenshot refreshed); no external/
  console errors.
- Note: fresh real-Edge SendKeys focus test of `/fullscreen` was blocked by this
  non-interactive session's foreground lock; JS network path + existing
  fullscreen/Esc window controller e2e + endpoint tests cover the chain.
- ADR 0017 + review; roadmap installer status corrected; docs/changelog updated.

## v0.6.0 verification — `look` + `check` word-friendly commands (2026-12-29)

- Read `deepseek.md`, HANDOFF, roadmap, BUILDPLAN, MANUAL; `look`/`check` were
  not in the roadmap, so owner clarified before coding: look = context viewer,
  check = audit + optional count, phrasing close to cmd/foot grammar.
- New `internal/cli/words.go`: `look`/`examine`/`inspect`/`x` context viewer
  (map / info / bin / dept-section scope / search / `INV:` scan code; optional
  articles/locator nouns and at/in/on/for/up), `check`/`verify` read-only stock
  audit + optional actual count (existing RecordCount transaction/undo), low/health
  summaries, unique-name resolution with ambiguity errors.
- `Store.CountLogFor(ctx,cid,limit)` (existing `(cid,ts)` countlog index),
  remote client, HTTP `GET /api/v1/items/{cid}/countlog?limit=20`; docs/api updated.
- CLI help, station palette entries `look`/`check`, COMMAND_WORDS aliases, ghost
  examples; server HTML test asserts palette strings + existing no-dot/no-titlebar.
- Tests: `TestLookAndCheckZorkWords` (look map/item/dept/section/bin/search/scan
  aliases; check read-only leaves counted_at nil; low/health; multi-bin refusal;
  bin/name counts; history/deltas; verify alias; undo restores qty; negative
  actual/missing/empty/ambiguous errors); remote server flow runs `check`/`look`
  through remote.Store + countlog route.
- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all pass.
- `scripts/build.ps1 -Version v0.6.0`: 6 binaries + 6 release zips + 12-entry
  `SHA256SUMS`; root `invc.exe` v0.6.0.
- **Live station app** PID **36708**, Edge window title `INVC` (PID **36060**),
  health `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.6.0"}`;
  UI `/invc/app`, scan `/invc/scan`; dev.db C-001 qty 50 bin 1101, C-002 qty 2
  bin 1601.
- Playwright final suites PASS on v0.6.0: look/check palette + window commands
  (`look`, `look at the C-001`, `x C-002`, `look in bin 1601`, `look up 10k
  resistor`, `check C-001`, `verify C-002`, `check health`), fullscreen command,
  keyboard nav, `/scan`, inspector; no external requests/console errors.
- ADR 0018 + review; README/MANUAL/BUILDPLAN/roadmap/CHANGELOG updated.

## v0.7.0 verification — Phase 5: department drill-in + cursor listing (2026-12-29)

- New Phase 5 opened per owner ("new phase then... no need native/cert").
  Phase 4 native/cert deferred.
- `internal/server/app.html`: home dept click/Enter/Space calls `openDepartment`
  (fetch `items?dept=N&sort=bin&limit=100`, swaps output; back row `‹ DEPARTMENTS`
  / Backspace; header+counts; 100 item rows in CLI format clickable/selectable
  with inspector preview; `more (shown of total)` row loads next page with
  `cursor=...&count=0`; view sequence guards stale loads; `list N` command still
  works). `clear`/Ctrl+L reset view.
- Backend: stable shelf order `(bin, name COLLATE NOCASE, cid)` + schema index
  `idx_items_bin_name_cid`; `ItemQuery.Cursor` / `Page.NextCursor` keyset
  `(bin,name,cid) > (?,?,?)`; limit+1 next detection; count excludes cursor
  filter; `ItemQuery.SkipCount` / API `count=0`; remote passes cursor/count;
  server rejects cursor with desc/approx/other sort (400); `allItems` uses
  cursor + skip-count for shelf order (offset fallback otherwise).
- `docs/api.md`: items query `cursor`, `count=0`, response `nextCursor`.
- Tests: `TestItemCursorPagingIsStable` (37 duplicate-name/bin rows, 7/page
  equals full order, skip-count total 0 + next cursor, invalid/desc/approx/sort
  cursor rejected). Existing `go test ./...` all pass; `gofmt`/`vet` clean.
- Seeded 155-item department temp station Playwright PASS: click dept 4 swaps
  home (no `› list 4` echo, header `4 WOODWORKING`, `155 items | 1450 pcs`, 100
  rows + more row = 101 `.line.idx`), click more loads 155 unique rows (C-155
  present), back row restores home, keyboard Space swaps, Backspace returns home,
  no console/external errors.
- `scripts/build.ps1 -Version v0.7.0`: 6 binaries + 6 release zips + 12-entry
  `SHA256SUMS`; root `invc.exe` v0.7.0.
- **Live station app** PID **13136**, Edge window title `INVC` (PID **35944**),
  health `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.7.0"}`;
  UI `/invc/app`, scan `/invc/scan`; dev.db C-001 qty 50 bin 1101, C-002 qty 2
  bin 1601.
- Playwright final live suites PASS on v0.7.0: look/check, fullscreen command,
  keyboard nav, `/scan`, inspector; no external/console errors.
- ADR 0019 + review; BUILDPLAN/roadmap/ARCHITECTURE/hosting/README/MANUAL/
  CHANGELOG updated. Backend options noted for later: SQL `Bins` aggregate,
  streaming export/labels, configurable UI page size, response gzip.

## v0.8.0 verification — Phase 6: Fallout department table + bibliography photos (2026-12-29)

- `internal/server/app.html`: department view now renders green letter-spaced
  header `C-ID BIN CATEGORY TYPE QTY MIN VALUE STATE NAME` + CSS-grid `.deptrow`
  cells (section category, pkg type, value, LOW state/colors, clickable/selectable,
  inspector preview; mobile <=760px collapses secondary columns). Inspector
  becomes `ITEM BIBLIOGRAPHY` (green kicker, 4 green HUD corner brackets, framed
  image/placeholder, add/replace/remove image buttons, `description` label);
  hidden file input + FileReader -> canvas 640px JPEG data URL upload; photo IDs
  from `/api/v1/photos` avoid missing-image 404 probes; data URL images keep CSP
  `img-src 'self' data:`.
- Backend: `photos` table (no FK cascade, permanent CID preserves blob for item
  delete/merge undo); `Store.SetPhoto/Photo/DeletePhoto/PhotoIDs`; jpeg/png/webp/
  gif only (SVG refused), 8 MiB decoded cap; transactional log/undo `photo.set`/
  `photo.del` storing previous/removed bytes; HTTP `GET /api/v1/photos`,
  `GET/PUT/DELETE /api/v1/items/{cid}/photo`; remote client methods; CLI
  `photo <C-ID> [file|rm]`; palette/help.
- Tests: `TestPhotoAttachReplaceRemoveUndo` (attach/status/PhotoIDs/undo, replace
  undo, remove undo, delete item hides photo + undo restores both, invalid type/
  missing item); remote CLI flow attach/status/remove; server HTML assertions for
  `ITEM BIBLIOGRAPHY`, photoinput, CATEGORY, stored component, deptrow;
  `go test ./...` passes; `gofmt`/`vet` clean.
- Playwright final v0.8.0 suites PASS: keys, inspector, look/check, fullscreen
  command, `/scan`, and biblio/department test (headers/grid/category, HUD corners,
  file-chooser upload shows JPEG data URL + `/photos` lists C-001, screenshot
  refreshed with fixture image, remove clears `/photos`, no errors/external);
  seeded 155-item dept swap/paging test PASS; dev.db C-001 qty 50, C-002 qty 2,
  `/photos` empty.
- `scripts/build.ps1 -Version v0.8.0`: 6 binaries + 6 zips + 12-entry SHA256SUMS;
  root `invc.exe` v0.8.0.
- **Live station app** PID **24984**, Edge window title `INVC` (PID **38612**),
  health `{"basePath":"/invc","ok":true,"service":"invc","version":"v0.8.0"}`;
  UI `/invc/app`, scan `/invc/scan`.
- ADR 0020 + review; ADR 0015/0019 marked extended/refined; README/MANUAL/
  hosting/ARCHITECTURE/known-issues/scanning/BUILDPLAN/roadmap/CHANGELOG updated.
  INVOS audit: added table/HUD/green accent/bibliography + stored component photo;
  node graph/glow/scanlines/themes/PWA/legacy import remain excluded.

## v0.9.0 verification — Excel dept grid, classic cmd chrome, settings menu/editor (2026-12-29)

- `internal/server/app.html`: department view banner centered (`DEPARTMENT n`
  kicker, 22px name, `N items | M pieces`); `.depthead`/`.deptrow` share a 13px
  grid base (header spans 11px green) with `9ch 6ch 22ch 10ch 6ch 5ch 10ch 7ch
  minmax(0,1fr)`, 1px cell borders, wider category/state; mobile <=760px keeps
  C-ID/BIN/QTY/NAME with no horizontal overflow. `#winbar` 26px classic cmd title
  bar (bordered `C:\_` icon, `#wintitle`, real buttons `winmin`/`winmax`/
  `winclose`; hidden in fullscreen) + 16px classic scrollbar vars. `#editor`
  full-screen `settings.cfg` overlay with line gutter/status/textarea.
- New `internal/cli/settings.go`: `settings [list|show]`, `settings get <key>`,
  `settings set <key> <value>` for `shop_name` (meta), `operator` (config/who),
  `dept.0..9` (SetDept), `ui.prompt` (nonempty <=8 runes), `ui.page_size`
  (10–500), `ui.title` (<=80), 13 hex colour tokens (`#rgb`/`#rrggbb`) in meta
  `settings.<key>`. Help/palette/constants updated; `/settings` intercept opens
  selectable menu (rows fill `settings set <key> `; Backspace home; access token
  and editor rows); `showMenu` ranks prefix matches before description matches.
  `/vim`, `/nano`, `vim`, `nano`, `settings edit` open the overlay; Ctrl+S saves
  changed keys and applies CSS vars/prompt/title/page size; Esc guards unsaved
  changes then discards; home refreshes after save. `ui.page_size` used by
  department view fetch/load-more.
- Window controls: `Server.SetWindowAction` + `POST /api/v1/window/control`
  (`minimize`|`close`, 501 without dedicated window); `appWindow.Control`,
  `controlAppWindow` in `window_windows.go` (ShowWindow SW_MINIMIZE;
  PostMessage WM_CLOSE) and `window_other.go` (Linux `xdotool`; readable error
  elsewhere); wired in `station.go`. Maximize button reuses window/fullscreen.
- `scripts/demo-parts.csv` (tracked via `.gitignore` exception): 72 dummy parts
  across departments 0–9; imported into `dev.db` as one undoable log entry
  (verify undo on temp copy restored 2 items/52 pcs). `dev.db` now 74 items /
  2054 pieces / 74 bins / 16 low; C-001 qty 50, C-002 qty 2 preserved.
- Tests: `TestSettingsListGetSet` covers list/get/set and invalid keys/values,
  store/config read-back; server test covers window/control validation + callback
  order and HTML assertions for `winbar`/`editor`/`settings.cfg`/`deptbanner`;
  `gofmt`/`vet`/`go test ./...` pass.
- Playwright final v0.9.0 suites PASS:
  - settings/chrome/grid test: titlebar visible/background/button calls
    (minimize, fullscreen, close), scrollbar style, centered banner + pieces,
    aligned header/row x positions + STATE not clipped, `/settings` menu edits
    shop name and updates titlebar, editor changes operator/dept.0/page size/
    green/prompt/title with Ctrl+S persisted (meta/depts/CSS/title), Esc closes
    and home refreshes, `/nano` and `/vim` open editor, no errors/external; 390px
    dept/settings/editor no overflow (verified separately with screenshots).
  - existing keys, inspector, look/check, fullscreen-command, `/scan`,
    bibliography/photo suites PASS on a clean temp copy with only C-001/C-002
    (restored after `undo`); seeded department paging checks no longer rely on
    `pcs` and expect an `items`/`pieces` banner (temp script updated).
  - live dev.db screenshots checked: home, dept grid, settings menu, vim editor.
- Cross-build v0.9.0 (`scripts/build.ps1 -Version v0.9.0`): 6 binaries + 6
  release zips + 12-entry `SHA256SUMS`; root `invc.exe` v0.9.0.
- **Live station app** on dev.db: `station --addr 127.0.0.1:8139 --base-path
  /invc --no-update --no-window` PID **7488**, health `version v0.9.0`, UI
  `/invc/app`, scan `/invc/scan`; dev.db 74 items / 2054 pieces / 74 bins / 16
  low (C-001 qty 50 bin 1101, C-002 qty 2 bin 1601).
- ADR 0021 + review; README/MANUAL/hosting/ARCHITECTURE/known-issues/roadmap/
  BUILDPLAN/CHANGELOG/api updated.

## v0.9.1 verification — single native OS bar, clean grid lines, `name@name>` prompt (2026-12-29)

- Supersedes v0.9.0 in-page titlebar/window-control decisions:
  - `internal/server/app.html`: removed `#winbar` markup/CSS/JS, winbar constants,
    `syncFullscreenClass`, `windowAction` and `window/control` calls; removed
    `internal/cli/window.go`/`window_other.go`/`window_control` additions and
    restored v0.8 `window*.go`; `Server.windowAction`/`SetWindowAction`, route and
    handler removed. Native Chromium/Edge app window bar is the only OS bar;
    `applySettingsFromMap` sets `document.title` from `ui.title` (default
    `Command Prompt - INVC`, prefixed by `shop_name`) so the native bar title
    follows settings. Classic 16px scrollbar remains.
  - Department grid: removed grey cell `border-right`, row `border-bottom` and
    header background band; kept green header underline; added
    `.deptrow .c-bin{border-left:2px solid var(--bright); padding-left:calc(1ch - 2px)}`
    for the white C-ID/BIN divider running down rows below the green line.
  - Prompt: `ui.prompt` default changed to `{operator}@{shop}>`, max runes 8 -> 80;
    `promptText()` expands `{operator}/{user}/{name}` and
    `{shop}/{station}/{host}` from `operator`/`shop_name`, falling back to
    `invc`/`shop` (`invc@shop>`); used by `#ps1` and `echoCommand` echoed lines.
    Literal prompts (`$`, `->`) still work unchanged.
- Bugs found and corrected while verifying actual window: Chromium/Edge draws its
  own app titlebar in the client area (Win32 `WS_CAPTION` removal leaves it), so
  the attempted frameless-window path was removed rather than shipped; owner saw
  two bars in v0.9.0 and the fake in-page bar is now gone.
- Tests: `TestSettingsListGetSet` expects new prompt default and rejects 81-char
  prompt; server test no longer expects `winbar`/window-control route; HTML
  assertions keep editor/settings.cfg/deptbanner. `gofmt`/`vet`/`go test ./...`
  pass.
- Playwright final v0.9.1 suites PASS:
  - settings/chrome/grid: no `#winbar`, native title updates
    (`Command Prompt - INVC` -> `Test Shop - Command Prompt - INVC` -> editor
    `Test Shop - Test Console`), initial prompt `invc@shop>` then
    `invc@Test Shop>` then literal `->`, computed styles confirm no grey borders,
    green header line rgb(156,204,101), 2px white BIN left border, aligned
    columns/STATE; scrollbar style; settings menu/editor; 390px no overflow.
  - existing keys, inspector, look/check, fullscreen-command, `/scan`,
    bibliography/photo suites PASS on clean temp copy with only C-001/C-002
    (`docs/assets/app-window.png` refreshed by inspector test); seeded 155-item
    dept paging PASS; no console/page errors or external requests.
  - live station window `PrintWindow` capture verified a single native dark bar
    titled `Command Prompt - INVC` above the page and prompt `invc@shop>`.
- `scripts/build.ps1 -Version v0.9.1`: 6 binaries + 6 release zips + 12-entry
  `SHA256SUMS`; root `invc.exe` v0.9.1.
- **Live station app** on dev.db: `station --addr 127.0.0.1:8139 --base-path
  /invc --no-update` PID **35440**, Edge window PID **37688** title `Command
  Prompt - INVC`, health `version v0.9.1`; dev.db 74 items / 2054 pieces / 74
  bins / 16 low, `/photos` empty (C-001 qty 50 bin 1101, C-002 qty 2 bin 1601).
- ADR 0022 + review; ADR 0021 marked partially superseded; README/MANUAL/
  hosting/ARCHITECTURE/known-issues/roadmap/BUILDPLAN/CHANGELOG/api updated.

## v0.9.2 verification — department selector aliases + clear returns home (2026-12-29)

- `internal/server/app.html`: station `run()` now intercepts `department`,
  `departments`, `dept`, `depts`, `home`, `/department`, `/departments`,
  `clear`, `cls`; clears selection, live timer/results, menu and prompt input then
  calls `await loadHome()` (same path as `‹ DEPARTMENTS`/Backspace), redrawing
  `DEPARTMENTS` + `COMMANDS` and refreshing counts. Palette gained `departments`
  (alias description), `clear` description updated to selector return; alias words
  added to `COMMAND_WORDS` so live search does not open while typing them.
- Tests: seeded 155-item dept Playwright test now checks `department`,
  `departments`, `/department`, `/departments`, `clear`: from department 4 view
  each returns to selector with `COMMANDS`, no `.deptbanner`, no
  `more (100 of 155)` rows, empty input. Settings/chrome/grid suite PASS; Go
  tests/vet/gofmt pass.
- `scripts/build.ps1 -Version v0.9.2`: 6 binaries + 6 release zips + 12-entry
  `SHA256SUMS`; root `invc.exe` v0.9.2.
- **Live station app** on dev.db: station PID **31604**, Edge window PID
  **16248** title `Command Prompt - INVC`, health `version v0.9.2`; dev.db 74
  items / 2054 pieces / 16 low unchanged.
- ADR 0023 + review; README/MANUAL/CHANGELOG/roadmap/BUILDPLAN updated.

## v0.9.3 verification — fullscreen toggle/windowed, exit/quit, Ctrl+C close (2026-12-29)

- `internal/server/app.html`: `/fullscreen`/`fullscreen` now requests
  `!isFullscreen()`; `windowed`/`/windowed`/`window`/`/window` request
  `{fullscreen:false}`; palette adds `windowed` entry and updates fullscreen
  description/toggle text; COMMAND_WORDS includes windowed/window/exit/quit.
  `exit`/`quit`/`/exit`/`/quit` clear input/menus and call `quitStation()` ->
  `POST /api/v1/station/quit`. Document keydown catches Ctrl+C outside the
  editor/inputs, prevents default and calls `quitStation()`; inside settings
  editor Ctrl+C remains copy.
- Backend/lifecycle: `Server.SetQuit`/`getQuit` + `POST /api/v1/station/quit`
  (501 without callback; flush then async callback 80ms); `cmdStation` wires
  buffered `quitCh` into `runStationWindowLoop`, which on quit stops updater,
  closes dedicated browser window (`win.Close`) and shuts down server/store so
  the process exits. Headless serve has no callback (501) so remote clients cannot
  kill a shared server. `TestStationQuitEndpoint` covers 501/200/callback; HTML
  assertions updated for toggle/windowed/quitStation.
- Playwright v0.9.3 PASS:
  - updated `invc-fullscreen-cmd.cjs`: windowed page (screen 1920x1080) sends
    true for `/fullscreen`, palette click, plain `fullscreen`; `windowed`,
    `/windowed`, `window`, `/window` send false; fullscreen-sized page
    (screen=viewport) sends false for `fullscreen` and `/fullscreen`; no
    errors/external.
  - new `invc-quit-ui.cjs`: `exit`, `quit`, `/exit`, `/quit` each call station/quit
    once, clear input, never hit `/api/v1/command`; Ctrl+C at prompt quits;
    Ctrl+C inside `/vim` editor does not quit; no errors/external.
  - real temp station window: direct POST station/quit closed invc process + Edge
    window within 2s; focusing a second temp window and injecting Win32 Ctrl+C via
    `keybd_event` also closed both window and station process (temporary data
    cleaned up).
- `gofmt`/`vet`/`go test ./...` pass; `scripts/build.ps1 -Version v0.9.3`: 6
  binaries + 6 release zips + 12-entry `SHA256SUMS`; root `invc.exe` v0.9.3.
- **Live station app** on dev.db: station PID **25772**, Edge window PID
  **36040** title `Command Prompt - INVC`, health `version v0.9.3`; dev.db 74
  items / 2054 pieces / 16 low unchanged.
- ADR 0024 + review; README/MANUAL/hosting/ARCHITECTURE/known-issues/API/
  roadmap/BUILDPLAN/CHANGELOG updated.

## v0.9.4 verification — Linux deploy readiness (2026-12-29)

- `scripts/install-linux.sh`: resolves `ROOT` from script path; checks
  `INVC_BIN`, `$ROOT/invc`, `dist/invc-linux-{amd64,arm64}` by file existence
  (no +x required; installs 0755); single data dir `~/.config/invc` (env file
  `INVC_DATA_DIR` matches CLI/station default); POSIX-safe
  `${USER:-$(id -un ...)}`; warns when Chromium/Chrome/Edge, xdotool or PATH are
  missing; supports running from repo or extracted bundle.
- `scripts/invc-station.sh`: resolves `INVC_BIN` -> sibling `invc` ->
  `$(dirname $0)/invc` -> PATH, so installed desktop entry works without
  `~/.local/bin` on session PATH.
- `deploy/INVC.env.example`, `deploy/invc.service` comment, `deploy/README.md`:
  data dir aligned to `~/.config/invc`; docs/hosting Linux desktop checklist
  added (install, deps, import/settings, smoke, phone/LAN modes).
- `sh -n` passes for `install-linux.sh`, `invc-station.sh`, `build.sh`.
  `sh test` in Git sh: `install-linux.sh --service` with temp HOME created
  `~/.local/bin/invc`, `invc-station`, desktop entry, systemd unit, `invc.env`,
  exit 0 (temp removed). Extracted bundle in Git sh also installed cleanly from
  bundle root; `invc` binary sha matched dist binary (ruleset mode caveats on
  Windows NTFS ignored).
- `scripts/build.ps1 -Version v0.9.4`: 6 binaries + 6 release zips + 12-entry
  `SHA256SUMS`. Linux install bundle:
  `dist/invc-v0.9.4-linux-amd64-install.tar.gz` (5,525,384 bytes, SHA-256
  `E32FF15EEDAA625C1BA517AC634E89E5C7136DBC71BAD7ABC2CBCEE796B21564`),
  contains `invc` (0755), `scripts/install-linux.sh` + `invc-station.sh` (0755),
  `deploy/` templates, README/MANUAL/LICENSE, `docs/hosting.md`.
- `gofmt`/`vet`/`go test ./...` pass (no Go behavior change). Root `invc.exe`
  rebuilt v0.9.4; live station PID **27288**, Edge window PID **39264** title
  `Command Prompt - INVC`, health `version v0.9.4`; dev.db unchanged 74 items /
  2054 pieces.
- Real Linux target smoke (Chromium app window, xdotool fullscreen, systemd user
  service, phone/TLS) remains to run on the Linux PC tonight; Windows host has no
  WSL distro/docker. ADR 0025 + review; README/MANUAL/hosting/known-issues/deploy
  README/BUILDPLAN/roadmap/CHANGELOG updated.

## v0.10.0 — M29 data/reports/tutorial + partial M30 phone PWA/TLS (2026-12-29)

- ADR 0026 v1.0 roadmap + senior methodology audit added before coding; roadmap
  M29–M34 and BUILDPLAN Phase 7 updated (M29 done, M30 partial, M31–M34 queued).
- M29 delivered: schema v2 cost_cents migration; `--cost`/`edit cost=`; CSV cost
  column; stdlib zip/xml xlsx import/export (first sheet, caps, shared/inline
  strings; fixed cell-col parser ignoring row digits); `import paste`;
  `import legacy <json> [confirm]` dry-run/empty-DB C-ID preserving items + undo
  (`Store.ImportLegacyItems`, remote/API route; projects counted not imported);
  `report [scope]` valuation/dept/supplier/low; `tutorial`; palette/help/docs.
- M30 partial delivered: `/phone` mobile PWA page (token gate/search/detail/
  take/stock/count/photo), manifest, service worker, generated PNG icons,
  `/api/v1/phone/info` URL list, station `phone` command; auto self-signed P-256
  TLS for non-loopback bind (persisted DataDir cert/key 0600, HTTPS). Remaining
  M30: start/stop phone host toggle, word passphrase rotation, QR cards. M31–M34
  untouched and documented as queued in roadmap/BUILDPLAN/known-issues/review.
- Tests PASS: `gofmt`/`vet`/`go test ./...`; `TestM29XLSXReportLegacyTutorial`,
  `TestSelfSignedCertGeneration`, `TestPhonePwaRoutes`; manual CLI xlsx/report/
  legacy/undo smoke and `serve --lan --token` HTTPS asset smoke. Build v0.10.0
  6 binaries + 6 zips + 12-entry SHA256SUMS. Live station PID **23316**, health
  v0.10.0. Review: `docs/reviews/2026-12-29-v010-m29-m30-review.md`.

## v0.11.0 — reminders + iPhone Web Push notifications (2026-12-29)

- Store: `reminders` + `push_subscriptions` tables; `Reminder`,
  `PushSubscription`, Store/remote methods; `remind.add`/`remind.done` logged
  undoable; due query and notified marker.
- Server: reminders GET/POST/done routes, push key/subscribe/unsubscribe/test,
  VAPID P-256 key generated/persisted under DataDir (vapid-private.key 0600),
  RFC8030 empty-payload push with `Authorization: vapid t=..., k=...`,
  30s `PushLoop` started/stopped with localServer, marks notified on success.
- Phone PWA: bell/reminders modal add/done/due highlight; Enable phone
  notifications requests permission, subscribes `pushManager` with VAPID key,
  stores subscription; service worker caches v2, `push` shows notification,
  `notificationclick` focuses/opens `/phone`; apple meta/touch icon.
- CLI: `remind [list]`, `remind add <text> [--in 2h|--due timestamp]`,
  `remind done <id>`; help/palette. Tests: `TestRemindersAndPush` (mock push
  endpoint, VAPID header, sent=1, done/undo), `TestPhonePwaRoutes` updated;
  CLI smoke add/list/done/undo. `gofmt`/`vet`/`go test ./...` pass.
- iPhone caveat: physical iPhone push not tested here; requires installed HTTPS
  PWA iOS 16.4+; in-app reminders work HTTP; documented known-issues.
- Build `scripts/build.ps1 -Version v0.11.0`; live station restart recorded below
  after build.

## v0.12.0 — attachments slice (M31 partial, 2026-12-30)

- Store/schema: `attachments` table; `Attachment` type; `Attachments`,
  `Attachment`, `AddAttachment`, `DeleteAttachment`; metadata listing excludes
  blobs; undo cases `attach.add`/`attach.del` with blob restore; 8 MiB cap,
  sanitized basename, conservative MIME allowlist, active HTML/SVG/XML/JS reject.
- Remote/API: parity methods; routes `GET/POST /api/v1/items/{cid}/attachments`,
  `GET/DELETE /api/v1/attachments/{id}` (base64 upload / raw download).
- CLI: `attach <C-ID>` list, `attach <C-ID> <file>` add, `attach <C-ID> rm <id>`;
  help/palette. Station UI/phone attachment upload still queued.
- Tests: `TestAttachmentsAddListUndo` passes (add/list/undo/delete/undo bytes,
  HTML rejected); all Go tests/vet/gofmt pass.
- Build `scripts/build.ps1 -Version v0.12.0`; live station PID in final chat.
- Remaining queue: M31 labels/scanning/UI attachments, M32 multi-bin/BOM depth,
  M33 redo/rollback/roles, M34 custom fields/metrics/CI.

## v0.13.0 — Code128 labels/size + scan --watch (M31 remainder, 2026-12-30)

- `internal/cli/code128.go`: stdlib Code128B encoder/checkum/SVG; `cmdLabels`
  supports `--barcode qr|code128|both`, `--code128`, `--both`, `--size WxH`
  (30-150x18-120mm), min-height labels; item labels C-### and bin INV:####.
- `cmdScan --watch/-w`: continuous scanner stdin loop even on TTY; per-line
  action/qty/actual; usage/help/palette updated.
- Test `TestCode128LabelsAndScanWatch`; all Go tests/vet/gofmt pass. Build
  v0.13.0; live station restart PIDs in final chat. Remaining M31: UI/phone
  attachment panels; printer presets. M32-M34 queued.

## v0.14.0 — /phone QR code (2026-12-30)

- New `internal/server/qr.go`: stdlib QR byte-mode encoder (versions 1-6, EC M,
  mask 0, Reed-Solomon, alignment v2-6, format 0x5412) → SVG; route
  `GET /phone/qr.svg?url=` validates http(s) URL ≤106 bytes, no token, no-store.
- `/phone`: QR button in header + Show QR button on token gate; modal `#qrbox`
  with QR image, current URL, Copy URL, Close and backdrop close; QR encodes
  page address only.
- Test `TestPhonePwaRoutes` covers QR SVG and rejects `javascript:`; all Go
  tests/vet/gofmt pass. Build/tag v0.14.0; live station PID in final chat.

## v0.15.0 — toggleable phone connection + passphrase auth (M30 complete, 2026-12-30)

- `internal/cli/phonehost.go`: `phoneHostManager` loopback-only manager bound to
  `Server.SetPhoneHost`; start binds 0.0.0.0 first free port 8140-8149 with
  self-signed TLS cert from DataDir; stop shuts listener; rotate stops, writes
  new 8-word passphrase (`phone-passphrase.txt` 0600), restarts if running;
  status reports running/port/tls/URLs/passphrase; wrapper sets
  `X-Invc-Phone-Listener`, requires `X-Invc-Phone` passphrase on non-public phone
  requests (normalizes spaces/hyphens, hashes compare), injects station token
  internally, handles `/api/v1/phone/login`, blocks `/api/v1/phone/host/*` with
  403, leaves `/phone`, manifest/sw/icons, `/phone/qr.svg`, `/api/v1/phone/status`,
  health/info public.
- `internal/server/phonehost.go` + routes: phone mode status, login, loopback-only
  host status/start/stop/passphrase; `Server` fields/callbacks; serve.go creates
  manager, wires callbacks, stores on localServer, shuts it down.
- `/phone` UI: PHONE CONNECTION panel on station (status, URLs, passphrase code,
  Start/Stop, New passphrase, Show QR disabled when stopped); phone listener
  hides panel, shows passphrase gate storing `invc.phone`, login verification on
  boot; QR modal/button uses running phone URL first; station loopback no gate.
- Test `TestPhoneHostTogglePassphraseAndListener` PASS (start/stop range/TLS/
  passphrase, public phone page, API 401 no/wrong passphrase, space normalization,
  login, host 403, rotate); Playwright live `/phone` toggle test PASS
  (start/stop, 8-word passphrase, https URL, QR address no passphrase, panel
  hides passphrase when stopped). Full Go gate PASS. Build v0.15.0; live PID
  in final chat.

## v0.16.0 — station /phone overlay + attachment UI (2026-12-30)

- Station app.html: `/phone`/`phone` opens `#phonebox` overlay with host
  status, Start/Stop, New passphrase, Refresh, URLs, passphrase and QR image
  (apiBase root + `/phone/qr.svg`); Esc/close. Inspector attachments section
  with list/get/rm/add file + hidden `#attachinput` + base64 upload/download/
  remove; matches `insp-attach-row` styling.
- Phone PWA detail: attachment list get/rm/add file, base64 upload, refresh.
- Live Playwright v0.16.0 PASS: station `/phone` overlay start/stop/passphrase/
  QR/escape; station inspector attachment file chooser add/list/remove;
  previous phone PWA/toggle/QR checks pass. Go gate PASS; build v0.16.0; live
  station restart PID in final chat. dev.db clean (test attachment removed).
- M31 marked complete; queue continues M32 multi-bin/BOM, M33 redo/rollback/
  roles, M34 custom fields/metrics/CI.

## v0.17.0 — M32 multi-location / recursive BOM / alternates / project docs (2026-12-30)

- `internal/store/locations.go` + schema v3: `item_locations` source for split
  stock, triggers maintain shelf_counts from location rows, migration seeds
  old items; setItemLocations keeps `items.bin/qty` mirrored to primary/total;
  all stock/edit/count/build/delete/merge/undo paths preserve exact split;
  `Locations`, `MoveStock`, `SplitStock`; Stats items/pieces from items and
  bins from placements.
- `internal/store/projects_components.go`: `ProjectComponents`,
  `SetProjectComponent`/`RemoveProjectComponent` with cycle/self rejection,
  recursive `expandBom` (depth 12, shared subassemblies, duplicate leaf sum),
  build/undo exact distribution; project delete snapshots/restores component
  links; DeleteProject undo restore.
- `internal/store/alternates.go`: `item_alternates` link/add/remove with undo;
  kept on item delete undo (no FK cascade).
- Project docs reuse `attachments.pid` (schema migration adds pid) with
  `ProjectDocs`/`AddProjectDoc`, allowlist/8 MiB/undo; download/delete via
  existing `/api/v1/attachments/{id}`.
- CLI `locations`/`split`/`move [qty]`/`alternate`/`project component`/
  `project unlink`/`project doc`; API/remote parity: locations, alternates,
  project components/docs; README/help/API/MANUAL/roadmap/BUILDPLAN updated.
- Tests: store `TestM32MultiLocationSplitMoveUndo`,
  `TestM32RecursiveBOMCycleAndDeleteUndo`,
  `TestM32AlternatesProjectDocsAndMigration`; CLI `TestM32CLI...`; server
  `TestRemoteM32...`. Full `go test ./...`, `go vet ./...`, gofmt passed;
  build v0.17.0; live station restarted.
- **Linux Arch/niri host goal planned** (not implemented): ADR 0027 +
  roadmap M35 describe Linux `serve` under systemd user service + Tailscale
  Serve HTTPS, Linux fullscreen kiosk via niri spawn/window-rule, Windows
  `invc.exe` `station --attach` remote app window, migration/rollback and
  tests. Needs M33/M34 first per roadmap.

## v0.18.0 — M33 redo/rollback + scoped tokens/roles + audit cleanup (2026-12-30)

- Audit cleanup commit `06ee847`: fixed duplicate v0.16 CHANGELOG header and
  literal `?` separators; refreshed stale roadmap/BUILDPLAN/ARCHITECTURE/hosting
  status; removed dead `os` guard in cli/items.go; fixed stale Stats comment;
  made phoneLogin passphrase compare constant-time; literal prose `?` fixes.
  Full audit note: `docs/reviews/2026-12-30-v017-audit-m33.md`.
- Schema v4: `log.redo`, `api_tokens(id,name,role,token_hash,created_at,
  revoked_at)`; migration adds redo column/creates table; schema_version 4.
- Store: `logPayload` refactor; `Undo` captures post-mutation state via
  `captureRedo` before reversing and stores `log.redo`; `Redo` reapplies oldest
  undone redo snapshot; `appendLog` clears stale redo snapshots on new mutation.
  Covers all undoable ops. `store/tokens.go`: APIToken list/create/revoke/
  authenticate (SHA-256 hash only, secret shown once, undo/redo).
  `store/snapshots.go`: verified snapshots with sidecar metadata, offline
  rollback with WAL/SHM/journal refusal + mandatory verified safety backup +
  atomic replace/verification/auto-restore.
- Server: auth resolves static admin or scoped tokens; role guard middleware
  (`readonly` GET/HEAD only, `editor` data writes except admin routes/commands,
  `admin` all); token name attribution fallback; routes `/redo`, `/tokens`,
  `/snapshots`, `/snapshots/verify`, `/rollback` (409 offline instructions).
- CLI: `redo`, `token [list|add|revoke]`, `snapshot [name]|list|verify`,
  `snapshots`, offline `rollback` intercept in main before Store open; help and
  /app palette updated. Remote Store Methods for Redo + token admin; snapshots
  CLI local-station only + admin API.
- Tests: store `TestM33RedoBasicsAndBranching`,
  `TestM33RedoLocationsBuildCountMergeAndDelete`,
  `TestM33RedoProjectsExtrasImportsAndTokens`,
  `TestM33RedoDeleteBranchesAndLegacyImport`,
  `TestM33SnapshotsVerifyAndOfflineRollback`; server
  `TestM33ScopedTokensRolesAndAudit`; CLI
  `TestM33CLIRedoTokenSnapshotAndRollback`. Full Go gate PASS.
- Build v0.18.0 (6 binaries+6 zips+SHA256SUMS); live station restarted on
  v0.18.0 (health + schema 4 + /app redo smoke checked); M34 (custom fields/tags,
  metrics/access log, systemd hardening, committed Playwright/CI, release docs)
  is next; M35 Linux/niri plan waits in ADR 0027.

## v0.19.0 — M34 customization/observability/release (2026-12-30)

- Schema v5: `custom_fields`, `item_fields`, `item_tags` (no FK cascade so item
  delete/undo keeps them); meta schema_version 5.
- Store `custom.go`: field key/label/value validation; `SetCustomField`
  (define/rename + reindex affected items), `SetItemField`/clear (+reindex),
  `Tags`/`AddTag`/`RemoveTag` (+reindex), undo/redo `field.def`/`field.set`/
  `tag.add`/`tag.del`, haystack folds keys/labels/values/tags; CLI `field`/`tag`,
  `info` shows them; station inspector fetches/displays custom fields + tags.
- API/remote `fields`, `items/{cid}/fields`, `items/{cid}/tags` routes.
- Server metrics: `server/metrics.go` status-recording observer with atomic
  request/error/latency/in-flight/status counters; `GET /api/v1/metrics` combines
  with live Stats; `--access-log` / `INVC_ACCESS_LOG=1` writes structured JSON
  lines to stderr (method/path/status/bytes/duration/remote/ts only; no tokens,
  bodies or query strings). Serve options/printed status updated.
- Systemd hardening in `deploy/invc.service` (ProtectSystem=strict,
  ProtectHome=read-only + ReadWritePaths=%h/.config/invc, NoNewPrivileges,
  PrivateTmp/Devices, restricted namespaces/address families, no capabilities,
  MemoryDenyWriteExecute, UMask=0077); deploy README/env example updated.
- Committed `test/ui/smoke.mjs` + `test/ui/package.json`; GitHub Actions adds
  `ui-smoke` job (build binary, install Playwright/Chromium, run smoke with
  INVC_BIN). Local Playwright run via existing playwright-core PASS; GitHub run
  awaits first push. `.gitignore` excludes test/ui/node_modules and PNGs.
- Tests: store `TestM34CustomFieldsTagsSearchAndRedo`; CLI
  `TestM34CLIFieldsTagsAndSearch`; server `TestM34MetricsAccessLogFieldsAndTags`
  (API/remote parity, counters, log redaction, readonly enforcement). Full gate
  PASS; build v0.19.0; live station restarted & UI smoke checked.
- Metadata docs updated: CHANGELOG, roadmap (M29–M34 complete, M35 next), BUILDPLAN,
  API, MANUAL, README, ARCHITECTURE, hosting, known-issues, development,
  `docs/reviews/2026-12-30-m34-release-review.md`.

## v0.20.0 ? M35 partial: attach client + kiosk + Linux/niri runbook (2026-12-30)

- `station --attach [URL]` / `--remote [URL]`: pure client mode; main
  `stationAttachFlag` resolves target before store selection, so no local SQLite
  is opened/created and no local server/updater/backup/phone host starts; opens
  `<server>/app?attach=1` in Chromium app window with dedicated
  `DataDir/window-attach` profile; URL validated/missing errors; exit/quit/Ctrl+C
  close client window only.
- Kiosk/attach page: URL params `attach=1`/`kiosk=1`; kiosk blocks
  fullscreen/windowed/exit/quit/Esc client-side; attach exit uses `window.close`
  and F11 guidance; non-loopback attached clients skip phone-host controls with
  station-host message. `--kiosk`/`invc kiosk` locked fullscreen; `--kiosk` +
  `--tui` rejected. Local `station --kiosk` appends `?kiosk=1`.
- Linux: Chromium args add `--class=invc` and `--ozone-platform=wayland` when
  `WAYLAND_DISPLAY` set; `window_other.go` tries `niri msg action fullscreen`
  when niri available before xdotool fallback. `scripts/invc-kiosk.sh` waits for
  `/api/v1/health` and loops attach kiosk; `install-linux.sh` installs
  `invc-kiosk`; `deploy/niri-invc.kdl` snippet; hardened `deploy/invc.service`
  hub ExecStart with `-db`, `--backup-dir`, `--no-update`.
- Runbook `docs/linux-niri-host.md` (Arch/Tailscale Serve/systemd/niri/Windows/
  phone/migration/rollback/verified-vs-pending). ADR 0027 marked partial.
- Tests: CLI `TestM35ParseStationAttachAndKiosk` /
  `TestM35AttachResolvesURLAndNeverOpensStoreOrServer` (nil Store, no DB, URL/
  profile/kiosk), `cmd/invc` `TestStationAttachFlagDetection`, UI smoke extended
  with `/app?attach=1&kiosk=1` locking windowed/exit with server still healthy;
  `sh -n` for kiosk/station/install scripts. Full gate PASS; build v0.20.0;
  live station restarted; UI smoke passed.
- **Pending M35 real-host gate:** physical Arch+niri cold boot/systemd linger,
  niri rule/app-id/fullscreen verification, Tailscale Serve TLS, three-client
  write/read-back and backup/restore drill. Roadmap keeps M35 open/partial.

## v1.0.0 ? final release build: icon + portable remote client (2026-12-30)

- New icon assets under `assets/` (black rounded square + pixel chest/graph);
  Windows amd64 resource compiled via windres (`cmd/invc/invc.rc`,
  `rsrc_windows_amd64.syso`); embedded icon verified via ExtractAssociatedIcon.
  Phone PWA icons now embed `icon-192.png`/`icon-512.png`; app favicon points to
  the icon.
- Portable client: `config.DataDir()` checks `invc.portable` marker beside the
  executable -> `<exe>/data`; `scripts/build-portable-windows.ps1` creates
  folder/zip with remote `data/config.json`, Start/Create Desktop Shortcut cmds,
  README/checksums, installs to `C:\Apps\INVC` and creates Desktop
  `INVC.lnk` (target `invc.exe station --attach`, embedded icon). Build script
  got explicit server URL `https://<host>.<tailnet>.ts.net/invc` and token
  from existing `%APPDATA%\invc\config.json` (not committed).
- M35 fixes: `invc-kiosk.sh` token header on health check; SSH deploy helper
  (`scripts/deploy-linux-ssh.ps1`, `scripts/install-linux-remote.sh`) + runbook.
- Final release build v1.0.0 (6 binaries + 6 archives incl. invc.ico/png +
  SHA256SUMS), portable folder/zip built and installed; live local station
  restarted on v1.0.0. Full Go gate + UI smoke rerun.

## v1.0.1 ? icon correction (2026-12-30)

- Replaced chest icon with pure black rounded-square + 5x5 pixel square grid and
  rising green/white graph blocks (`assets/icon*.png`, `icon.ico`); regenerated
  `cmd/invc/rsrc_windows_amd64.syso`, embedded PWA icons and favicon.
- Rebuilt v1.0.1 release binaries/zips + `SHA256SUMS`; rebuilt portable
  `invc-v1.0.1-windows-amd64-portable(.zip)`, refreshed `C:\Apps\INVC`
  and Desktop `INVC.lnk`; restarted live station on v1.0.1.

## v1.0.2 ? plain white-grid icon (2026-12-30)

- Icon assets are now pure black rounded square + 5x5 solid white squares (no
  chest/green/shading/outline); regenerated Windows syso, PWA icons/favicon,
  v1.0.2 release archives and portable folder/zip/app folder/Desktop shortcut.

## v1.0.3 — desktop launcher, real icon, and Tailscale Serve fix (2026-12-31)

- **Connection refused root cause/fix:** Arch hub service was active on loopback
  8139 but `tailscale serve status` reported `No serve config`, so port 443 on
  `<host>.<tailnet>.ts.net` refused connections. Ran `tailscale serve --bg 8139`
  on the host; remote HTTPS health now returns v1.0.3. Updated
  `scripts/install-linux-remote.sh` to start Serve only when no Serve config
  exists (preserves co-hosted Serve rules) and added a troubleshooting section to
  `docs/linux-niri-host.md`.
- **No cmd/console window:** build scripts now also build a Windows GUI-subsystem
  twin (`invc-windows-amd64-desktop.exe`, `-H=windowsgui`, same `cmd/invc` code,
  embedded INVC icon). Portable script ships it as `invc-desktop.exe`, removes
  `Start INVC.cmd`, and points both the Desktop shortcut and
  `Create Desktop Shortcut.cmd` at `invc-desktop.exe station --attach`;
  `invc.exe` remains the console CLI. Windows amd64 release archives include
  `invc-desktop.exe`.
- **Actual app icon:** hub upgraded to v1.0.3 (same schema) so `/app` declares
  `<link rel="icon" href="./icons/icon-192.png">` and serves the v1.0.2
  black/white-grid icon (old hub v0.20.0 served `data:,`, causing Edge's icon).
  Added an app-favicon assertion in `internal/server/server_test.go`.
- **Verified:** gofmt/vet/go test all pass; PowerShell parse checks for
  build/build-portable scripts; Git `sh -n` for build.sh and
  install-linux-remote.sh; `scripts/build.ps1 -Version v1.0.3` (6 binaries + GUI
  launcher + 6 zips + 13-entry SHA256SUMS); portable v1.0.3 folder/zip built and
  installed to `C:\Apps\INVC` + Desktop `INVC.lnk` (target
  `invc-desktop.exe`, icon `invc-desktop.exe,0`). Deployed v1.0.3 Linux binary
  to Arch `~/.local/bin/invc`, restarted `invc.service`, remote health
  `v1.0.3`, app favicon/icon hashes match repo assets. Launched the installed
  GUI launcher: `invc-desktop.exe` PE subsystem=2 (GUI; `invc.exe`=3 console),
  no visible launcher window, Edge attached window opened
  `https://<host>.<tailnet>.ts.net/invc/app?attach=1` with INVC window icon
  (extracted 32x32 matches the 5x5 grid icon), closing the window exited the
  launcher cleanly. Live local dev station on 8139 remains running (dev.db
  74 items).
- Review note: `docs/reviews/2026-12-31-desktop-launcher-icon-review.md`.

## Linux phone QR fix (2026-12-31)

- Root cause of "QR code on Linux not showing up": `deploy/invc.service` hardened
  `RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX`; on Linux Go's
  `net.Interfaces()` uses an `AF_NETLINK` socket, fails silently, yields no
  LAN/Tailscale addresses, and `app.html` hides the phone QR when `urls` is empty.
- Fixed `deploy/invc.service` to allow `AF_NETLINK` (commented why); extracted
  shared `server.PhoneReachableURLs` with UDP routing-table fallback for
  Tailscale (100.100.100.100:41641) and LAN (8.8.8.8:53) when enumeration is
  blocked; `phonehost.go` and `phoneInfo` now share it. `install-linux-remote.sh`
  restarts `invc.service` after install so new binary/unit actually load.
- Regression test `TestLinuxServiceAllowsNetlinkForPhoneURLs` in
  `internal/cli/phonehost_test.go`; `gofmt -l .` empty, `go vet ./...` clean,
  `go test ./...` all pass; `GOOS=linux go build ./...` passes; versioned build
  `v1.0.3-linuxqr`; isolated serve smoke on port 18153 started phone host with 3
  URLs (Tailscale first), `phone/info` 4 URLs, `/invc/phone/qr.svg` HTTP 200
  SVG 17,661 bytes; Git `sh -n` passed for install/kiosk/remote scripts.
  Review note: `docs/reviews/2026-12-31-linux-phone-qr-review.md`.
  Live Arch host was not reachable via SSH here, so it still needs the updated
  unit/binary deployed and `systemctl --user daemon-reload && systemctl --user
  restart invc.service` (or rerun `scripts/deploy-linux-ssh.ps1`).
- Follow-up same day: station `phone`/`/phone` panel is now docked on the right
  (`body.phone-open #stage` margin; terminal stays usable while phone listener
  runs; `/phone` toggles; close keeps listener running; focus stays on command
  prompt). Phone PWA `/phone` on station loopback under `--require-key` now asks
  for and sends the station token (`X-INVC-Token`) and `loadHost`/`hostAction`
  send auth headers, fixing the soft-locked passphrase gate; QR SVG roots now
  include explicit `width`/`height`. Verified with Go gate + Edge Playwright
  (docked panel 380px, QR natural size loaded, `stats` while panel open, listener
  still running after close, fresh `/phone` token gate -> app+host panel -> start
  -> QR modal). Follow-up: QR target always prefers the Tailscale URL when
  present (station panel + `/phone`); panel header buttons nowrap/flex-wrap so
  `new passphrase` fits its button box (Edge check: no button overflow, header
  single row at 380px). Phone page follow-up: removed leftover undefined `token`
  reference in `loadItems` (caused `ReferenceError: token is not defined`),
  reskinned `/phone` to match the Linux station terminal palette/layout
  (prompt search row, C-ID/BIN/QTY/NAME grid rows, ITEM BIBLIOGRAPHY detail,
  matching panels/buttons), and caught service-worker registration rejection.
  Edge Playwright verified loopback `/phone` + phone-listener mode at 390x844:
  no JS errors, rows `C-001 1101 50 10k resistor`, detail opens, zero horizontal
  overflow. `scripts/build.ps1 -Version v1.0.4` rebuilt 6 binaries +
  Windows desktop launcher + 6 release zips + 13-entry `SHA256SUMS` into `dist/`
  for deploy.

## Phone mini terminal + GitHub auto-updates (2026-12-31)

- **Phone `/phone` = mini vertical station terminal.** `phonePage` now serves the
  shared embedded `app.html` template with PWA head tags injected, `PHONE_MODE`
  detected from `/phone`. It has the same department selector, prompt, `/` palette,
  live search, clickable rows and `/api/v1/command` execution (add/take/stock/
  info/find/settings/...); phone-only layers add the passphrase/token gate, top
  bar QR / REM / CONN (CONN loopback-only), QR modal and reminders/push sheet.
  `info C-###`/row tap opens the desktop ITEM BIBLIOGRAPHY as a full-screen phone
  sheet (photo upload/replace/remove, attachments add/get/remove, take/stock/
  count/edit, fields/tags/description, recent activity); live-preview fetches stay
  off, compact 390px home rows, prompt autofocus removed until unlocked;
  service-worker cache bumped v3.
  Deleted the old separate phone page (`phone.go` ~420 lines removed); fixed
  `phonePass` element vs auth variable collision during live test; `isAppPath`
  now accepts stripped `/phone`, `/phone/qr.svg`, `/manifest.webmanifest`, `/sw.js`,
  `/icons/`. Note: phone passphrase gates `/api/v1/command` and therefore carries
  station command authority (documented).
- **GitHub auto-updates on Linux hub.** `parseServeOptions` reads
  `INVC_GIT_DIR`/`INVC_GIT_REMOTE`/`INVC_GIT_BRANCH` when flags are omitted
  (flags win). New `scripts/setup-github-updates.sh <repo-url> [branch] [remote]`
  clones/fast-forwards `~/.config/invc/src`, builds/installs
  `~/.local/bin/invc` (`git-<sha>`), generates `INVC_TOKEN` if needed, writes env
  keys, installs `deploy/invc.service` and restarts the user unit. `invc.service`
  now runs `--exit-on-update --update-interval 1m` (no `--no-update`), sets
  `HOME`/`GOCACHE`/`GOPATH`/`PATH` under `~/.config/invc`, and keeps hardening
  (checkout/caches inside `ReadWritePaths`). Pushing a commit triggers fetch →
  `go build` → SHA-256/version checks → activate with `.old` → exit 0 → systemd
  restart. `INVC.env.example`, `deploy/README.md`, `docs/updates.md`,
  `docs/linux-niri-host.md`, hosting/ARCHITECTURE/MANUAL/README/known-issues/
  roadmap/CHANGELOG updated; ADR 0028 + review
  `docs/reviews/2026-12-31-phone-terminal-github-updates-review.md`.
- **Verification run:** `gofmt -l .` empty; `go vet ./...` clean; `go test ./...`
  all packages pass (updated `TestPhonePwaRoutes`, new
  `TestParseServeOptionsGitEnv`, `TestLinuxServiceGitAutoUpdateReady`). Playwright
  Edge at 390×844: loopback `--require-key` gate→terminal→add/take→department
  drill-in→info→palette→live search→QR→reminder→connection panel start/passphrase,
  and HTTPS phone-listener passphrase gate→commands; zero overflow/page errors/
  external requests. Committed `test/ui/smoke.mjs` PASS with temp binary + Edge.
  Real env git auto-update smoke PASS: temp working copy/bare remote, pushed a
  new commit, `serve` with `INVC_GIT_*` + `--exit-on-update` rebuilt with real Go,
  staged/verified/activated, exited 0, refreshed binary printed
  `invc git-<sha>` and restarted health matched. `setup-github-updates.sh` tested
  in Git sh with temp HOME + local bare repo (clone/build/env/unit/READY), and
  `sh -n` passes for setup/install/remote/kiosk/station/build scripts.
- **Not run here:** live Arch/niri host unit restart with GitHub remote (no SSH
  target configured) and real systemd `systemctl --user` run of Go build under
  `MemoryDenyWriteExecute`. On the Arch host, run once:
  `sh scripts/setup-github-updates.sh https://github.com/OopsieLazy/invc.git`
  or set `INVC_GIT_DIR` etc. manually; watch
  `journalctl --user -u invc.service -f`.

## Public repo, history sanitization and GitHub settings (2026-12-31)

- **Remote created:** https://github.com/OopsieLazy/invc (public, AGPL-3.0),
  `origin` set to `https://github.com/OopsieLazy/invc.git`; `main` + all 36
  annotated tags pushed (history rewritten before first push; old local commit
  SHAs from earlier notes no longer exist).
- **Sanitized before publishing:** the real tailnet hostname was replaced with
  the `<host>.<tailnet>.ts.net` placeholder; local Windows username paths were
  replaced with `C:\Users\<you>`; the local portable app path was replaced with
  `C:\Apps\INVC`. A Go sanitizer ran over the
  working tree and every commit/tag via `git filter-branch --tree-filter
  --tag-name-filter cat -- --all`; `refs/original` removed, reflog expired and
  `git gc --prune=now`; `git log --all -p` verified no matching internal names.
  GitHub username `OopsieLazy` remains in source/build defaults and remote URL
  (public account identity; commits authored by its noreply address).
- **`.gitignore` hardened:** existing `*.db`/`*.exe`/`*.env`/`dist` rules kept;
  added `*.key`, `*.pem`, `*.crt`, `*.p12`, `*.pfx`, `phone-passphrase.txt`,
  `vapid-private.key`, `tls-selfsigned.*`, `config.json`, `invc.portable`,
  `data/`, `srv.out`, `srv.err`, `*.log`. No secrets/config/db/certs tracked.
- **GitHub settings applied via API:** wiki/projects/discussions off,
  delete-branch-on-merge on, squash/merge/rebase on, auto-merge off,
  allow-update-branch on; secret scanning + push protection enabled, Dependabot
  vulnerability alerts + automated security fixes enabled, private vulnerability
  reporting enabled (non-provider-pattern/validity scans report disabled by
  GitHub on this repo); default workflow token permissions `read` and no
  approving PR reviews; `main` protection requires `verify-linux`,
  `verify-windows`, `ui-smoke` (strict), linear history, no force pushes or
  deletions, conversation resolution, 0 approving reviews; `enforce_admins=false`
  so owner direct pushes still trigger the auto-update host while non-admins use
  PRs.
- **Added `SECURITY.md`** for private vulnerability reporting and secret-handling
  guidance; docs now reference the public repo URL and removed stale "no remote"
  caveats. CI (`ci` + `ui-smoke` jobs) triggered on the initial push.

## Near-real-time sync across station + phones (2026-12-31)

- **Symptom:** all clients share one SQLite store, but the UI loaded once; a
  resistor added on one phone stayed invisible on the station/other phones until
  manual reload/command.
- **Store/server/remote:** `schema.sql` adds one-row `sync_state(id=1, revision)`
  with `sync_log_ai`/`sync_log_au` triggers on `log` (covers all logged mutations
  plus undo/redo) and `SetMeta` bumps revision in the same transaction (shop/UI
  settings). `Store.Revision(ctx)` O(1) read; remote `Store.Revision` over
  `GET /api/v1/revision`; server handler returns `{revision}` behind normal
  auth/phone-listener/rate-limit middleware. Existing DBs get the table/triggers
  idempotently from `schema.sql` on open (schema_version stays 5).
- **Shared `app.html` UI:** polls `GET /api/v1/revision` every 1s while visible
  and idle with a 5s AbortController timeout. On change: refresh current home
  department counts (`loadHome({refresh:true})`), current department table
  (`openDepartment(..., {refresh:true})`), and pinned ITEM BIBLIOGRAPHY sheet
  (`loadInspector(pinnedCid)`), preserving scroll where practical; reloads
  reminders if open. Polling pauses while busy/typing/palette/live search/editor
  open or hidden/backgrounded; visibility/focus listeners trigger immediate
  catch-up. Command scrollback is marked `view.terminalDirty` and never wiped by
  a remote change; half-typed input untouched. Background refresh aborts if a
  user command dirties the view mid-fetch. Live test bug fixed: `syncCanRun`
  must not check `syncBusy` after `syncTick` sets it (refresh had been skipped).
- **Tests:** store `TestRevisionTracksMutationsUndoRedoAndSettings`,
  `TestRevisionMigratesExistingDatabase`; server
  `TestRevisionEndpointAndRemoteStore`; phone page test asserts sync strings.
  Live Edge Playwright: station + two phone pages + HTTPS phone-listener page —
  phone A add → station/phone B home `1 items`; dept rows update on `take`;
  open bibliography sheets update qty on `stock`; station `find` scrollback and
  half-typed input preserved across remote adds; listener mode polls with
  passphrase (`3 items`); zero errors/external requests. Existing phone UI test +
  `test/ui/smoke.mjs` re-run PASS. `gofmt -l .` empty; `go vet ./...`; `go test
  ./...` all packages pass.
- **Docs:** ADR 0029, `docs/reviews/2026-12-31-live-sync-review.md`,
  ARCHITECTURE, API, hosting, MANUAL, README, known-issues, CHANGELOG.
- **Deploy note:** the Linux hub only picks this up after it pulls the commit
  (GitHub auto-update setup must be active, or restart/update manually once).

## GitHub update activation fix on Linux hub (2026-12-31)

- **Diagnosis from live hub:** `GET /api/v1/health` reported
  `version=git-7401b823b40f`, `pendingUpdate=git-73ea1f44bdea`; journal showed
  repeated `update activation failed: stage beside executable: open
  /home/station/.local/bin/invc.new: read-only file system`. Fetch + Go build +
  stage worked; activation was blocked because `deploy/invc.service` had
  `ProtectHome=read-only` and `ReadWritePaths=%h/.config/invc` only (binary lives
  in `~/.local/bin`). Also saw early-boot `git fetch: Could not resolve host:
  github.com` transients; later fetch succeeded and staged.
- **Fix:** unit `ReadWritePaths=%h/.config/invc %h/.local/bin` (with comment);
  test asserts both paths; docs/updates/linux-niri-host/deploy README/
  ARCHITECTURE/known-issues/CHANGELOG updated with troubleshooting.
- **Host action:** copied updated unit to station, `daemon-reload`/restart;
  pending sync commit activated and future pushes auto-update (verified via host
  health/version + journal). During activation the journal also exposed a second
  bug: validating the new candidate while an older pending update existed made
  the candidate auto-apply the pending update to itself and print
  `invc: staged update activated...` instead of `invc <version>`, rejecting a
  valid build until the next minute. `ValidateBinary` now sets
  `INVC_NO_AUTO_APPLY=1`; regression test
  `TestValidateBinaryIgnoresPendingAutoApply` passes.

## Phone listener persistence after auto-update restart (2026-12-31)

- **Symptom from user:** phone page only showed `COMMANDS`; add/other commands
  did nothing. Host SSH/API inspection showed no listener on 8140–8149 and the
  service had restarted at 01:03 for auto-update. Phones were installed against
  the temporary phone-listener URL/port (8140, Tailscale IP) and the PWA service
  worker served the cached page while API fetches failed; `loadHome()` swallowed
  the fetch error and still rendered `COMMANDS`, making it look like the page
  loaded but commands were dead. Logs earlier had iPhone TLS handshake EOFs on
  the listener, confirming phone use; listener was not persisted across restart.
- **Fix backend:** `phoneHostManager` persists enabled state + port to
  `<DataDir>/phone-host.enabled` (0600) on successful `Start()`, removes on
  explicit `Stop()`, preserves on `Close()` (used by `localServer.shutdown()`),
  and `startLocalServer` calls `AutoStart()` which reopens on the saved port
  (falling back to 8140–8149) with same passphrase. `Rotate` keeps saved port and
  rewrites marker when running. Added `.gitignore` for marker. Test
  `TestPhoneHostAutoStartPersistsAcrossRestart` covers marker, same port,
  Close keeps marker, re-autostart, Stop clears marker.
- **Fix frontend:** `loadHome` fetches depts before clearing/rendering, shows
  `error: cannot load departments: ...` plus `phone: check Tailscale/Wi-Fi and
  reload the page` when offline instead of bare COMMANDS, and keeps the last
  good view on transient refresh failure (no blank wipe). Sync refresh already
  skipped on failures.
- **Host recovery action:** after pushing/deploying this build, start the phone
  listener once via loopback host API so the marker is written for the first
  time; then verify it auto-returns on 8140 after a service restart/next update.
- **Verification:** gofmt/vet/go test all pass; phone UI + live sync + smoke
  Playwright tests pass; real host auto-update to this commit then manual
  restart/listener checks recorded here after deploy.

## Live refresh + stock autocomplete + same-bin add stock (2027-01-01)

- **Owner request:** while adding to the DB live updates must not conflict; any
  device's change should auto-refresh the homepage it is on (Linux required typing
  `home` after add); need update/add quantity for stocked items; `add` exact same
  name+bin should straight-update quantity instead of duplicating; autofill should
  keep guessing from current stock as DB grows and Tab should complete without
  sending so it stays editable.
- **Live refresh fix:** `internal/server/app.html` now tracks home rows and
  updates their count/title text in place on refresh (`updateHomeInPlace`), and
  builds department view nodes off-DOM (`buildDeptNodes`) swapping only nodes
  before a `dept-view-end` comment sentinel; trailing command scrollback and typed
  input are preserved. `syncCanRun` no longer blocks on non-empty command input
  (palette/live results still pause); `run()` calls `syncTick(true)` after command
  completion so own `add`/`stock`/`take` refreshes home/department immediately.
  `applyRemoteChange` refreshes home/dept regardless of `view.terminalDirty`; the
  functions only fall back/abort when there is no scrollback-safe container.
  Department refresh also updates dept piece counts from `/depts`. `loadMore`
  inserts continuation rows before the sentinel preserving output order.
- **Add dedupe + update amount:** `cmdAdd` (`internal/cli/items.go`) checks
  normalized exact names via paged shelf-order `Items` queries: explicit `@BIN`
  matches only that bin; no `@BIN` reuses an exact match in the classified
  department/section. Match calls `AdjustQty(+qty)` (logged/undoable stock, no new
  item); explicit different bin still creates a separate item.
  `exactItemsInQuery` handles paging. Existing `stock <ref> <n>` adds and
  `edit <ref> qty=<n>` sets exact; `resolveItem` (`internal/cli/app.go`) now falls
  back to a unique name search (quoted names with spaces work; ambiguity lists
  C-IDs). Help text updated. `/api/v1/items` POST and imports keep insert semantics.
- **Stock-aware autocomplete:** `app.html` adds `completionContext`,
  `stockSuggestion`, `completionFill`, `tabComplete`; input debounce queries the
  existing `GET /api/v1/items?q=...&limit=20&approx=1` (no new route/Store method)
  for commands/bare search. Ghost completes command words, item names (prefix
  matching, quoted fill when needed), C-IDs for reference commands; static
  `GHOST_EXAMPLES` remain fallback. Tab prevents default, accepts completion into
  input (fetching on demand if debounce has not returned), never runs/submits,
  leaves caret at end; live-search rows fallback for non-prefix matches; `/`
  palette Tab still cycles. `onInput` clears live for command contexts and keeps
  live search rows for bare search.
- **Tests/docs:** new `TestAddSameNameBinStocksAndAmountCommands` in
  `internal/cli/cli_test.go`; server HTML assertions for completion/in-place
  sync markers. `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all
  packages pass. Built root `invc.exe` `v1.0.5-dev`; live Playwright Edge test
  against temp server/DB PASS (own add home refresh, duplicate add single item,
  stock name ghost+Tab no-send then edit+Enter, C-ID Tab, remote home/dept refresh
  preserving half-typed input and find scrollback, home fresh counts; zero
  errors/external requests). Committed `test/ui/smoke.mjs` PASS. ADR 0030 +
  `docs/reviews/2027-01-01-live-refresh-autocomplete-add-stock-review.md`;
  README/MANUAL/ARCHITECTURE/known-issues/CHANGELOG updated.
- **Not run:** did not commit/tag/push or deploy to the Arch hub; GitHub
  auto-update will pick this up after the owner commits/pushes `main` (or manual
  deploy). Existing `dev.db`/local station untouched; UI test used temp DB.

## Department Esc/Backspace + explicit classification (2027-01-01 follow-up)

- **Owner request:** department Esc returns straight to home; typing Backspace all
  the way to empty must not exit the department (only Backspace with focus clicked
  off the typing line may exit); items can be classified in a specific department
  (and section) while physically placed in a bin that can house another
  department's item.
- **Esc/Backspace (`internal/server/app.html`):** department Esc clears
  selection/live/menu/input and calls `loadHome()` (guarded for phone panel/sheet
  and editor overlays); focused prompt Backspace on empty only `preventDefault`s;
  document keydown handles Backspace only when target is not INPUT/TEXTAREA/
  contentEditable and returns department/settings view to home. Existing
  `‹ DEPARTMENTS`/`home`/`clear`/fullscreen Esc behavior unchanged.
- **Explicit classification (schema v6, ADR 0031):** owner chose "Explicit dept +
  section" after being shown the data-model impact. `items` gains `class_dept`/
  `class_sec` defaulting to `bin/1000` and `(bin/100)%10`; migration adds columns
  (backfilled from bin for existing rows), classification indexes, moves
  `shelf_counts` triggers onto `items` classification/qty, rebuilds counters, and
  sets `schema_version=6`. `Item` has optional JSON `dept`/`sec` pointer fields;
  `Item.Dept()`/`Section()` prefer classification then bin; `Item.SetClassification`
  helper. `Depts`/`Sections`/`Items(Dept,Sec)`/`SetSection` clear check/
  `reindexDept` use classification; `Bin` remains physical; `NextFreeBin` avoids
  bins used by items or locations. All item writes (add, update, delete undo,
  merge, bulk, legacy import, redo/re-insert/update all) include class columns;
  old undo payloads fall back to bin. `BulkAdd` fast path merges classification
  counters from `items` and recreates the `shelf_ai` trigger on `items`.
- **CLI/API/data/UI:** `add ... [@BIN] [--dept 0-9] [--section 0-9]` chooses free
  bin in the classified section when no `@BIN` and sets classification after bin
  (bin digits unless overridden; duplicate same-name stock logic unchanged).
  `edit <C-ID> dept=1 section=2` maps to `class_dept`/`class_sec`; `edit bin=`/
  `move` keep classification. `info`/`look` print `bin %04d` plus `class d / s`
  labels. CSV/XLSX header appends `dept,sec`; import reads optional dept/sec and
  template sample updated. API Item JSON exposes `dept`/`sec`; POST/bulk accept
  them; PATCH accepts `dept`/`section`/`sec` aliases. Station/phone `itemDept`/
  `itemSec` use JSON classification fields (fallback bin) for category and
  inspector labels while keeping physical bin display.
- **Tests/docs:** new store `classification_test.go` (classification counts,
  filters, search labels, reclassify/section-clear refusal, undo/redo, physical
  move/delete restore, bulk counters, v5->v6 migration), CLI
  `TestClassificationIndependentOfPhysicalBin`, server
  `TestRemoteClassificationIndependentOfBin`; updated shelf-counter invariant and
  schema-version 6 test expectations. ADR 0031 + review
  `docs/reviews/2027-01-01-classification-esc-backspace-review.md`; deepseek.md
  amendment log + invariant updated with owner-approved classification exception;
  ARCHITECTURE/API/MANUAL/README/known-issues/CHANGELOG updated.
- **Verification run:** `gofmt -l .` empty; `go vet ./...` clean; `go test ./...`
  all packages pass; built `invc.exe` `v1.0.5`; Playwright Edge classification
  UI test PASS (home/dept counts by classification, physical bin + category in
  dept row, inspector classification labels, edit reclassify moves counts), plus
  Esc/Backspace test and live refresh/autocomplete/add-stock test PASS. Committed
  `test/ui/smoke.mjs` re-run after final build PASS.
- **Final pre-commit verification (2027-01-01):** `gofmt -l .` empty, `go vet
  ./...` clean, `go test ./...` all packages pass, `go build -ldflags "-X
  main.version=v1.0.5" -o invc.exe ./cmd/invc` -> `invc v1.0.5`, JS syntax OK.
  Isolated CLI smoke (`CLI_SMOKE_OK`: add/take/undo/classification add+info+
  duplicate/stock by name/project build/undo/scan/labels with throwaway
  INVC_DATA_DIR), shared-store smoke (`SHARED_STORE_SMOKE_OK`: token serve,
  phone-style POST item with `dept`/`sec`, remote CLI find/recent/classified
  list), two-version push update smoke (`UPDATE_SMOKE_OK`: v1 -> push v2 ->
  health v2, pending consumed, on-disk binary v2). All four Playwright suites
  re-run PASS. Linux hub pre-check: `invc.service` active, GitHub auto-update env
  keys present, source checkout clean at `4766f17`.
- **Committed/pushed/deployed (2027-01-01):** commit `849576a`
  (`feat: live refresh, stock autocomplete, explicit classification, dept
  navigation`) pushed to `origin/main`. Linux Arch hub auto-updated within the
  minute: journal showed `update git: staged git-849576aebc01` -> activation ->
  systemd restart; `/invc/api/v1/health` reports `version=git-849576aebc01`;
  `~/.local/bin/invc version` matches; checkout `~/.config/invc/src` clean at
  `849576a`; `invc.service` active; Tailscale Serve still proxies
  `https://station.tailc18501.ts.net` -> `127.0.0.1:8139`. Host verification
  (read-only): `/invc/app` contains the new UI (`function itemDept`), API items
  return `dept`/`sec` fields, host DB `stats` = 2 items / 12 pcs / 2 bins /
  0 low / 20 log entries (schema v6 migrated on startup, data preserved), app
  token still protects API. No manual Linux binary copy was needed.

## Home scrollback/history navigation + classification duplicate guard (2027-01-01 follow-up 2)

- **Owner request:** on home after typing/commands, arrows could scroll command
  history/output but locked out department scrolling; Esc should exit the
  command scroll window and allow department arrows; arrows should traverse recent
  commands and Down should eventually return to an empty line; same-name add with
  differing `--dept`/`--section` must not auto-merge.
- **Navigation (`internal/server/app.html`):** added `navBatch` separate from
  `currentBatch`, plus `homeBatch`/`deptBaseBatch`; `browseRows()` uses `navBatch`
  and skips `data-nav-skip="1"` (COMMANDS shortcut row). `run()` after output sets
  `navBatch` to the command batch only when that batch has selectable `.line.idx`
  rows, else keeps the home/dept base batch; Esc on home with a command-output
  batch resets `navBatch=homeBatch`, clears selection/input/live and arms
  department navigation. Department and settings bases set their batch; Ctrl+L
  resets nav batches.
- **History state:** `historyBrowsing`/`histIdx`/`histDraft`/`deptNavPreferred`
  implement Up older / Down newer; Down past newest exits history back to the
  saved draft (empty when started empty); typed input, Tab completion, clearInput
  reset history state; Esc while browsing clears to empty and arms department
  arrows. With empty input after Esc/Down exit, Up/Down select last/first browse
  rows instead of re-entering history until user types; Up/Down when not armed
  enter history as before. Esc priority: dept -> home, history exit, home command
  scope reset, selection, menu/live, typed input, fullscreen.
- **Duplicate classification guard (`internal/cli/items.go`):** computes final
  requested dept/section (explicit flags override bin digits) before duplicate
  matching; existing match requires name + bin/section query + matching
  `Dept()`/`Section()`. Differing explicit classification or default-bin class
  mismatch creates a separate item; matching class still stocks existing qty.
  New CLI regression `TestAddSameNameDifferentClassificationDoesNotMerge`.
- **Docs/tests:** ADR 0032 + senior audit review
  `docs/reviews/2027-01-01-nav-history-duplicate-classification-review.md`;
  ADR 0031, MANUAL, known-issues, CHANGELOG updated. `gofmt -l .` empty; `go vet
  ./...` clean; `go test ./...` all pass; built `invc.exe` `v1.0.6`; JS syntax OK;
  all five Playwright Edge suites PASS (smoke, classification, Esc/Backspace,
  live refresh/autocomplete/add-stock, new history/command-scroll test).
- **Committed/pushed/deployed (2027-01-01 follow-up 2):** commit `95597a9`
  (`fix(ui): restore home arrow navigation and command history browsing`) pushed
  to `origin/main`. Linux Arch hub auto-updated via GitHub: `/invc/api/v1/health`
  reports `version=git-95597a913338`; `~/.local/bin/invc version` matches;
  checkout `~/.config/invc/src` clean at `95597a9`; `invc.service` active;
  `/invc/app` serves the new UI (`historyBrowsing` present); host DB still has
  its data (`stats`: 4 items / 113 pcs / 4 bins / 25 log entries). All local
  checks/smokes above re-ran clean before push.

## Next step

Owner review of v0.9 INVC, then decide whether to:
1. try the real binary on a shop dataset (`import` / `add` / `labels` / `serve`
   behind Tailscale with `tailscale cert` and phone `/scan`),
2. approve or defer the ML Scan Identifier phases in `docs/scanning.md`,
3. tag/copy builds via `scripts/build.sh` and deploy behind the shared proxy using
   `deploy/` templates.

## Known limits

See `docs/known-issues.md`. Key ones: attribution not auth; single shared token;
not encrypted at rest; update push is code execution for token holders; git update
needs Go + git on host; camera scan needs HTTPS + BarcodeDetector; no offline
replica sync by design; Ularis fix verified by Rust tests, not a physical
Tailscale phone/desktop run this session.
