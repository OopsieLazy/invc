#!/usr/bin/env sh
# One-time setup for GitHub auto-updates on a Linux INVC hub.
#
# Usage (run on the Linux host as the service user):
#   sh scripts/setup-github-updates.sh https://github.com/<owner>/invc.git
#   sh scripts/setup-github-updates.sh <url> [branch] [remote]
#
# What it does:
#   1. Checks git and Go are installed.
#   2. Clones the repo into ~/.config/invc/src (or fast-forwards an existing clean
#      checkout) and points it at the GitHub URL/branch.
#   3. Builds and installs ~/.local/bin/invc from that checkout.
#   4. Creates/updates ~/.config/invc/invc.env with INVC_GIT_DIR/REMOTE/BRANCH
#      (and generates INVC_TOKEN if it is still missing/placeholder).
#   5. Installs deploy/invc.service as the systemd user unit, enables/restarts it.
#
# After this, every push to the branch is fetched, rebuilt, verified and
# activated automatically by `invc serve` (poll interval 1m in the unit). The
# host only needs read access to the repo (public repo, or a deploy key/HTTPS
# credential for a private repo).
set -eu

REPO_URL="${1:-${INVC_GIT_URL:-}}"
BRANCH="${2:-${INVC_GIT_BRANCH:-main}}"
REMOTE="${3:-${INVC_GIT_REMOTE:-origin}}"

if [ -z "$REPO_URL" ]; then
  echo "usage: $0 <git-url> [branch] [remote]" >&2
  echo "example: $0 https://github.com/OopsieLazy/invc.git main origin" >&2
  exit 2
fi

for tool in git go; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "missing '$tool' on PATH; install git and Go (1.27+ for this repo) first" >&2
    echo "  Arch: sudo pacman -S git go" >&2
    exit 1
  fi
done

CONFIG_DIR="$HOME/.config/invc"
SRC_DIR="$CONFIG_DIR/src"
BIN_DIR="$HOME/.local/bin"
ENV_FILE="$CONFIG_DIR/invc.env"
UNIT_DIR="$HOME/.config/systemd/user"
mkdir -p "$CONFIG_DIR" "$BIN_DIR" "$UNIT_DIR"

echo "==> syncing checkout in $SRC_DIR"
if [ -d "$SRC_DIR/.git" ]; then
  if [ -n "$(git -C "$SRC_DIR" status --porcelain)" ]; then
    echo "error: $SRC_DIR has local changes; clean or move it before enabling auto-updates" >&2
    exit 1
  fi
  if git -C "$SRC_DIR" remote get-url "$REMOTE" >/dev/null 2>&1; then
    git -C "$SRC_DIR" remote set-url "$REMOTE" "$REPO_URL"
  else
    git -C "$SRC_DIR" remote add "$REMOTE" "$REPO_URL"
  fi
  if ! git -C "$SRC_DIR" fetch --quiet "$REMOTE" "$BRANCH"; then
    echo "error: could not fetch $REMOTE/$BRANCH from $REPO_URL (check network/credentials)" >&2
    exit 1
  fi
  if git -C "$SRC_DIR" show-ref --verify --quiet "refs/heads/$BRANCH"; then
    git -C "$SRC_DIR" checkout --quiet "$BRANCH"
  else
    git -C "$SRC_DIR" checkout --quiet -b "$BRANCH" "$REMOTE/$BRANCH"
  fi
  if git -C "$SRC_DIR" merge --ff-only FETCH_HEAD >/dev/null 2>&1; then
    :
  else
    echo "note: checkout could not fast-forward; updater will refuse until it stays clean/fast-forwardable" >&2
  fi
elif [ -e "$SRC_DIR" ]; then
  echo "error: $SRC_DIR exists but is not a git checkout; move it aside first" >&2
  exit 1
else
  git clone --quiet --branch "$BRANCH" --single-branch "$REPO_URL" "$SRC_DIR"
fi

