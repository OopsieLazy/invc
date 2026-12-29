//go:build !windows

package cli

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
)

func controlAppWindow(_ *appWindow, action string) error {
	if action != "minimize" && action != "close" {
		return errors.New("unknown window action")
	}
	if runtime.GOOS != "linux" {
		return errors.New("titlebar window controls are best effort on this platform (use the OS window controls)")
	}
	path, err := exec.LookPath("xdotool")
	if err != nil {
		return errors.New("titlebar window controls need xdotool on Linux")
	}
	if err := exec.Command(path, "getactivewindow", "window"+action).Run(); err != nil {
		return fmt.Errorf("window %s failed (install xdotool on X11/XWayland)", action)
	}
	return nil
}

// Chromium needs its own fullscreen shortcut to leave --start-fullscreen on
// Linux and macOS too. This is best effort because synthetic key presses depend
// on the desktop session (X11 vs Wayland, Accessibility permissions). F11 (Linux)
// and Ctrl+Cmd+F (macOS) always remain available as native fallbacks.
func setAppWindowFullscreen(_ *appWindow, fullscreen bool) error {
	switch runtime.GOOS {
	case "linux":
		path, err := exec.LookPath("xdotool")
		if err != nil {
			return errors.New("leaving fullscreen with Esc needs xdotool on Linux (or press F11)")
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
