package cli

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"invc/internal/server"
)

func TestPhoneHostTogglePassphraseAndListener(t *testing.T) {
	dir := t.TempDir()
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := stripBaseForPhone(r.URL.Path, "/invc")
		if p == "/api/v1/items" {
			if r.Header.Get("X-Invc-Token") != "station-secret" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		if p == "/phone" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("phone page"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	mgr := newPhoneHostManager(dir, "/invc", "station-secret", inner)
	if mgr.Status().Running {
		t.Fatal("phone host starts running; must wait for toggle")
	}
	info, err := mgr.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Stop()
	if !info.Running || info.Port < 8140 || info.Port > 8149 || info.Passphrase == "" || !strings.Contains(info.Passphrase, "-") {
		t.Fatalf("start info=%+v", info)
	}
	if _, err := os.Stat(filepath.Join(dir, "phone-passphrase.txt")); err != nil {
		t.Fatalf("passphrase file: %v", err)
	}
	// The cert is generated when the host starts (self-signed TLS).
	if _, err := os.Stat(filepath.Join(dir, "tls-selfsigned.crt")); err != nil {
		t.Fatalf("phone cert: %v", err)
	}
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	base := "https://127.0.0.1:" + itoa64(int64(info.Port)) + "/invc"
	get := func(path, pass string) int {
		req, _ := http.NewRequest(http.MethodGet, base+path, nil)
		if pass != "" {
			req.Header.Set("X-Invc-Phone", pass)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	if code := get("/phone", ""); code != 200 {
		t.Fatalf("phone page without passphrase = %d, want 200 (page shows gate)", code)
	}
	if code := get("/api/v1/items", ""); code != 401 {
		t.Fatalf("unauth API = %d, want 401", code)
	}
	if code := get("/api/v1/items", "wrong words"); code != 401 {
		t.Fatalf("wrong pass = %d, want 401", code)
	}
	if code := get("/api/v1/items", strings.ReplaceAll(info.Passphrase, "-", " ")); code != 200 {
		t.Fatalf("space-normalized pass = %d, want 200", code)
	}
	if code := get("/api/v1/phone/host/status", info.Passphrase); code != 403 {
		t.Fatalf("host controls from phone listener = %d, want 403", code)
	}
	// POST login validates passphrase and rejects wrong ones.
	postLogin := func(pass string) int {
		body, _ := json.Marshal(map[string]string{"passphrase": pass})
		resp, err := client.Post(base+"/api/v1/phone/login", "application/json", strings.NewReader(string(body)))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	if postLogin("nope") != 401 || postLogin(info.Passphrase) != 200 {
		t.Fatal("phone login validation failed")
	}
	if err := mgr.Stop(); err != nil {
		t.Fatal(err)
	}
	if mgr.Status().Running {
		t.Fatal("phone host still running after Stop")
	}
	// Rotate while stopped changes the passphrase; old one no longer matches.
	old := mgr.Status().Passphrase
	rot, err := mgr.Rotate()
	if err != nil || rot.Passphrase == old {
		t.Fatalf("rotate pass=%q old=%q err=%v", rot.Passphrase, old, err)
	}
	if mgr.Status().Running {
		t.Fatal("rotate while stopped started the host")
	}
}

func TestPhoneHostAutoStartPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mgr := newPhoneHostManager(dir, "/invc", "station-secret", inner)
	info, err := mgr.Start()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "phone-host.enabled")); err != nil {
		t.Fatalf("enabled marker missing after Start: %v", err)
	}
	// Simulate the service process dying/restarting: drop the old listener without
	// calling Stop (which would clear the marker), then AutoStart a new manager.
	mgr.mu.Lock()
	_ = mgr.stopLocked()
	mgr.mu.Unlock()
	restarted := newPhoneHostManager(dir, "/invc", "station-secret", inner)
	enabled, err := restarted.AutoStart()
	if err != nil || !enabled {
		t.Fatalf("AutoStart enabled=%v err=%v", enabled, err)
	}
	after := restarted.Status()
	if !after.Running || after.Port != info.Port || after.Passphrase != info.Passphrase {
		t.Fatalf("autostart state=%+v want port=%d pass=%q", after, info.Port, info.Passphrase)
	}
	// Process shutdown must keep the marker (only explicit Stop clears it).
	if err := restarted.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "phone-host.enabled")); err != nil {
		t.Fatalf("enabled marker missing after Close: %v", err)
	}
	if enabled, err := restarted.AutoStart(); err != nil || !enabled {
		t.Fatalf("AutoStart after Close enabled=%v err=%v", enabled, err)
	}
	if err := restarted.Stop(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "phone-host.enabled")); !os.IsNotExist(err) {
		t.Fatalf("enabled marker still exists after Stop: %v", err)
	}
	again := newPhoneHostManager(dir, "/invc", "station-secret", inner)
	if enabled, err := again.AutoStart(); err != nil || enabled {
		t.Fatalf("AutoStart after Stop enabled=%v err=%v", enabled, err)
	}
}

// The hardened systemd unit must keep AF_NETLINK available: net.Interfaces()
// needs it to list LAN/Tailscale URLs, and without a URL the station phone
// panel hides the QR code.
func TestLinuxServiceAllowsNetlinkForPhoneURLs(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "deploy", "invc.service"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "RestrictAddressFamilies=") {
			if !strings.Contains(line, "AF_NETLINK") {
				t.Fatalf("deploy/invc.service blocks AF_NETLINK: %s", line)
			}
			return
		}
	}
	t.Fatal("deploy/invc.service has no RestrictAddressFamilies line")
}

func TestLinuxServiceGitAutoUpdateReady(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "deploy", "invc.service"))
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, want := range []string{
		"--exit-on-update", "--update-interval 1m",
		"GOCACHE=%h/.config/invc/go-cache", "GOPATH=%h/.config/invc/go",
		"ReadWritePaths=%h/.config/invc %h/.local/bin", "EnvironmentFile=%h/.config/invc/invc.env",
		"INVC_GIT_DIR",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("deploy/invc.service missing %q", want)
		}
	}
	if strings.Contains(body, " --no-update") {
		t.Fatal("deploy/invc.service still disables updates with --no-update")
	}
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

var _ = server.PhoneHostInfo{}
