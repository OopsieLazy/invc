# ADR 0023 — `department(s)` and `clear` return to the department selector menu

- **Status:** Accepted / Implemented (2026-12-29, v0.9.2)
- **Deciders:** Owner ("clear works good wiping everything, but department/s
  should bring you back to the department area selector menu; maybe even just
  clear working the same")
- **Related:** `internal/server/app.html`, ADR 0019/0022

## Context

The station's department view is reached by clicking/selecting a department row
from the home selector and left via the `‹ DEPARTMENTS` action row, Backspace on
an empty prompt, or `clear`/`cls`. The latter wiped `#out` to a blank screen and
reset the internal view to home without redrawing the selector, which looked like
an empty terminal. Typing `department` or `departments` was treated as search
text and opened live search instead of navigating home.

## Decision

- Intercept `department`, `departments`, `dept`, `depts`, `home`,
  `/department`, `/departments`, `clear` and `cls` in the station `run()` before
  the server command call. Clear selection/live/menu/input and call the same
  `loadHome()` used by the back row, which clears `#out`, refreshes department
  labels/counts and redraws `DEPARTMENTS` + `COMMANDS`.
- Add `departments` to the `/` palette (`return to the department selector menu`)
  and update `clear`'s description; mark the aliases as command words so live
  search does not fire while typing them. `clear`/`cls` remain CLI/TUI commands
  unchanged; this is station navigation behaviour.

## Consequences

- `department`/`departments` and `clear` behave like the back row/Backspace: one
  clean selector screen, no stale department rows, input cleared.
- `clear` is no longer a blank screen in the station UI; it clears everything and
  redraws the department selector (matching "maybe even just clear working the
  same").
- No server/API changes; CLI command dispatch is untouched.
