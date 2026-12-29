# ADR 0020 — Fallout-style department layout + item bibliography with stored photos

- **Status:** Accepted / Implemented (2026-12-29, v0.8.0) — Phase 6 opened
- **Deciders:** Owner ("when clicking into department it should build into a
  fallout like computer layout of cmd. Where bins categories qty type all have
  different headers. In the original invos the goal was to have a bibliography pop
  up with description name and etc. happen in the same style above with an image
  of the stored component. See what is missing stylisticly from invos that could
  be implemented as cmd style (the node graph is definitely no)"), Agent
- **Related:** `internal/server/app.html`, `internal/store/photos.go`,
  `internal/store/schema.sql`, `internal/store/sqlite.go`,
  `internal/store/store.go`, `internal/remote/remote.go`,
  `internal/server/handlers.go`, `internal/cli/photos.go`, `docs/api.md`,
  ADR 0015/0019

## Context

After opening Phase 5 (department drill-in + cursor listing), the owner asked to
push the station UI toward the original INVOS "Fallout terminal" feel in cmd
style and to restore the biggest missing INVOS stylistic feature: an item
bibliography/detail card with an image of the stored component. Original INVOS
had a green/amber/cyan terminal palette, HUD corner brackets, a photo table and
an item card with a framed photo, labelled fields, history and action hints; the
node graph remains explicitly out of scope.

INVC previously had no photos table/API/command and deliberately omitted photos
(ADR 0001/0008/0015); the inspector was a plain text rail without imagery and the
department view was an unbounded plain line format with no column headers.

## Decision

### 1. Department view as a labelled Fallout-style terminal table

- `renderDeptHeader()` emits a green, letter-spaced header row:
  `C-ID  BIN  CATEGORY  TYPE  QTY  MIN  VALUE  STATE  NAME`.
- Department rows render as sharp CSS-grid rows (not flexed prose) with one cell
  per header; `CATEGORY` is the section label for the item's bin, `TYPE` is the
  stored package/footprint (`pkg`, `-` when empty), `VALUE` is the item value,
  `STATE` shows `LOW` for at/below minimum, and low rows use yellow accents while
  selection keeps the inverse highlight. Rows remain clickable/keyboard
  selectable and preview the inspector; at <=760px nonessential columns collapse
  to C-ID/BIN/QTY/NAME so the layout fits narrow screens.
- Kept pure-black background, sharp corners, monospace, no blue/glow/gradient/
  scanlines; `--green` is used only as a restrained terminal accent for the
  table header and HUD framing (Fallout cmd feel).

### 2. Item bibliography panel with stored component image

- The existing right inspector rail (310px, hidden <=900px) becomes **ITEM
  BIBLIOGRAPHY**: green kicker, C-ID/name, a framed stored-component image area
  with four HUD corner brackets (1px green, no glow), then the grouped stock,
  location, fields, `description` (item notes), recent activity, timestamps and
  actions (`take 1`, `stock 1`, `count`, `edit`).
- With a photo, the frame shows the image, caption (`C-001  stored component`)
  and real `replace image`/`remove image` buttons; without one it shows
  `no stored image` + `add image` button. A hidden `<input type=file
  accept="image/*" capture="environment">` feeds a browser downscaler (max
  640px, JPEG quality 0.72), uploaded as a base64 data URL. Images are fetched
  with auth headers and converted to data URLs, so CSP stays `img-src 'self'
  data:` (no blob: exception needed).
- `GET /api/v1/photos` gives the cheap C-ID index so the window never probes raw
  image endpoints for missing photos (avoids 404 console noise).

### 3. Photo storage backend, CLI and undo

- Schema: `photos(cid PRIMARY KEY, mime, data BLOB, added_at)` with deliberately
  no FK cascade: item delete/merge keeps the blob keyed by permanent CID so undo
  restores the item **and** its photo; C-IDs are never reused, so an orphaned
  photo cannot attach to a new item.
- `Store` gains `SetPhoto`, `Photo`, `DeletePhoto`, `PhotoIDs`; SQLite validates
  item existence, JPEG/PNG/WebP/GIF mime (SVG refused), and 8 MiB decoded cap;
  each set/delete is one transaction + log entry (`photo.set`/`photo.del`) with
  an undo payload holding the previous/removed blob so `undo` reverts/restores;
  remote client implements the same interface via HTTP.
- HTTP routes (`docs/api.md`): `GET /api/v1/photos`, `GET/PUT/DELETE
  /api/v1/items/{cid}/photo`; PUT accepts `{"dataUrl":"data:<mime>;base64,..."}`
  within 12 MiB request/8 MiB decoded, returns `{cid,mime,bytes}`; GET serves raw
  bytes with `Cache-Control: no-cache`; all under existing auth/private-network/
  same-origin middleware.
- CLI: `photo <C-ID>` reports status, `photo <C-ID> <file>` attaches (sniffs/validates
  mime, max 8 MiB), `photo <C-ID> rm|remove|del|-` removes; both attach/remove
  print undo hint and create undoable log entries. Palette gets `photo`, help and
  MANUAL updated.

### Missing INVOS style audit result

Implemented now: Fallout terminal table headers/columns, green terminal accents,
HUD corner-bracket photo frame, item bibliography card with image/description/
fields/history/actions, database-backed photo storage with UI upload/downscale/
replace/remove, remote/CLI photo access.

Still intentionally not implemented: node graph/canvas/3D, glow/scanline
animations, theme picker, PWA/service worker, legacy HTML import wizard, bundled
xlsx engine; those either conflict with the cmd-first/single-file-no-CDN
invariants or add runtime weight without inventory value.

## Consequences

**Positive:** department views read like a Fallout terminal data table with
clear headers; selecting an item opens a bibliography panel with a HUD-framed
image of the stored component and upload/replace/remove controls; photos live in
the one SQLite file, work from CLI/remote/phone-side API, survive backup, and are
undoable; no new dependencies; pure-black sharp cmd identity kept.

**Negative / limits:** photo uploads add database bytes and undo log payload size
(a replaced/removed photo's previous bytes are stored in the log payload to make
undo faithful); photo UI is desktop-panel only (hidden <=900px); CSV export does
not embed photos; merging duplicates leaves the dropped item's photo keyed by
its CID (restored on undo; not auto-transferred to the survivor); SVG/external
image URLs/PDFs are not accepted; 640px browser downscale is a UI default, CLI
accepts up to 8 MiB.

## Verification

- `TestPhotoAttachReplaceRemoveUndo`: attach PNG, status, PhotoIDs, undo removes;
  replace + undo restores first bytes; remove + undo restores; delete item hides
  photo + undo restores item/photo; invalid text file/unsupported type and missing
  item errors. Remote server flow covers attach/status/remove via `remote.Store`.
- Server HTML test asserts `ITEM BIBLIOGRAPHY`, `id="photoinput"`, `CATEGORY`,
  `stored component`, `deptrow`.
- Playwright biblio/department test: department table has all nine headers and
  grid rows/CATEGORY; bibliography opens with `ITEM BIBLIOGRAPHY`, 4 HUD corners,
  `no stored image`, file chooser upload shows JPEG data-URL image and server
  `/photos` contains C-001; screenshot refreshed; remove returns to placeholder
  and clears `/photos`; no errors/external requests. Existing inspector/keys/
  look-check/fullscreen/scan suites pass. Cross-build v0.8.0 6 binaries + 6 zips
  + 12-entry SHA256SUMS.
