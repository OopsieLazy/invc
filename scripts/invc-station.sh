#!/usr/bin/env sh
# Launch the INVC station application full-screen on Linux.
# The station opens its own Chromium/Edge app window (--start-fullscreen) pointed
# at the embedded command UI served by the in-process server; no terminal emulator
# is needed. Use `invc tui` / `invc-station.sh --tui ...` for a true terminal UI.
set -eu
# Resolve the sibling binary installed by scripts/install-linux.sh so the
# desktop entry works even when ~/.local/bin is not on the desktop session PATH.
SELF_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
if [ -n "${INVC_BIN:-}" ]; then
  BIN="$INVC_BIN"
elif [ -x "$SELF_DIR/invc" ]; then
  BIN="$SELF_DIR/invc"
else
  BIN="invc"
fi
exec "$BIN" station --fullscreen "$@"
