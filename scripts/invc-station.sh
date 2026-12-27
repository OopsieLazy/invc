#!/usr/bin/env sh
# Launch the INVC station application full-screen on Linux.
# - If already on a TTY/terminal, it takes over that terminal (alternate screen).
# - If launched from a desktop/autostart without a terminal, try a fullscreen
#   terminal emulator and run `invc station` inside it.
# Usage: invc-station.sh [station/serve options, e.g. --base-path /invc --token ...]
set -eu
BIN="${INVC_BIN:-invc}"
if [ -t 0 ] && [ -t 1 ]; then
  exec "$BIN" station "$@"
fi
if command -v kitty >/dev/null 2>&1; then
  exec kitty --start-as=fullscreen -- "$BIN" station "$@"
fi
if command -v alacritty >/dev/null 2>&1; then
  exec alacritty --option window.startup_mode=Fullscreen -e "$BIN" station "$@"
fi
if command -v foot >/dev/null 2>&1; then
  exec foot --fullscreen "$BIN" station "$@"
fi
if command -v gnome-terminal >/dev/null 2>&1; then
  exec gnome-terminal --full-screen -- "$BIN" station "$@"
fi
if command -v xfce4-terminal >/dev/null 2>&1; then
  exec xfce4-terminal --fullscreen -x "$BIN" station "$@"
fi
if command -v xterm >/dev/null 2>&1; then
  exec xterm -fullscreen -e "$BIN" station "$@"
fi
echo "invc-station: no terminal emulator found; run: $BIN station $*" >&2
exit 1
