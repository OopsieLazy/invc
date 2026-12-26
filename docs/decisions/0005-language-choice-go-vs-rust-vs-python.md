# ADR 0005 — Language choice: stay Go; evaluate Rust or Python only for specific roles

- **Status:** Accepted (2026-12-26)
- **Deciders:** Owner (asked for benefits/difficulties) + Agent recommendation
- **Related:** `docs/ARCHITECTURE.md`, `docs/scanning.md`, `internal/*`, `scripts/build.ps1`

## Context

INVC v0.1 is implemented in Go (23 Go files, about 7,700 production lines plus
1,300 test lines; pure-Go SQLite; one static binary per platform, cross-compiled
from Windows to Windows/Linux/macOS amd64+arm64 with `CGO_ENABLED=0`). The owner
asked what would be gained or lost by swapping the application to Rust or keeping
it as Python. This ADR records the comparison and the decision so a future agent
does not start a speculative rewrite.

## Decision

**Keep Go as the production INVC application.** Do not rewrite the store, CLI,
HTTP server, or updater in Rust or Python now. If an optional feature later needs a
different runtime (notably the ML Scan Identifier in `docs/scanning.md`), add it as
a clearly separated, opt-in local helper or training tool with its own ADR — not a
replacement of the core binary.

## Comparison

### Go (current)

Benefits:
- One static binary per platform; trivial cross-compile (`GOOS/GOARCH`, no CGO);
  verified builds for 6 targets from Windows in seconds.
- Existing verified CRUD/undo/transaction invariants and tests; rewriting puts
  permanent-ID, undo-payload, atomic-build, and co-hosting behaviour at risk.
- Fast startup, low memory, simple deployment beside other hosted apps; single
  `serve` process owns SQLite.
- Pure-Go SQLite (`modernc.org/sqlite`) supports FTS5 + triggers; no C runtime.
- Small standard library surface: `net/http`, `encoding/json`, `crypto/sha256`,
  `os/exec` cover the whole server/client/updater.
- Low build times and simple contributor onboarding.

Difficulties / costs:
- Less expressive type system than Rust (interfaces are implicit; no sum types).
- GC instead of deterministic memory (not a practical issue at this scale).
- ML ecosystem is weaker than Python; Go bindings for ONNX/lightweight inference
  exist but are not as mature as Rust `ort`/`candle` or Python.
- Manual error wrapping is verbose; need discipline to keep comments/tests strong.

### Rust

Benefits:
- Memory safety without GC, strong enums/pattern matching/ownership for invariants
  like undo payloads, state machines, and input validation.
- Single native binary (like Go) and excellent server ecosystem (Axum; already used
  by Ularis, so code patterns/experience exist in the owner's other project).
- Good native ML paths later (`ort`/ONNX bindings, `candle`) and system-level
  performance; strong type-driven tests.
- Cargo workspaces, clippy/rustfmt, great release tooling.

Difficulties:
- Full rewrite of ~7,700 production lines + tests. All store/undo/permanent-ID/
  bin/import/update CRUD invariants must be re-proven; this is the largest risk.
- Larger compile times and more boilerplate for `database/sql`-style dynamic patch
  maps, JSON boundaries, CLI parsing; likely more lines than Go for the same
  feature set.
- Cross-compilation is materially harder than Go: `rusqlite` bundled SQLite needs a
  C toolchain per target unless using a pure-Rust SQLite layer; Windows→Linux/mac
  arm64 cross builds generally need target toolchains/zig/cross or CI runners per
  OS. This directly weakens the "build Pi binary from Windows" convenience.
- SQLite FTS5/triggers and concurrency tuning must be re-verified; `sqlx`/`rusqlite`
  choices and async/sync split add decisions.
- Two binaries/languages in the owner's ecosystem only make sense if the UI/Tauri
  desktop app returns; INVC deliberately has no browser UI/Tauri.
- Time cost: realistic full parity rewrite + tests + packaging is weeks of work
  versus zero new value for existing commands.

### Python

Benefits:
- Fastest to prototype CRUD/import scripts; excellent ML/data libraries (numpy,
  torch, ONNX Runtime, Pillow) for the planned Scan Identifier or training tools.
- SQLite is in the standard library; easy to read and modify for a solo owner.
- Very large pool of libraries for spreadsheet parsing/image work.

Difficulties:
- **Runtime/install burden:** not a single native binary; users need Python (or a
  frozen PyInstaller/pyoxidation build that is platform-specific, large, slower to
  start, and prone to AV/SmartScreen friction on Windows). Violates INVC's
  one-binary/no-runtime invariant and the kiosk/Pi deployment simplicity.
- Startup and memory are worse; packaging 6 cross-platform targets from one host
  is not comparable to Go's `GOOS/GOARCH` build.
- Self-update in-process is fragile: a Python app is a runtime + source tree (or a
  large frozen bundle); replacing code cleanly while serving is much harder than
  swapping one exe. Windows service/systemd deployment becomes wrapper scripts.
- Dynamic typing shifts safety to tests/runtime validation; concurrent server and
  SQLite locking semantics need extra care; dependency/security maintenance across
  packages is higher.
- Python is best reserved for offline tooling/ML experiments, not the shipped
  station binary.

### Role split if the project grows

| Component | Recommend | Why |
| --- | --- | --- |
| CLI / store / HTTP / updater | **Go (stay)** | one binary, cross-compile, existing verified invariants |
| Optional ML Scan Identifier helper | Python or Rust **helper**, opt-in local service/process | leverage ML ecosystem without bloating core binary; see `docs/scanning.md` |
| Desktop GUI someday (if any) | Rust/Tauri only with a new ADR | matches Ularis patterns; UI is out of scope for INVC now |
| Data/export experiments/training | Python scripts outside the product binary | no deployment impact |

## Consequences

- No rewrite now; v0.1 stays Go and retains its verification base.
- Any future language change requires an explicit owner decision and a migration
  ADR with parity tests, packaging plan, and rollback plan.
- Python/Rust experiments must stay out of the shipped binary unless approved.

## Verification

This is a documentation/decision change only; no build files or dependencies
changed. Existing gate remains `gofmt -l .`, `go vet ./...`, `go test ./...`,
cross-build script, and real smokes recorded in `docs/HANDOFF.md`.
