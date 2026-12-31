package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"invc/internal/config"
)

func TestM35ParseStationAttachAndKiosk(t *testing.T) {
	_, so, err := parseStationOptions([]string{"--attach", "http://127.0.0.1:8139/invc"}, "")
	if err != nil || !so.attachSet || so.attachURL != "http://127.0.0.1:8139/invc" || so.kiosk {
		t.Fatalf("attach parse = %+v err=%v", so, err)
	}
	_, so, err = parseStationOptions([]string{"--remote=https://host.ts.net/invc", "--kiosk"}, "")
	if err != nil || !so.attachSet || so.attachURL != "https://host.ts.net/invc" || !so.kiosk || !so.fullscreen {
		t.Fatalf("remote kiosk parse = %+v err=%v", so, err)
	}
	_, so, err = parseStationOptions([]string{"--attach"}, "")
	if err != nil || !so.attachSet || so.attachURL != "" {
		t.Fatalf("bare attach parse = %+v err=%v", so, err)
	}
	if _, so, err := parseStationOptions([]string{"--attach", "http://x/invc", "--tui"}, ""); err == nil {
		t.Fatalf("attach+tui should error: %+v", so)
	}
	if _, so, err := parseStationOptions([]string{"--attach", "http://x/invc", "--no-window"}, ""); err == nil {
		t.Fatalf("attach+no-window should error: %+v", so)
	}
	if _, so, err := parseStationOptions([]string{"--kiosk", "--tui"}, ""); err == nil {
		t.Fatalf("kiosk+tui should error: %+v", so)
	}
}

func TestM35AttachResolvesURLAndNeverOpensStoreOrServer(t *testing.T) {
	dataDir := t.TempDir()
	var out bytes.Buffer
	// Deliberately nil Store: attach mode must never touch SQLite/Store/server.
	a := New(nil, config.Config{ServerURL: "https://host.ts.net/invc"}, &out, strings.NewReader(""), false, "test", "source", dataDir)
	var gotURL, gotProfile string
	var gotFull bool
	orig := openAppWindowHook
	defer func() { openAppWindowHook = orig }()
	openAppWindowHook = func(url, profile string, fullscreen bool) (*appWindow, error) {
		gotURL, gotProfile, gotFull = url, profile, fullscreen
		done := make(chan error, 1)
		close(done)
		return &appWindow{appMode: true, url: url, done: done}, nil
	}
	if err := a.cmdStation([]string{"--attach"}); err != nil {
		t.Fatalf("attach with configured server: %v", err)
	}
	if gotURL != "https://host.ts.net/invc/app?attach=1" {
		t.Fatalf("attach URL = %q", gotURL)
	}
	if filepath.Base(gotProfile) != "window-attach" || !strings.HasPrefix(gotProfile, dataDir) {
		t.Fatalf("attach profile = %q", gotProfile)
	}
	if gotFull {
		t.Fatalf("non-kiosk attach fullscreen = true")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "invc.db")); !os.IsNotExist(err) {
		t.Fatalf("attach created local database: %v", err)
	}
	out.Reset()
	if err := a.cmdStation([]string{"--attach", "http://127.0.0.1:8139/invc", "--kiosk"}); err != nil {
		t.Fatalf("kiosk attach: %v", err)
	}
	if gotURL != "http://127.0.0.1:8139/invc/app?attach=1&kiosk=1" || !gotFull {
		t.Fatalf("kiosk URL=%q full=%v", gotURL, gotFull)
	}
	if !strings.Contains(out.String(), "no local database or server is started") || !strings.Contains(out.String(), "kiosk mode: fullscreen locked") {
		t.Fatalf("attach output = %q", out.String())
	}

	// URL validation/missing errors.
	a.Cfg.ServerURL = ""
	if err := a.cmdStation([]string{"--attach"}); err == nil || !strings.Contains(err.Error(), "needs a server URL") {
		t.Fatalf("missing attach URL err=%v", err)
	}
	if err := a.cmdStation([]string{"--attach", "not-a-url"}); err == nil {
		t.Fatalf("invalid attach URL accepted")
	}
}
