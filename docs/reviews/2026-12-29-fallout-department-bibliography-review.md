# Review — Fallout department table + item bibliography photos (v0.8.0)

- **Date:** 2026-12-29
- **Scope:** Phase 6 opening slice — Fallout-terminal department table with column
  headers, item bibliography panel with stored component image, undoable photo
  storage/API/CLI; original INVOS style audit (no node graph).
- **Decision record:** `docs/decisions/0020-fallout-department-and-bibliography-photos.md`

## Changes

| Area | Change | Evidence |
| --- | --- | --- |
| Department table | Green letter-spaced header row `C-ID BIN CATEGORY TYPE QTY MIN VALUE STATE NAME`; CSS-grid `deptrow` rows with section category, pkg type, value, LOW state/color; clickable/keyboard/inspector preview preserved; responsive collapse <=760px | Playwright: nine headers present, row for C-001 includes C-001/RESISTORS/1101, computed display grid; existing keys/nav tests pass |
| Bibliography | Inspector becomes `ITEM BIBLIOGRAPHY` with 310px rail; `description` label for notes; HUD corner brackets frame (1px green, no glow) around image/placeholder; add/replace/remove image buttons; hidden file input | Playwright: `ITEM BIBLIOGRAPHY`, 4 `.insp-corner`, `no stored image`, chooser upload shows `data:image/jpeg` img with alt, caption `C-001 stored component` |
| Photo upload | Browser FileReader data-URL -> canvas downscale 640px JPEG 0.72 -> PUT `/items/{cid}/photo` `{dataUrl}`; on success refresh inspector + photoIds; remove DELETE; data URLs keep CSP `img-src 'self' data:` unchanged | Playwright upload persists (`/photos` contains 1, GET photo 200); remove clears; no console errors (photos index avoids 404 probes) |
| Photo backend | `photos` table (no cascade so undo restores item+photo); `SetPhoto`/`Photo`/`DeletePhoto`/`PhotoIDs`; 8 MiB cap, jpeg/png/webp/gif allowlist (no SVG); tx + log `photo.set`/`photo.del` with previous/removed bytes in undo payload; Undo cases restore/delete; remote HTTP client | `TestPhotoAttachReplaceRemoveUndo` attach/status/PhotoIDs/undo/replace undo/remove undo/delete+undo; remote server flow attach/status/remove; `go test ./...` passes |
| HTTP API | `GET /api/v1/photos`, `GET/PUT/DELETE /api/v1/items/{cid}/photo`; PUT 12 MiB request/8 MiB decoded; GET raw mime/no-cache/404; docs/api updated | remote CLI flow exercises PUT/GET/DELETE; server tests pass |
| CLI | `photo <C-ID>` status, `photo <C-ID> <file>` attach with sniff/extension validation, `photo <C-ID> rm` remove; help + palette entry + ghost | CLI test checks attach/status/undo/replace/remove/errors; palette HTML test updated |
| Docs | ADR 0020 + review; README/MANUAL/hosting/ARCHITECTURE/known-issues/roadmap/BUILDPLAN/CHANGELOG/HANDOFF; ADR 0015/0019 marked extended/refined; photo out-of-scope line removed | Docs diff |

## Correctness / safety review

- Photo blob table keyed by permanent CID; no cascade means delete/merge undo
  preserves photo, and deleted items' photos are hidden by JOIN in `Photo`/`PhotoIDs`.
- Upload validation: data URL required, base64 required, mime allowlist rejects SVG
  and non-images, decoded cap 8 MiB (request cap 12 MiB), item must exist; errors
  map 400/404; same-origin/auth middleware covers PUT/DELETE; GET returns raw bytes
  with mime from DB, no-cache; CSP unchanged.
- Undo payload stores prior/removed bytes as base64 inside log JSON; undo cases
  replace/delete/restore precisely; log entries visible with cid/text; remote undo
  flows through server store. CLI `photo` uses same store validation.
- UI uses textContent/attribute-only updates, no innerHTML; FileReader/canvas
  decode local file; fetch uses auth headers; photo IDs avoid probing missing
  images; stale inspector loads guarded by inspectSeq; `currentPhotoUrl` cleared
  on hide.
- Table CSS grid columns include ellipsis for long category/type/value/name;
  selection class `.sel span` still overrides colors; mobile grid hides extra
  columns; no horizontal overflow tested by existing 390px suite (inspector hidden).

## Limits

- Photos are not embedded in CSV export; merge does not auto-transfer a dropped
  item's photo to survivor; undo log grows with photo bytes; UI upload downscales
  to 640px JPEG (CLI accepts up to 8 MiB original); no camera integration in
  station UI beyond file input capture attribute; mobile <=900px hides inspector.
- Original INVOS node graph, glow/scanlines, themes/PWA and legacy import remain
  deliberately out of scope.

## Verification gate

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` pass.
- Playwright biblio/department test PASS; existing keys/inspector/look-check/
  fullscreen-command/scan suites PASS on live v0.8.0; dev.db C-001 qty 50, C-002
  qty 2, `/photos` empty after test cleanup.
- `scripts/build.ps1 -Version v0.8.0` 6 binaries + 6 zips + 12-entry SHA256SUMS;
  root `invc.exe` v0.8.0; live station restart.
