package server_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"invc/internal/cli"
	"invc/internal/config"
	"invc/internal/remote"
	"invc/internal/server"
	"invc/internal/store"
	"invc/internal/update"
)

const testToken = "0123456789abcdef0123456789abcdef"

func testStore(t *testing.T) *store.SQLite {
	t.Helper()
	db, err := store.OpenSQLite(filepath.Join(t.TempDir(), "srv.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestRoutesBasePathCoHostingAndHeaders(t *testing.T) {
	db := testStore(t)
	srv := server.New(db)
	srv.Version = "test-1"
	srv.BasePath = "/invc"
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	get := func(path string) (*http.Response, string) {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp, string(body)
	}
	// Prefixed route works.
	resp, body := get("/invc/api/v1/health")
	if resp.StatusCode != 200 || !strings.Contains(body, `"ok":true`) || !strings.Contains(body, `"basePath":"/invc"`) {
		t.Fatalf("prefixed health %d %s", resp.StatusCode, body)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'none'") ||
		resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("security headers missing: %+v", resp.Header)
	}
	// Reverse-proxy stripped route also works (signals path-preserving and
	// strip-prefix deployments both work when the base path is configured).
	resp, body = get("/api/v1/health")
	if resp.StatusCode != 200 || !strings.Contains(body, `"service":"invc"`) {
		t.Fatalf("stripped-root health %d %s", resp.StatusCode, body)
	}
	for _, stripped := range []string{"/app", "/info", "/scan", "/phone", "/manifest.webmanifest", "/sw.js"} {
		if resp, _ = get(stripped); resp.StatusCode != 200 {
			t.Fatalf("stripped path %s status = %d, want 200", stripped, resp.StatusCode)
		}
	}
	// Paths belonging to other hosted apps are not claimed.
	resp, _ = get("/other-app/api/v1/health")
	if resp.StatusCode != 404 {
		t.Fatalf("unrelated path status = %d, want 404", resp.StatusCode)
	}
	for _, appPath := range []string{"/invc/", "/invc/app"} {
		resp, body = get(appPath)
		if resp.StatusCode != 200 || !strings.Contains(body, "<title>INVC</title>") ||
			!strings.Contains(body, `id="cmd"`) || !strings.Contains(body, `id="promptrow"`) ||
			!strings.Contains(body, `id="inspector"`) || !strings.Contains(body, `aria-label="Item bibliography"`) ||
			!strings.Contains(body, "ITEM BIBLIOGRAPHY") || !strings.Contains(body, `id="photoinput"`) ||
			!strings.Contains(body, "toggle fullscreen") || !strings.Contains(body, `low==='fullscreen'`) ||
			!strings.Contains(body, "return the station window to windowed mode") || !strings.Contains(body, "quitStation") ||
			!strings.Contains(body, "view shelves, item, bin or search") || !strings.Contains(body, "audit stock & counts") ||
			!strings.Contains(body, "CATEGORY") || !strings.Contains(body, "stored component") || !strings.Contains(body, "deptrow") ||
			!strings.Contains(body, `id="editor"`) ||
			!strings.Contains(body, "settings.cfg") || !strings.Contains(body, "deptbanner") ||
			!strings.Contains(body, `rel="icon" href="./icons/icon-192.png"`) ||
			!strings.Contains(body, "body.phone-open #stage") ||
			!strings.Contains(body, "if(phoneOpen){ closePhonePanel(); return; }") ||
			!strings.Contains(body, "function tailscalePhoneURL") ||
			!strings.Contains(body, "white-space:nowrap") ||
			!strings.Contains(body, "function itemDept") ||
			!strings.Contains(body, "function completionContext") ||
			!strings.Contains(body, "function tabComplete") ||
			!strings.Contains(body, "stockSuggestion") ||
			!strings.Contains(body, "function updateHomeInPlace") ||
			!strings.Contains(body, "dept-view-end") ||
			!strings.Contains(body, "syncTick(true)") {
			t.Fatalf("app page %s status=%d", appPath, resp.StatusCode)
		}
		if strings.Contains(body, "http://") || strings.Contains(body, "https://") {
			t.Fatalf("app page %s must not reference external resources", appPath)
		}
		if strings.Contains(body, "\u00b7") {
			t.Fatalf("app page %s must not contain middle-dot separators", appPath)
		}
		if strings.Contains(body, `id="bar"`) || strings.Contains(body, "wbtn") {
			t.Fatalf("app page %s must not draw fake OS titlebar/window controls", appPath)
		}
	}
	resp, body = get("/invc/info")
	if resp.StatusCode != 200 || !strings.Contains(body, "inventory command server") {
		t.Fatalf("info page %d %s", resp.StatusCode, body)
	}
	resp, body = get("/invc/scan")
	if resp.StatusCode != 200 || !strings.Contains(body, "BarcodeDetector") || !strings.Contains(body, "INV:1101") {
		t.Fatalf("scan page %d %s", resp.StatusCode, body[:min(len(body), 200)])
	}
	if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "connect-src 'self'") ||
		strings.Contains(body, "http://") || strings.Contains(body, "https://") {
		t.Fatal("scan page must be self-contained and same-origin only")
	}
	if !strings.Contains(body, `rel="icon"`) {
		t.Fatal("scan page should declare an inline/empty favicon to avoid a browser 404 console error")
	}
	if strings.Contains(body, "\u00b7") {
		t.Fatal("scan page must not contain middle-dot separators")
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

type healthOnlyStore struct{ store.Store }

func (healthOnlyStore) Stats(context.Context) (store.Stats, error) {
	return store.Stats{}, errors.New("health must not compute full stats")
}

func TestHealthIsLightweight(t *testing.T) {
	db := testStore(t)
	srv := server.New(healthOnlyStore{db})
	srv.Version = "health-test"
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), `"version":"health-test"`) {
		t.Fatalf("lightweight health = %d %s", resp.StatusCode, body)
	}
}

func TestWindowFullscreenEndpoint(t *testing.T) {
	db := testStore(t)
	srv := server.New(db)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	post := func(body string) (*http.Response, string) {
		resp, err := http.Post(ts.URL+"/api/v1/window/fullscreen", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp, string(data)
	}
	if resp, _ := post(`{}`); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing fullscreen status = %d, want 400", resp.StatusCode)
	}
	if resp, _ := post(`{"fullscreen":false}`); resp.StatusCode != http.StatusNotImplemented {
		t.Fatalf("no window control status = %d, want 501", resp.StatusCode)
	}
	var calls []bool
	srv.SetWindowControl(func(fullscreen bool) error {
		calls = append(calls, fullscreen)
		if fullscreen {
			return errors.New("cannot go fullscreen")
		}
		return nil
	})
	resp, body := post(`{"fullscreen":false}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"fullscreen":false`) {
		t.Fatalf("exit fullscreen = %d %s", resp.StatusCode, body)
	}
	resp, _ = post(`{"fullscreen":true}`)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("failing window control status = %d, want 500", resp.StatusCode)
	}
	if len(calls) != 2 || calls[0] != false || calls[1] != true {
		t.Fatalf("window control calls = %v", calls)
	}
}

