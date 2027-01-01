# ADR 0030 — In-place live refresh, stock-aware autocomplete, and same-bin add stock

- **Status:** Accepted (owner request 2027-01-01: live updates must not conflict
  while adding stock, home should auto refresh on every device including Linux
  after an add, update/add quantity for an already stocked item, and autofill
  should keep guessing from existing stock with Tab completing without sending).
- **Deciders:** Owner, Agent
- **Related:** ADR 0029 (near-real-time sync), ADR 0001 (command-first CLI),
  ADR 0007 (embedded command window).

## Context

The revision-poll sync from ADR 0029 refreshed home/department views only when the
command output view was not marked dirty. Running `add` on a station marked the
view dirty, so its own home counts stayed stale until the owner typed `home`
(especially visible on the Linux station). Department views also rebuilt by
wiping output, so remote changes were skipped while scrollback existed.

Separately, `add` always inserted a new row, so re-adding the exact item into the
same bin created a duplicate until manually merged. `stock` and `edit qty=` /
`count` already existed for quantity changes, but typing unique item names was not
accepted and autocomplete only matched a fixed list of example strings, vanishing
as soon as the typed text diverged.

## Decision

1. **In-place home/department refresh.** Home department rows are tracked and
   their counts/labels are updated in place by `loadHome({refresh:true})`; the
   department view is built off-DOM and swapped in before a comment sentinel so
   command scrollback after the table stays intact. Both own commands
   (`syncTick(true)` after a command completes) and remote revision polls use this
   path. Full re-render remains the fallback only when there is no scrollback to
   preserve. Polling still pauses while a command is busy, a menu/live result is
   open, the editor is open, or the page is hidden; typed input is left untouched
   even while home counts refresh behind it.
2. **Same-name add stocks the existing item.** `add` normalizes the requested
   name (`store.Norm`, trimmed). With an explicit `@BIN`, an exact normalized
   match in that bin calls `Store.AdjustQty(+qty)` instead of inserting; without
   `@BIN`, an exact match in the keyword-classified department/section is reused.
   An explicit different bin still creates a separate item/location. The update is
   a normal logged/undoable stock transaction, not a new item row.
3. **Update-amount commands stay the existing ones.** `stock <ref> <n>` adds stock
   (alias `add-stock`), `edit <C-ID> qty=<n>` sets an exact quantity, and
   `count <C-ID> <actual>` records a cycle count. `resolveItem` now also accepts a
   unique item name (quoted when it contains spaces) for commands that take an
   item reference; ambiguous names return a C-ID list instead of guessing.
4. **Stock-aware ghost + Tab.** On each input, the shared station/phone page
   debounces a suggestions query (`GET /api/v1/items?q=...&approx=1`) for command
   arguments or bare search phrases. Prefix matches from actual inventory item
   names (and C-IDs for reference commands) drive the inline ghost suffix; static
   examples remain the fallback. Tab accepts the current completion into the input
   (fetching on demand if needed), never submits/runs it, leaves the caret at the
   end for editing, and falls back to the first matching live-search row for
   middle-of-name matches. `/` palette Tab still cycles palette rows.

## Consequences

- Home counts and open department tables update within about a second after
  changes from any device, and immediately after a command on the same device,
  without requiring `home` or wiping scrollback/typed input.
- Re-running `add` for an already stocked item updates quantity and remains one
  undo step; `doctor` still reports legacy duplicates, and `merge` remains for
  them.
- Inline completion keeps working as inventory grows and learns new item names
  automatically; no separate completion index or schema migration is needed.
- The suggestions request is a normal authenticated `items` query with a 20-row
  cap; no new HTTP route, dependency, or Store method was added.
