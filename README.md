# INVC

**The inventory command.** One Go binary, one SQLite file, typed commands. No
graph, no dashboard, no browser framework, no account, no telemetry.

INVC is the deliberately stripped-down branch of INV.OS for people who live in a
terminal: same Dewey-style bin numbering, same permanent C-IDs, same transactional
undo, same search — with the graph and web glitter removed. It keeps scanning,
prints QR bin labels, runs alongside other hosted apps under its own base path, and
can update itself automatically from a git checkout or a verified external push.

```
$ invc add "10k resistor" x50
C-001    1101  qty 50    min 0    10k resistor
$ invc take C-001 5
C-001    1101  qty 45    min 0    10k resistor
$ invc undo
undid: took 5 10k resistor (now 45)
$ invc find 10kohm
C-001    1101  qty 50    min 0    10k resistor
```

## Why

An inventory terminal should answer *what is here, where is it, how many, who
changed it* and get out of the way. INVC is small enough to audit, starts
instantly, owns an ordinary database file you can copy, and still works when the
network does not.

## What you get

- **Git-style commands** — one binary, one-shot commands or an interactive prompt.
  Any unknown word is treated as search, never as an error.
- **Dedicated command window app** — `invc station` owns the SQLite database,
  runs the embedded HTTP/scan/update server in-process, and opens its own
  Chromium/Edge app window (`INVC`, default 1024×640) with an embedded single-file
  terminal UI modelled on the original INV.OS shell (department home, live search,
  `/` command palette, stock-aware ghost autofill, clickable rows, prompt in flow),
  where Tab completes command/item names without running the line, rendered
  as a sharp pure-black pane (no blue, crisp 13px monospace). The native OS window
  bar is the single title bar: its title follows `ui.title` (default `Command
  Prompt - INVC`, prefixed with `shop_name`), and the terminal has a classic
  grey/dark scrollbar. The prompt defaults to `{operator}@{shop}>` (for example
  `invc@shop>` or `alice@Corner Shop>`; edit `operator`/`shop_name` or
  `ui.prompt` in `/settings`). From any view, typing `department` or
  `departments` (aliases `dept`, `depts`, `home`, `/department`, `/departments`)
  or `clear`/`cls` clears output and returns to the department selector menu. On wide screens a quiet 310px item inspector sits beside the
  recent activity, with `take 1`, `stock 1`, `count` and `edit` actions; it stays
  out of the way on narrow screens. Clicking a home department row swaps the
  department index for a Fallout-style terminal table with a centered large
  department header and spelled-out pieces count (C-ID/BIN/CATEGORY/TYPE/QTY/
  MIN/VALUE/STATE/NAME headers, clean grid rows with only the green header line
  and a white C-ID/BIN divider, back row or Esc (Backspace off the typing line also
  returns home; backspacing to an empty focused prompt stays in the table),
  cursor-paged `more` rows
  past the page size). Clicking an item opens its
  **ITEM BIBLIOGRAPHY** with a
  HUD-framed photo of the stored component (undoable photo attach/replace/remove,
  also `photo <C-ID> <file>`), description, fields and history. `/settings` opens
  a selectable token menu (shop name, operator, department names, UI colours,
  prompt, page size, title); `/vim` or `/nano` opens the same tokens as an
  editable `settings.cfg` text file. The single native OS bar shows this title
  text; there is no duplicate in-page titlebar. `--fullscreen` hides the OS
  taskbar and window bar; in the window, **`/fullscreen`**/`fullscreen` toggles
  fullscreen/windowed, **`windowed`** (or `/windowed`) returns to the windowed
  1024×640 frame, and pressing **Esc** also returns from fullscreen (the station
  switches the window with the browser's own fullscreen key; Linux Esc needs
  `xdotool`, and F11 always works). Typing **`exit`**/**`quit`** or pressing
  **Ctrl+C** at the prompt closes the station window and stops its local server.
  `--tui` keeps a pure terminal full-screen UI for SSH/kiosk TTYs; `serve` remains
  headless service mode. `scripts/demo-parts.csv` is a 72-part test fixture
  (`invc import scripts/demo-parts.csv`).

![INVC station app window](docs/assets/app-window.png)
- **Self-describing bins** — `1101` = department 1, section 1, drawer 01. Items are
  classified by department/section (defaulting to the bin digits), and can be
  reclassified independently with `add --dept/--section` or `edit dept=/section=`
  so a bin can hold mixed-department items. Rename departments/sections with
  `set dept` / `set section`.
- **Permanent IDs** — `C-001`, `C-002`, ... are never reused, even after
  delete and undo; a printed label always points at one thing.
- **Real undo/redo** — every mutation is one transaction and one log entry;
  imports, project builds and merges undo/redo as one step. Verified snapshots
  (`snapshot`) and offline `rollback` protect the database; scoped API tokens
  (`readonly`/`editor`/`admin`) cover shared clients.
- **Projects / BOM** — add parts to a project, check readiness, and `build` consumes
  the whole bill of materials atomically (or `build --partial`).
- **Search that tolerates typing** — fragments anywhere; `100uf` finds `100µF`,
  `10kohm` finds `10kΩ`.
- **Cycle count and activity log** — count quantities against expected, attribute
  changes with `who <name>` (a claim, not a password), `recent [by <name>]`.
- **Scanning** — print QR labels (`labels`), resolve scanned codes with
  `invc scan` (typed, piped stdin, or USB wedge), or open the bare `/scan` phone page
  on a hosted station. A Machine Learning Scan Identifier plan lives in
  [`docs/scanning.md`](docs/scanning.md).
- **Co-hosting ready** — bind loopback, choose a base path like `/invc`, set a token
  and put it behind your existing reverse proxy beside other apps. No route
  collisions.
- **Automatic updates** — `serve` can poll a git repo (fast-forward + rebuild) or
  accept verified pushed binaries; both stage, checksum, validate, activate and
  restart automatically. On a Linux hub, run `scripts/setup-github-updates.sh
  <repo-url>` once and pushing a commit to GitHub refreshes the service within a
  minute with no SSH copy.
- **Custom fields + tags** ? define workflow fields (`field add material Material`),
  set values on items (`field set C-001 material PLA`), tag them, and search all
  of it; values are reindexed on change and undo/redo with the item history.
- **Observability** ? `/api/v1/metrics` counters + optional JSON access log
  (`--access-log`), with no tokens/bodies logged.
- **Shared store for phones/laptops** — another `invc` can attach to the station over
  HTTP (`-server`), and the phone page writes the same SQLite database. No
  local-only replica drift. The station app and phone pages poll an O(1) revision
  counter once a second, so home counts, department tables and open item
  bibliography sheets refresh across all devices in near real time while idle,
  including the device's own home counts right after its own `add`/`stock`/`take`
  (command scrollback and typed input are left alone). `add` with the exact same
  name in the same bin stocks the existing item instead of duplicating it;
  `stock` adds quantity and `edit <C-ID> qty=<n>` sets an exact quantity. The `/phone` PWA is the station command terminal
  shrunk into a vertical phone screen: department selector, prompt with `add`/
  `take`/`stock`/`info`/`find` and the `/` palette, live search, a full-screen
  ITEM BIBLIOGRAPHY sheet (photo/attachments/actions) on `info`/row tap, plus
  QR/reminder/connection buttons and a passphrase gate on the phone listener. `invc station
  --attach [URL]` opens the command window
  against a shared Linux/niri host without a local database (`--kiosk` locks
  fullscreen; see `docs/linux-niri-host.md`). A portable Windows remote client
  (`scripts/build-portable-windows.ps1`) carries its own `data/` config and
  `invc-desktop.exe` GUI launcher so its Desktop shortcut opens only the app
  window with the INVC icon (no console/cmd window).

## Quick start

Requires Go 1.27+ to build. Pure-Go SQLite means no CGO and easy cross-compiles.

```bash
go build -ldflags "-X main.version=v0.1.0" -o invc ./cmd/invc
./invc help                 # command reference
./invc add "10k resistor" x50
./invc list
./invc project new drone
./invc project add drone C-001 2
./invc build drone
./invc undo
```

No arguments opens the interactive prompt. Piping lines runs them as a script.

## Everyday commands

| Command | What it does |
| --- | --- |
| `add <name> [xN] [@BIN] [--dept N] [--section N] [--min N]` | add an item, auto-filing by keyword into the Dewey sections; explicit `--dept`/`--section` can classify it independently of the physical bin; exact same name in the same bin adds to its qty instead of duplicating |
| `take <C-ID\|bin> <n>` · `stock <C-ID\|bin\|"name"> <n>` | off the shelf / add stock to an existing item (`edit <C-ID> qty=<n>` sets an exact amount) |
| `find <text>` or just type | substring search across name, value, package, part, notes, bin, shelf labels |
| `list [dept\|section\|bin]` · `low [scope]` | browse inventory or low stock |
| `info <C-ID\|bin>` · `map` · `bins` · `stats` | inspect detail, shelf tree, bins, totals |
| `look [at\|in\|for] <C-ID\|bin\|scope\|text>` · `examine`/`inspect`/`x` | shelves, item, bin, scope listing, or search (also `look up` codes) |
| `check [on] <C-ID\|bin\|text> [actual]` · `verify` | audit stock/count history; with actual records a count like `count` |
| `photo <C-ID> [file\|rm]` | attach/replace/remove the stored component image (shown in ITEM BIBLIOGRAPHY; undoable) |
| `labels [scope] [--items] [--barcode qr\|code128\|both] [--size WxH] [-o file]` · `scan [--watch] <code>` | printable QR/Code128 labels (modes + mm size, e.g. `--size 62x29`); continuous stdin scanner loop (`--watch --action take --qty 1`) |
| `attach <C-ID> [file\|rm <id>]` | list/add/remove multiple datasheet/file attachments (pdf/images/text/zip, max 8 MiB, undoable) |
| `report [dept\|section\|bin]` · `tutorial` | stock/valuation report grouped by department/supplier + low list; guided tour |
| `remind [add <text> --in 2h\|--due 2026-12-30T09:00]` · `remind done <id>` | reminders stored in SQLite; phone PWA Web Push alerts when due (iPhone requires installed HTTPS PWA, iOS 16.4+) |
| `settings [list\|get <key>\|set <key> <value>]` | shop name, operator, department names (`dept.0..9`), prompt template, title, page size, UI colours |
| `move <C-ID> <bin>` · `edit <C-ID> field=value` · `del <C-ID>` | re-bin, edit, delete (undo restores) |
| `undo` · `recent [by <name>] [n]` · `who <name\|->` | reverse last change, activity log, attribution |
| `redo` | reapply last undone change (new mutation clears redo) |
| `snapshot [name]` / `rollback <name> --yes` | verified snapshots and offline rollback with safety backup |
| `token [list\|add\|revoke]` | scoped API tokens: readonly/editor/admin |
| `field [list\|add\|set\|show\|rm]` | custom fields (searchable, undoable) |
| `tag <C-ID> [add\|rm <tag>]` | searchable item tags |
| `project new/<name>/add/use/rm/del/done` · `build <name>` | bill of materials and atomic build |
| `count <C-ID\|bin> <actual>` · `countlog` | cycle count and discrepancy history |
| `import <file.csv\|tsv>` · `export [file]` · `template` | spreadsheet in/out |
| `backup <file>` · `db` · `health` · `doctor` · `merge` | safety and maintenance |
| `labels [scope] [-o file.html]` · `scan <code>` | printable QR bin labels and code lookup/actions |
| `serve --base-path /invc --token ...` | headless shared API + bare `/scan` page |
| `station [serve flags]` | station app: DB + server + dedicated command window (`--tui`, `--no-window`, `--fullscreen`) |
| `update` · `push-update` | auto-update status, git check, stage, apply, external push |

Full reference: [`MANUAL.md`](MANUAL.md).

## Station app (command window)

```bash
invc station --base-path /invc --token ...     # DB + server + dedicated INVC app window
invc station --fullscreen                      # fullscreen hides OS bar; Esc returns to normal 1024×640 window
invc tui                                       # pure terminal full-screen UI (SSH/kiosk tty)
scripts/invc-station.sh                        # Linux fullscreen launcher
```

`station` starts the embedded HTTP/scan server in-process, then opens the embedded
command UI (`<base>/app`) in Chromium/Edge app mode — its own `INVC` window with a
pure-black cmd terminal look (no blue, square corners, crisp monospace), classic
grey/dark scrollbar, native OS window bar titled from settings, department home +
COMMANDS row, live item search, `name@name>` prompt
(`{operator}@{shop}>`, fallback `invc@shop>`), `/` command palette, ghost
examples, block cursor, clickable rows, history/Tab completion, the `key`
command/token bar, `/settings` token menu and `/vim`/`/nano` `settings.cfg`
editor, and the wide-screen item inspector (preview on selection, pin on open,
`take 1`/`stock 1`/`count`/`edit` actions, recent activity). All commands execute
through the same Go CLI dispatcher.
Piped/non-TTY with `--tui` gives a plain command loop for scripts/tests;
`--no-window` is headless serve mode. Closing the window leaves the station server
running; stop it with `exit`/`quit` or Ctrl+C at the window prompt, or
Ctrl+C/Stop-Process in its console. If no Chromium-family browser is found,
station falls back to the OS default browser URL. See
[`docs/hosting.md`](docs/hosting.md), ADR 0006 (TUI), ADR 0007 (window frontend),
ADR 0008 (original terminal shell layout), ADR 0009 (pure-black cmd palette),
ADR 0014 (real fullscreen + Esc), ADR 0015 (taste-guided item inspector) and
ADR 0021/0022 (settings tokens/editor, Excel department grid, single native OS bar).

Install helpers: `scripts/install-linux.sh [--service]` (needs Chromium/Chrome/Edge
for the app window and `xdotool` for Linux fullscreen Esc/windowed; otherwise use
`invc station` windowed, `--tui`, or the default browser fallback) and
`scripts/install-windows.ps1`; CI workflow in `.github/workflows/ci.yml`.

Quick Linux install from the bundled tarball (built on Windows as
`dist/invc-v0.9.4-linux-amd64-install.tar.gz`):

```bash
tar -xzf invc-v0.9.4-linux-amd64-install.tar.gz
cd invc-v0.9.4-linux-amd64
./scripts/install-linux.sh            # adds --service for systemd user unit
invc-station                          # fullscreen station window
# or: invc station / invc -db ~/.config/invc/invc.db station / invc --tui
```

## Hosting beside other apps

```bash
invc -db /srv/invc/invc.db serve \
  --addr 127.0.0.1:8139 --base-path /invc --token "$(openssl rand -hex 32)"
```

Routes live at `/invc/api/v1/...` and `/invc/scan`; put it behind your existing
Caddy/nginx next to your other apps. Tailscale + `tailscale cert` gives phones
HTTPS so the camera scanner works. Details and templates are in
[`docs/hosting.md`](docs/hosting.md) and `deploy/`.

## Automatic updates

- **Git repo / GitHub:** `invc serve --git-dir /path/to/invc-checkout` (or
  `INVC_GIT_DIR`/`INVC_GIT_REMOTE`/`INVC_GIT_BRANCH` in the service env) fetches
  the remote, fast-forwards only when clean, rebuilds into a staged binary,
  validates it, then activates and restarts `serve`. On a Linux hub
  `scripts/setup-github-updates.sh <repo-url>` configures the checkout, env, unit
  and restart in one step.
- **External push:** `invc push-update invc-new.exe --to https://host/invc --version v1.2.3 --token ...`
  (or `POST /invc/api/v1/update` with SHA-256 + version headers). The server verifies
  checksum and that the candidate answers `invc <version>`, stages it, swaps it in
  with a `.old` backup, and restarts itself.
- **Inbox drop:** `--inbox /path` watches a folder for a manifest + binary.

See [`docs/updates.md`](docs/updates.md).

## Repository docs

- [`MANUAL.md`](MANUAL.md) — command and operations manual
- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — components, boundaries, invariants
- [`docs/roadmap.md`](docs/roadmap.md) — approved scope and deferred work
- [`docs/BUILDPLAN.md`](docs/BUILDPLAN.md) — ordered engineering build plan and release gates
- [`docs/reviews/2026-12-26-senior-audit.md`](docs/reviews/2026-12-26-senior-audit.md) — senior audit findings and resolutions
- [`docs/HANDOFF.md`](docs/HANDOFF.md) — current verified state and next step
- [`docs/scanning.md`](docs/scanning.md) — scanning today and ML Scan Identifier plan
- [`docs/sync.md`](docs/sync.md) — shared-store model and the Tailscale phone fix
- [`docs/known-issues.md`](docs/known-issues.md) — honest limits
- [`docs/api.md`](docs/api.md) — HTTP API reference for hosted mode/scan page
- [`docs/decisions/`](docs/decisions/) — ADRs
- [`docs/skills.md`](docs/skills.md) — repo-scoped skills
- [`CONTRIBUTING.md`](CONTRIBUTING.md) — verification gate, commit standard, release timeline

## Building and verifying

```bash
gofmt -l .                      # must be empty
go vet ./...
go test ./...
go build -ldflags "-X main.version=v0.1.0" -o invc ./cmd/invc
./scripts/build.sh [version]    # 6 binaries + 6 release tarballs in dist/ with SHA256SUMS
scripts/build.ps1 -Version vX   # Windows host: 6 binaries + 6 release zips + SHA256SUMS
```

Each release archive contains the target binary (`invc.exe` or `invc`), `README.md`,
`LICENSE`, and `MANUAL.md`; signing and GitHub publishing remain owner ops.

## Licence

**AGPL-3.0.** Use it, read it, change it, run it in your shop. If you run a modified
version somewhere other people can reach it, offer them your changes too. No
warranty; see [LICENSE](LICENSE).
