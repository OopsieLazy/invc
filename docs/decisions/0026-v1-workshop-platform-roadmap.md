# ADR 0026 — v1.0 workshop platform roadmap: data interchange, phone PWA, operational depth

- **Status:** Accepted (owner-directed 2026-12-29) — phased implementation
- **Deciders:** Owner (items 3–13 from the workshop-tracker gap review, plus
  xlsx/legacy import, rollback, tutorial, automatic self-signed LAN setup; "no
  fluff like node graph")
- **Related:** `docs/roadmap.md`, `docs/BUILDPLAN.md`, `docs/ARCHITECTURE.md`,
  `docs/reviews/2026-12-29-v1-methodology-senior-audit.md`,
  `C:\Users\<you>\Desktop\Ularis` (reference for phone/webserver pattern), ADR
  0001/0003/0016/0022

## Owner-approved scope (M29–M34)

| Milestone | Scope | Items |
| --- | --- | --- |
| **M29 Data interchange, reports, tutorial** | xlsx/xlsm/ods/csv/tsv import, `import paste`, legacy INVOS JSON/state import with dry-run `confirm`, xlsx/report export, cost/valuation field + `report`, guided `tutorial` | 3, 4, tutorial, xlsx/legacy import |
| **M30 Phone PWA + automatic LAN/TLS** | Ularis-style phone use: mobile web app `/phone` with token gate and full browse/action UI, PWA manifest/service worker/icons, `phone` command/menu dialog with QR/LAN/Tailscale URLs and word passphrase, runtime/flag LAN exposure with automatic self-signed HTTPS, same SQLite DB | 5, automatic self-signed LAN setup |
| **M31 Attachments + labels/scanning depth** | Multiple attachments/datasheets per item (list/download/delete, no CSV/photos confusion), merge transfer option, labels with Code128 + template/size options + batch reprint, continuous scan loop/`scan --watch` | 6, 7 |
| **M32 Multi-location stock + BOM depth** | Split stock per item across multiple bins/locations with one source of truth and atomic moves/splits; project components/subassemblies (multi-level BOM, cycle rejection, recursive shortage/build), variants/alternates, project docs/gallery (text/attachments, no graph) | 8, 9 |
| **M33 Versioning/redo/rollback + users/roles** | Redo stack, snapshot checkpoints and safe `rollback`/`restore` with automatic pre-rollback backup; API users/tokens with roles (read-only/editor/admin), token hashing, revocation, audit attribution; shared legacy token remains admin | 10, 11 |
| **M34 Customization + observability/release** | Custom fields/tags (searchable), department/label/theme tokens (no graph), request metrics/structured access log, systemd hardening/log guidance, committed Playwright smoke + CI execution, release artifact updates | 12, 13 |

Explicitly **not** in scope: node graph/3D/2D visualisation, glow/scanlines,
cloud accounts/SaaS, ERP purchasing/accounting/shipping, offline multi-master
sync, ML inference without separate owner decision. External assets/CDNs and new
runtime dependencies remain forbidden; xlsx uses Go stdlib zip/xml, TLS uses
Go stdlib crypto, PWA assets are inline/local embedded.

## Methodology (gated)

1. **Read first** (`deepseek.md`, HANDOFF, roadmap, architecture, relevant ADRs,
   INVOS legacy/import and Ularis phone-host references). Record assumptions.
2. **Contract before code:** model/schema/API/command contracts and invariants
   written into ADR/BUILDPLAN/API docs before implementation.
3. **Backward-compatible migrations:** schema_version bump with idempotent v1→v2+
   upgrades; existing DBs/tests/backups open; new tables/columns default empty.
4. **Vertical slices:** each milestone lands store → remote/API → CLI → station
   UI/phone → tests → docs, keeping repo green; no half-wired commands.
5. **Invariants:** SQL only in `internal/store`; every reversible mutation is one
   transaction + log/undo; C-IDs permanent; bins encode category; remote parity;
   no external assets; `who` free attribution but authenticated roles for tokens.
6. **Security/performance review per slice:** auth/CSRF/CSP/rate limit for new
   routes, upload caps/sniffing, TLS key permissions, 100k-item query plans,
   payload limits, no secrets in logs/QRs/URLs.
7. **Verification gate:** `gofmt`, `go vet`, `go test ./...`, focused new tests
   (store round-trips, migrations, remote parity, HTTP security, CLI), Playwright
   phone/station checks, `scripts/build.ps1` release build; update docs/HANDOFF/
   CHANGELOG/ADR/review and tag only after read-back evidence.
8. **Stop line:** if a slice threatens invariants/security/perf, shrink it,
   document the decision, do not fake completion.

## Architecture decisions

- **xlsx/legacy:** stdlib `archive/zip` + `encoding/xml` minimal xlsx reader/
  writer; legacy importer parses old INVOS JSON state/backup shapes, dry-runs,
  preserves C-IDs where valid, refuses collisions, commits as one undoable log
  entry. CSV stays canonical for backups; xlsx is a convenience interchange.
- **Phone PWA:** no new runtime; server embeds `/phone`, `/manifest.webmanifest`,
  `/sw.js`, local PNG icons; phone page is single-file mobile UI using same
  `/api/v1` with token header/localStorage; PWA shell cached but writes online
  (same shared store, no replica). `phone` station dialog uses same pattern as
  Ularis: word passphrase, LAN/Tailscale URL list, QR address only (never token),
  start/stop/rotate; auto self-signed cert stored under DataDir with 0600 key
  for HTTPS/LAN (`--lan`/phone host), proxy/Tailscale still recommended.
- **Cost/valuation:** `cost_cents` on item (integer minor units) editable via
  `edit cost=`, included in import/export, report sums qty*cost; component
  `value` remains the electrical value string.
- **Multi-location:** `item_locations(cid,bin,qty)` with primary row mirrored to
  `items.bin/qty` for compatibility; stock/build operations update rows atomically
  and shelf_counts derive from aggregate; API/CLI expose `locations`/`place`.
  Migration initializes each existing item to one row. Legacy one-bin invariants
  (add/move/edit) preserved until explicitly split.
- **Subassemblies:** `project_components(parent_pid, child_pid, qty)` resolved
  recursively by `project`/`build`; cycles rejected at link time; build consumes
  leaf items in one transaction/undo; circular/self references refused.
- **Attachments vs photo:** keep `photos` contract for the bibliography image;
  add `attachments(id,cid,name,mime,bytes,data,added_at)` with allowlist/cap;
  merge leaves or transfers per flag; undo payload includes prior state.
- **Versioning:** `redo` uses saved inverse on undo; `snapshots` are verified
  SQLite copies in DataDir/snapshots with metadata; `rollback` takes a safety
  backup, validates integrity/schema, and only runs when the station is stopped
  or via exclusive maintenance mode; never silently overwrite live WAL.
- **Roles:** `api_tokens(id,name,token_hash,role,created_at,revoked_at)` with
  SHA-256+per-token salt or bcrypt-less stdlib SHA-256 of high-entropy token
  (constant-time compare); roles `readonly` (GET/scan only), `editor` (writes
  except admin ops), `admin`; token shown once; existing `--token` remains admin.
- **Custom fields/tags:** `custom_fields(key,label)`, `item_fields(cid,key,value)`,
  `item_tags(cid,tag)`, folded into search haystack; CLI `field`/`tag`, API
  routes, UI detail rows; no schema-per-shop columns.
- **Observability/release:** `/api/v1/metrics` (request/error/latency counters,
  DB size, counts) + optional structured access log; systemd template hardened;
  committed Playwright tests under `test/ui` documented for CI; signed release
  remains owner ops.

## Audit summary

A fresh senior review is recorded in
`docs/reviews/2026-12-29-v1-methodology-senior-audit.md`; it accepted the phase
split/gates and called out migration, file-upload, TLS-key, auth-role, multi-bin
and rollback safety as release blockers to test before each milestone is marked
done. No node-graph/visual fluff is approved.
