package remote

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"invc/internal/store"
)

func TestRemoteHeadersErrorSurfacingAndResponseCap(t *testing.T) {
	var gotToken, gotOperator string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-INVC-Token")
		gotOperator = r.Header.Get("X-INVC-Operator")
		switch r.URL.Path {
		case "/api/v1/stats":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":1,"pieces":2,"bins":1,"low":0,"projects":0,"log":0}`))
		case "/api/v1/items/1":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"boom happened"}`))
		case "/api/v1/items/2":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
		case "/api/v1/meta/big":
			_, _ = w.Write([]byte(`{"value":"0123456789abcdef0123456789abcdef0123456789abcdef"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	st := New(srv.URL, "0123456789abcdef")
	ctx := store.WithOperator(context.Background(), "laptop")
	stats, err := st.Stats(ctx)
	if err != nil || stats.Items != 1 {
		t.Fatalf("Stats = %+v err=%v", stats, err)
	}
	if gotToken != "0123456789abcdef" || gotOperator != "laptop" {
		t.Fatalf("headers token=%q operator=%q", gotToken, gotOperator)
	}
	if _, err := st.Item(ctx, 1); err == nil || !strings.Contains(err.Error(), "boom happened") || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("500 error = %v", err)
	}
	if _, err := st.Item(ctx, 2); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("404 error = %v, want ErrNotFound", err)
	}

	oldCap := maxResponseBytes
	maxResponseBytes = 32
	defer func() { maxResponseBytes = oldCap }()
	if _, err := st.Meta(ctx, "big"); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("oversized response error = %v", err)
	}
}

func TestRemoteDoesNotFollowRedirects(t *testing.T) {
	var targetHits int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&targetHits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/stolen", http.StatusFound)
	}))
	defer redirector.Close()

	st := New(redirector.URL, "secret-token")
	if _, err := st.AddItem(context.Background(), store.Item{Name: "x", Bin: 1101, Qty: 1}); err == nil {
		t.Fatal("redirect response should be an error")
	}
	if atomic.LoadInt32(&targetHits) != 0 {
		t.Fatalf("redirect target received %d requests; token must not follow redirects", targetHits)
	}
}

func TestRemoteBuildShortageAndErrorSurfacing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/projects/1/build":
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"not enough stock","short":[{"pid":1,"cid":2,"name":"Widget","bin":1101,"need":5,"have":2,"min":1}]}`))
		case "/api/v1/projects/2/build":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"kaboom"}`))
		case "/api/v1/projects/3/build":
			_, _ = w.Write([]byte(`{"taken":3,"short":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	st := New(srv.URL, "")

	taken, short, err := st.BuildProject(context.Background(), 1, false)
	if !store.ErrShort(err) || taken != 0 || len(short) != 1 || short[0].CID != 2 || short[0].Need != 5 {
		t.Fatalf("shortage = taken %d short %+v err=%v", taken, short, err)
	}
	if _, _, err := st.BuildProject(context.Background(), 2, false); err == nil || !strings.Contains(err.Error(), "kaboom") {
		t.Fatalf("500 build error = %v", err)
	}
	taken, short, err = st.BuildProject(context.Background(), 3, false)
	if err != nil || taken != 3 || len(short) != 0 {
		t.Fatalf("success build = taken %d short %+v err=%v", taken, short, err)
	}
}
