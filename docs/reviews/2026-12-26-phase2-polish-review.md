# Senior-developer review — Phase 2 polish (v0.1.2)

- **Date:** 2026-12-26
- **Scope:** P2.1–P2.6 from `docs/BUILDPLAN.md`: CSV formula guard, remote client
  hardening, `--exit-on-update` coverage, default/verified backups, C-ID item
  labels, API reference; station `/scan` frontend end-to-end test.
- **Verdict:** Approved; all checks green and station frontend verified in a real
  headless Chromium session at 390 px.

## Changes and rationale

| Area | Finding/change | Test evidence |
| --- | --- | --- |
| CSV export | Text cells beginning `= + - @` (or tab/CR) could execute formulas when an export is opened in a spreadsheet. Export now prefixes `'` and doubles literal leading apostrophes; import reverses losslessly. | `TestCSVGuardRoundTripItemLabelsAndBackup`: raw CSV cell assertions + re-import exact names/values/notes. |
| Remote client | Unbounded JSON decode and generic build errors. Added 64 MiB response cap on regular/build responses, consistent JSON/plain error extraction, kept redirect refusal. | `remote_test.go`: headers/operator forwarding, 500/404 mapping, oversized response rejection, redirect target never hit, 409 shortage/500/200 build paths. |
| Backups | `backup` required a path and did not verify the copy. No-arg writes timestamped path beside DB; `VACUUM INTO` output checked with `PRAGMA integrity_check`, failed copy removed. | CLI test default path + open/rows; store test backup opens. |
| Item labels | Bin labels only; parts needed item IDs. `labels --items` prints per-item QR `C-###` labels; `scan` already resolves C-IDs. | CLI labels test + QR tests for C-001/C-1234. |
| Service manager | `--exit-on-update` only documented. Added option tests and real two-version smoke. Activation log no longer prints both restart and exit messages. | `serve_test.go` parsing/loopback/token rules; real v1→v2 smoke: v1 exited, port closed, no pending dir, on-disk binary reported v2. |
| Scan page frontend | Headless Chromium test found a console 404 (missing favicon). Added inline empty data favicon. | `server_test.go` asserts `rel="icon"`; Playwright frontend session passed no console/page errors, no external requests, lookup/Enter/empty-bin/actions at 390 px. |
| API docs | HTTP surface was only partially described in MANUAL. | `docs/api.md` route tables + curl examples; README/MANUAL links. |

## Verification (actual)

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- `scripts/build.ps1 -Version v0.1.2` cross-built 6 targets + `SHA256SUMS`.
- Real `serve --exit-on-update` push smoke: health v1 before, push v2 staged,
  old process exited, no listener left, on-disk binary `invc v2`, pending cleared.
- Station `/scan` frontend via Playwright headless Chromium at 390×844:
  page load + controls, `INV:1101` lookup, take 1 → qty 49, stock 1 → qty 50,
  `C-002` via Enter, `INV:9999` empty hint, overflow 0, no external requests, no
  console/page errors; screenshot captured to temp.

## Remaining limits / next

- Phase 3 ML Scan Identifier remains gated on owner approval.
- Phase 4 packaging/deployment remains next: Windows service wrapper/installer,
  Linux install helper, CI cross-build workflow; code signing blocked on owner
  certificate.
- No new runtime dependencies; core remains one Go binary + SQLite.
