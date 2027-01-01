# ADR 0032 — Home arrow navigation: command history vs department rows

- **Status:** Accepted (owner request 2027-01-01: command scrolling must not lock
  out department scrolling; Esc exits the command scroll window; arrow history
  must walk recent commands and Down must eventually return an empty line; same
  name with different explicit dept/section must not auto-merge).
- **Deciders:** Owner, Agent
- **Related:** ADR 0030 (live refresh/autocomplete/add stock), ADR 0031
  (explicit classification).

## Context

After a command produced selectable output lines on the home screen, keyboard
navigation was tied to the command-output batch and/or a single history index.
Arrow keys then either selected command output rows or history state and could
not return to scrolling the home department rows without running `home`; pressing
Down during history browsing did not exist; Esc cleared selection but left the
stale batch/history state. Also, once classification became explicit per item,
same-name/same-bin `add` with different `--dept`/`--section` still merged into
the old item.

## Decision

1. **Separate keyboard navigation batch.** `navBatch` is independent of
   `currentBatch` and the base view batch (`homeBatch`/`deptBaseBatch`). Home
   department rows keep batch `0`; command output keeps its command batch.
   `browseRows()` reads `navBatch`. After a command, `navBatch` points at the
   command output only when that batch actually has selectable `.line.idx` rows;
   otherwise it stays on the base view rows. On home, Esc while `navBatch` is a
   command-output batch restores `navBatch=homeBatch`, clears selection/input/
   live state, and arms department navigation so the next Up/Down selects
   department rows. The `COMMANDS` shortcut row is skipped by arrow navigation
   (`data-nav-skip`).
2. **History browsing state machine.** `historyBrowsing`/`histIdx`/`histDraft`
   track Up/Down over `history` (max 300): Up walks older commands (from empty or
   typed text; typed text is saved as draft), Down walks back toward newer
   commands, and Down past the newest exits history to the draft (empty line when
   started from empty). Editing the input, Tab completion or Esc exits history
   state cleanly. Esc while browsing history clears to an empty line and arms
   department arrows. When armed (`deptNavPreferred`) and input is empty, Up/Down
   select the last/first browse row instead of re-entering history; typing a new
   character re-arms normal prompt/history behavior.
3. **Duplicate add requires matching classification.** `add` computes the
   requested final dept/section first (explicit `--dept`/`--section`, otherwise
   bin digits). It only stocks an existing normalized-name match when the
   physical bin/section query AND the classification (`Dept()`/`Section()`) both
   match. Same name in the same bin with a different explicit classification (or
   default bin classification differing from an explicitly classified item)
   creates a separate item instead of merging.

## Consequences

- Arrows scroll recent commands, Down returns to an empty prompt, Esc exits the
  command scroll/history layer, and Up/Down immediately work on home department
  rows again.
- Command-result selection still works after commands that render selectable
  C-ID rows, but it no longer permanently replaces home department navigation.
- `add` without matching classification no longer folds mixed-classification
  items together; users re-sending the same classification still gets the
  one-undo stock update.
- No schema/API change in this ADR.
