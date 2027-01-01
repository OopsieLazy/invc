# INVC â€” the manual

One Go binary, one SQLite file, typed commands. INVC is the command-first branch of
INV.OS: it keeps the Dewey bins, permanent C-IDs, transactional undo, search,
projects, labels, scanning, and shared LAN/phone access, and drops the node graph and
browser UI. Everything below describes what the current build actually does.

---

## 1. Running it

```bash
invc                                  # interactive prompt (or run piped lines)
invc add "10k resistor" x50           # one-shot command
invc station                           # full-screen station app (DB + server + cmd UI)
invc -db shop.db list                 # pick a database
invc -server https://shop.ts.net/invc find resistor  # use a shared station
invc -token <secret> serve --base-path /invc
invc version
invc help
```

Global flags (before the command):

| flag | what it does |
| --- | --- |
| `-db <path>` | SQLite database file (default: OS config dir `invc/invc.db`) |
| `-server <url>` | attach to a running INVC server; no local database is used |
| `-token <secret>` | token sent as `X-INVC-Token` to a server |
| `-as <name>` | attribution name for this invocation (`who` is the persistent form) |
| `-version` / `--version` | print version and source URL |
| `-h` / `--help` | show `help` |

Environment variables override config, flags override environment:
`INVC_DB`, `INVC_SERVER`, `INVC_TOKEN`, `INVC_AS`, `INVC_DATA_DIR`.
`INVC_DATA_DIR` changes where config, default DB, and staged updates live (useful for
tests and service accounts). `INVC_NO_AUTO_APPLY=1` stops a one-shot command from
applying a staged update at startup. `serve`/`station` also read
`INVC_GIT_DIR`, `INVC_GIT_REMOTE` (default `origin`) and `INVC_GIT_BRANCH`
(default `main`) as the git auto-update source when the matching CLI flags are
not given; `deploy/invc.service` uses these keys so a GitHub checkout refreshes
without editing ExecStart.

Where things live: `invc config` prints the paths. Default data directory is the
OS user config directory plus `/invc` (Windows `%AppData%\invc`, Linux
`~/.config/invc`). The database is an ordinary SQLite file â€” copy it, back it up, put
it on a USB stick. In remote mode `invc db` prints the server URL instead.

Interactive mode reads one command per line with the same parser and quotes as
one-shot mode. `exit`/`quit` leaves; Ctrl+C stops `serve`.