func TestRevisionEndpointAndRemoteStore(t *testing.T) {
	db := testStore(t)
	srv := server.New(db)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	getRev := func() int64 {
		resp, err := http.Get(ts.URL + "/api/v1/revision")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("revision status=%d body=%s", resp.StatusCode, data)
		}
		var out struct {
			Revision int64 `json:"revision"`
		}
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatal(err)
		}
		return out.Revision
	}
	before := getRev()
	if _, err := db.AddItem(context.Background(), store.Item{Name: "resistor", Bin: 1101, Qty: 1}); err != nil {
		t.Fatal(err)
	}
	after := getRev()
	if after <= before {
		t.Fatalf("revision did not increment over HTTP: %d -> %d", before, after)
	}
	rs := remote.New(ts.URL, "")
	got, err := rs.Revision(context.Background())
	if err != nil || got != after {
		t.Fatalf("remote Revision = %d err=%v, want %d", got, err, after)
	}
}

func TestPhonePwaRoutes(t *testing.T) {
	db := testStore(t)
	srv := server.New(db)
	srv.BasePath = "/invc"
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	get := func(path string) (int, string, string) {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(data), resp.Header.Get("Content-Type")
	}
	code, body, ctype := get("/invc/phone")
	if code != 200 || !strings.Contains(body, "INVC Phone") || !strings.Contains(body, "serviceWorker") || !strings.HasPrefix(ctype, "text/html") {
		t.Fatalf("phone page code=%d type=%s", code, ctype)
	}
	code, body, ctype = get("/invc/manifest.webmanifest")
	if code != 200 || !strings.Contains(body, "INVC Phone") || !strings.Contains(ctype, "manifest+json") {
		t.Fatalf("manifest code=%d type=%s", code, ctype)
	}
	code, body, _ = get("/invc/sw.js")
	if code != 200 || !strings.Contains(body, "invc-phone-v3") || !strings.Contains(body, "addEventListener('push'") {
		t.Fatalf("sw code=%d", code)
	}
	code, _, ctype = get("/invc/icons/icon-192.png")
	if code != 200 || ctype != "image/png" {
		t.Fatalf("icon code=%d type=%s", code, ctype)
	}
	code, body, _ = get("/invc/api/v1/phone/info")
	if code != 200 || !strings.Contains(body, "/invc/phone") || strings.Contains(body, "token") {
		t.Fatalf("phone info code=%d body=%s", code, body)
	}
	code, body, ctype = get("/invc/phone/qr.svg?url=" + url.QueryEscape("https://100.64.0.10:8139/invc/phone"))
	if code != 200 || !strings.HasPrefix(ctype, "image/svg+xml") || !strings.Contains(body, "Phone access QR code") || strings.Count(body, "<rect ") < 20 {
		t.Fatalf("phone qr code=%d type=%s body=%s", code, ctype, body[:min(len(body), 120)])
	}
	code, body, _ = get("/invc/phone")
	if !strings.Contains(body, `id="qrbox"`) || !strings.Contains(body, "Show QR to open on phone") || !strings.Contains(body, "phone/qr.svg") ||
		!strings.Contains(body, `id="phonebar"`) || !strings.Contains(body, `id="phonegate"`) || !strings.Contains(body, `id="reminders"`) {
		t.Fatalf("phone terminal UI missing phone bar/gate/QR/reminders")
	}
	if !strings.Contains(body, "X-INVC-Token") || !strings.Contains(body, "X-Invc-Phone") || !strings.Contains(body, "Access token required") ||
		!strings.Contains(body, "applyPhoneGateMode") || !strings.Contains(body, "phoneModeBoot") ||
		!strings.Contains(body, "phone/host/status',{headers:headers()}") || !strings.Contains(body, "indexOf('tailscale')") {
		t.Fatalf("phone page missing loopback token / phone passphrase mode or Tailscale QR preference")
	}
	if !strings.Contains(body, "PHONE_MODE=/\\/phone\\/?$/.test(location.pathname)") ||
		!strings.Contains(body, "body.phone-mode #inspector.open") ||
		!strings.Contains(body, "apiBase+'revision'") || !strings.Contains(body, "applyRemoteChange") {
		t.Fatalf("phone page missing /phone mode activation, bibliography sheet or live sync")
	}
	if !strings.Contains(body, "line idx deptrow") || !strings.Contains(body, "COMMANDS") ||
		!strings.Contains(body, "ITEM BIBLIOGRAPHY") || !strings.Contains(body, "PHONE CONNECTION") ||
		!strings.Contains(body, "apiBase+'command'") {
		t.Fatalf("phone page missing shared station terminal/department/command layout")
	}
	code, _, _ = get("/invc/phone/qr.svg?url=" + url.QueryEscape("javascript:alert(1)"))
	if code != http.StatusBadRequest {
		t.Fatalf("bad QR url status=%d", code)
	}
}

