# INVC HTTP API reference

`invc serve` exposes the same `store.Store` contract used by the CLI. The HTTP
surface exists for the phone `/scan` page, remote CLI clients (`invc -server`),
and verified update pushes.

## Base URL and co-hosting

- Default listen: `http://127.0.0.1:8139`
- With `--base-path /invc`, routes are under `http://127.0.0.1:8139/invc/api/v1/...`
  and `/invc/scan`.
- The handler also accepts already-stripped `/`, `/app`, `/scan`, `/info` and
  `/api/v1/...` paths for proxies that remove the prefix. Unrelated paths return
  `404`.
- JSON request/response; UTF-8; errors are `{"error":"message"}` with an HTTP status.

## Authentication and headers

| header | purpose |
| --- | --- |
| `X-INVC-Token: <token>` (or `Authorization: Bearer <token>`) | static `--token` (admin) or a scoped `invc_...` token. Required for API calls when auth is configured; loopback is exempt unless `--require-key`; `/api/v1/update` always requires the credential. Invalid/revoked presented tokens return 401 even on loopback |
| `X-INVC-Operator: <name>` | optional attribution recorded on mutations (`who` claim, not auth); if omitted, scoped tokens attribute to the token name |
| `Origin` | browser writes must match the Host header or are refused (non-browser clients omit it) |
| `Content-Type: application/json` | JSON bodies |

**Token roles (M33):** static `--token` is `admin`. Scoped tokens created with
`invc token add <name> --role readonly|editor|admin` are stored as SHA-256 hashes
and show the secret once at creation:

- `readonly`: GET/HEAD API reads only (no writes, no `/command`).
- `editor`: data writes (items, stock, build, projects, attachments, undo/redo,
  etc.) except admin operations: token management, snapshots/rollback, update
  push, `PUT /api/v1/meta/*`, phone host controls, push test, station quit, and
  admin CLI commands through `/command` (`settings`, `config`, `update`,
  `backup`, `snapshot*`, `rollback`, `token*`, `push-update`).
- `admin`: everything, including `/api/v1/update` and token/snapshot APIs.

Revoking a token (`DELETE /api/v1/tokens/{id}`) takes effect on the next request;
`undo` restores it because token mutations are undoable. Phone access still uses
the separate phone listener passphrase, never the station token.

Requests from non-private addresses are refused with `403` unless
`--open-to-internet`; Tailscale (`100.64.0.0/10`, `fd7a:115c:a1e0::/48`), RFC1918 and
loopback are treated as local. Responses set a strict CSP, nosniff, no-referrer,
frame-deny and `Cache-Control: no-store` on API routes. A per-IP fixed-window rate
limit returns `429` above 200 requests/second.

```bash
BASE=http://127.0.0.1:8139/invc
TOKEN=0123456789abcdef0123456789abcdef
curl -s -H "X-INVC-Token: $TOKEN" "$BASE/api/v1/health"
# {"basePath":"/invc","ok":true,"service":"invc","version":"v0.1.2"}
```

## Routes

### Health, stats, scan

