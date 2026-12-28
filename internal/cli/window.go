package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// appWindow is the station window launched in Chromium/Edge app mode, mirroring
// the original INV.OS window.go approach. It is deliberately not an embedded
// WebView/Qt window: keeping the one static Go binary free of CGO and GUI
// toolchains is the reason the window can be cross-built everywhere.
type appWindow struct {
	cmd     *exec.Cmd
	appMode bool
	url     string
}

func chromiumWindowArgs(url, profileDir string, fullscreen bool) []string {
	args := []string{
		"--app=" + url,
		"--user-data-dir=" + profileDir,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
	}
	if fullscreen {
		args = append(args, "--start-fullscreen")
	} else {
		args = append(args, "--window-size=1024,640")
	}
	return args
}

// findChromium returns the first Chromium-family browser (Edge or Chrome) it can
// find, or "". Mirrors cmd/invos/window.go so a station box already set up for
// INV.OS opens the same kind of dedicated command window.
func findChromium() string {
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		for _, base := range []string{
			os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData"),
		} {
			if base == "" {
				continue
			}
			candidates = append(candidates,
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
			)
		}
	case "darwin":
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
	default:
		for _, name := range []string{
			"chromium", "chromium-browser", "google-chrome", "google-chrome-stable",
			"microsoft-edge", "brave-browser",
		} {
			if p, err := exec.LookPath(name); err == nil {
				return p
			}
		}
	}
	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	return ""
}

// openAppWindow launches the embedded UI in a Chromium-family app window. If no
// such browser exists it falls back to the OS default browser handler (still the
// same UI, just inside a normal browser window).
func openAppWindow(url, profileDir string, fullscreen bool) (*appWindow, error) {
	if profileDir != "" {
		if err := os.MkdirAll(profileDir, 0o700); err != nil {
			return nil, fmt.Errorf("create window profile: %w", err)
		}
	}
	if exe := findChromium(); exe != "" {
		cmd := exec.Command(exe, chromiumWindowArgs(url, profileDir, fullscreen)...)
		if err := cmd.Start(); err != nil {
			return nil, fmt.Errorf("start app window (%s): %w", exe, err)
		}
		return &appWindow{cmd: cmd, appMode: true, url: url}, nil
	}
	// Fallback: default browser / OS URL handler.
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("no Chromium/Edge window browser found and could not open the default browser: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return &appWindow{cmd: nil, appMode: false, url: url}, nil
}

// Close stops the browser process we launched (best effort). Child browser
// helpers may outlive it; the dedicated --user-data-dir profile isolates them.
func (w *appWindow) Close() {
	if w == nil || w.cmd == nil || w.cmd.Process == nil {
		return
	}
	_ = w.cmd.Process.Kill()
}
