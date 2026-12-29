package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestFullSizeShopScale is the opt-in full-size-shop benchmark/probe:
//
//	INVC_SCALE_TEST=1 go test ./internal/store -run TestFullSizeShopScale -v -timeout 5m
//
// It seeds the default 100,000 items (override with INVC_SCALE_N), then checks the
// full-size queries and logs timings. The modest ceilings guard against accidental
// table scans or lost indexes without being flaky on a busy CI box.
func TestFullSizeShopScale(t *testing.T) {
	if os.Getenv("INVC_SCALE_TEST") != "1" {
		t.Skip("set INVC_SCALE_TEST=1 to run the large inventory scale probe")
	}
	n := 100000
	if v := os.Getenv("INVC_SCALE_N"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 1000 {
			t.Fatalf("INVC_SCALE_N must be an integer >= 1000, got %q", v)
		}
		n = parsed
	}
	db, err := OpenSQLite(filepath.Join(t.TempDir(), "scale.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	items := make([]Item, 0, n)
	for i := 0; i < n; i++ {
		dept := i % 10
		sec := (i / 10) % 10
		bin := dept*1000 + sec*100 + (i % 99) + 1
		items = append(items, Item{
			Name:  fmt.Sprintf("resistor 10k %d widget capacitor 100uf esp32 sensor %d", i%997, i%1000),
			Bin:   bin,
			Qty:   i % 50,
			Min:   i % 7,
			Value: fmt.Sprintf("%dk", i%100),
			Pkg:   "0603",
			Notes: fmt.Sprintf("shelf note for row %d with some extra words searchable", i),
		})
	}
	start := time.Now()
	if got, err := db.BulkAdd(ctx, items, "scale"); err != nil || got != n {
		t.Fatalf("BulkAdd got=%d err=%v", got, err)
	}
	bulkDur := time.Since(start)
	t.Logf("BulkAdd %d items: %v", n, bulkDur)
	if bulkDur > 2*time.Minute {
		t.Errorf("BulkAdd %d items took %v (want under 2m)", n, bulkDur)
	}

	cases := []struct {
		name  string
		q     ItemQuery
		limit time.Duration
	}{
		{"approx 10k", ItemQuery{Search: "10k", Approx: true, Limit: 8}, 250 * time.Millisecond},
		{"approx common", ItemQuery{Search: "searchable", Approx: true, Limit: 8}, 250 * time.Millisecond},
		{"short 2char", ItemQuery{Search: "10", Approx: true, Limit: 8}, 250 * time.Millisecond},
		{"exact common", ItemQuery{Search: "searchable", Limit: 200}, 3 * time.Second},
		{"list all", ItemQuery{Limit: 200}, 250 * time.Millisecond},
		{"dept list", ItemQuery{Dept: intPtr(3), Limit: 200}, 250 * time.Millisecond},
		{"low", ItemQuery{LowSet: true, Limit: 200}, 250 * time.Millisecond},
		{"sort name", ItemQuery{Sort: "name", Limit: 200}, 250 * time.Millisecond},
		{"sort qty", ItemQuery{Sort: "qty", Limit: 200}, 250 * time.Millisecond},
		{"sort updated", ItemQuery{Sort: "updated", Limit: 200}, 250 * time.Millisecond},
		{"scan bin", ItemQuery{Bin: intPtr(1101), Limit: 1000}, 250 * time.Millisecond},
	}
	for _, c := range cases {
		start = time.Now()
		page, err := db.Items(ctx, c.q)
		dur := time.Since(start)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		t.Logf("%-16s %-10v rows=%d total=%d capped=%v", c.name, dur, len(page.Rows), page.Total, page.Capped)
		if dur > c.limit {
			t.Errorf("%s took %v (want <= %v)", c.name, dur, c.limit)
		}
	}

	start = time.Now()
	st, err := db.Stats(ctx)
	statsDur := time.Since(start)
	if err != nil || st.Items != n {
		t.Fatalf("Stats items=%d err=%v, want %d", st.Items, err, n)
	}
	t.Logf("Stats %v items=%d pieces=%d bins=%d low=%d", statsDur, st.Items, st.Pieces, st.Bins, st.Low)
	if statsDur > 500*time.Millisecond {
		t.Errorf("Stats took %v (want <= 500ms)", statsDur)
	}

	// The inspector's per-item log lookup must use the cid index; create a few
	// thousand entries first so a missing index would be visible.
	start = time.Now()
	for i := 0; i < 2000; i++ {
		if _, err := db.AdjustQty(ctx, int64((i%100)+1), 1); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("2000 single AdjustQty: %v", time.Since(start))
	start = time.Now()
	logPage, err := db.Log(ctx, LogQuery{CID: int64Ptr(42), Limit: 4})
	logDur := time.Since(start)
	if err != nil || len(logPage.Rows) == 0 {
		t.Fatalf("Log cid rows=%d err=%v", len(logPage.Rows), err)
	}
	t.Logf("Log cid=42 %v rows=%d total=%d", logDur, len(logPage.Rows), logPage.Total)
	if logDur > 250*time.Millisecond {
		t.Errorf("Log by cid took %v (want <= 250ms)", logDur)
	}
}

func intPtr(n int) *int       { return &n }
func int64Ptr(n int64) *int64 { return &n }
