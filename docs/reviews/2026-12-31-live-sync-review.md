# Senior review — near-real-time device sync (2026-12-31)

Scope: one-row SQLite revision + triggers, `Store.Revision`/remote/HTTP endpoint,
and station + phone UI polling/refresh behaviour.

## Correctness

- `sync_state` is created idempotently by `schema.sql` on every open (existing DBs
  migrate without a schema_version bump), seeded at 0, and bumped by `sync_log_ai`
  / `sync_log_au` triggers on `log` insert/update. All logged mutations plus
  undo/redo update `log`; `SetMeta` bumps in its own transaction (settings/theme).
- Bug caught in live test: `syncCanRun` originally included `syncBusy`, but
  `syncTick` sets `syncBusy` before checking again after fetch, so refreshes never
  ran. Fixed by checking `syncBusy` at `syncTick` entry and keeping `syncCanRun`
  about page/input state.
- Live browser test (Edge, station 1280×800 + two phone pages 390×844 + HTTPS
  phone-listener page):
  - phone A `add "resistor" x2 @1101` → station + phone B home department counts
    update to `1 items` within ~1s;
  - station + phone B drill into department 1 → phone A `take C-001 1` → both
    department rows update to qty 1;
  - station + phone B open full-screen bibliography sheet → phone A
    `stock C-001 3` → both sheets show qty 4;
  - station page with `find resistor` scrollback stays intact and half-typed input
    is not clobbered when phone A adds another item;
  - listener-mode phone with passphrase (`X-Invc-Phone`) updates to `3 items`
    after another add;
  - no page errors, no external requests.
- Existing CSS/JS phone UI test still passes (gate, departments, add/take,
  bibliography sheet, palette, live search, QR, reminders, connection panel).
- Guard checks in `loadHome`/`openDepartment` abort a background refresh if a user
  command marked the current view dirty mid-fetch; polling pauses when busy,
  typing/palette/live results, editor open, or document hidden.

## Security

- `GET /api/v1/revision` sits behind the same auth/private-network/rate-limit
  middleware as other API routes; phone listener requires `X-Invc-Phone` (not in
  public path list) and station token is never in URLs. It returns only an
  integer counter, no item names/counts/secrets. No SQL leaked outside store.

## Performance

- SQLite revision read is a single-row primary-key lookup; station/phone poll once
  per second per visible page (4 clients ≈ 4 req/s total; rate limit 200 req/s).
  Polling aborts after 5s and pauses when hidden/busy/typing/editor open. Trigger
  overhead is one integer UPDATE inside existing write transactions; bulk import
  adds one log row -> one increment, not per item.

## Architecture / maintainability

- `Store` boundary preserved: SQL only in `internal/store`; remote client mirrors
  `Revision`; server handler is thin. UI sync is one block in shared `app.html`
  so station and phone stay consistent.
- Docs updated: ADR 0029, API route, ARCHITECTURE, hosting, MANUAL, README,
  known-issues limits, CHANGELOG, HANDOFF; store/server tests added.

## Verification run

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass.
- Live Playwright station+2 phones+listener sync test PASS.
- Existing phone UI test + committed `test/ui/smoke.mjs` re-run.
