package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"invc/internal/store"
)

func freeLoopbackAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return "127.0.0.1:" + strconv.Itoa(port)
}

func TestStartLocalServerHealthAndScanPage(t *testing.T) {
	a, _ := testApp(t)
	addr := freeLoopbackAddr(t)
	o, err := parseServeOptions([]string{"--addr", addr, "--base-path", "/invc", "--no-update"}, "")
	if err != nil {
		t.Fatal(err)
	}
	ls, err := a.startLocalServer(o)
	if err != nil {
		t.Fatal(err)
	}
	defer ls.shutdown()
	if got := ls.baseURL(); got != "http://"+addr+"/invc" {
		t.Fatalf("baseURL = %q", got)
	}
	resp, err := http.Get(ls.baseURL() + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), `"service":"invc"`) || !strings.Contains(string(body), `"version":"test"`) {
		t.Fatalf("health = %d %s", resp.StatusCode, body)
	}
	// Root and /app serve the embedded command window UI.
	for _, p := range []string{"/", "/app"} {
		resp, err = http.Get(ls.baseURL() + p)
		if err != nil {
			t.Fatal(err)
		}
		body, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.Contains(string(body), "<title>INVC</title>") || !strings.Contains(string(body), `id="cmd"`) {
			t.Fatalf("app page %s = %d", p, resp.StatusCode)
		}
	}
	// Command endpoint runs the real CLI dispatcher against the same store.
	postCmd := func(line string) map[string]any {
		req, _ := http.NewRequest(http.MethodPost, ls.baseURL()+"/api/v1/command", strings.NewReader(`{"input":`+strconv.Quote(line)+`}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		var out map[string]any
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatalf("command %q response: %v (%s)", line, err, data)
		}
		return out
	}
	res := postCmd(`add "ui widget" x3`)
	if res["ok"] != true || !strings.Contains(res["output"].(string), "C-001") || !strings.Contains(res["output"].(string), "ui widget") {
		t.Fatalf("add command response = %+v", res)
	}
	res = postCmd("list")
	if res["ok"] != true || !strings.Contains(res["output"].(string), "ui widget") {
		t.Fatalf("list command response = %+v", res)
	}
	res = postCmd("serve")
	if res["ok"] != false || !strings.Contains(res["error"].(string), "not available inside the station window") {
		t.Fatalf("nested serve should be refused: %+v", res)
	}
	resp, err = http.Get(ls.baseURL() + "/scan")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "INVC scan") {
		t.Fatalf("scan page = %d", resp.StatusCode)
	}
	if err := ls.shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestStationNonInteractiveStartsServerAndRunsCommands(t *testing.T) {
	a, db := testApp(t)
	addr := freeLoopbackAddr(t)
	a.IsTTY = false
	a.In = strings.NewReader("add \"widget\" x2\nlist\nstats\nexit\n")
	var out bytes.Buffer
	a.Out = &out
	if err := a.cmdStation([]string{"--tui", "--addr", addr, "--base-path", "/invc", "--no-update"}); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{
		"invc station test", "http://" + addr + "/invc", "/scan",
		"C-001", "widget", "items", "1 bins",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("station output missing %q:\n%s", want, text)
		}
	}
	page, err := db.Items(a.ctx(), store.ItemQuery{})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].Name != "widget" || page.Rows[0].Qty != 2 {
		t.Fatalf("station commands did not persist: %+v err=%v", page.Rows, err)
	}
}

func TestParseStationOptionsAndWindowArgs(t *testing.T) {
	o, so, err := parseStationOptions([]string{"--fullscreen", "--addr", "127.0.0.1:9100"}, "")
	if err != nil || !so.fullscreen || so.tui || so.noWindow || o.addr != "127.0.0.1:9100" {
		t.Fatalf("parse station = %+v %+v err=%v", o, so, err)
	}
	if _, so, err := parseStationOptions([]string{"--tui", "--agent"}, ""); err == nil || !so.tui {
		// unknown serve flag still rejected
		t.Fatalf("unknown station flag err=%v so=%+v", err, so)
	}
	if _, _, err := parseStationOptions([]string{"--tui", "--no-window"}, ""); err == nil {
		t.Fatal("--tui and --no-window together should error")
	}
	args := chromiumWindowArgs("http://127.0.0.1:8139/invc/app", `C:\profile`, true)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"--app=http://127.0.0.1:8139/invc/app", "--user-data-dir=C:\\profile",
		"--start-fullscreen", "--window-size=1024,640",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("fullscreen args missing %q: %v", want, args)
		}
	}
	args = chromiumWindowArgs("http://x/app", "profile", false)
	joined = strings.Join(args, " ")
	if strings.Contains(joined, "--start-fullscreen") || !strings.Contains(joined, "--window-size=1024,640") {
		t.Errorf("normal window args = %v", args)
	}
	if findChromium() == "" {
		// environment dependent; do not fail tests when no browser is installed,
		// but keep the check visible in test output
		t.Log("no Chromium/Edge found in this environment (window mode will use browser fallback)")
	}
}

func TestWrapTextAndStationRender(t *testing.T) {
	got := wrapText("abcdefghij", 4)
	if len(got) != 3 || got[0] != "abcd" || got[1] != "efgh" || got[2] != "ij" {
		t.Fatalf("wrapText = %#v", got)
	}
	if got := wrapText("", 10); len(got) != 1 || got[0] != "" {
		t.Fatalf("wrapText empty = %#v", got)
	}
	if got := wrapText("a\tb", 10); got[0] != "a    b" {
		t.Fatalf("wrapText tab = %#v", got)
	}

	a, _ := testApp(t)
	a.Version = "v9"
	ls := &localServer{o: serveOptions{addr: "127.0.0.1:8139", basePath: "/invc"}, scheme: "http"}
	st := &stationTUI{
		app: a, ls: ls, width: 120, height: 12,
		lines: []string{"line one", strings.Repeat("x", 250)},
	}
	var frame bytes.Buffer
	st.draw(&frame)
	f := frame.String()
	for _, want := range []string{
		"\x1b[2J\x1b[H", "\x1b[1;1H\x1b[7m", "INVC v9 | 0 items / 0 pcs / 0 low | http://127.0.0.1:8139/invc",
		"\x1b[2;1H\x1b[2m" + strings.Repeat("-", 120),
		"line one", strings.Repeat("x", 120), strings.Repeat("x", 10),
		"\x1b[11;1H\x1b[K\x1b[1minvc> \x1b[0m",
		"\x1b[12;1H\x1b[2m", "\x1b[11;7H",
	} {
		if !strings.Contains(f, want) {
			t.Errorf("frame missing %q", want)
		}
	}
	if strings.Contains(f, "line one") && strings.Index(f, "line one") > strings.Index(f, strings.Repeat("x", 120)) {
		t.Error("line one should precede wrapped tail line")
	}
}