| method | path | notes |
| --- | --- | --- |
| GET | `/api/v1/health` | `{ok, service, version, basePath, pendingUpdate?}` |
| GET | `/api/v1/stats` | `{items, pieces, bins, low, projects, log, dbBytes}` |
| GET | `/api/v1/revision` | `{revision}` O(1) monotonic counter bumped by every logged mutation + settings change; station/phone UIs poll it every ~1s for near-real-time refresh |
| GET | `/api/v1/metrics` | `{version, uptime_seconds, requests, errors, client_errors, server_errors, in_flight, latency_avg_ms, latency_max_ms, status_counts, items, pieces, bins, low, projects, log_entries, db_size_bytes}` (readonly GET allowed; counters reset on process restart; optional JSON access log via `--access-log` / `INVC_ACCESS_LOG=1` redacts tokens/bodies/query) |
| GET | `/api/v1/scan?code=INV:1101` | resolves `INV:1101`, `1101`, `C-001` → `{code, kind, bin, cid, item, items, message}` |
| GET | `/` or `<base>/` | embedded command window UI (`app.html`, single file; also at `/app`); `?attach=1` client mode (exit closes window, F11 fullscreen, remote phone controls hidden), `?kiosk=1` locks fullscreen and blocks exit/quit/windowed client-side |
| GET | `/phone` | mobile PWA phone page: shared station terminal in phone mode (departments, prompt/commands, bibliography sheet, QR/REM/CONN bar, passphrase/token gate, live sync, service worker) |
| GET | `/manifest.webmanifest`, `/sw.js`, `/icons/icon-192.png`, `/icons/icon-512.png` | PWA shell assets |
| GET | `/phone/qr.svg?url=<http(s) URL>` | server-generated SVG QR (up to 106 bytes; http/https only; never contains token/passphrase) |
| GET | `/api/v1/phone/status` | `{phone_listener,tls}` public mode probe (no secrets) |
| POST | `/api/v1/phone/login` | `{passphrase}` — phone-listener passphrase check (401 wrong) |
| GET | `/api/v1/phone/host/status` | loopback station only: `{available,running,port,tls,urls,passphrase}` |
| POST | `/api/v1/phone/host/start` · `/stop` · `/passphrase` | loopback station only: toggle phone HTTPS listener (8140–8149) / rotate passphrase; 403 from phone listener |
| GET | `/api/v1/phone/info` | `{urls:[{label,url}], tls, manifest}` phone-reachable URLs; never contains the token |
| GET/POST | `/api/v1/reminders` | list (`?all=1`) / `{text,due_at,cid?}` add reminder |
| POST | `/api/v1/reminders/{id}/done` | mark reminder done (undo restores) |
| GET | `/api/v1/push/key` | VAPID public key for `pushManager.subscribe` |
| POST | `/api/v1/push/subscribe`, `/unsubscribe`, `/push/test` | save/remove phone Web Push subscription; test send returns `{sent,failed}` |
| GET | `/info` | plain text server info |

### Command window endpoint

| method | path | body | response |
| --- | --- | --- | --- |
| POST | `/api/v1/command` | `{"input":"list"}` (max 16 KiB) | `{ok, output, error?, stats?}` — runs the same Go CLI dispatcher as the terminal; nested server commands (`serve`, `station`, `tui`, ...) are refused. |
| POST | `/api/v1/window/fullscreen` | `{"fullscreen":false}` (max 1 KiB) | `{ok:true, fullscreen:false}` — station window mode only; switches the dedicated Chromium/Edge window between fullscreen and normal (Esc uses this to leave fullscreen). Returns `501` on headless `serve` or when no dedicated window exists. |
| POST | `/api/v1/station/quit` | `{}` (no body required) | `{ok:true}` — dedicated station window only; closes the window and shuts down the local station process (used by `exit`/`quit` and Ctrl+C at the prompt). Returns `501` on headless `serve` so remote clients cannot stop a shared server. |

The embedded window uses same-origin `GET api/v1/depts`, `GET api/v1/sections`,
`GET api/v1/items`, `GET api/v1/items/{cid}`, `GET api/v1/log?cid=...`,
`GET api/v1/scan`, and `POST api/v1/command` (plus `POST api/v1/window/fullscreen`
for fullscreen Esc); it is self-contained (no external assets) and keeps the
optional access token in that window profile's localStorage (`invc.token`).

### Items

