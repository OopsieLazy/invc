//go:build !linux && !windows

package cli

// terminalSize on other Unix targets uses COLUMNS/LINES or the 80x24 fallback;
// the ANSI full-screen UI still works when the terminal reports its size there.
func terminalSize() (int, int) { return envTermSize() }