**Station application:** `invc station [serve options]` starts the local SQLite
store and the embedded HTTP server in-process, then opens the embedded command UI
(`<base>/app`) in its own Chromium/Edge app window (title `Command Prompt - INVC`
by default) -- the same dedicated-window model as original INV.OS, with the
original terminal shell interactions on a pure-black terminal pane that fills the
whole window (no blue, square corners, crisp 13px monospace with ligatures
disabled, restrained grey text with yellow warnings and red errors). There is one
native OS window bar; the page has no duplicate in-page titlebar and updates the
native window title from `ui.title` (prefixed with `shop_name` when set). The
terminal scrollbar is a classic 16px grey/dark track and thumb. The prompt
defaults to `name@name>` shape via the template `{operator}@{shop}>` (for example
`invc@shop>` until you set names, then `alice@Corner Shop>`); echoed commands use
the same prompt. The window
has a department-index home screen with a COMMANDS row, scrolling output with
colored line classes and clickable C-ID rows, live item search as you type, a `/`
command palette (filter, fill or run), stock-aware inline autofill and a block
cursor on the empty prompt, and the prompt as the last line of output (not a
pinned bar). The ghost completes command words and item names/C-IDs already in
stock as you type; Tab accepts the completion into the prompt without sending it
so you can keep editing (static examples remain the fallback).
Keyboard list navigation: Up/Down select department, list, live and menu rows
(selected row scrolls into view), Enter or Space activates the selected row,
PageUp/PageDown scroll the terminal, and Space types normally when nothing is
selected. On the home screen, Up/Down also walk recent command history: Up moves
older, Down moves newer and past the newest returns to an empty line. Esc exits
command-history/command-output scrolling (clearing the line) and arms department
arrows so the next Up/Down selects department rows; command-result rows from the
last command remain selectable until Esc. In a department view, Esc returns
straight to the department selector home; elsewhere Esc peels back one layer at
a time: selection, then palette/live results, then typed input/history, then
(when nothing is left to clear) it leaves fullscreen and returns to the normal
1024x640 window. Type `help` for all
commands; `clear` (or `cls`) clears output and returns to the department selector
home; typing `department` or `departments` (also `dept`, `depts`, `/department`,
`/departments`, `home`) from any view also returns to the department selector
menu, as does the `‹ DEPARTMENTS` back row. While the prompt is focused,
Backspace only edits the line (backspacing all the way to empty stays in the
department/settings view); Backspace with focus clicked off the typing line still
returns to the selector. Up/Down history; Tab completes commands/stock names
without running the line; Ctrl+L/U/W/A/E line keys; Ctrl+C closes the station window and stops its local
server (Ctrl+C inside the settings editor still copies). Every command goes to
`POST <base>/api/v1/command` and
runs through the same Go CLI dispatcher. An access token can be set with the `key`
command (stored only in that window profile). On wide windows an item inspector
sits beside the terminal: selecting an inventory row previews its bin,
department/section, stock, fields, notes, recent activity and timestamps;
clicking a row or running `info C-###` pins it; `take 1` and `stock 1` run those
commands and refresh the panel, while `count` and `edit` fill the prompt so you
can supply the value. `close` hides the panel and `clear` closes it too and
returns to the department selector. The rail
is hidden at 900px and narrower so small windows keep the single-column terminal.
On the home screen, clicking a department row (or selecting it and pressing
Space/Enter) swaps the department index for a Fallout-style terminal table: a
`‹ DEPARTMENTS` row (or Esc in the department view, or Backspace with focus off
the prompt) returns home, a centered
banner shows kicker `DEPARTMENT n`, the large department name and `N items | M
pieces` (`pieces` spelled out), and up to `ui.page_size` items (default 100) are
listed under the column headers `C-ID`, `BIN`, `CATEGORY`, `TYPE`, `QTY`, `MIN`,
`VALUE`, `STATE`, `NAME` (category = section label, type = package/footprint,
LOW highlighted). The table keeps the green header line and drops the grey
column/row grid lines; a 2px white divider splits C-ID from BIN in the rows below
the green line. Header and rows share the same base font size so `ch` tracks
align, and at <=760px only C-ID/BIN/QTY/NAME remain. When a department has more items a
clickable/selectable `more (shown of total)` row loads the next page with cursor
paging (no repeated command echo). Clicking an
item row (or running `info C-001`) opens/refreshes the wide-screen **ITEM
BIBLIOGRAPHY** beside the terminal: C-ID/name, a HUD-framed photo of the stored
component (or `no stored image` with `add image`), stock/location/fields,
`description` (notes), recent activity, timestamps and actions. Photo buttons
downscale a chosen image to 640px JPEG and store it in SQLite; `replace image` /
`remove image` work the same way and are undoable. Type `/fullscreen` (palette row
or Enter) or plain `fullscreen` to toggle fullscreen from inside the window; type
`windowed` (or `/windowed`, `/window`) to return to the 1024x640 window, and Esc
also leaves fullscreen. Typing `exit` or `quit` (or `/exit`, `/quit`) closes the
station window and stops its local server; Ctrl+C at the prompt does the same.
Type `/settings` (or `settings`) to open
the selectable **settings menu**: every token with its current value, plus
`edit settings file` and `access token`; choosing a row fills
`settings set <key> ` in the prompt; Backspace off the typing line returns home.
Type `/vim` or `/nano` (or `vim` / `nano` / `settings edit`) to open the
full-screen `settings.cfg` editor (line-number gutter, status bar): edit
`key = value` lines and press Ctrl+S to save changed keys and apply UI tokens;
Esc warns once on unsaved changes and closes/discards on the next press.

Station flags (in addition to the `serve` options below): `--fullscreen` (alias
`fullscreen` command) starts the app window fullscreen, hiding the OS
taskbar/title bar; `--kiosk` locks fullscreen and disables exit/quit/windowed
(`kiosk` command alias); `--attach [URL]` / `--remote [URL]` opens a client
window against an existing server (`URL` or `config server`) and never opens a
local database or starts a local server/updater/backup loop (dedicated
`window-attach` profile; first run enter the API token once). `exit`/`quit`/
Ctrl+C in attach mode only close the client window; the server keeps running.
The Windows portable client (`scripts/build-portable-windows.ps1`) ships
`invc-desktop.exe`, a GUI-subsystem twin of the same binary with the embedded
INVC icon: its Desktop shortcut runs `invc-desktop.exe station --attach`, so no
cmd/console window pops up and the app window/taskbar uses the INVC icon (the
hub must run v1.0.0+ so `/app` serves that favicon). The console `invc.exe`
stays in the folder for terminal CLI commands.
In `--kiosk`/attached pages `?attach=1`/`?kiosk=1`, Esc/windowed/fullscreen and
exit/quit are blocked client-side and non-loopback attached clients explain
that phone-host controls live on the station host; typing `fullscreen`/`/fullscreen` again or `windowed` returns to
the windowed 1024x640 frame (Esc also leaves fullscreen). `--tui` (alias `tui`)
runs the native full-screen terminal UI instead (alternate screen, header,
scrollback, prompt) for SSH/kiosk TTYs or when no browser window is available;
`--no-window` runs headless serve mode. On Linux `scripts/invc-station.sh` runs
`invc station --fullscreen`; the station expects Chromium/Chrome/Edge for the
dedicated app window and `xdotool` (X11/XWayland) for synthetic F11 used by
Esc/windowed/fullscreen. Without them use `invc station` windowed, `invc tui` /
`--tui`, or native F11; `exit`/`quit`/Ctrl+C close still work without xdotool.
`scripts/install-linux.sh [--service]` installs the binary, sibling-resolving
launcher and desktop entry under `~/.local`; all modes share the default data dir
`~/.config/invc` (same DB/config/env). Leaving fullscreen with Esc works out of the box on
Windows; on Linux it needs `xdotool` (macOS needs Accessibility permission for
System Events), and the browser's own F11 (Linux/Windows) or Ctrl+Cmd+F (macOS)
always works as a fallback. Typing `exit`/`quit` or Ctrl+C at the station prompt
closes the dedicated window and stops the local server; closing the window with
its OS close button still leaves the server running (use Ctrl+C/stop the process,
as with the original launcher). In headless `serve`/`station --no-window` there is
no station window to close, so `exit`/`quit` only leaves the CLI/TUI. If no
Chromium-family browser is found, station falls back to the default browser URL
(the same UI page). Non-TTY stdin/stdout with `--tui` runs the same station server
and command loop without ANSI redraws (scripts/tests).