SHA=$(git -C "$SRC_DIR" rev-parse HEAD)
SHORT=$(printf '%s' "$SHA" | cut -c 1-12)
VER="git-$SHORT"
echo "    checkout at $VER ($REPO_URL, $REMOTE/$BRANCH)"

echo "==> building $BIN_DIR/invc from the checkout"
TMP_DIR=$(mktemp -d "${TMPDIR:-/tmp}/invc-build-XXXXXX")
(
  cd "$SRC_DIR"
  CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.version=$VER -X main.sourceURL=$REPO_URL" \
    -o "$TMP_DIR/invc" ./cmd/invc
)
install -m 0755 "$TMP_DIR/invc" "$BIN_DIR/invc"
rm -rf "$TMP_DIR"

set_env() {
  key="$1"
  val="$2"
  if [ -f "$ENV_FILE" ] && grep -q "^$key=" "$ENV_FILE"; then
    sed -i "s|^$key=.*|$key=$val|" "$ENV_FILE"
  else
    printf '%s=%s\n' "$key" "$val" >> "$ENV_FILE"
  fi
}

if [ ! -f "$ENV_FILE" ]; then
  : > "$ENV_FILE"
  chmod 600 "$ENV_FILE"
fi
if ! grep -q '^INVC_DATA_DIR=' "$ENV_FILE"; then
  set_env INVC_DATA_DIR "$CONFIG_DIR"
fi
TOKEN=$(sed -n 's/^INVC_TOKEN=//p' "$ENV_FILE" | head -n 1 || true)
case "$TOKEN" in
  ""|REPLACE-WITH-A-LONG-RANDOM-TOKEN*)
    if command -v openssl >/dev/null 2>&1; then
      TOKEN=$(openssl rand -hex 32)
    else
      TOKEN=$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')
    fi
    set_env INVC_TOKEN "$TOKEN"
    chmod 600 "$ENV_FILE"
    echo "    generated a new INVC_TOKEN in $ENV_FILE"
    ;;
esac
set_env INVC_GIT_DIR "$SRC_DIR"
set_env INVC_GIT_REMOTE "$REMOTE"
set_env INVC_GIT_BRANCH "$BRANCH"
chmod 600 "$ENV_FILE"
echo "==> wrote env keys to $ENV_FILE"

UNIT_SRC="$SRC_DIR/deploy/invc.service"
SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
if [ ! -f "$UNIT_SRC" ] && [ -f "$SCRIPT_DIR/../deploy/invc.service" ]; then
  UNIT_SRC="$SCRIPT_DIR/../deploy/invc.service"
fi
if [ ! -f "$UNIT_SRC" ]; then
  echo "error: deploy/invc.service not found in checkout or next to this script" >&2
  exit 1
fi
install -m 0644 "$UNIT_SRC" "$UNIT_DIR/invc.service"
echo "==> installed $UNIT_DIR/invc.service"

if command -v systemctl >/dev/null 2>&1; then
  systemctl --user daemon-reload || echo "note: systemctl --user unavailable; enable invc.service when the user manager is running" >&2
  systemctl --user enable invc.service >/dev/null 2>&1 || true
  if systemctl --user restart invc.service >/dev/null 2>&1; then
    echo "==> restarted invc.service"
  else
    echo "note: could not restart invc.service; run: systemctl --user enable --now invc.service" >&2
  fi
  if command -v loginctl >/dev/null 2>&1; then
    loginctl enable-linger "${USER:-$(id -un)}" >/dev/null 2>&1 || true
  fi
else
  echo "note: systemctl not found; start the unit from your user systemd manager" >&2
fi

echo
echo "GITHUB_UPDATES_READY=1"
echo "  repo     $REPO_URL"
echo "  branch   $BRANCH ($VER)"
echo "  checkout $SRC_DIR"
echo "  env      $ENV_FILE"
echo "  token    $TOKEN"
echo "  service  systemctl --user restart invc.service"
echo "  logs     journalctl --user -u invc.service -f"
echo "Push to $BRANCH; the service polls every 1m, rebuilds, verifies and restarts itself."
