# ADR 0029 — Near-real-time UI sync via O(1) revision polling

- **Status:** Accepted (owner request 2026-12-31: "sync all 3 standalone phone and
  station ... close to real time")
- **Deciders:** Owner, Agent
- **Related:** ADR 0003 (shared store), ADR 0027 (Linux hub + phone PWA),
  ADR 0028 (shared station/phone terminal UI).

## Context

All devices already share one SQLite store through the station HTTP API (no
replicas), so writes are immediately durable and visible to the next read. The
remaining symptom was UI staleness: the station `/app` and phone `/phone` pages
rendered home/department/bibliography data once and had no update trigger, so a
resistor added on one phone did not appear on the station or other phones until a
manual reload/command. The owner wants close-to-real-time sync across three phones
and the station.

## Decision

1. Add a one-row `sync_state(id=1, revision)` table in SQLite. Triggers on `log`
   INSERT/UPDATE bump the revision; every logged mutation plus undo/redo writes
   `log`, and `SetMeta` bumps the revision in the same transaction for settings
   changes. `Store.Revision(ctx)` reads it in O(1); the remote Store implements it
   over `GET /api/v1/revision` and the server exposes that lightweight endpoint
   (normal auth / phone-listener passphrase rules apply).
2. The shared `app.html` (station `/app` and phone `/phone`) polls the revision
   about once a second while the page is visible and idle, with a 5 second
   `AbortController` timeout. When it changes, the client refreshes the current
   home department counts, the current department table, and any pinned ITEM
   BIBLIOGRAPHY sheet/inspector. Command scrollback is never wiped, and typing /
   palette / live search / settings editor pause polling; visibility and focus
   events trigger an immediate catch-up tick.
3. Polling only: no WebSocket dependency or SSE token-in-URL plumbing, and the
   poll is one tiny authenticated read per visible client per second (O(1)
   single-row SQLite read). The revision persists across process restarts and
   still changes if a local CLI/other writer mutates the same SQLite file.

## Consequences

- Home counts, department tables and open item sheets update across station and
  all phones within roughly 1–2 seconds after a change; no manual reload.
- Terminal command output views (e.g. `find` scrollback) are deliberately left
  intact when a remote change arrives; `clear`/home or opening an item sheet
  shows fresh data. Backgrounded phone PWAs pause until focus.
- One extra O(1) request per visible client per second; no change to write
  transactions beyond a tiny trigger/update on `sync_state`.
- If a future workload needs sub-100ms fan-out, a hub-side SSE/WebSocket can
  replace the poll loop behind the same revision client logic without changing
  the data model.