---

## 2. The idea in one minute

- **Just type to search** â€” any fragment matches name, value, package, part number,
  notes, bin, department/section labels, and C-ID. `find <text>` is the explicit form.
- **Typing is never punished** â€” an unknown first word is treated as a search.
- **Bins are self-describing** â€” `1403` is department 1, section 4, drawer 03.
  Category is derived from the number, never stored separately.
- **C-IDs are permanent** â€” `C-001`, `C-002`, ... auto-increment and are never
  reused, even after delete and undo. Printed labels stay true forever.
- **Every mutation is undoable** â€” one transaction and one log entry. Import, build,
  merge, bulk maintenance and undo back out as one step.

### Command grammar

```
invc <global flags> <command> [args...]
```

Most commands accept a C-ID (`C-001`, `C-1`, `#1`), a plain item id, or a 4-digit
bin number. A bin reference works for item commands only when that bin holds exactly
one item; otherwise INVC asks you to name the C-ID. A 1-digit scope is a department
(`1`), 2 digits a section (`15`), 4 digits a bin (`1501`).

---

## 3. Everyday commands

### Finding

| command | result |
| --- | --- |
| *(any unknown word)* Â· `find <text>` Â· `search <text>` | fragment search, sorted by bin |
| `list` Â· `ls` Â· `l` `[scope]` | items sorted by bin (200 default; `--all` for the full result) |
| `list <dept>` / `list <section>` / `list <bin>` | focused shelf/bin listing |
| `low [scope]` | items with `qty <= min` |
| `bins` | distinct bins with item and piece counts |
| `map` Â· `sections` Â· `shelves` | department/section tree with live counts |
| `info <C-ID\|bin>` | full detail card plus last five log entries; bin shows contents |
| `look [around]` Â· `look map` Â· `examine`/`inspect`/`x` | context viewer: no target maps shelves; `look [at] C-001` shows info; `look [in] bin 1101` shows bin contents; `look 1` or `look 15` lists department/section; `look text` / `look for` / `look up` searches or resolves a C-ID/bin/`INV:` code |
| `check [on] <C-ID\|bin\|text>` Â· `verify` | read-only stock audit: bin/labels, qty vs min and LOW state, last counted, recent count history; `check <ref> <actual>` records a cycle count exactly like `count` (one transaction + undo); `check` / `check low [scope]` lists low stock; `check health` shows health |
| `stats` | items, pieces, bins (physical placements), low, projects, log size, database bytes |
| `health` | store check and path |

Search normalization folds typing shortcuts: `Âµ` â†’ `u`, `Î©`/`Ï‰` â†’ `ohm` (so
`100uf` finds `100ÂµF` and `10kohm` finds `10kÎ©`). 3+ character fragments use the
SQLite FTS5 trigram index; shorter fragments use LIKE, so one- and two-character
searches still work.

### Changing

