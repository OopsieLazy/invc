//go:build windows

package cli

import (
	"os"

	"golang.org/x/sys/windows"
)

// terminalSize returns the current console window dimensions on Windows. If
// stdout is redirected or not a console, fall back to env/defaults.
func terminalSize() (int, int) {
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(os.Stdout.Fd()), &info); err == nil {
		w := int(info.Window.Right-info.Window.Left) + 1
		h := int(info.Window.Bottom-info.Window.Top) + 1
		if w > 0 && h > 0 {
			return w, h
		}
	}
	return envTermSize()
}
