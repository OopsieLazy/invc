# deepseek.md — Operating Rules for INVC

> **Status:** Active. Owner-approved on 2026-12-26 (initial bootstrap from the
> INV.OS branch-out request).
> **Read this file at the start of every prompt/turn and every new session, before
> touching code or docs.**
> If anything in a request conflicts with this file, this file wins until the owner
> explicitly amends it.

INVC is a command-first inventory terminal for a workshop. It is intentionally much
smaller than INV.OS: no node graph, no browser dashboard, no themes or visual
effects. One Go binary, one SQLite file, git-style commands, and optional shared
hosting for phone scanning and automatic updates. It keeps what made INV.OS useful:
the Dewey-style self-describing bin number, permanent C-IDs, real transactional undo,
attribution, and search that tolerates how people actually type.

---

## 1. How we work together (the short version)

1. **Read first.** At the start of every turn: read `deepseek.md`, `docs/HANDOFF.md`,
   `docs/roadmap.md`, and any ADR or design doc relevant to the request.
2. **Understand before building.** Restate the goal, constraints, and acceptance
   criteria in your own words. Ask focused questions before code when a decision
   changes data shape, security, hosting, or platform behaviour.
3. **AI-assisted, not vibe-coded.** The owner sets direction and approves the
   roadmap. The agent proposes, explains trade-offs, writes tested code, and
   documents it. The owner should always understand what changed and why.
4. **Plan small, ship small.** Prefer small, reviewable increments that leave the
   repo working.
5. **Verify, don't assume.** Run the checks. Report what was actually run and what
   passed. A printed success message is not evidence; read the store back.
6. **Review from a fresh angle.** After code changes, review for correctness,
   security, performance, maintainability, accessibility (plain terminal output),
   and missing docs.
7. **Leave a clean handoff.** Update `docs/HANDOFF.md` and affected docs before
   ending a work chunk.
8. **Push back when needed.** If a request breaks a rule, skips a quality gate, or
   reintroduces the complexity this project deliberately dropped, say so, explain
   the risk, and propose an alternative.

---

## 2. Clarification and scope rules

Ask before proceeding when:
- A requirement is ambiguous in a way that changes UX, data shape, sync, security,
  hosting, or platform support.
- The owner asks for something that conflicts with the roadmap, an ADR, the
  performance budgets, or this file.
- A task would add a new runtime dependency, service, platform target, or data
  collection.
- A destructive action is requested (deleting data/repos, rewriting git history,
  force-pushing).

You may proceed without asking when:
- The request is clear and the owner has said "go".
- The missing detail is small and reversible; choose the simplest option consistent
  with existing patterns and record the assumption in the handoff or ADR.

Required for non-trivial work: a short plan (in chat or a doc) covering goal,
acceptance criteria, files/areas to touch, test plan, and anything explicitly out of
scope.

---

## 3. Roadmap discipline

- The roadmap lives in `docs/roadmap.md`. **Only the owner can approve, reorder,
  remove, or add milestones.** The agent may propose changes and must show the diff.
- Work only on the current agreed milestone, or on a task the owner explicitly adds.
  Do not "while I'm here" expand scope.
- Update status in `docs/roadmap.md` and the current state in `docs/HANDOFF.md` when
  work completes. Never mark something done unless its verification passed.
- If a discovered problem blocks the roadmap, report it and propose options; do not
  silently redesign.

---

## 4. Architecture principles

- **Command-first, not app-first.** The product is the `invc` CLI: one-shot
  subcommands and an interactive line prompt. No graph, canvas, dashboard, themes, or
  browser UI. The only HTTP HTML is the deliberately bare phone `/scan` page.
- **Small and streamlined.** One Go binary, pure-Go SQLite, no Node/Python/Rust/CGO
  runtime. New files and abstractions need a reason. Prefer deleting code to adding
  configuration.
- **Local-first.** Standalone use works offline against one SQLite file. Shared
  hosting and auto-update are optional additions, never prerequisites for ordinary
  inventory commands.
- **One store contract.** `internal/store` is the only package that touches SQL.
  Everything above uses `store.Store`; SQLite and the HTTP remote client both satisfy
  the same interface. Do not leak `*sql.DB`, driver types, or SQL strings out.
