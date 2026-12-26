# Contributing and commit/release timeline

This repository follows `deepseek.md` operating rules. The short version:

## Verification before every commit

```bash
gofmt -l .                 # must print nothing (gofmt -w . if needed)
go vet ./...
go test ./...
go build -ldflags "-X main.version=v0.1.0" -o invc ./cmd/invc
```

Use the repo skills:
- `.opencode/skills/verify-invc/SKILL.md` — full gate + isolated CLI/remote smoke.
- `.opencode/skills/update-invc/SKILL.md` — two-version push/restart update proof.

Never commit `.db` files, local config/tokens, `.env`, `labels*.html`, or generated
`dist/`/`invc(.exe)` binaries. Tests/manual smokes always use a throwaway
`INVC_DATA_DIR`.

## Commit standard (Conventional Commits)

- Format: `type(scope): imperative summary` (≤72 chars preferred), optional body
  explaining **why**, then footer if needed.
- Types: `feat`, `fix`, `docs`, `refactor`, `test`, `chore`, `build`, `ci`, `perf`.
- Scopes used here: `store`, `cli`, `server`, `remote`, `update`, `config`, `docs`,
  `release`, `adr` (or omit if cross-cutting).
- One logical change per commit. Keep docs/ADR changes separate from behavior when
  practical; reference the ADR/task in the body.
- Example: `fix(sync): always merge remote snapshots so phone additions pull automatically`
  with a body naming the root cause and the regression test.
- Do **not** rewrite pushed history or force-push. Do not commit unrelated
  work-in-progress from other sessions.

## Branching and timeline

- Default branch: `main`; work stays runnable on `main` after each commit.
- Larger changes may use short-lived `feat/<slug>` or `fix/<slug>` branches and
  merge only after the verification gate passes.
- Releases are annotated semantic-version tags on verified `main` commits
  (`vMAJOR.MINOR.PATCH`), e.g. `v0.1.0`; the tag message summarizes the release and
  points at the `CHANGELOG.md` entry.
- Change history is chronological and auditable: baseline scaffold commit →
  fix commits → verification/docs commits → decision/process docs → annotated tag.
  Do not backdate or rewrite commits to manufacture a timeline; add a new
  conventional commit instead.
- Update `docs/HANDOFF.md` at the end of every work chunk with what actually ran.

## Release checklist

1. Full gate above passes.
2. `./scripts/build.ps1 -Version vX.Y.Z` (Windows) or `./scripts/build.sh vX.Y.Z`
   produces `dist/` binaries + `SHA256SUMS`.
3. `CHANGELOG.md` has the version/date entry; `docs/HANDOFF.md` reflects verified
   state and honest limits.
4. ADRs updated if a costly-to-reverse decision changed.
5. Commit verified work, then create an **annotated** tag:
   `git tag -a vX.Y.Z -m "INVC vX.Y.Z: <summary>"`.
   Push branch and tag only when the owner asks / remote is configured.
