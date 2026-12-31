#!/usr/bin/env sh
# Linux installer for INVC (user-local, no root needed).
#
# Usage (from the repo or an extracted Linux install bundle):
#   ./scripts/install-linux.sh [--service]
#
# Installs:
#   ~/.local/bin/invc              (binary; uses INVC_BIN, ./invc, or dist/invc-linux-{amd64,arm64})
#   ~/.local/bin/invc-station      (Linux fullscreen window launcher; finds sibling invc)
#   ~/.local/bin/invc-kiosk        (niri/attach kiosk loop; waits for invc.service health)
#   ~/.local/share/applications/invc-station.desktop
# With --service also installs the systemd user unit for headless `invc serve`
# and creates ~/.config/invc/invc.env from the example if absent (edit the token!).
# Data dir (DB/config/updates/env) is ~/.config/invc for CLI, station and service.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
INSTALL_DIR="${PREFIX:-$HOME/.local}/bin"
APPS_DIR="$HOME/.local/share/applications"
CONFIG_DIR="$HOME/.config/invc"
DATA_DIR="$CONFIG_DIR"
WITH_SERVICE=0
for arg in "$@"; do
  case "$arg" in
    --service) WITH_SERVICE=1 ;;
    -h|--help)
      echo "usage: $0 [--service]"; exit 0 ;;
    *) echo "unknown option: $arg" >&2; exit 2 ;;
  esac
done

# Find a binary to install. Check file existence, not the executable bit: a zip
# extracted from Windows may have lost +x and install -m 0755 restores it.
if [ -n "${INVC_BIN:-}" ]; then
  SRC="$INVC_BIN"
elif [ -f "$ROOT/invc" ]; then
  SRC="$ROOT/invc"
elif [ -f "$ROOT/dist/invc-linux-amd64" ]; then
  SRC="$ROOT/dist/invc-linux-amd64"
elif [ -f "$ROOT/dist/invc-linux-arm64" ]; then
  SRC="$ROOT/dist/invc-linux-arm64"
else
  echo "No Linux invc binary found. Build one first:" >&2
  echo "  go build -ldflags \"-X main.version=v0.9.4\" -o invc ./cmd/invc" >&2
  echo "or run ./scripts/build.sh v0.9.4 and pass INVC_BIN=dist/invc-linux-amd64" >&2
  exit 1
fi
if [ ! -f "$SRC" ]; then
  echo "install-linux: binary not found: $SRC" >&2
  exit 1
fi
mkdir -p "$INSTALL_DIR" "$APPS_DIR" "$CONFIG_DIR" "$DATA_DIR"
install -m 0755 "$SRC" "$INSTALL_DIR/invc"
install -m 0755 "$ROOT/scripts/invc-station.sh" "$INSTALL_DIR/invc-station"
install -m 0755 "$ROOT/scripts/invc-kiosk.sh" "$INSTALL_DIR/invc-kiosk"
sed "s|^Exec=.*|Exec=$INSTALL_DIR/invc-station|" "$ROOT/deploy/invc-station.desktop" \
  > "$APPS_DIR/invc-station.desktop"
echo "installed $INSTALL_DIR/invc"
echo "installed $INSTALL_DIR/invc-station"
echo "installed $INSTALL_DIR/invc-kiosk"
echo "installed $APPS_DIR/invc-station.desktop"
echo "data dir $DATA_DIR (shared by CLI, station and service)"

if [ "$WITH_SERVICE" = "1" ]; then
  UNIT_DIR="$HOME/.config/systemd/user"
  mkdir -p "$UNIT_DIR"
  install -m 0644 "$ROOT/deploy/invc.service" "$UNIT_DIR/invc.service"
  if [ -n "${INVC_GIT_URL:-}" ]; then
    echo "note: INVC_GIT_URL is set; after install run scripts/setup-github-updates.sh \"$INVC_GIT_URL\" to enable GitHub auto-updates"
  else
    echo "note: for GitHub auto-updates run scripts/setup-github-updates.sh <repo-url> once on this host"
  fi
  if [ ! -f "$CONFIG_DIR/invc.env" ]; then
    {
      echo "INVC_DATA_DIR=$DATA_DIR"
      echo "INVC_TOKEN=REPLACE-WITH-A-LONG-RANDOM-TOKEN"
    } > "$CONFIG_DIR/invc.env"
    chmod 600 "$CONFIG_DIR/invc.env"
    echo "created $CONFIG_DIR/invc.env - edit INVC_TOKEN before starting the service"
  fi
  echo "next: systemctl --user daemon-reload && systemctl --user enable --now invc"
  echo "      (and optionally: systemctl --user enable-linger ${USER:-$(id -un 2>/dev/null || echo user)})"
fi

# Friendly warnings for the station window's Linux runtime needs (not fatal).
if ! command -v chromium >/dev/null 2>&1 && ! command -v chromium-browser >/dev/null 2>&1 && \
   ! command -v google-chrome >/dev/null 2>&1 && ! command -v microsoft-edge >/dev/null 2>&1; then
  echo "note: no Chromium/Chrome/Edge found; station window needs one (or falls back to default browser)"
fi
if ! command -v xdotool >/dev/null 2>&1 && ! command -v niri >/dev/null 2>&1; then
  echo "note: neither xdotool nor niri found; fullscreen Esc/windowed toggling needs niri IPC or xdotool (or F11)"
fi

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) echo "note: $INSTALL_DIR is not on PATH; add it in your shell profile." ;;
esac
echo "try: invc-station     # fullscreen command window (needs Chromium/Chrome/Edge + xdotool)"
echo "     invc station     # windowed command window"
echo "     invc -db $DATA_DIR/invc.db station"