func TestRemindersAndPush(t *testing.T) {
	db := testStore(t)
	var pushed int
	var authHeader string
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pushed++
		authHeader = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusCreated)
	}))
	defer mock.Close()
	srv := server.New(db)
	srv.DataDir = t.TempDir()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	post := func(path, body string) (int, string) {
		resp, err := http.Post(ts.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(data)
	}
	code, body := post("/api/v1/reminders", `{"text":"reorder solder","due_at":1}`)
	if code != http.StatusCreated || !strings.Contains(body, "reorder solder") {
		t.Fatalf("add reminder = %d %s", code, body)
	}
	resp, err := http.Get(ts.URL + "/api/v1/reminders?due=" + strconv.FormatInt(time.Now().UnixMilli(), 10))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(data), "reorder solder") {
		t.Fatalf("due reminders = %d %s", resp.StatusCode, data)
	}
	// Push key + subscription + test send.
	resp, _ = http.Get(ts.URL + "/api/v1/push/key")
	data, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(data), "publicKey") {
		t.Fatalf("push key = %d %s", resp.StatusCode, data)
	}
	code, body = post("/api/v1/push/subscribe", `{"endpoint":"`+mock.URL+`/push","p256dh":"k","auth":"a"}`)
	if code != http.StatusCreated {
		t.Fatalf("subscribe = %d %s", code, body)
	}
	code, body = post("/api/v1/push/test", `{}`)
	if code != 200 || !strings.Contains(body, `"sent":1`) || pushed != 1 {
		t.Fatalf("push test = %d %s pushed=%d", code, body, pushed)
	}
	if !strings.HasPrefix(authHeader, "vapid t=") || !strings.Contains(authHeader, ", k=") {
		t.Fatalf("vapid auth header = %q", authHeader)
	}
	// Mark done and undo leaves it open again.
	code, body = post("/api/v1/reminders/1/done", `{}`)
	if code != 200 {
		t.Fatalf("done reminder = %d %s", code, body)
	}
	code, body = post("/api/v1/undo", `{}`)
	if code != 200 || !strings.Contains(body, `"undone":true`) {
		t.Fatalf("undo reminder = %d %s", code, body)
	}
}

