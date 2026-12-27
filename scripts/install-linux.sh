#!/usr/bin/env sh
# Linux installer for INVC (user-local, no root needed).
#
# Usage:
#   ./scripts/install-linux.sh [--service]
#
# Installs:
#   ~/.local/bin/invc              (binary; uses INVC_BIN, ./invc, or dist/invc-linux-amd64)
#   ~/.local/bin/invc-station      (Linux fullscreen window launcher)
#   ~/.local/share/applications/invc-station.desktop
# With --service also installs the systemd user unit for headless `invc serve`
# and creates ~/.config/invc/invc.env from the example if absent (edit the token!).
set -eu

INSTALL_DIR="${PREFIX:-$HOME/.local}/bin"
APPS_DIR="$HOME/.local/share/applications"
CONFIG_DIR="$HOME/.config/invc"
DATA_DIR="$HOME/.local/share/invc"
WITH_SERVICE=0
for arg in "$@"; do
  case "$arg" in
    --service) WITH_SERVICE=1 ;;
    -h|--help)
      echo "usage: $0 [--service]"; exit 0 ;;
    *) echo "unknown option: $arg" >&2; exit 2 ;;
  esac
done

# Find a binary to install.
if [ -n "${INVC_BIN:-}" ]; then
  SRC="$INVC_BIN"
elif [ -x "./invc" ]; then
  SRC="./invc"
elif [ -f "./dist/invc-linux-amd64" ]; then
  SRC="./dist/invc-linux-amd64"
elif [ -f "./dist/invc-linux-arm64" ]; then
  SRC="./dist/invc-linux-arm64"
else
  echo "No Linux invc binary found. Build one first:" >&2
  echo "  go build -ldflags \"-X main.version=v0.1.5\" -o invc ./cmd/invc" >&2
  echo "or run ./scripts/build.sh v0.1.5 and pass INVC_BIN=dist/invc-linux-amd64" >&2
  exit 1
fi
if [ ! -f "$SRC" ]; then
  echo "install-linux: binary not found: $SRC" >&2
  exit 1
fi
mkdir -p "$INSTALL_DIR" "$APPS_DIR" "$CONFIG_DIR" "$DATA_DIR"
install -m 0755 "$SRC" "$INSTALL_DIR/invc"
install -m 0755 "./scripts/invc-station.sh" "$INSTALL_DIR/invc-station"
sed "s|^Exec=.*|Exec=$INSTALL_DIR/invc-station|" "./deploy/invc-station.desktop" \
  > "$APPS_DIR/invc-station.desktop"
echo "installed $INSTALL_DIR/invc"
echo "installed $INSTALL_DIR/invc-station"
echo "installed $APPS_DIR/invc-station.desktop"

if [ "$WITH_SERVICE" = "1" ]; then
  UNIT_DIR="$HOME/.config/systemd/user"
  mkdir -p "$UNIT_DIR"
  install -m 0644 "./deploy/invc.service" "$UNIT_DIR/invc.service"
  if [ ! -f "$CONFIG_DIR/invc.env" ]; then
    {
      echo "INVC_DATA_DIR=$DATA_DIR"
      echo "INVC_TOKEN=REPLACE-WITH-A-LONG-RANDOM-TOKEN"
    } > "$CONFIG_DIR/invc.env"
    chmod 600 "$CONFIG_DIR/invc.env"
    echo "created $CONFIG_DIR/invc.env — edit INVC_TOKEN before starting the service"
  fi
  echo "next: systemctl --user daemon-reload && systemctl --user enable --now invc"
  echo "      (and optionally: systemctl --user enable-linger $USER)"
fi

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) echo "note: $INSTALL_DIR is not on PATH; add it in your shell profile." ;;
esac
echo "try: invc-station     # fullscreen window (needs Chromium/Chrome/Edge)"
echo "     invc -db $DATA_DIR/invc.db station"