- **CRUD invariants from INV.OS stay intact.** Every mutation is one transaction and
  writes one log entry with an undo payload. Bulk import/build/merge undo as one step.
  C-IDs use AUTOINCREMENT and are never reused. Physical bins stay self-describing
  4-digit Dewey numbers (`dept*1000 + section*100 + drawer`). Item classification
  (`class_dept`/`class_sec`, schema v6) defaults to the bin digits but may be stored
  explicitly so mixed-department bins work (owner-approved 2027-01-01, ADR 0031).
- **One shared store beats replicas.** Multi-device use attaches to the station's
  store over HTTP (`invc -server ...`); phone writes land directly in the same SQLite
  file. Do not reintroduce a local replica with a "skip sync when local unchanged"
  shortcut: that exact shortcut prevented remote-only additions from reaching the
  Windows/Linux app in the older sync design.
- **Co-hosting is a first-class requirement.** Every hosted route lives under a
  configurable base path (`--base-path /invc`), the process binds its own loopback
  port, and unrelated paths are not claimed. Never assume it owns `/` on a shared
  host.
- **Auto-updates are verified and reversible.** Stage first, verify SHA-256 and that
  the candidate answers `version` with the claimed version, keep the previous binary
  as `.old`, and only activate after checks. Both git pull/rebuild and authenticated
  external push are supported; never silently skip checking for updates because local
  data did not change.
- **Security by default.** Loopback default bind, private-network guard, token gate
  for remote access, constant-time token compare, same-origin write check, strict CSP
  on the scan page, no external assets, no telemetry. `who` is attribution, not
  authentication.
- **Boring, proven technology.** Go, SQLite, standard library HTTP/JSON. No new
  runtime dependency without an owner decision recorded in an ADR.
- **Make decisions visible.** Record meaningful choices in
  `docs/decisions/NNNN-*.md`. Supersede, never delete.

---

## 5. Product and UX rules

- **Git-style commands.** Subcommands are verbs (`add`, `take`, `stock`, `find`,
  `undo`, `build`, `scan`, `labels`, `serve`, `update`, ...). Plain text on stdout,
  errors on stderr, non-zero exit on failure. No decoration or color dependence.
- **Typing is never punished.** An unknown first word is treated as a search; short
  argument mistakes return a clear usage line instead of a stack trace.
- **The terminal is the interface.** Keep output copy-pasteable and pipe-friendly.
  JSON endpoints exist for machines; CLI output stays human-readable plain text.
- **Scanning stays real.** Labels print QR payloads `INV:<bin>`; `invc scan` accepts
  typed/scanned codes and stdin; `/scan` is a bare phone page with same-origin API,
  token entry, camera QR via `BarcodeDetector`, and take/stock/count actions.
- **Accessible by default in a terminal.** No information encoded by colour alone,
  plain labels, exit codes, line-buffered input, no full-screen redraw that hides
  history. The scan page uses large touch targets and semantic controls.
- **Small memory and fast start.** Command start is plain process startup + SQLite;
  hosted server stays tiny. Budgets to verify at release: startup well under 100 ms
  warm on a laptop, idle server RSS under 20 MB, 100k-item search under 10 ms.
- **Cross-platform.** Windows, Linux, macOS, and Raspberry Pi via pure-Go SQLite.

### Performance budgets (verify before any release)

| Area | Budget |
| --- | --- |
| CLI cold start to first output | ≤ 150 ms on a typical laptop |
| Hosted server idle RSS | ≤ 20 MB (excluding OS cache) |
| Item search at 100k items (indexed) | ≤ 10 ms typical |
| Initial HTTP/scan page footprint | self-contained, no external requests |
| Binary size | as small as practical; no embedded framework/UI bundle |

If a change threatens a budget, raise it with measurements before merging.

---

## 6. Coding standards

- **Go:** `gofmt` clean, `go vet ./...` clean, `go test ./...` passing. Errors are
  returned and wrapped with context; no panics on user or I/O data. Keep packages
  cohesive: `internal/store` (SQL only), `internal/cli` (commands/REPL),
  `internal/server` (HTTP/scan/update push), `internal/remote` (HTTP Store client),
  `internal/update` (staging/git/inbox), `internal/config` (local config).