func TestStationQuitEndpoint(t *testing.T) {
	db := testStore(t)
	srv := server.New(db)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	post := func() (*http.Response, string) {
		resp, err := http.Post(ts.URL+"/api/v1/station/quit", "application/json", strings.NewReader(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp, string(data)
	}
	if resp, _ := post(); resp.StatusCode != http.StatusNotImplemented {
		t.Fatalf("no quit callback status = %d, want 501", resp.StatusCode)
	}
	quit := make(chan struct{}, 1)
	srv.SetQuit(func() error {
		quit <- struct{}{}
		return nil
	})
	resp, body := post()
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"ok":true`) {
		t.Fatalf("station quit = %d %s", resp.StatusCode, body)
	}
	select {
	case <-quit:
	case <-time.After(2 * time.Second):
		t.Fatal("station quit callback was not invoked")
	}
}

func TestNetworkGuardAuthAndCSRF(t *testing.T) {
	db := testStore(t)
	srv := server.New(db)
	srv.Token = testToken
	h := srv.Handler()

	do := func(method, target, remote, origin, token, auth string, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.RemoteAddr = remote
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if token != "" {
			req.Header.Set("X-INVC-Token", token)
		}
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	// Public internet refused before anything else.
	if rec := do("GET", "/api/v1/stats", "8.8.8.8:4567", "", testToken, "", ""); rec.Code != 403 {
		t.Fatalf("public IP status=%d, want 403", rec.Code)
	}
	// Tailscale CGNAT and RFC1918 are treated as local.
	if rec := do("GET", "/api/v1/stats", "100.64.0.10:4567", "", "", "", ""); rec.Code != 401 {
		t.Fatalf("tailscale no token status=%d, want 401", rec.Code)
	}
	if rec := do("GET", "/api/v1/stats", "[fd7a:115c:a1e0::1234]:4567", "", "", "", ""); rec.Code != 401 {
		t.Fatalf("tailscale v6 no token status=%d, want 401", rec.Code)
	}
	if rec := do("GET", "/api/v1/stats", "192.168.1.50:4567", "", "", "", ""); rec.Code != 401 {
		t.Fatalf("lan no token status=%d, want 401", rec.Code)
	}
	if rec := do("GET", "/api/v1/stats", "100.64.0.10:4567", "", testToken, "", ""); rec.Code != 200 {
		t.Fatalf("tailscale header token status=%d, want 200", rec.Code)
	}
	if rec := do("GET", "/api/v1/stats", "100.64.0.10:4567", "", "", "Bearer "+testToken, ""); rec.Code != 200 {
		t.Fatalf("tailscale bearer status=%d, want 200", rec.Code)
	}
	if rec := do("GET", "/api/v1/stats", "100.64.0.10:4567", "", "wrong-token", "", ""); rec.Code != 401 {
		t.Fatalf("wrong token status=%d, want 401", rec.Code)
	}
	// Loopback is exempt by default, but -require-key drops the exemption.
	if rec := do("GET", "/api/v1/stats", "127.0.0.1:4567", "", "", "", ""); rec.Code != 200 {
		t.Fatalf("loopback exempt status=%d, want 200", rec.Code)
	}
	srv.RequireKey = true
	if rec := do("GET", "/api/v1/stats", "127.0.0.1:4567", "", "", "", ""); rec.Code != 401 {
		t.Fatalf("require-key loopback status=%d, want 401", rec.Code)
	}
	srv.RequireKey = false

	// CSRF: cross-origin browser writes refused; same-origin and non-browser pass.
	item := `{"name":"widget","bin":1101,"qty":1}`
	if rec := do("POST", "http://shop.local/api/v1/items", "127.0.0.1:4567", "http://evil.example", "", "", item); rec.Code != 403 {
		t.Fatalf("cross-origin write status=%d, want 403", rec.Code)
	}
	if rec := do("POST", "http://shop.local/api/v1/items", "127.0.0.1:4567", "null", "", "", item); rec.Code != 403 {
		t.Fatalf("null origin write status=%d, want 403", rec.Code)
	}
	if rec := do("POST", "http://shop.local/api/v1/items", "127.0.0.1:4567", "http://shop.local", "", "", item); rec.Code != 201 {
		t.Fatalf("same-origin write status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := do("POST", "http://shop.local/api/v1/items", "127.0.0.1:4567", "", "", "", item); rec.Code != 201 {
		t.Fatalf("no-origin client write status=%d", rec.Code)
	}
	// Open-to-internet only when explicitly set.
	srv.OpenToInternet = true
	if rec := do("GET", "/api/v1/stats", "8.8.8.8:4567", "", testToken, "", ""); rec.Code != 200 {
		t.Fatalf("open-to-internet status=%d, want 200", rec.Code)
	}
}

func TestRemoteStoreAndPhoneAdditionsAreVisible(t *testing.T) {
	db := testStore(t)
	srv := server.New(db)
	srv.Version = "test-1"
	srv.BasePath = "/invc"
	srv.Token = testToken
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	t.Setenv("INVC_DATA_DIR", t.TempDir())
	cfg := config.Config{ServerURL: ts.URL + "/invc", Token: testToken, Operator: "laptop"}
	var out bytes.Buffer
	app := cli.New(remote.New(cfg.ServerURL, cfg.Token), cfg, &out, strings.NewReader(""), false,
		"test", "source", config.DataDir())
	run := func(line string) string {
		out.Reset()
		args, err := cli.SplitArgs(line)
		if err != nil {
			t.Fatal(err)
		}
		if err := app.Exec(args); err != nil {
			t.Fatalf("%q: %v (out=%s)", line, err, out.String())
		}
		return out.String()
	}

	// Laptop CLI adds a part through the shared server store.
	if got := run(`add "10k resistor" x50`); !strings.Contains(got, "C-001") || !strings.Contains(got, "1101") {
		t.Fatalf("remote add = %q", got)
	}

	// Phone writes directly to the same server over Tailscale-like transport.
	phone := func(method, path, body, operator string) (int, string) {
		req, err := http.NewRequest(method, ts.URL+"/invc/api/v1/"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-INVC-Token", testToken)
		if operator != "" {
			req.Header.Set("X-INVC-Operator", operator)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(data)
	}
	code, body := phone("POST", "items", `{"name":"ESP32 DevKit","bin":1601,"qty":5,"min":2}`, "iphone")
	if code != 201 || !strings.Contains(body, "ESP32 DevKit") {
		t.Fatalf("phone add status=%d body=%s", code, body)
	}

	// The very next laptop command sees the phone addition; there is no local
	// replica and no "only sync when local changed" gate to miss it.
	if got := run("find ESP32"); !strings.Contains(got, "ESP32 DevKit") || !strings.Contains(got, "C-002") {
		t.Fatalf("laptop did not see phone addition: %q", got)
	}
	if got := run("recent"); !strings.Contains(got, "iphone") {
		t.Fatalf("recent missing phone attribution: %q", got)
	}
	// Full remote CRUD/project flow against the same API.
	if got := run("take C-002 2"); !strings.Contains(got, "qty 3") {
		t.Fatalf("remote take = %q", got)
	}
	run("stock C-002 1")
	if got := run("edit C-001 value=10k pkg=0805"); !strings.Contains(got, "10k") {
		t.Fatalf("remote edit = %q", got)
	}
	if got := run("move C-001 1102"); !strings.Contains(got, "1102") {
		t.Fatalf("remote move = %q", got)
	}
	if got := run("project new drone"); !strings.Contains(got, "P-001") {
		t.Fatalf("remote project = %q", got)
	}
	run("project add drone C-001 2")
	run("project add drone C-002 9")
	if got := run("project drone"); !strings.Contains(got, "SHORT") {
		t.Fatalf("remote project report should show shortage: %q", got)
	}
	if got := run("build drone --partial"); !strings.Contains(got, "took 6 pieces") {
		t.Fatalf("remote partial build = %q", got)
	}
	if got := run("count C-002 9"); !strings.Contains(got, "counted") {
		t.Fatalf("remote count = %q", got)
	}
	if got := run("check C-002"); !strings.Contains(got, "stock") || !strings.Contains(got, "expected") {
		t.Fatalf("remote check = %q", got)
	}
	if got := run("look C-001"); !strings.Contains(got, "10k resistor") {
		t.Fatalf("remote look = %q", got)
	}
	// Remote photo attach/status/remove through the shared HTTP store.
	photoFile := filepath.Join(t.TempDir(), "part.png")
	if err := os.WriteFile(photoFile, append([]byte("\x89PNG\r\n\x1a\n"), []byte("remote-photo")...), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := run("photo C-001 " + photoFile); !strings.Contains(got, "photo attached") {
		t.Fatalf("remote photo attach = %q", got)
	}
	if got := run("photo C-001"); !strings.Contains(got, "image/png") || !strings.Contains(got, "bytes") {
		t.Fatalf("remote photo status = %q", got)
	}
	if got := run("photo C-001 rm"); !strings.Contains(got, "photo removed") {
		t.Fatalf("remote photo remove = %q", got)
	}
	if got := run("map"); !strings.Contains(got, "ELECTRICAL") {
		t.Fatalf("remote map = %q", got)
	}
	if got := run("stats"); !strings.Contains(got, "items") {
		t.Fatalf("remote stats = %q", got)
	}
	if got := run("undo"); !strings.Contains(got, "undid") {
		t.Fatalf("remote undo = %q", got)
	}
	if got := run("labels"); !strings.Contains(got, "<svg") {
		t.Fatalf("remote labels = %q", got)
	}
	if got := run("scan --action count --actual 4 C-002"); !strings.Contains(got, "counted") {
		t.Fatalf("remote scan = %q", got)
	}
	if got := run("del C-001"); !strings.Contains(got, "deleted") {
		t.Fatalf("remote del = %q", got)
	}
	run("undo")

	// Wrong token is a clear error, never a silent local fallback. Force token
	// checks on loopback too (the default deployment behind a proxy/tunnel).
	srv.RequireKey = true
	bad := cli.New(remote.New(cfg.ServerURL, "wrong-token"), cfg, &out, strings.NewReader(""), false,
		"test", "source", config.DataDir())
	out.Reset()
	if err := bad.Exec([]string{"stats"}); err == nil {
		t.Fatal("remote store with wrong token should fail")
	}
	if err := app.Exec([]string{"stats"}); err != nil {
		t.Fatalf("remote store with correct token failed under require-key: %v", err)
	}
}

func TestScanResolutionAPI(t *testing.T) {
	db := testStore(t)
	ctx := t.Context()
	it, err := db.AddItem(ctx, store.Item{Name: "Resistor 10kΩ", Bin: 1101, Qty: 5})
	if err != nil {
		t.Fatal(err)
	}
	srv := server.New(db)
	srv.BasePath = "/invc"
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	for _, code := range []string{"INV:1101", "1101"} {
		resp, err := http.Get(ts.URL + "/invc/api/v1/scan?code=" + code)
		if err != nil {
			t.Fatal(err)
		}
		var res server.ScanResult
		_ = json.NewDecoder(resp.Body).Decode(&res)
		resp.Body.Close()
		if resp.StatusCode != 200 || res.Kind != "bin" || res.Bin != 1101 || len(res.Items) != 1 || res.Items[0].CID != it.CID {
			t.Fatalf("scan %s => %d %+v", code, resp.StatusCode, res)
		}
	}
	for _, code := range []string{"C-001", "C-1"} {
		res, err := server.ResolveCode(ctx, db, code)
		if err != nil || res.Kind != "item" || res.Item == nil || res.Item.CID != it.CID {
			t.Fatalf("resolve %s => %+v err=%v", code, res, err)
		}
	}
	if _, err := server.ResolveCode(ctx, db, "not-a-code"); err == nil {
		t.Fatal("invalid code should error")
	}
}

func TestPushUpdateEndpoint(t *testing.T) {
	dataDir := t.TempDir()
	db := testStore(t)
	mgr := update.New(dataDir, filepath.Join(t.TempDir(), "invc.exe"), "v1")
	mgr.Validate = func(path, version string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(data) != "fake-binary-"+version {
			return errors.New("not the expected fake binary")
		}
		return nil
	}
	srv := server.New(db)
	srv.BasePath = "/invc"
	srv.Token = testToken
	srv.UpdateMgr = mgr
	srv.OnUpdateReady = make(chan struct{}, 1)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	push := func(version, body, sha, token string) (*http.Response, string) {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/invc/api/v1/update", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("X-Invc-Version", version)
		req.Header.Set("X-Invc-Sha256", sha)
		if token != "" {
			req.Header.Set("X-INVC-Token", token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, string(data)
	}
	payload := "fake-binary-v2"
	sum := sha256.Sum256([]byte(payload))
	goodSha := hex.EncodeToString(sum[:])

	// Update push requires the token even on loopback.
	if resp, _ := push("v2", payload, goodSha, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("update without token status=%d, want 401", resp.StatusCode)
	}
	if resp, _ := push("v2", payload, strings.Repeat("0", 64), testToken); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad checksum status=%d, want 400", resp.StatusCode)
	}
	if resp, _ := push("bad version!", payload, goodSha, testToken); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad version status=%d, want 400", resp.StatusCode)
	}
	if resp, body := push("v2", payload, goodSha, testToken); resp.StatusCode != http.StatusCreated || !strings.Contains(body, `"status":"staged"`) {
		t.Fatalf("good push status=%d body=%s", resp.StatusCode, body)
	}
	if man, _, err := mgr.Pending(); err != nil || man == nil || man.Version != "v2" || man.SHA256 != goodSha {
		t.Fatalf("pending manifest=%+v err=%v", man, err)
	}
	select {
	case <-srv.OnUpdateReady:
	default:
		t.Fatal("OnUpdateReady was not signalled")
	}
	// Status endpoint reports it.
	resp, err := http.Get(ts.URL + "/invc/api/v1/update/status")
	if err != nil {
		t.Fatal(err)
	}
	var status map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&status)
	resp.Body.Close()
	if status["pending"] != true || status["pendingVersion"] != "v2" {
		t.Fatalf("update status = %+v", status)
	}
	// A server without a configured token refuses to accept updates at all.
	db2 := testStore(t)
	srv2 := server.New(db2)
	srv2.UpdateMgr = mgr
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	req, _ := http.NewRequest(http.MethodPost, ts2.URL+"/api/v1/update", strings.NewReader(payload))
	req.Header.Set("X-Invc-Version", "v2")
	req.Header.Set("X-Invc-Sha256", goodSha)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("update on tokenless server status=%d, want 403", resp.StatusCode)
	}
}

func TestRemoteClassificationIndependentOfBin(t *testing.T) {
	db := testStore(t)
	srv := server.New(db)
	srv.Version = "test-1"
	srv.BasePath = "/invc"
	srv.Token = testToken
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	t.Setenv("INVC_DATA_DIR", t.TempDir())
	cfg := config.Config{ServerURL: ts.URL + "/invc", Token: testToken, Operator: "laptop"}
	var out bytes.Buffer
	app := cli.New(remote.New(cfg.ServerURL, cfg.Token), cfg, &out, strings.NewReader(""), false,
		"test", "source", config.DataDir())
	run := func(line string) string {
		out.Reset()
		args, err := cli.SplitArgs(line)
		if err != nil {
			t.Fatal(err)
		}
		if err := app.Exec(args); err != nil {
			t.Fatalf("%q: %v (out=%s)", line, err, out.String())
		}
		return out.String()
	}
	if got := run(`add "Mixed relay" x2 @3201 --dept 1 --section 4`); !strings.Contains(got, "3201") {
		t.Fatalf("remote classified add = %q", got)
	}
	if got := run("info C-001"); !strings.Contains(got, "bin      3201") || !strings.Contains(got, "class    1 / 4") {
		t.Fatalf("remote classified info = %q", got)
	}
	if got := run("list 14"); !strings.Contains(got, "Mixed relay") {
		t.Fatalf("remote classified list = %q", got)
	}
	api := func(method, path, body string) (int, string) {
		req, err := http.NewRequest(method, ts.URL+"/invc/api/v1/"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-INVC-Token", testToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(data)
	}
	code, body := api("GET", "items?dept=1", "")
	if code != 200 || !strings.Contains(body, `"name":"Mixed relay"`) || !strings.Contains(body, `"dept":1`) || !strings.Contains(body, `"sec":4`) {
		t.Fatalf("API classification filter = %d %s", code, body)
	}
	code, body = api("PATCH", "items/1", `{"dept":2,"section":1}`)
	if code != 200 || !strings.Contains(body, `"dept":2`) || !strings.Contains(body, `"bin":3201`) {
		t.Fatalf("API classification patch = %d %s", code, body)
	}
	if got := run("list 21"); !strings.Contains(got, "Mixed relay") {
		t.Fatalf("remote list after patch = %q", got)
	}
	code, body = api("POST", "items", `{"name":"API mixed","bin":3202,"qty":1,"dept":1,"sec":4}`)
	if code != 201 || !strings.Contains(body, `"dept":1`) || !strings.Contains(body, `"sec":4`) {
		t.Fatalf("API classified add = %d %s", code, body)
	}
	if got := run("list 14"); !strings.Contains(got, "API mixed") || strings.Contains(got, "Mixed relay") {
		t.Fatalf("remote list 14 after API add = %q", got)
	}
}

func TestRemoteM32LocationsAlternatesProjectDocs(t *testing.T) {
	db := testStore(t)
	srv := server.New(db)
	srv.Version = "test-1"
	srv.BasePath = "/invc"
	srv.Token = testToken
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	t.Setenv("INVC_DATA_DIR", t.TempDir())
	cfg := config.Config{ServerURL: ts.URL + "/invc", Token: testToken, Operator: "laptop"}
	var out bytes.Buffer
	app := cli.New(remote.New(cfg.ServerURL, cfg.Token), cfg, &out, strings.NewReader(""), false,
		"test", "source", config.DataDir())
	run := func(line string) string {
		out.Reset()
		args, err := cli.SplitArgs(line)
		if err != nil {
			t.Fatal(err)
		}
		if err := app.Exec(args); err != nil {
			t.Fatalf("%q: %v (out=%s)", line, err, out.String())
		}
		return out.String()
	}
	run(`add "M3 bolt" x10 @1101`)
	run(`add "M3 nut" x5 @1102`)
	if got := run("split C-001 1202 4"); !strings.Contains(got, "split 4 x C-001") {
		t.Fatalf("remote split = %q", got)
	}
	if got := run("locations C-001"); !strings.Contains(got, "1101") || !strings.Contains(got, "1202") || !strings.Contains(got, "6") || !strings.Contains(got, "4") {
		t.Fatalf("remote locations = %q", got)
	}
	if got := run("locations C-001"); !strings.Contains(got, "1101") || !strings.Contains(got, "1202") {
		t.Fatalf("remote locations = %q", got)
	}
	if got := run("move C-001 1301 2"); !strings.Contains(got, "moved 2 x C-001") {
		t.Fatalf("remote move qty = %q", got)
	}
	if got := run("alternate add C-001 C-002"); !strings.Contains(got, "now an alternate") {
		t.Fatalf("remote alternate add = %q", got)
	}
	if got := run("alternate C-001"); !strings.Contains(got, "C-002") {
		t.Fatalf("remote alternate list = %q", got)
	}
	run(`project new "Top"`)
	doc := filepath.Join(t.TempDir(), "board.pdf")
	if err := os.WriteFile(doc, []byte("%PDF-1.4\nremote board\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := run(`project doc "Top" ` + doc); !strings.Contains(got, "doc #") {
		t.Fatalf("remote project doc add = %q", got)
	}
	if got := run(`project doc "Top"`); !strings.Contains(got, "board.pdf") {
		t.Fatalf("remote project doc list = %q", got)
	}
	if got := run("undo"); !strings.Contains(got, "undid") {
		t.Fatalf("remote undo doc = %q", got)
	}
	if got := run(`project doc "Top"`); !strings.Contains(got, "no docs") {
		t.Fatalf("remote project doc after undo = %q", got)
	}
	// Server-side read-back proves remote operations landed on the shared store.
	locs, err := db.Locations(t.Context(), 1)
	if err != nil || len(locs) != 3 {
		t.Fatalf("server locations after remote move = %+v err=%v", locs, err)
	}
	alts, err := db.Alternates(t.Context(), 1)
	if err != nil || len(alts) != 1 || alts[0].CID != 2 {
		t.Fatalf("server alternates = %+v err=%v", alts, err)
	}
	if docs, _ := db.ProjectDocs(t.Context(), 1); len(docs) != 0 {
		t.Fatalf("server project docs after undo = %+v", docs)
	}
}