| command | result |
| --- | --- |
| `add <name> [xN] [@BIN] [--dept 0-9] [--section 0-9] [--qty N] [--min N] [--value V] [--pkg P] [--part P] [--supplier S] [--source S] [--link L] [--notes T]` | add an item; without `@BIN`, keyword-classifies into a Dewey department/section and takes the next free drawer (`xx01` upward). `--dept`/`--section` set the item's classification independently of the physical bin, so it can be classified in one department/section while stored in another department's bin. If the exact same normalized name already exists with the same bin/section and classification, its quantity is increased instead of creating a duplicate item; a differently specified classification creates a separate item |
| `take <C-ID\|bin\|"name"> <n>` | subtract stock (clamped at 0) |
| `stock <C-ID\|bin\|"name"> <n>` · `add-stock` | add stock to an existing item (a unique quoted/name token also resolves) |
| `photo <C-ID> [file\|rm]` | report, attach/replace (`file`: jpeg/png/webp/gif, max 8 MiB) or remove the stored component image; undo reverts; shown in ITEM BIBLIOGRAPHY |
| `attach <C-ID> [file\|rm <id>]` | list/add/remove datasheet/file attachments (pdf, images, text/csv/json/zip/octet-stream; max 8 MiB; sanitized names; active HTML/SVG/XML rejected; undo restores bytes); station inspector and `/phone` detail also add/get/remove attachments |
| `labels [scope] [--items] [--barcode qr\|code128\|both] [--size WxH] [-o file]` · `scan [--watch] <code>` | printable labels with QR, Code128B barcode or both, width×height in mm; `--watch` keeps reading scanner lines from stdin (`--action take --qty 1`, etc.) |
| `move <C-ID> <bin>` | re-bin/consolidate an item into one bin |
| `move <C-ID> <bin> <qty>` | move qty from the primary bin to another bin (partial split) |
| `split <C-ID> <bin> <qty>` | split qty from the primary bin into another bin; undo restores the split |
| `locations <C-ID>` (`loc`, `locs`) | list per-bin quantities and mark the primary bin |
| `alternate <C-ID>` / `alternate add\|rm <C-ID> <alt C-ID>` | list/add/remove substitute parts (undoable) |
| `field [list]` / `field add <key> <label>` | list or define/rename a custom field (key starts a-z, then a-z/0-9/_/-; label required) |
| `field set <C-ID> <key> <value>` / `field show <C-ID>` / `field rm <C-ID> <key>` | set/list/clear a searchable custom field value (undoable; reindexed) |
| `tag <C-ID>` / `tag <C-ID> add\|rm <tag>` | list/add/remove lowercase searchable tags (optional leading `#`; undoable) |
| `snapshot ...` / `rollback ...` / `token ...` | see history/snapshots/tokens section below |
| `edit <C-ID\|"name"> field=value ...` | edit `name, bin, dept, section, qty, min, value, pkg, part, supplier, source, link, notes` (`field value` pairs also accepted); `edit C-001 qty=50` sets an exact amount and `edit C-001 dept=1 section=2` reclassifies without moving the physical bin |
| `del <C-ID>` Â· `rm` Â· `delete` | delete; `undo` restores the same C-ID and fields |
| `undo` (`u`) | reverse the most recent reversible mutation |
| `redo` | reapply the most recent undone mutation (a new mutation clears redo) |
| `who [name]` Â· `who -` | show/set/clear the attribution name (saved in client config, not a password) |
| `recent [n]` Â· `recent by <name>` Â· `recent <C-ID>` | activity log, newest first (max 1000 per call) |
| `set dept <0-9> <label>` Â· `set section <code> <label\|->` | rename departments/sections; clearing a non-empty section is refused |
| `count <C-ID\|bin> <actual>` | record a cycle count; logs discrepancy and can be undone |
| `countlog [n]` | recent count discrepancies |
| `settings [list\|show]` · `settings get <key>` · `settings set <key> <value>` | settings tokens: `shop_name`, `operator`, `dept.0..9`, `ui.prompt`, `ui.page_size` (10–500), `ui.title` and hex colour tokens `ui.color.bg/fg/dim/bright/accent/green/yellow/red/title_bg/title_fg/title_border/scroll_track/scroll_thumb` |

`add` quoting: quote names with spaces (`add "10k resistor" x50`). Qty can be
`x50`, `x 50`, or `--qty 50`. `--bin` is not a flag; use `@1101`.
`--dept 1 --section 4 @3201` classifies the item in department 1/section 4 while
its physical bin stays `3201`; `move`/`edit bin=` relocate stock physically and
keep the classification, while `edit dept=`/`edit section=` reclassify it.
Departments are 0â€“9 and sections are the tens digit inside a department (the section
code is two digits like `15`).

### Projects / bills of materials

| command | result |
| --- | --- |
| `project new <name>` Â· `create` Â· `start` | create and make active |
| `project list` | all projects with status, part count, active marker |
| `project <name>` | readiness report (`need`, `have`, `SHORT`, bin, C-ID) and ready %, recursive subassembly lines, docs count |
| `project add "<name>" <C-ID\|bin> [need]` | add/update a BOM line; `need` can be `2`, `x2`, or `2x` |
| `project rm "<name>" <C-ID\|bin>` | remove a BOM line |
| `project component "<parent>" "<child>" [qty]` | use qty copies of another project as a subassembly; recursive BOM; self/cycles rejected |
| `project unlink "<parent>" "<child>"` | remove a subassembly link (undo restores) |
| `project doc "<name>" [file\|rm <id>]` | list/add/remove project docs/drawings/gallery attachments (same allowlist/8 MiB/undo; API `/projects/{pid}/docs`) |
| `project use <name>` Â· `active` | mark/show active project (`build` with no name uses it) |
| `project done <name>` | set status `done` |
| `project rename "<old>" "<new>"` Â· `project note "<name>" <text>` | metadata |
| `project del <name>` | delete project and BOM; undo restores both |
| `build [<name>] [--partial]` | consume the whole BOM in one transaction. Non-partial refuses on shortage and leaves stock untouched. `--partial` takes what exists. One `undo` restores every piece and the project status. |

