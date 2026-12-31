//go:build !windows

package cli

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
)

// Chromium needs its own fullscreen shortcut to leave --start-fullscreen on
// Linux and macOS too. This is best effort because synthetic key presses depend
// on the desktop session (X11 vs Wayland, Accessibility permissions). F11 (Linux)
// and Ctrl+Cmd+F (macOS) always remain available as native fallbacks.
func setAppWindowFullscreen(_ *appWindow, fullscreen bool) error {
	switch runtime.GOOS {
	case "linux":
		// Native Wayland/niri: toggle the focused window via niri IPC (no xdotool
		// dependency). On X11/XWayland fall back to sending the browser's F11.
		if os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("NIRI_SOCKET") != "" {
			if path, err := exec.LookPath("niri"); err == nil {
				if err := exec.Command(path, "msg", "action", "fullscreen").Run(); err == nil {
					return nil
				}
			}
		}
		path, err := exec.LookPath("xdotool")
		if err != nil {
			return errors.New("leaving fullscreen needs niri IPC or xdotool on Linux (or press F11)")
		}
		if err := exec.Command(path, "key", "F11").Run(); err != nil {
			return errors.New("could not send F11 to the window (press F11 to leave fullscreen)")
		}
		return nil
	case "darwin":
		script := `tell application "System Events" to keystroke "f" using {control down, command down}`
		if err := exec.Command("osascript", "-e", script).Run(); err != nil {
			return errors.New("could not switch window mode (press Ctrl+Cmd+F to leave fullscreen)")
		}
		return nil
	default:
		_ = fullscreen
		return errors.New("window mode control is not supported on this platform (press F11)")
	}
}
