# Senior review — live refresh, stock-aware autocomplete, same-bin add stock (2027-01-01)

Scope: `internal/cli/items.go` (`cmdAdd` dedupe + `exactItemsInQuery`),
`internal/cli/app.go` (`resolveItem` unique-name fallback, help), and
`internal/server/app.html` (in-place home/dept refresh, own-command sync tick,
stock-aware completion + Tab).

## Correctness

- `add` only reuses an existing item when normalized names match exactly and the
  bin matches (explicit `@BIN`) or the classified department/section contains the
  match (no `@BIN`). Explicit different bin still creates a separate item.
  Reuse goes through `AdjustQty`, so it is transactional, logged (`stock`), and
  undo/redo restores the previous quantity without leaving a deleted duplicate.
- `exactItemsInQuery` uses shelf-order cursor pages so a bin/section larger than
  one page cannot hide a duplicate; no SQL was added outside `internal/store`.
- Unique-name resolution only runs after C-ID, numeric ID, and bin parsing fail;
  ambiguous names return all matching C-IDs instead of picking one.
- Home refresh updates tracked department row text/title in place; department
  refresh replaces only nodes before the `dept-view-end` comment sentinel, keeping
  trailing command output and input untouched. Refresh aborts on transient
  fetch/auth errors and preserves the last good view; stale seq/async loads still
  guard via `viewSeq`.
- Own commands call `syncTick(true)` after completion; baseline-first-page-load
  and normal revision changes both refresh. Search/live-menu/editor/busy still
  pause sync; typed input is not cleared.
- Completion debounce uses a sequence number and value check so stale queries
  cannot overwrite newer input; Tab always `preventDefault`s, never submits, and
  reuses the same `completionFill` path as the ghost. Contains matches complete on
  Tab without pretending to append inline.

## Security

- No new route or external asset; suggestions use the existing authenticated
  `GET /api/v1/items` endpoint and CSP `connect-src 'self'` still covers it.
- No token, query, or item data added to logs; names are rendered with
  `textContent` through the existing DOM helpers (no innerHTML injection).
- Completion input is passed only into `run()` on explicit Enter, same as before.

## Performance

- Add duplicate check is one bin/section-indexed `Items` page in the common case
  (cursor continuation only for huge bins); name resolution adds one search query
  only when C-ID/bin parsing fails.
- Autocomplete fetches at most 20 rows after an 80ms input debounce; no extra
  backend query on idle/sync. Home/dept in-place refresh avoids full DOM rebuild
  and preserves scroll.
- Existing sync poll remains one O(1) revision read per visible client per second.

## Accessibility/UX

- Plain-text ghost remains dim, Tab no longer moves focus out of the prompt or
  executes a command, and completion can be edited before Enter.
- Home/department tables update without stealing focus, moving scrollback, or
  clearing the prompt.
- Palette `/` Tab behaviour unchanged.

## Verification

- `gofmt -l .` empty; `go vet ./...` clean; `go test ./...` all packages pass,
  including new `TestAddSameNameBinStocksAndAmountCommands` and HTML marker
  assertions.
- Built `invc.exe` `v1.0.5-dev`; live Playwright Edge test against temp server/DB
  PASS: own add updates home counts without `home`, duplicate add stocks and keeps
  one item, stock-name ghost + Tab fills/edit does not send, C-ID ghost + Tab,
  remote add/take updates home/dept in place preserving half-typed input and
  `find` scrollback, `home` returns fresh counts, zero page errors/external
  requests. Committed `test/ui/smoke.mjs` PASS.
