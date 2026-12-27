//go:build linux

package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

// terminalSize returns the current terminal width/height in character cells.
// It is called before each redraw so a resized Linux terminal/kiosk is picked
// up on the next command; fall back to environment/defaults if stdout is not a tty.
func terminalSize() (int, int) {
	if ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ); err == nil &&
		ws.Col > 0 && ws.Row > 0 {
		return int(ws.Col), int(ws.Row)
	}
	return envTermSize()
}
