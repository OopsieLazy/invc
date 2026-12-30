# Review — M34 customization + observability/release (v0.19.0)

## Scope

Final v1.0 slice from ADR 0026: custom fields/tags (searchable, schema v5),
`/api/v1/metrics` + optional structured JSON access log, systemd hardening,
committed Playwright UI smoke + CI job, release archives/checksums/docs.

## Verification evidence

- `gofmt -l .` empty; `go vet ./...` clean.
- `go test ./...` passes all packages, including new store/CLI/server M34 tests
  and M33 regression tests; schema v5 migration expectations updated in M32/M33
  tests.
- Committed `test/ui/smoke.mjs` local run PASS (`INVC_BIN` built temp binary,
  PLAYWRIGHT_CORE/CHROME_PATH from local playwright-core/Chromium): `/app`
  fields/tags inspector + search, `/api/v1/metrics` counters/DB stats, JSON
  access-log lines with token/body redaction.
- `scripts/build.ps1 -Version v0.19.0`: 6 binaries + 6 release zips + checksums.
- Live station restarted on v0.19.0; health/schema 5 verified; /app smoke run.

## Contract notes / residual limits

- Custom field definitions can be added/renamed (not deleted yet); tags are
  lowercase single tokens (no spaces). Item delete undo preserves fields/tags;
  merge does not transfer dropped-item fields/tags (documented in known-issues).
- Metrics are per-process in-memory aggregates (reset on restart), not per-route
  histograms; access log is opt-in JSON to stderr with no rotation and never
  includes tokens/bodies/query strings.
- `deploy/invc.service` hardening is template-level verified only; real Arch/
  systemd smoke and GitHub Actions `ui-smoke` run await the owner's host/remote.
  M35 Linux Arch/niri host + Windows attached desktop plan remains ADR 0027.
