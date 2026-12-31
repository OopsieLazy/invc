# Automatic updates

INVC can update itself from two sources. Both produce the same artifact: a verified
binary staged under `<data dir>/updates/pending/` with a `manifest.json` containing
version, SHA-256, source, timestamp, and binary filename.

## GitHub auto-updates on a Linux hub (one-time setup)

`serve` accepts `INVC_GIT_DIR`, `INVC_GIT_REMOTE` (default `origin`) and
`INVC_GIT_BRANCH` (default `main`) from the environment when the matching
`--git-dir`/`--git-remote`/`--git-branch` flags are not given. The shipped
`deploy/invc.service` therefore needs no ExecStart changes to auto-update from a
git host: it runs with `--exit-on-update --update-interval 1m` and
`Restart=always`, and reads the source settings from
`~/.config/invc/invc.env`.

Run this once on the Linux host:

```bash
sh scripts/setup-github-updates.sh https://github.com/OopsieLazy/invc.git
```

The helper checks that `git` and Go 1.27+ are installed, clones the repo into
`~/.config/invc/src` (or fast-forwards an existing clean checkout), builds and
installs `~/.local/bin/invc` from that checkout, generates `INVC_TOKEN` if the env
file is still missing/placeholder, writes:

```ini
INVC_GIT_DIR=/home/<you>/.config/invc/src
INVC_GIT_REMOTE=origin
INVC_GIT_BRANCH=main
```

installs `deploy/invc.service` as `~/.config/systemd/user/invc.service`, and
restarts it. From then on:

1. Commit and push to the branch on GitHub.
2. Within the next 1-minute poll, `serve` runs `git fetch`, fast-forwards only a
   clean checkout, and builds `./cmd/invc` with version `git-<12-char-sha>`.
3. The candidate is SHA-256 verified and must answer `invc git-<sha>`; it is staged
   and activated with the `.old` backup.
4. The unit exits 0 and systemd restarts it with the new binary. No SSH/scp step is
   needed.

The host needs read access to the repo (a public repo works with no credentials; a
private repo needs a deploy key or HTTPS credential for the service user). The unit
sets `GOCACHE=%h/.config/invc/go-cache`, `GOPATH=%h/.config/invc/go` and writes under
`~/.config/invc` plus `~/.local/bin` (the updater must create `<exe>.new`/`.old`
beside the running binary during activation), so it fits the
`ProtectHome=read-only` + `ReadWritePaths=%h/.config/invc %h/.local/bin` hardening.
If you change the binary path (`INVC_BIN`/custom install dir), add its directory to
`ReadWritePaths=` as well. First-run deploy over SSH
(`scripts/deploy-linux-ssh.ps1`) is still useful to bootstrap the host, but later
updates come from GitHub.

## 1. Git repository source

Run `serve` with a checkout of this project:

```bash
invc serve --base-path /invc --token "$(openssl rand -hex 32)" \
  --git-dir /srv/invc-src --git-remote origin --git-branch main \
  --update-interval 5m
```

On each tick (and via `invc update check --git /srv/invc-src`):

1. `git rev-parse HEAD` and `git fetch --quiet <remote> <branch>`.
2. If `HEAD` differs from `FETCH_HEAD`, refuse if `git status --porcelain` shows
   unpushed/local changes, otherwise `git merge --ff-only FETCH_HEAD`. No forced
   pulls, no merge commits, no clobbering local edits.
3. Build `./cmd/invc` from that directory with
   `-ldflags "-X main.version=git-<12-char-commit>"` into a temp file.
4. Stage through the same verifier as pushed binaries (SHA-256 + running
   `invc version` must print first line `invc git-<sha>`).
5. On activation the daemon swaps binaries, closes its listener, spawns the new
   binary with the same arguments, and exits.

If a build fails after the git merge, nothing is staged; the next check sees HEAD
already at the remote revision but the running/pending version is not that target,
so it rebuilds and stages. Go and git must be installed on the host for this source.
`--update-interval` default is 5 minutes (minimum 100 ms for tests). Disable with
`--no-update`.

Manual:
```bash
invc update check --git /srv/invc-src --remote origin --branch main
invc update status
invc update apply     # swap staged binary; takes effect on next invocation
```

## 2. Pushed update from an external system

This is for an external machine/CI/phone-driven workflow that cannot git-pull on the
host. It is available when `serve` is started with `--token` (the token is mandatory
for update push, including from loopback).

### CLI helper

```bash
invc push-update ./invc-new.exe \
  --to https://shop.ts.net:8139/invc \
  --version v1.2.3 \
  --token <token-or-configured-token>
```

It computes SHA-256, sends the binary to `POST <base>/api/v1/update` with:

| header | value |
| --- | --- |
| `X-Invc-Version` | safe version, 1–64 chars `[A-Za-z0-9._+-]` |
| `X-Invc-Sha256` | lowercase hex SHA-256 of the body |
| `X-INVC-Token` (or `Authorization: Bearer`) | station token |
| `Content-Type` | `application/octet-stream` |

Response `201`: `{"status":"staged","version":"v1.2.3","sha256":"...","stagedAt":...}`.
The push handler validates the checksum against the streamed body (128 MiB cap),
runs the candidate's own `version` command and requires its first output line to be
exactly `invc <version>`, then publishes the pending manifest and wakes the serve
loop. `serve` activates and restarts automatically.

A tokenless `serve` returns 403 for update push. Missing/wrong token returns 401.
Wrong checksum/version/validation returns 400. The response never echoes the token.

### Inbox drop (file-based external push)

`serve --inbox /srv/invc-inbox` (or `invc update inbox <dir>`) scans for `*.json`
manifests:

```json
{"version":"v1.2.3","binary":"invc-new.exe","sha256":"<hex>"}
```

The binary must sit beside the manifest. Checksum mismatch or failed validation is
marked `.rejected`; processed manifests become `.done`. Useful when another process
can write a shared folder but not make HTTP calls.

## Activation, rollback, and safety

`Manager.Activate()`:

1. Read pending manifest; require a safe bare filename.
2. Recompute SHA-256 of the pending binary and compare with the manifest (detects
   tampering between stage and apply).
3. Copy the pending binary beside the running executable (`<exe>.new`) so the final
   move is same-filesystem.
4. Rename the current executable to `<exe>.old` (works for the running EXE on Windows
   and Unix), then rename `.new` to the real path.
5. If the second rename fails, rename `.old` back and keep pending for retry.
6. Remove pending directory; `.old` is cleaned on the next manager startup. After a
   successful `serve` restart, the new process also calls cleanup.

The candidate was already executed once (with `version`) during validation. That is
inherent to verifying a binary works; only a token holder can reach this endpoint on
the station. Treat the token as code-install authority.

One-shot commands apply a pending update at startup (`invc version`, `invc list`,
etc.) so the following invocation runs the new build. `serve`/`daemon` skip the
one-shot swap and let the updater loop handle activate → shutdown → spawn, so the
new binary actually serves. `INVC_NO_AUTO_APPLY=1` disables startup activation for a
specific process (useful in tests).

## Why there is no "skip when local unchanged" shortcut

The automatic updater never compares only local data fingerprints before checking a
source. Remote changes (a phone adding inventory, a new git commit, a pushed binary)
do not change local state; skipping would mean never noticing them. This is the same
class of bug fixed in the Ularis desktop sync client (see `docs/sync.md`).