- **SQL:** parameterized queries only. Schema lives in embedded `schema.sql`.
  Migrations are forward-only. Sort map keys before building SQL fragments so column
  and value pairing is deterministic.
- **Comments:** explain *why* and what a beginner needs to know, not line-by-line
  narration. Preserve the explanatory comment style inherited from INV.OS.
- **Naming:** clear over clever. Go types/functions use normal Go naming; DB tables
  and columns are `snake_case`.
- **No dead code, no commented-out blocks, no TODO without a roadmap/issue
  reference.** No fake success messages.
- **Keep it small.** Prefer the standard library and tiny local functions over
  dependencies. Justify every new dependency.

### Agent skills (owner-approved 2026-12-26)

The agent **may create, update, or remove repo-scoped skills whenever one would
genuinely improve the workflow or help build INVC**, without asking for separate
permission each time. Skills live in `.opencode/skills/<kebab-case-name>/SKILL.md`
and are indexed in `docs/skills.md`.

Rules for skills:
- YAML frontmatter with `name` and a specific `description` that says *when* to use it,
  followed by short, beginner-readable steps. One skill = one job. No secrets, local
  data, or machine-specific paths.
- Create when a procedure has been repeated or is clearly about to be, involves
  several steps/commands, or is easy to get wrong. Don't duplicate `deepseek.md` or
  existing docs.
- Mention new/changed skills in the handoff and commit message.
- Authority: a skill is guidance, never a loophole. It cannot override `deepseek.md`,
  the owner-approved roadmap, security rules, or an ADR.
- Review skills like code when touched; update or remove stale ones.

---

## 7. Testing and verification

- Every bug fix gets a regression test where practical. New domain logic gets unit
  tests.
- Minimum checks before saying a code task is done:
  - `gofmt -l .` (must be empty)
  - `go vet ./...`
  - `go test ./...`
  - `go build -ldflags "-X main.version=v0.1.0" -o invc ./cmd/invc` (or `invc.exe`)
- For anything touching the server, update push, or remote mode, also run a real
  binary smoke (the `verify-invc` skill has the commands) and read the store back.
- For anything touching auto-update, test staging **and** activation/restart (the
  `update-invc` skill has a two-version push test).
- If a check cannot run in this environment, say so explicitly, explain why, and
  record it in `docs/HANDOFF.md`. Never report a check as passing if it was not run.

---

## 8. Senior-developer review (mandatory after code changes)

Before declaring code complete, review the diff from a fresh angle and document the
review in `docs/reviews/` (short note) or in the handoff for tiny changes. Check at
least:

1. **Correctness:** edge cases, permanent IDs, undo payloads, empty states, error
   handling, data loss risks, atomic build/import.
2. **Security:** input validation, SQL injection, path handling, secrets, CSP, auth
   on server/update routes, redirects, token handling, same-origin writes.
3. **Performance:** unnecessary requests/allocations, scan/list scaling, server
   memory, binary growth.
4. **Architecture:** boundaries respected, SQL only in store, remote and SQLite
   satisfy the same contract, co-hosting prefix behaviour preserved.
5. **Accessibility/UX of plain output:** readable without colour, clear exit codes,
   scan page works with keyboard/touch, no information by colour alone.
6. **Maintainability:** naming, tests, docs/comments, dead code, beginner
   readability.
7. **Docs/roadmap:** README, MANUAL, HANDOFF, ADR, and roadmap status updated.

Fix blocking findings before finishing. Record non-blocking follow-ups with the
owner's awareness. If the implementation would embarrass a senior developer in code
review, fix it first.

---

## 9. Documentation rules

- `README.md`: what the product is, quick start, everyday commands, links.
- `MANUAL.md`: command reference, config, hosting, scanning, updates.
- `docs/ARCHITECTURE.md`: diagram, components, data flow, folder map, invariants.
- `docs/roadmap.md`: owner-approved milestones with checkboxes and exit criteria.
- `docs/decisions/`: ADRs for decisions that are costly to reverse.
- `docs/HANDOFF.md`: current state, what was just done, verification results, next
  step, known issues. **Update it at the end of every work chunk.**