| method | path | body / query |
| --- | --- | --- |
| GET | `/api/v1/items` | query `q`, `bin` (physical), `dept`/`sec` (classified), `low=1`, `sort=name\|bin\|qty\|updated`, `desc=1`, `limit`, `offset`, `approx=1`, `cursor` (shelf-order keyset page from `nextCursor`; incompatible with desc/approx/other sort), `count=0` (omit total on continuation pages) → `{rows,total,capped?,nextCursor?}` (items expose optional `dept`/`sec` classification fields) |
| POST | `/api/v1/items` | `{name, bin, qty, min, value, pkg, part, supplier, source, link, notes, dept?, sec?}` → 201 item; omit `dept`/`sec` to classify from the bin |
| POST | `/api/v1/items/bulk` | `{source, items:[...]}` (one transaction/undo; up to 64 MiB) → `{added}` |
| POST | `/api/v1/import/legacy` | `{source,items:[...]}` — legacy import with original C-IDs into an empty inventory; one undoable step |
| POST | `/api/v1/items/merge` | `{keep, drop}` (one undo; exact BOM restore) → `{ok:true}` |
| GET | `/api/v1/items/{cid}` | item JSON |
| PATCH | `/api/v1/items/{cid}` | partial fields: `name,bin,dept,section,sec,qty,min,value,pkg,part,supplier,source,link,notes` (`dept`/`section` reclassify independently of the physical bin); invalid bins/quantities/names/class digits rejected 400 |
| DELETE | `/api/v1/items/{cid}` | 204; undo restores same CID |
| POST | `/api/v1/items/{cid}/qty` | `{delta}` non-zero; clamp at 0; adds to primary bin, takes primary then overflow bins and promotes remaining bin |
| GET | `/api/v1/items/{cid}/locations` | per-bin stock `[{cid,bin,qty}]` summing to item qty; primary bin is `items.bin` |
| GET | `/api/v1/fields` | custom field definitions `[{key,label,created_at}]` |
| PUT | `/api/v1/fields/{key}` | `{label}` define/rename custom field (undoable; reindexes affected items) |
| GET | `/api/v1/items/{cid}/fields` | item custom fields `[{key,label,value}]` |
| PUT | `/api/v1/items/{cid}/fields/{key}` | `{value}` set field value (empty clears; fold into search haystack; undoable) |
| DELETE | `/api/v1/items/{cid}/fields/{key}` | clear a field value (same as PUT `{value:""}`) |
| GET | `/api/v1/items/{cid}/tags` | sorted lowercase tags `["..."]` |
| POST | `/api/v1/items/{cid}/tags` | `{tag}` add tag (normalized lowercase, optional leading `#`; undoable) |
| DELETE | `/api/v1/items/{cid}/tags/{tag}` | remove tag (undo restores) |
| POST | `/api/v1/items/{cid}/locations/move` | `{from_bin,to_bin,qty}` move part of stock between bins; one undo restores exact distribution |
| POST | `/api/v1/items/{cid}/locations/split` | `{bin,qty}` move qty from the item's primary bin to `bin` |
| POST | `/api/v1/items/{cid}/count` | `{actual, scope}` → item with count log entry |
| GET | `/api/v1/items/{cid}/countlog?limit=20` | item's count history, newest first |
| GET | `/api/v1/items/{cid}/alternates` | substitute items `[]Item` |
| PUT | `/api/v1/items/{cid}/alternates/{alt}` | add alternate (undoable); `DELETE` removes (undo restores) |
| GET | `/api/v1/items/{cid}/attachments` | metadata list `{id,cid,name,mime,bytes,added_at}` (no blobs) |
| POST | `/api/v1/items/{cid}/attachments` | `{name,mime,data:base64}` (max 8 MiB, allowlisted, active HTML/SVG rejected) → 201 |
| GET | `/api/v1/attachments/{id}` | raw bytes with Content-Type + Content-Disposition attachment |
| DELETE | `/api/v1/attachments/{id}` | remove attachment; logged/undoable (undo restores bytes) |
| GET | `/api/v1/photos` | array of C-IDs that have a stored component image |
| GET | `/api/v1/items/{cid}/photo` | raw stored component image (`image/jpeg\|png\|webp\|gif`); 404 when absent |
| PUT | `/api/v1/items/{cid}/photo` | `{"dataUrl":"data:image/jpeg;base64,..."}` (max 8 MiB decoded; jpeg/png/webp/gif) → `{cid,mime,bytes}`; logged/undoable |
| DELETE | `/api/v1/items/{cid}/photo` | 204; logged/undoable |

```bash
curl -s -X POST "$BASE/api/v1/items" \
  -H "X-INVC-Token: $TOKEN" -H "X-INVC-Operator: iphone" -H 'Content-Type: application/json' \
  -d '{"name":"ESP32 DevKit","bin":1601,"qty":5,"min":2}'
curl -s -X POST "$BASE/api/v1/items/1/qty" -H "X-INVC-Token: $TOKEN" \
  -H 'Content-Type: application/json' -d '{"delta":-2}'
```

### Layout, bins, counts

| method | path | body / query |
| --- | --- | --- |
| GET | `/api/v1/depts` | departments with live item/piece counts |
| PUT | `/api/v1/depts/{n}` | `{label}` for n 0–9 |
| GET | `/api/v1/sections?dept=1` | shelves (omit dept for all) |
| PUT | `/api/v1/sections/{code}` | `{label}`; empty clears only when empty |
| GET | `/api/v1/bins/next?dept=1&sec=1` | next free bin (`1101` upward) |
| GET | `/api/v1/countlog?limit=100` | recent counts with expected/actual |

### Projects / BOM

