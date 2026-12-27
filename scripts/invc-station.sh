#!/usr/bin/env sh
# Launch the INVC station application full-screen on Linux.
# The station opens its own Chromium/Edge app window (--start-fullscreen) pointed
# at the embedded command UI served by the in-process server; no terminal emulator
# is needed. Use `invc tui` / `invc-station.sh --tui ...` for a true terminal UI.
set -eu
BIN="${INVC_BIN:-invc}"
exec "$BIN" station --fullscreen "$@"
