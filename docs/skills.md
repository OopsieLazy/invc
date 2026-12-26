# Repo-scoped skills

Skills live in `.opencode/skills/<kebab-case-name>/SKILL.md` and are guidance for
repeating a verified workflow. They never override `deepseek.md`, the roadmap,
security rules, or an ADR.

| Skill | When to use | What it does |
| --- | --- | --- |
| [`verify-invc`](../../.opencode/skills/verify-invc/SKILL.md) | After any code/config change, before claiming done | Runs gofmt/vet/tests/build and a real binary smoke against an isolated `INVC_DATA_DIR` |
| [`update-invc`](../../.opencode/skills/update-invc/SKILL.md) | After touching `internal/update`, serve restart logic, or update docs | Builds v1/v2, starts a token-protected `serve`, pushes a verified update via CLI, proves the running health version flips and the pending folder clears |

## Adding or changing a skill

Per `deepseek.md` §6: create/update/remove when a procedure is repeated or easy to
get wrong; one skill = one job; YAML frontmatter `name` + specific `description`;
no secrets, local data, or machine-specific paths; keep this table in sync and
mention it in the handoff/commit.