Quote multi-word project names as a single argument to `project add/rm/rename/note`;
`project <name>` accepts the remaining words joined.

### History, snapshots and scoped API tokens

`undo` and `redo` walk the log linearly: a new mutation after an undo clears
stale redo snapshots so an old branch can never resurrect over new work. `redo`
re-applies the oldest undone entry (the reverse of the last undo).

Snapshots are verified SQLite copies under `DataDir/snapshots/` with JSON
sidecars (SHA-256, byte size, schema version). `rollback` is intentionally
offline: stop the station/close INVC, confirm `--yes`, and run it on the machine
holding the database (`invc -db <path> rollback <snapshot> --yes`). It refuses
when `-wal`/`-shm`/`-journal` exist, takes a verified safety backup first, and
verifies the restored file. The HTTP API exposes admin snapshot list/create/verify
but returns 409 for online rollback.

Scoped API tokens are for shared hosting/desktop clients: static `--token` stays
admin; `token add <name> --role readonly|editor|admin` prints an `invc_...`
secret once. `readonly` is GET/head only, `editor` writes data except admin
operations (tokens, snapshots/rollback, update push, meta writes, phone host
controls, station quit, admin CLI commands via `/command`), `admin` does
everything. Requests without `X-INVC-Operator` are attributed to the scoped
token name; revocation is immediate and undoable.

### Linux host + attached desktop/kiosk (M35 partial)

`invc station --attach [URL]` is a pure client for a shared Linux server: no
local SQLite, server, updater, backup loop or phone host; it opens
`<server>/app?attach=1` in a dedicated Chromium-family window with profile under
`DataDir/window-attach/`. Configure the target with `invc config server
https://host/invc` + `invc config token <token>` (or pass `--attach URL`), then
enter the token once in the window. `--kiosk` / `invc kiosk` locks fullscreen and
disables exit/quit/windowed. On Linux, Chromium uses Wayland Ozone when
`WAYLAND_DISPLAY` is set, fullscreen toggling prefers `niri msg action
fullscreen`, and `scripts/invc-kiosk.sh` waits for `/api/v1/health` then loops
the attached kiosk window (see `deploy/niri-invc.kdl` and
`docs/linux-niri-host.md`). Real Arch/niri host smoke is still pending.

### Multi-location stock and subassemblies

An item can live in several bins at once: `items.qty` is the total and
`items.bin` is the primary bin; `item_locations` rows sum to the total. `split`
moves stock from the primary bin into another bin, `move <C-ID> <bin> <qty>` moves
from the primary bin, and `move <C-ID> <bin>` consolidates the whole item. Taking
stock consumes the primary bin first, then overflow bins, and promotes the lowest
remaining bin; builds/counts/edits/merge/delete/undo all restore exact splits.
`labels` still labels the primary bin and `list <bin>` filters by primary bin, so
use `locations C-###` for the full distribution.

Projects can include other projects (`project component "Top" "Sub" 2`): BOM
reports and `build` expand leaf items recursively, multiply quantities and sum
duplicates; cycles/self-links and nesting over 12 levels are refused. Project docs
are stored in the same `attachments` table with a project id (earlier item
attachments remain visible in station inspector and `/phone`).

### Observability and access logs

`GET <base>/api/v1/metrics` returns process counters (requests, client/server
errors, latency avg/max, in-flight, status buckets, uptime) plus live database
counts/bytes. Start serve/station with `--access-log` (or `INVC_ACCESS_LOG=1`) to
emit one JSON line per request to stderr: `ts`, `method`, `path`, `status`,
`bytes`, `duration_ms`, `remote`. Tokens, request bodies and query strings are
never logged. Metrics are in-memory per process and reset on restart.

### Data in and out