| method | path | body |
| --- | --- | --- |
| GET | `/api/v1/projects` | list with part counts/status/active |
| POST | `/api/v1/projects` | `{name}` → 201 |
| GET | `/api/v1/projects/{pid}` | project |
| PATCH | `/api/v1/projects/{pid}` | `{name?, notes?, status?}` (status planning/building/done) |
| DELETE | `/api/v1/projects/{pid}` | 204; undo restores project+BOM |
| POST | `/api/v1/projects/{pid}/active` | mark active (pid 0 clears) |
| GET | `/api/v1/projects/{pid}/bom` | lines `{pid,cid,name,bin,need,have,min}` |
| PUT | `/api/v1/projects/{pid}/bom/{cid}` | `{need}` (≥1) |
| DELETE | `/api/v1/projects/{pid}/bom/{cid}` | 204 |
| POST | `/api/v1/projects/{pid}/build` | `{partial:false}`; shortage → 409 `{error, short:[...]}` and writes nothing; success `{taken, short}` |
| GET | `/api/v1/projects/{pid}/components` | subassembly links `[{parent_pid,child_pid,child_name,qty}]` |
| PUT | `/api/v1/projects/{pid}/components/{child}` | `{qty}` add/update subassembly (cycles/self rejected) |
| DELETE | `/api/v1/projects/{pid}/components/{child}` | remove link (undo restores) |
| GET | `/api/v1/projects/{pid}/docs` | project docs/gallery attachments metadata (no blobs) |
| POST | `/api/v1/projects/{pid}/docs` | `{name,mime,data:base64}` (allowlist/8 MiB) → 201; download/delete via `/api/v1/attachments/{id}` |

### Log, undo, meta

| method | path | body / query |
| --- | --- | --- |
| GET | `/api/v1/log?limit=20&offset=0&by=dave&cid=1` | `{rows,total}` newest first |
| POST | `/api/v1/undo` | reverses newest reversible log entry → `{undone:true, entry}` or `{undone:false, reason}` |
| POST | `/api/v1/redo` | reapplies oldest undone entry with a redo snapshot ? `{redone:true, entry}` or `{redone:false, reason}` |
| GET | `/api/v1/tokens` | admin: token metadata list (never secrets/hashes) |
| POST | `/api/v1/tokens` | admin `{name,role}` ? 201 metadata plus `secret` shown once |
| DELETE | `/api/v1/tokens/{id}` | admin revoke; undo restores |
| GET | `/api/v1/snapshots` | admin: verified snapshot metadata list from DataDir/snapshots |
| POST | `/api/v1/snapshots` | admin `{name?}` ? 201 new verified snapshot (SHA-256/schema sidecar) |
| POST | `/api/v1/snapshots/verify` | admin `{ref}` ? verify checksum + SQLite integrity/schema |
| POST | `/api/v1/rollback` | admin: 409 offline-only instructions (stop station and run `invc rollback` locally) |
| GET | `/api/v1/meta/{key}` | `{key, value}` |
| PUT | `/api/v1/meta/{key}` | `{value}` |

### Updates

| method | path | notes |
| --- | --- | --- |
| GET | `/api/v1/update/status` | `{version, pending, pendingVersion?, pendingSHA256?, pendingSource?, pendingStagedAt?}` |
| POST | `/api/v1/update` | raw binary body (≤128 MiB) with headers `X-Invc-Version`, `X-Invc-Sha256`; token mandatory even from loopback; server verifies hash + candidate `invc <version>` first line, stages, wakes activation |

```bash
curl -s -X POST "$BASE/api/v1/update" \
  -H "X-INVC-Token: $TOKEN" -H 'Content-Type: application/octet-stream' \
  -H "X-Invc-Version: v0.1.3" -H "X-Invc-Sha256: $(sha256sum invc-new | cut -d' ' -f1)" \
  --data-binary @invc-new
# 201 {"status":"staged","version":"v0.1.3","sha256":"...","stagedAt":...}
```

Or use the CLI helper: `invc push-update <file> --to <base> --version <v> --token ...`.

## Local scan-page API usage

The `/scan` page computes its API base relative to its own path, stores the token in
localStorage (`invc.token`) on that browser only, and calls:

- `GET api/v1/scan?code=...`
- `POST api/v1/items/{cid}/qty` `{delta}`
- `POST api/v1/items/{cid}/count` `{actual, scope:"scan"}`

It never loads external scripts/styles/fonts; CSP allows only inline style/script
and `connect-src 'self'`.
