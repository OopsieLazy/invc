package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"invc/internal/remote"
	"invc/internal/server"
)

func TestM34MetricsAccessLogFieldsAndTags(t *testing.T) {
	db := testStore(t)
	srv := server.New(db)
	srv.BasePath = "/invc"
	srv.Token = testToken
	srv.DataDir = t.TempDir()
	var logs bytes.Buffer
	srv.AccessLog = true
	srv.AccessLogWriter = &logs
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	call := func(method, path, token, body string) (int, []byte) {
		req, err := http.NewRequest(method, ts.URL+"/invc/api/v1/"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("X-INVC-Token", token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, data
	}
	getMetrics := func() map[string]any {
		code, body := call("GET", "metrics", testToken, "")
		if code != 200 {
			t.Fatalf("metrics status=%d body=%s", code, body)
		}
		var m map[string]any
		if err := json.Unmarshal(body, &m); err != nil {
			t.Fatalf("metrics JSON: %v body=%s", err, body)
		}
		return m
	}

	before := getMetrics()
	if _, ok := before["db_size_bytes"]; !ok {
		t.Fatalf("metrics missing db_size_bytes: %v", before)
	}
	if _, ok := before["status_counts"]; !ok {
		t.Fatalf("metrics missing status_counts: %v", before)
	}
	// Generate one success and one client error; ensure counters move.
	if code, body := call("GET", "items", testToken, ""); code != 200 {
		t.Fatalf("items status=%d body=%s", code, body)
	}
	if code, _ := call("POST", "items", testToken, `{"name":"BODY_SECRET_XYZ","bin":99999,"qty":1}`); code != 400 {
		t.Fatalf("bad bin status=%d, want 400", code)
	}
	after := getMetrics()
	if after["requests"].(float64) < before["requests"].(float64)+2 {
		t.Fatalf("requests did not increase: before=%v after=%v", before["requests"], after["requests"])
	}
	if after["errors"].(float64) < 1 || after["client_errors"].(float64) < 1 {
		t.Fatalf("error counters wrong: %v", after)
	}
	if st, _ := after["status_counts"].(map[string]any); st["400"] == nil {
		t.Fatalf("status_counts missing 400: %v", after["status_counts"])
	}
	// Access log must be structured JSON and never contain token/body.
	if logs.Len() == 0 {
		t.Fatal("access log is empty")
	}
	logText := logs.String()
	if strings.Contains(logText, testToken) || strings.Contains(logText, "BODY_SECRET_XYZ") {
		t.Fatalf("access log leaked token/body: %q", logText)
	}
	line := strings.Split(strings.TrimSpace(logText), "\n")[0]
	var rec map[string]any
	if err := json.Unmarshal([]byte(line), &rec); err != nil {
		t.Fatalf("access log line not JSON: %q err=%v", line, err)
	}
	for _, k := range []string{"ts", "method", "path", "status", "bytes", "duration_ms", "remote"} {
		if _, ok := rec[k]; !ok {
			t.Fatalf("access log missing %s: %v", k, rec)
		}
	}

	// Custom fields/tags API + search + readonly role enforcement.
	if code, body := call("PUT", "fields/material", testToken, `{"label":"Material"}`); code != 200 {
		t.Fatalf("field def status=%d body=%s", code, body)
	}
	code, body := call("POST", "items", testToken, `{"name":"API reel","bin":1101,"qty":2}`)
	if code != 201 {
		t.Fatalf("add item status=%d body=%s", code, body)
	}
	var item map[string]any
	_ = json.Unmarshal(body, &item)
	cid := int64(item["cid"].(float64))
	if code, body := call("PUT", "items/"+strconvI(cid)+"/fields/material", testToken, `{"value":"PETG"}`); code != 200 || !strings.Contains(string(body), "PETG") {
		t.Fatalf("field set status=%d body=%s", code, body)
	}
	if code, body := call("GET", "items/"+strconvI(cid)+"/fields", testToken, ""); code != 200 || !strings.Contains(string(body), "Material") || !strings.Contains(string(body), "PETG") {
		t.Fatalf("field get status=%d body=%s", code, body)
	}
	if code, body := call("GET", "items?q=PETG", testToken, ""); code != 200 || !strings.Contains(string(body), "API reel") {
		t.Fatalf("field search status=%d body=%s", code, body)
	}
	if code, body := call("POST", "items/"+strconvI(cid)+"/tags", testToken, `{"tag":"#Shop-Floor"}`); code != 200 || !strings.Contains(string(body), "shop-floor") {
		t.Fatalf("tag add status=%d body=%s", code, body)
	}
	if code, body := call("GET", "items?q=shop-floor", testToken, ""); code != 200 || !strings.Contains(string(body), "API reel") {
		t.Fatalf("tag search status=%d body=%s", code, body)
	}
	// readonly token can GET metrics/fields but not write them.
	code, body = call("POST", "tokens", testToken, `{"name":"ro","role":"readonly"}`)
	if code != 201 {
		t.Fatalf("create ro status=%d body=%s", code, body)
	}
	var tok map[string]any
	_ = json.Unmarshal(body, &tok)
	ro := tok["secret"].(string)
	if code, _ := call("GET", "metrics", ro, ""); code != 200 {
		t.Fatalf("readonly metrics status=%d", code)
	}
	if code, _ := call("POST", "items/"+strconvI(cid)+"/tags", ro, `{"tag":"nope"}`); code != http.StatusForbidden {
		t.Fatalf("readonly tag add status=%d", code)
	}
	if code, body := call("DELETE", "items/"+strconvI(cid)+"/tags/shop-floor", testToken, ""); code != 200 || strings.Contains(string(body), "shop-floor") {
		t.Fatalf("tag rm status=%d body=%s", code, body)
	}
	if code, body := call("DELETE", "items/"+strconvI(cid)+"/fields/material", testToken, ""); code != 200 || strings.Contains(string(body), "PETG") {
		t.Fatalf("field rm status=%d body=%s", code, body)
	}
	// Remote Store parity for fields/tags.
	rst := remote.New(ts.URL+"/invc", testToken)
	if err := rst.SetCustomField(t.Context(), "finish", "Finish"); err != nil {
		t.Fatalf("remote field def: %v", err)
	}
	if err := rst.SetItemField(t.Context(), cid, "finish", "Matte"); err != nil {
		t.Fatalf("remote field set: %v", err)
	}
	if fv, err := rst.ItemFields(t.Context(), cid); err != nil || len(fv) != 1 || fv[0].Value != "Matte" {
		t.Fatalf("remote item fields=%+v err=%v", fv, err)
	}
	if err := rst.AddTag(t.Context(), cid, "Remote-Tag"); err != nil {
		t.Fatalf("remote tag add: %v", err)
	}
	if tags, err := rst.Tags(t.Context(), cid); err != nil || len(tags) != 1 || tags[0] != "remote-tag" {
		t.Fatalf("remote tags=%+v err=%v", tags, err)
	}
	if err := rst.RemoveTag(t.Context(), cid, "remote-tag"); err != nil {
		t.Fatalf("remote tag rm: %v", err)
	}
	if all, err := rst.CustomFields(t.Context()); err != nil || len(all) != 2 {
		t.Fatalf("remote custom fields=%+v err=%v", all, err)
	}
}