| command | result |
| --- | --- |
| `template` | print the canonical CSV header and an example row |
| `import <file.csv\|.tsv\|.xlsx\|.xlsm>` | spreadsheet import (xlsx uses the first sheet); header names matched by synonyms (`name`, `bin`, `dept`, `sec`, `qty`, `min`, `value`, `pkg`, `part`, `supplier`, `source`, `link`, `notes`, `cost`); rows without a bin auto-file, and optional `dept`/`sec` preserve explicit classification; one transaction/undo step |
| `import paste` | paste TSV/CSV rows from Excel/Sheets on stdin (first row header) |
| `import legacy <file.json> [confirm]` | preview/import old INVOS v20.2 JSON state/envelopes into an empty inventory preserving C-IDs; one undo step; projects are counted but not imported yet |
| `export [file.csv\|file.xlsx]` | write CSV or xlsx (CSV remains canonical; formula-injection guard applies to both) |
| `report [dept\|section\|bin]` | stock and cost valuation summary by department and supplier plus low-stock list (`cost` is integer cents; add/edit with `--cost 12.50` or `edit C-ID cost=12.50`) |
| `tutorial` | short guided tour of the everyday workflow |
| `export [file]` Â· `export -` | write CSV (`cid,name,bin,qty,min,value,pkg,part,supplier,source,link,notes,cost,dept,sec`) to a file or stdout. Text cells starting `= + - @` (or tab/CR) are prefixed with `'` to prevent spreadsheet formula injection; a literal leading apostrophe is doubled; `import` reverses this losslessly. |
| `backup [file.db]` | consistent SQLite `VACUUM INTO` copy; safe while in use. With no path, writes `<db>-backup-YYYYMMDD-HHMMSS.db` beside the database and verifies it with `PRAGMA integrity_check` (removes the copy if verification fails). Local station only. |
| `snapshot [name]` / `snapshots` / `snapshot verify <name\|file>` | create/list/verify SHA-256 + integrity-checked snapshots in `DataDir/snapshots/` |
| `rollback <snapshot> [--yes]` | **offline** restore (main intercepts before opening SQLite): requires `--yes`, refuses if station WAL/SHM/journal sidecars exist, verifies snapshot, writes a mandatory verified `safety-*.db` backup, swaps the database atomically and verifies the restored DB; must run on the database host |
| `token [list]` / `token add <name> [--role readonly\|editor\|admin]` / `token revoke <id>` | manage scoped API tokens (secret shown once; readonly/editor/admin roles; revoke undoable) |
| `db` | print the database path (or server URL in remote mode) |
| `doctor` | report duplicate normalized names and messy names/bins, with a ready-made `merge` line |
| `merge <keep C-ID> <drop C-ID>` | fold duplicate into survivor: add qty, keep max min, fill blanks, repoint BOM; one undo restores both |

### Labels and scanning

| command | result |
| --- | --- |
| `labels [scope] [-o out.html]` | printable 62Ã—29 mm label sheet with inline SVG QR (payload `INV:<bin>`), bin, section, contents; `-o` writes HTML |
| `labels --items [scope] [-o out.html]` | one label per item with QR payload `C-###` (C-ID), bin/qty/name; scan resolves C-IDs with action flags |
| `scan <code>` | resolve a code and print the matching item/bin |
| `scan --action take\|stock --qty N <code>` | apply stock change to a single-item bin or C-ID |
| `scan --action count --actual N <code>` | record a cycle count |
| `invc scan` (no args, non-TTY) | read codes line by line from stdin â€” USB keyboard-wedge friendly; errors print and scanning continues |

Accepted codes: `INV:1101`, plain 4-digit bin `1101`, and C-IDs `C-001`/`C-001`-style.
The QR encoder is a minimal Version 1-M payload â‰¤14 bytes implementation, enough for
`INV:1101`.

The hosted `/scan` page is a deliberately plain HTML page served at
`<base>/scan`. It stores the access token in that browser's localStorage, looks up
codes through `<base>/api/v1/scan`, offers take/stock/count per item, and uses
`BarcodeDetector` for camera QR where available (Chrome/Edge/Android; camera requires
HTTPS or localhost). The HTTP API is documented in [`docs/api.md`](docs/api.md).

---

## 4. Configuration

`invc config [show]` prints store mode, token state, attribution name, DB path,
config file, and data directory.

```
invc config server <http(s)://host[:port][/prefix] | ->
invc config token <secret | ->
invc config as <name | ->
invc config db <path | ->
invc config path
```

Config lives at `<data dir>/config.json` (written atomically with mode 0600 where the
OS supports it). The token is never printed by `config show`; prefer environment
variables or the config file for secrets, because command-line arguments can appear
in shell history/process lists.

Remote mode: when a server URL is configured, every command talks HTTP to that
server's `/api/v1` endpoints; no local replica is created. If the server is
unreachable the command fails clearly instead of writing to a hidden local copy.

### Settings tokens and editor

`invc settings` prints the canonical settings document (`key = value` lines;
`#` comments are ignored by the editor):

- `shop_name` — prefix shown with the station title bar (stored in meta).
- `operator` — same local attribution name as `who` (config, not authentication).
- `dept.0` … `dept.9` — department names (`SetDept`, undoable transaction).
- `ui.prompt` — prompt template (nonempty, max 80 characters). Default
  `{operator}@{shop}>`; supports `{operator}`/`{user}`/`{name}` and
  `{shop}`/`{station}`/`{host}` placeholders. Empty names fall back to
  `invc`/`shop`, e.g. `invc@shop>`; a literal glyph such as `$` also works.
