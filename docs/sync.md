# Shared store and the Tailscale phone additions bug

## The reported bug (Ularis Windows/Linux app)

Symptom: a Windows/Linux desktop app configured to sync with a server (reachable
over Tailscale) did not receive additions made on an iPhone connected to that
Tailscale network. The phone's additions appeared only local to the phone/server
side, not in the desktop app, until someone manually pressed Sync now or edited the
desktop itself.

### Root cause found in the code

In `C:\Users\<you>\Desktop\Ularis\apps\desktop\src-tauri\src\sync.rs`:

- `auto_sync` (the Tauri command called by the UI's 30-second retry, window focus,
  and online events) called `run_sync(state, true)` (`only_if_pending = true`).
- `run_sync` computed a fingerprint of the **local** snapshot. If it matched
  `last_synced_fingerprint`, it returned immediately with `status: "synced"` and
  sent **no HTTP request**.
- A phone addition changes only server state. The desktop's local fingerprint does
  not change, so every automatic tick skipped the network round-trip. Only manual
  "Sync now" (which passed `only_if_pending = false`) or a local edit pulled it.

### Fix applied in Ularis (2026-12-26)

- Removed the `only_if_pending` gate entirely from `run_sync`; both `sync_now` and
  `auto_sync` now always POST the full snapshot to the configured server and merge
  the returned canonical snapshot. The merge is deterministic and idempotent, so
  repeating it is safe.
- Added a regression test in `sync.rs`: after a successful sync, create a task
  directly in the server database (simulating the phone PWA), confirm the desktop's
  local pending state is false, run sync again and assert the task count rises to 2
  and the phone task exists in the local desktop DB.
- Verification: `cargo fmt --all -- --check` exit 0; `cargo test -p ularis-desktop
  --lib sync` 4 passed.
- Review note added at `docs/reviews/2026-12-26-sync-remote-pull-fix.md`.

Honest limit: this was verified with Rust tests against a real Axum server over
loopback, not with a physical iPhone/Tailscale run in this session. The previous
manual-sync path was already verified on real release builds.

## How INVC avoids the same class of bug

INVC deliberately does not keep a second local replica that must be reconciled. It
offers two modes:

1. **Local station (default):** one SQLite file. `serve` runs the HTTP API and phone
   `/scan` page on the station machine against that exact file. Inventory commands
   run on the same machine and read the same file. Phone writes are immediate.
2. **Remote client:** `invc -server https://station/invc` implements `store.Store`
   over HTTP (`internal/remote`). Every command reads/writes the station store. No
   local DB is created or consulted, so there is no "additions only local" state.
   A phone action and a laptop CLI command are both HTTP requests to the same
   server and same SQLite database.

The tests prove the property directly (`TestRemoteStoreAndPhoneAdditionsAreVisible`
in `internal/server/server_test.go`): laptop adds through the remote store, phone
POSTs an item with operator `iphone`, and the very next laptop command sees it
along with the phone attribution.

### If a future INVC ever adds an offline replica

Do not introduce a fingerprint-based "skip sync if local unchanged" check for
automatic pulls. Any replica design must distinguish "local changed" (push needed)
from "remote changed" (pull needed), e.g. by always contacting the server on the
timer/focus/online triggers or by using a revision/cursor protocol. Record that in
an ADR first; it is a much larger scope than this CLI.
