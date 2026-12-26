# ADR 0002 — Verified automatic updates from git or external push

- **Status:** Accepted / Implemented (2026-12-26)
- **Deciders:** Owner (requested auto updates both ways), Agent
- **Related:** `internal/update`, `internal/cli/serve.go`, `internal/server/update.go`, `docs/updates.md`

## Context

The owner asked for automatic updates whether INVC pulls from a git repository or
receives a pushed update from an external system ("auto auto"). The older Ularis
desktop app had just shown how an automatic path can silently do nothing when it
skips work based on local-only state. Updates replace executable code, so a broken
or tampered candidate must never brick a station, and Windows running-executable
replacement semantics must be handled.

## Decision

1. **One staging pipeline for every source.** `Manager.StageReader/StageFile`
   writes the candidate into a temp stage dir, hashes it (SHA-256), executes the
   candidate with `version` and requires its first line to equal `invc <version>`,
   then atomically publishes `<data>/updates/pending/` with `manifest.json`.
2. **Git source:** on each tick/poll, fetch remote branch, refuse if working tree is
   dirty, `merge --ff-only FETCH_HEAD`, build `./cmd/invc` with
   `-X main.version=git-<sha>`, stage. If HEAD already matches remote but neither
   running nor pending version is that target (previous build failed), rebuild and
   stage.
3. **Push source:** `POST <base>/api/v1/update` protected by the station token
   (mandatory even from loopback; disabled with 403 when no token configured),
   body streamed with 128 MiB cap, `X-Invc-Version` + `X-Invc-Sha256` headers
   validated, candidate staged, wake channel signals `serve`. CLI helper
   `invc push-update` performs the upload.
4. **Inbox source:** folder of `{version,binary,sha256}.json` + binary manifests for
   external systems that can only write files; bad entries become `.rejected`,
   processed manifests `.done`.
5. **Activation is verified and reversible:** re-check pending hash, copy beside
   target `.new`, rename running binary to `.old` (works on Windows and Unix),
   rename `.new` into place, roll back rename on failure; `.old` cleaned on next
   startup. No automatic deletion of the previous binary before the new one is in
   place.
6. **Automatic activation:** `serve` runs an updater loop (tick + wake on push);
   activation swaps the binary, shuts down its listener, and either spawns the new
   binary with the same args (default) or exits 0 for a service manager
   (`--exit-on-update`, `Restart=always`). One-shot CLI invocations apply pending
   updates at startup so the next run uses the new build.
7. **No local-unchanged skip.** Update checks always contact the configured
   source(s) on the interval; local data state is irrelevant.

## Options considered

| Topic | Chosen | Alternative | Why not |
| --- | --- | --- | --- |
| Sources | git rebuild + HTTP push + inbox | One only | Owner explicitly asked git and external push |
| Binary validation | run `version` exact first line + SHA-256 | checksum only | catches wrong arch/truncated/unrelated files |
| Swap | rename running exe → .old, move new | overwrite in place | overwrite can fail/partially write; no rollback |
| Serving update | `serve` restarts itself | require manual restart | owner asked automatic |
| Service hosts | `--exit-on-update` + service restart | always spawn child | systemd cgroup would kill spawned child |
| Auth | existing station token mandatory for push | separate key/config | single-token model accepted; documented as code-exec authority |

## Consequences

**Positive:** fully automatic for both sources; tampered/corrupt candidate rejected
without touching the working binary; rollback path; Windows-compatible swap verified
by real test.

**Negative / limits:** git source requires Go and git on host and uses disk/time to
build; push endpoint executes candidate `version` (token holders are trusted for
code exec); no signature beyond SHA-256 header transported over TLS/Tailscale; Go
builds are not reproducible bit-for-bit (version label is).

## Verification

`go test ./internal/update` covers stage/tamper/activate/cleanup, inbox checksum
rejection, real git remote ff + dirty refusal, build-failure retry. Server tests
cover push auth/checksum/version/staging/status. Real binary smoke: v1 `serve`
received pushed v2, health switched to `"version":"v2"` after automatic activation
and spawn; old process exited; pending consumed.