- `ui.page_size` — department-view page size (10–500, default 100).
- `ui.title` — base title bar title (max 80 characters).
- `ui.color.*` — `#rgb`/`#rrggbb` hex tokens for terminal background, text,
  dimensions, accents, title bar and scrollbar; defaults reproduce the classic
  black cmd palette.

In the station window `/settings` opens a selectable menu; `/vim`/`/nano` opens
the `settings.cfg` editor and Ctrl+S saves only changed keys through the same
`settings set` validation. The database stores UI tokens as meta `settings.<key>`;
client `operator` stays in local config. `scripts/demo-parts.csv` is a tracked
72-part fixture for trying department grids and settings on a test database
(`invc import scripts/demo-parts.csv`, one undoable import).

---

## 5. Hosting and shared use

```
invc -db /srv/invc/invc.db serve \
  --addr 127.0.0.1:8139 \
  --base-path /invc \
  --token <long-random-token> \
  --require-key
```

| serve option | meaning |
| --- | --- |
| `--addr host:port` | listen address (default `127.0.0.1:8139`) |
| `--port <n>` | convenience port when storing a single port flag |
| `--lan` | bind `0.0.0.0:<port>`; refuses without a token |
| `--base-path /invc` | mount routes under this prefix; unrelated paths return 404 |
| `--token <secret>` | required on API calls from non-loopback clients (and all update pushes) |
| `--require-key` | require the token even from loopback â€” use behind a reverse proxy/tunnel |
| `--open-to-internet` | allow non-private client addresses (off by default; avoid) |
| `--cert <file>` / `--key <file>` | serve HTTPS (e.g. `tailscale cert` output) |
| `--git-dir <dir>` `--git-remote <r>` `--git-branch <b>` | auto-update from a git checkout (also read from `INVC_GIT_DIR`/`INVC_GIT_REMOTE`/`INVC_GIT_BRANCH` when flags are omitted) |
| `--inbox <dir>` | auto-update from dropped manifest+binary pairs |
| `--update-interval <duration>` | poll interval (default `5m`, min `100ms`) |
| `--no-update` | disable the updater and update-push endpoint |
| `--exit-on-update` | after activation, exit 0 instead of spawning a replacement; use with a service manager `Restart=always` (also honored by `station`) |
| `--backup-dir <dir>` | schedule verified backups in this folder (off when unset; also honored by `station`) |
| `--backup-interval <duration>` | time between scheduled backups (default `24h`, minimum `1s`) |
| `--backup-keep <n>` | number of newest `invc-backup-*.db` files to keep (default `7`, 1â€“365) |

`invc station` accepts the same table (without needing a separate `serve`
process); it is the station application and also exposes the HTTP API, command
endpoint for the app window, and `/scan` page while running. The embedded app
window is served at `/` and `/app`; plain server info remains at `/info`.

**Near-real-time sync:** station and `/phone` clients poll
`GET <base>/api/v1/revision` about once a second while visible and idle. Any
mutation (add/take/stock/edit/undo/redo/photo/attachment/reminder/settings) bumps
the revision; other open clients refresh home department counts, the current
department table, or a pinned ITEM BIBLIOGRAPHY sheet without wiping command
scrollback or a half-typed prompt. A device refreshes home/table counts in place
immediately after its own command too (no need to type `home`), and remote
changes update only the home/department section above any command scrollback.
Polling pauses while a command runs, a palette/live result is open, the settings
editor is open, or the page is hidden/backgrounded, and resumes on
visibility/focus. CLI/remote commands always read the shared store directly, so
their results are current.

Scheduled backups: `invc serve --backup-dir /srv/invc/backups` (and `station`)
writes a verified `invc-backup-YYYYMMDD-HHMMSS.db` at startup and every interval,
keeping the newest `--backup-keep` (default 7) and never touching other files in
that folder.

The server exposes JSON CRUD for every Store operation under
`/api/v1/...`, health at `/api/v1/health`, scan resolution at
`/api/v1/scan?code=...`, update status/push at `/api/v1/update`, and the scan page at
`/scan`. The header token is `X-INVC-Token` (or `Authorization: Bearer <token>`).
Mutation attribution comes from `X-INVC-Operator`.

Requests from loopback, RFC1918/ULA LAN, and Tailscale ranges (`100.64.0.0/10`,
`fd7a:115c:a1e0::/48`) are allowed by default; other addresses are refused before
work happens. Cross-origin browser writes (an `Origin` header not matching the Host)
are refused. Responses set a strict CSP (`default-src 'none'`, inline styles/scripts
only for the scan page, `connect-src 'self'`), nosniff, no-referrer, frame-deny, and
`no-store` on API routes. There is a small per-IP request-rate limiter.

Co-hosting details, Caddy/nginx samples, systemd unit, and Tailscale HTTPS notes are
in [`hosting.md`](hosting.md). Service templates are in `deploy/`.

### Security limits â€” be honest