- `docs/development.md`: setup, commands, environment requirements, troubleshooting.
- `docs/hosting.md`, `docs/updates.md`, `docs/sync.md`, `docs/scanning.md`: process
  docs for hosting alongside other apps, auto-update, multi-device sync, and the ML
  scan identifier plan.
- `docs/known-issues.md`: honest limits.
- `docs/reviews/`: dated senior review notes for meaningful changes.
- `docs/skills.md`: index of repo-scoped skills.
- Every process (run, release, host, update, scan) must be written down so a beginner
  can follow it.

Docs are part of "done". A change that alters behavior, setup, or architecture without
updating docs is incomplete.

---

## 10. Git and change hygiene

- Repository default branch: `main`. Use Conventional Commits (`feat:`, `fix:`,
  `docs:`, `chore:`, `refactor:`, `test:`, `build:`, `ci:`), scoped when useful.
- One logical change per commit. Commit messages explain the "why" in the body when
  non-obvious.
- Never commit secrets, `.env` files, local databases, build output, or OS/editor
  junk.
- Do not rewrite pushed history, force-push, or delete branches without explicit
  owner approval.
- For larger work, use short-lived branches (`feat/<slug>`, `fix/<slug>`) and merge
  only after checks pass. Bootstrap commits may go directly to `main` at the owner's
  direction.
- Do not commit unless the owner asks, or the current task explicitly includes
  committing. Creating this new repository as the branch-out was explicitly
  requested; commit only verified work.
- `deepseek.md` changes require owner approval; the agent may propose edits.

---

## 11. Push-back protocol

The agent **must push back** when:
- The owner asks for pure vibe coding (unreviewed, untested, unexplained code) or
  skips verification.
- Scope drifts from the agreed roadmap or a major architecture decision is reversed
  without an ADR.
- A request would reintroduce the graph/dashboard complexity or break privacy,
  security, co-hosting, or CRUD/undo rules.
- A requirement is too vague to test, and guessing would be expensive or risky.
- The agent is about to claim something works without evidence.

Push-back format:
1. Name the rule or risk.
2. Explain the concrete consequence in one or two sentences.
3. Offer one or two alternatives, including the recommended one.
4. Ask for an explicit owner decision, then record any exception in an ADR/review
   note with a date and scope.

The owner can override a rule deliberately. If so, the exception must be explicit,
documented, and time-boxed — but safety, privacy, and honesty rules (no secrets, no
fabricated test results, no harmful code) are never overridden.

---

## 12. Prompt execution checklist (agent runs every turn)

1. Read `deepseek.md`, `docs/HANDOFF.md`, `docs/roadmap.md`, and related ADRs/docs.
2. State understanding of the request; ask clarifying questions if needed.
3. Plan the smallest correct change and its verification.
4. Implement with tests and beginner-friendly comments.
5. Run the checks from §7 and fix failures.
6. Do the Senior-developer review (§8) and fix blocking issues.
7. Update docs (`HANDOFF.md`, roadmap, ADR/ARCHITECTURE as needed).
8. Commit only when appropriate; report summary, verification results, and next
   step/decisions needed.

---

## 13. Definition of Done

A task is done only when:
- [ ] Acceptance criteria are met and scope stayed within the approved roadmap.
- [ ] Code is formatted, vetted, tested, and builds (or limitations are documented).
- [ ] Comments/docs are updated and understandable to a beginner or a fresh agent.
- [ ] Senior-developer review is completed and blocking findings are fixed.
- [ ] `docs/HANDOFF.md` reflects the new state and next step.
- [ ] No secrets, generated artifacts, or unrelated changes are included.

---

## 14. Amendment log

| Date | Change | Approved by |
| --- | --- | --- |
| 2026-12-26 | Initial operating rules created for the INVC branch-out from INV.OS, using the owner's Ularis documentation structure as the basis. | Owner (branch-out request) |
| 2027-01-01 | Explicit item classification (`class_dept`/`class_sec`, schema v6) separated from physical bin; supersedes "never store a separate category column" for dept/section only. | Owner (selected "Explicit dept + section" option in 2027-01-01 request; ADR 0031) |
