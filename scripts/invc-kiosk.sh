#!/usr/bin/env sh
# INVC Linux/niri kiosk launcher (M35).
# Waits for the local INVC service, then keeps a fullscreen attached client
# window alive. This script NEVER starts a server or opens a local database: the
# database/server are owned by invc.service; the window is `invc station --attach`.
# Add to niri config (~/.config/niri/config.kdl):
#   spawn-at-startup "invc-kiosk"
# and see deploy/niri-invc.kdl for the fullscreen window rule.
set -eu
SELF_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
if [ -n "${INVC_BIN:-}" ]; then
  BIN="$INVC_BIN"
elif [ -x "$SELF_DIR/invc" ]; then
  BIN="$SELF_DIR/invc"
else
  BIN="invc"
fi
URL="${INVC_URL:-http://127.0.0.1:8139/invc}"
WAIT="${INVC_KIOSK_WAIT:-60}"

wait_health() {
  i=0
  while [ "$i" -lt "$WAIT" ]; do
    if command -v curl >/dev/null 2>&1; then
      if curl -fsS "$URL/api/v1/health" >/dev/null 2>&1; then return 0; fi
    elif command -v wget >/dev/null 2>&1; then
      if wget -q -O /dev/null "$URL/api/v1/health" 2>/dev/null; then return 0; fi
    else
      echo "invc-kiosk: curl or wget is required to wait for $URL/api/v1/health" >&2
      return 1
    fi
    sleep 1
    i=$((i + 1))
  done
  return 1
}

trap 'exit 0' INT TERM HUP
while :; do
  if ! wait_health; then
    echo "invc-kiosk: waiting for INVC service at $URL (is invc.service enabled?)" >&2
    sleep 5
    continue
  fi
  "$BIN" station --attach "$URL" --kiosk --fullscreen || true
  sleep 2
done