- **`who`/operator is attribution, not authentication.** Anyone can claim any name.
- **One shared token** gates the network; it is not a user system. Everyone who can
  reach the store can edit. Use `--require-key` behind proxies/tunnels. Linux/Unix
  file permissions still matter.
- **The database is not encrypted at rest.** It is an ordinary SQLite file.
- **Update push is code execution.** It requires a configured token even from
  loopback, verifies SHA-256 and the candidate's `version` line, but a token holder
  can install a binary. Protect the token.
- **`--open-to-internet`** turns off the private-network refusal; only use with a
  fronting proxy/auth and `--require-key`.

---

## 6. Automatic updates

See [`updates.md`](updates.md) for the full model, security checks, and test
procedure. Quick reference:

```
invc update [status]
invc update check --git <dir> [--remote origin] [--branch main] [--inbox <dir>]
invc update stage <file> --version <version>
invc update apply
invc push-update <file> --to <http://host:port[/prefix]> --version <version> [--token T]
```

`invc serve` polls configured sources, verifies and stages candidates, activates by
renaming the current binary to `.old` and moving the verified binary into place, then
shuts down its listener, spawns the new binary with the same arguments, and exits.
One-shot CLI invocations also apply a pending update at startup so the next run uses
the new build. `update status` shows current version, pending version/source/hash,
and stage directory.

**GitHub auto-update on a Linux hub:** run once on the host:
`sh scripts/setup-github-updates.sh https://github.com/OopsieLazy/invc.git`. It clones
`~/.config/invc/src`, builds `~/.local/bin/invc`, writes `INVC_GIT_DIR`/
`INVC_GIT_REMOTE`/`INVC_GIT_BRANCH` into `~/.config/invc/invc.env`, installs
`deploy/invc.service` and restarts it. Pushing to the branch is then enough: the
service polls every minute, fetches/fast-forwards, rebuilds with Go, verifies and
activates, exits 0 and systemd starts the new binary. Go 1.27+ and git are needed
on the host; see [`docs/updates.md`](docs/updates.md) and
[`docs/linux-niri-host.md`](docs/linux-niri-host.md).

**Phone page:** `<base>/phone` is the same command terminal shrunk into a vertical
mobile page: department selector, prompt accepting every CLI command (`add`,
`take`, `stock`, `info`, `find`, `count`, `undo`, ...), `/` palette, live search,
history, PWA manifest/service worker, a full-screen **ITEM BIBLIOGRAPHY** sheet on
`info`/row tap (photo and attachment upload/get/remove, action buttons), plus a
top bar with **QR**, **REM** (reminders/notifications) and **CONN** (loopback-only
phone connection controls). The phone listener enable state and port persist in
`<DataDir>/phone-host.enabled`, so after a service restart/auto-update the listener
auto-starts on the same port with the same passphrase; **Stop** clears it.
The phone listener gates API access with the word passphrase (`X-Invc-Phone`) or
the station token on loopback; because the terminal exposes `/api/v1/command` the
passphrase carries station command authority, so keep it private.

---

## 7. Keys of the data model

- `items`: `cid` permanent integer primary key; `name, norm, bin` (physical primary
  bin), `class_dept, class_sec` (classification, defaulting to bin digits),
  `qty, min, value, pkg, part, supplier, source, link, notes, created_at,
  updated_at, counted_at, cost_cents`.
- `depts(n 0-9, label)` Â· `sections(code "11", dept, digit, label)`.
- `shelf_counts` is derived from item classification (`class_dept`/`class_sec`);
  `item_locations` holds the physical per-bin stock distribution.
- `projects(pid, name, notes, status, created_at, active)` Â· `bom(pid, cid, qty)`.
- `log(id, ts, op, text, cid, operator, undo JSON, undone)` â€” the activity trail and
  undo stack.
- `countlog(id, ts, cid, expected, actual, scope)`.
- Derived: `items_fts` trigram index, `shelf_counts` trigger counters.
- `meta(key, value)` â€” schema version, shop name, optional update source keys.

All writes go through `store.Store`; `internal/store` is the only package that touches
SQL.

---

## 8. If something goes wrong

| symptom | what to do |
| --- | --- |
| a change looks wrong | `undo` (repeat to walk back) |
| duplicates or messy fields | `doctor`, then `merge <keep> <drop>` |
| you want an older state | restore a `backup` copy or copy the `db` path file while stopped |
| server port busy | change `--addr`/`--port`; check `invc serve` banner |
| phone cannot connect | check the URL/banner, Tailscale/VPN, `--token`, and HTTPS for camera |
| phone additions not appearing | you are probably in local mode on one device; configure both to the same server (`config server`) or run `serve` on the station |
| update did not apply | `invc update status`; check `update check` output; confirm binary ran `version` for candidate; see stage directory |
| scan returns "empty bin" | add with `add <name> @<bin>` or use the C-ID label |
