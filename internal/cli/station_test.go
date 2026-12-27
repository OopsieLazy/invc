package cli

import (
	"bytes"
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
	if err := a.cmdStation([]string{"--addr", addr, "--base-path", "/invc", "--no-update"}); err != nil {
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
