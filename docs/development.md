# Development

## Requirements

- Go 1.27+ (pure-Go SQLite via `modernc.org/sqlite`, no CGO toolchain)
- `git` only for the optional git auto-update source and its integration test
- Windows, Linux, macOS, Raspberry Pi (arm64) all build from the same source

## Setup and checks

```bash
gofmt -l .                 # must print nothing
go vet ./...
go test ./...
go build -ldflags "-X main.version=v0.19.0" -o invc ./cmd/invc
# committed Playwright UI smoke (needs Node + Playwright; temp binary/DB):
INVC_BIN=./invc node test/ui/smoke.mjs
```

On Windows use `invc.exe` as the output path. The `verify-invc` skill in
`.opencode/skills/verify-invc/SKILL.md` runs the full gate plus a real binary smoke.

## Running locally without touching your real data

Set `INVC_DATA_DIR` to a temporary folder for every experiment:

```bash
# bash
export INVC_DATA_DIR=/tmp/invc-dev
./invc add "10k resistor" x50
./invc list

# PowerShell
$env:INVC_DATA_DIR = Join-Path $env:TEMP "invc-dev"
.\invc.exe add '"10k resistor"' x50
```

Because `INVC_DATA_DIR` also redirects config and staged updates, tests never
touch a real shop database, token, or update folder.

Build outputs: `scripts/build.sh <version>` and `scripts/build.ps1 -Version <version>`
write six cross-platform binaries into `dist/`, six versioned release archives
(`.tar.gz` from POSIX sh, `.zip` from PowerShell) containing the target binary +
`README.md` + `LICENSE` + `MANUAL.md`, and a sorted `SHA256SUMS` covering the six
binaries and six archives for that version.

## Manual test recipes

- **Piped REPL:** `printf 'add "widget" x2\nlist\nexit\n' | ./invc`
- **USB scanner feed:** `printf 'INV:1101\nINV:1601\n' | ./invc scan`
- **Hosted server:** build, then
  `./invc -db /tmp/invc-test.db serve --addr 127.0.0.1:18139 --base-path /invc --token <32+ chars>`
  and exercise `curl -H 'X-INVC-Token: ...' http://127.0.0.1:18139/invc/api/v1/health`.
- **Remote CLI:** `INVC_SERVER=http://127.0.0.1:18139/invc INVC_TOKEN=... ./invc find ...`
- **Auto-update push:** see `update-invc` skill (two versioned binaries, push, poll
  health for the new version).
- **Git update:** create a temp clone with a remote commit, run
  `./invc update check --git <clone>`; staging must happen, then `update apply`.
  `serve --git-dir <clone>` polls and restarts automatically; the same source can
  be set with `INVC_GIT_DIR`/`INVC_GIT_REMOTE`/`INVC_GIT_BRANCH` env vars (unit
  env file), and `scripts/setup-github-updates.sh <repo-url>` configures the
  Linux hub for push-to-GitHub refresh.
- **Full-size scale probe (opt-in):**
  `INVC_SCALE_TEST=1 go test ./internal/store -run TestFullSizeShopScale -v -timeout 5m`
  seeds 100,000 items by default (`INVC_SCALE_N=20000` to shrink) and logs
  BulkAdd/list/search/sort/Stats/Log timings against conservative ceilings.

## Test layout

| path | covers |
| --- | --- |
| `internal/store/sqlite_test.go` | CRUD/undo, permanent IDs, attribution, bins/search/layout, atomic builds, bulk import/count/merge/backup |
| `internal/store/robust_test.go` | bulk-import fast path triggers/FTS/shelf/undo/rollback, concurrent writers/readers with immediate transactions |
| `internal/store/scale_test.go` | opt-in 100k-item scale probe (`INVC_SCALE_TEST=1`, `INVC_SCALE_N` override) |
| `internal/cli/cli_test.go` | command workflows, projects, scan, labels, import/export, REPL, config, QR |
| `internal/server/server_test.go` | base-path co-hosting/headers, network guard/auth/CSRF, remote store + phone additions, scan API, push-update endpoint |
| `internal/store/m33_test.go`, `m34_test.go` | redo/snapshots/rollback, scoped tokens, custom fields/tags/search/reindex |
| `internal/server/m33_test.go`, `m34_test.go` | role matrix, tokens/snapshots/redo API, metrics/access-log redaction, fields/tags API/remote |
| `internal/update/update_test.go` | stage/validate/tamper/activate, inbox, real git repository ff + dirty refusal, build-failure retry |
| `test/ui/smoke.mjs` | committed Playwright station `/app` fields/tags inspector/search, metrics and JSON access-log smoke (spawns temp binary/DB) |

## Architecture rules in one line

SQL only in `internal/store`; every mutation transactional + logged + undoable; C-IDs
never reused; bins encode category; remote mode is a shared store (no replica);
updates verify checksum + version before replacing the binary. See
[`ARCHITECTURE.md`](ARCHITECTURE.md).

## Troubleshooting

- **Port already in use:** `serve` fails loudly with the bind error; pick another
  `--addr`/`--port` (it never silently kills another app).
- **`serve` refused non-loopback without token:** deliberate. Add `--token` or bind
  `127.0.0.1` and front with a reverse proxy.
- **Camera scan unavailable on phone:** requires HTTPS (Tailscale cert or proxy TLS)
  and a browser with `BarcodeDetector` (Chrome/Edge/Android). Typing the bin still
  works everywhere.
- **Wrong token errors in remote CLI:** tokens are never logged; re-check with
  `invc config show` (shows only whether a token is set) or set `INVC_TOKEN`.
- **Staged update not applying:** `invc update status`; pending stays if activation
  failed (e.g. binary locked or checksum changed); restage and retry.
