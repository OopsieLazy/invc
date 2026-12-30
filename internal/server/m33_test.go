package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"invc/internal/cli"
	"invc/internal/config"
	"invc/internal/remote"
	"invc/internal/server"
	"invc/internal/store"
)

func TestM33ScopedTokensRolesAndAudit(t *testing.T) {
	db := testStore(t)
	srv := server.New(db)
	srv.BasePath = "/invc"
	srv.Token = testToken
	srv.DataDir = t.TempDir()
	var out bytes.Buffer
	cfg := config.Config{Operator: "tester"}
	app := cli.New(db, cfg, &out, strings.NewReader(""), false, "test", "source", srv.DataDir)
	srv.Commander = app
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	call := func(method, path, token, operator, body string) (int, map[string]any, string) {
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
		if operator != "" {
			req.Header.Set("X-INVC-Operator", operator)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		var m map[string]any
		_ = json.Unmarshal(data, &m)
		return resp.StatusCode, m, string(data)
	}
	createToken := func(name, role string) (int64, string) {
		code, m, raw := call("POST", "tokens", testToken, "", `{"name":"`+name+`","role":"`+role+`"}`)
		if code != http.StatusCreated {
			t.Fatalf("create %s token status=%d body=%s", role, code, raw)
		}
		id, _ := m["id"].(float64)
		secret, _ := m["secret"].(string)
		if secret == "" || !strings.HasPrefix(secret, "invc_") {
			t.Fatalf("token secret=%q", secret)
		}
		return int64(id), secret
	}

	// Static --token remains admin and can list/create tokens.
	readID, readSecret := createToken("reader", "readonly")
	editorID, editorSecret := createToken("editor-laptop", "editor")
	_, adminSecret := createToken("admin-backup", "admin")
	_ = readID
	if code, _, raw := call("GET", "tokens", testToken, "", ""); code != 200 || !strings.Contains(raw, "reader") || strings.Contains(raw, "invc_") {
		t.Fatalf("admin token list status=%d body=%s", code, raw)
	}
	if code, _, _ := call("POST", "tokens", testToken, "", `{"name":"bad","role":"root"}`); code != 400 {
		t.Fatalf("bad role status=%d", code)
	}

	// Readonly: GET allowed, writes/admin routes refused.
	if code, _, raw := call("GET", "items", readSecret, "", ""); code != 200 {
		t.Fatalf("readonly GET items status=%d body=%s", code, raw)
	}
	if code, _, _ := call("POST", "items", readSecret, "", `{"name":"no","bin":1101,"qty":1}`); code != http.StatusForbidden {
		t.Fatalf("readonly POST items status=%d", code)
	}
	if code, _, _ := call("POST", "command", readSecret, "", `{"input":"list"}`); code != http.StatusForbidden {
		t.Fatalf("readonly command status=%d", code)
	}
	if code, _, _ := call("GET", "tokens", readSecret, "", ""); code != http.StatusForbidden {
		t.Fatalf("readonly token list status=%d", code)
	}

	// Editor: writes work, token/meta/settings/update/snapshot admin routes refused.
	code, m, raw := call("POST", "items", editorSecret, "", `{"name":"Editor widget","bin":1101,"qty":4}`)
	if code != http.StatusCreated {
		t.Fatalf("editor POST items status=%d body=%s", code, raw)
	}
	cid := int64(m["cid"].(float64))
	// No operator header -> token name is recorded as attribution.
	logPage, _ := db.Log(t.Context(), store.LogQuery{Limit: 1})
	if len(logPage.Rows) == 0 || logPage.Rows[0].Operator != "editor-laptop" {
		t.Fatalf("editor attribution log=%+v", logPage.Rows)
	}
	if code, _, _ := call("POST", "items/"+strconvI(cid)+"/qty", editorSecret, "dave", `{"delta":-1}`); code != 200 {
		t.Fatalf("editor adjust status=%d", code)
	}
	if code, _, _ := call("GET", "tokens", editorSecret, "", ""); code != http.StatusForbidden {
		t.Fatalf("editor token list status=%d", code)
	}
	if code, _, _ := call("POST", "tokens", editorSecret, "", `{"name":"x","role":"admin"}`); code != http.StatusForbidden {
		t.Fatalf("editor token create status=%d", code)
	}
	if code, _, _ := call("PUT", "meta/shop_name", editorSecret, "", `{"value":"hacked"}`); code != http.StatusForbidden {
		t.Fatalf("editor meta put status=%d", code)
	}
	if code, _, _ := call("POST", "command", editorSecret, "", `{"input":"settings set shop_name hacked"}`); code != http.StatusForbidden {
		t.Fatalf("editor settings command status=%d", code)
	}
	code, m, raw = call("POST", "command", editorSecret, "", `{"input":"add \"Command item\" x2 @1102"}`)
	if code != 200 || m["ok"] != true {
		t.Fatalf("editor add command status=%d body=%s", code, raw)
	}
	if page, _ := db.Items(t.Context(), store.ItemQuery{Search: "Command item"}); len(page.Rows) != 1 {
		t.Fatalf("editor command add not persisted: %+v", page.Rows)
	}
	if code, _, _ := call("POST", "snapshots", editorSecret, "", `{"name":"nope"}`); code != http.StatusForbidden {
		t.Fatalf("editor snapshot create status=%d", code)
	}
	if code, _, _ := call("POST", "update", editorSecret, "", ""); code != http.StatusForbidden {
		t.Fatalf("editor update push status=%d", code)
	}

	// Admin scoped token can create/revoke and access admin routes.
	if code, _, raw := call("GET", "tokens", adminSecret, "", ""); code != 200 {
		t.Fatalf("admin scoped list status=%d body=%s", code, raw)
	}
	if code, _, raw := call("POST", "snapshots", adminSecret, "", `{"name":"api-snap"}`); code != http.StatusCreated {
		t.Fatalf("admin snapshot create status=%d body=%s", code, raw)
	}
	if code, m, raw := call("GET", "snapshots", adminSecret, "", ""); code != 200 || !strings.Contains(raw, "api-snap") {
		t.Fatalf("snapshot list status=%d body=%s m=%v", code, raw, m)
	}
	// Rollback API refuses online and points to the offline command.
	if code, _, raw := call("POST", "rollback", adminSecret, "", `{}`); code != http.StatusConflict || !strings.Contains(raw, "offline") {
		t.Fatalf("rollback API status=%d body=%s", code, raw)
	}

	// Revocation invalidates the credential immediately; undo restores it.
	if code, _, raw := call("DELETE", "tokens/"+strconvI(editorID), adminSecret, "", ""); code != 200 {
		t.Fatalf("revoke editor status=%d body=%s", code, raw)
	}
	if code, _, _ := call("GET", "items", editorSecret, "", ""); code != http.StatusUnauthorized {
		t.Fatalf("revoked editor usable status=%d", code)
	}
	if code, _, raw := call("POST", "undo", adminSecret, "", `{}`); code != 200 || !strings.Contains(raw, `"undone":true`) {
		t.Fatalf("undo revoke status=%d body=%s", code, raw)
	}
	if code, _, _ := call("GET", "items", editorSecret, "", ""); code != 200 {
		t.Fatalf("editor after undo revoke status=%d", code)
	}

	// Wrong token on loopback is rejected when a static token is configured.
	if code, _, _ := call("GET", "items", "wrong-token", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("wrong token on loopback status=%d", code)
	}

	// Remote Store parity for redo via an editor credential.
	rst := remote.New(ts.URL+"/invc", editorSecret)
	if _, err := rst.AddItem(t.Context(), store.Item{Name: "Remote redo", Bin: 1103, Qty: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := rst.Undo(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := rst.Redo(t.Context()); err != nil {
		t.Fatalf("remote redo: %v", err)
	}
	if page, _ := db.Items(t.Context(), store.ItemQuery{Search: "Remote redo"}); len(page.Rows) != 1 {
		t.Fatalf("remote redo item missing: %+v", page.Rows)
	}
}

func strconvI(n int64) string {
	return strconv.FormatInt(n, 10)
}
