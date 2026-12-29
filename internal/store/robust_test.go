package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// The bulk-import fast path temporarily drops the INSERT triggers inside its
// transaction. That is only safe if FTS, shelf counters, undo and later writes all
// still behave as before; this test exercises each one after a bulk import.
func TestBulkAddFastPathIndexesCountersAndTriggers(t *testing.T) {
	db, ctx := openTestDB(t)

	items := make([]Item, 0, 300)
	wantPieces := 0
	for i := 0; i < 300; i++ {
		qty := i % 17
		wantPieces += qty
		items = append(items, Item{
			Name:  fmt.Sprintf("bulk widget %03d special-token-%03d", i, i),
			Bin:   (i%10)*1000 + ((i/10)%10)*100 + (i % 99) + 1,
			Qty:   qty,
			Min:   i % 3,
			Pkg:   "0603",
			Notes: fmt.Sprintf("shelf note %03d", i),
		})
	}
	if n, err := db.BulkAdd(ctx, items, "robust.csv"); err != nil || n != 300 {
		t.Fatalf("BulkAdd n=%d err=%v", n, err)
	}

	st, err := db.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Items != 300 || st.Pieces != wantPieces || st.Bins == 0 {
		t.Fatalf("stats after bulk = %+v, want items=300 pieces=%d", st, wantPieces)
	}
	depts, err := db.Depts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	deptItems := 0
	for _, d := range depts {
		deptItems += d.Items
	}
	if deptItems != 300 {
		t.Fatalf("department item sum = %d, want 300", deptItems)
	}

	// New rows are searchable through the trigram index, including unique tokens.
	page, err := db.Items(ctx, ItemQuery{Search: "special-token-299", Limit: 10})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].Name != "bulk widget 299 special-token-299" {
		t.Fatalf("bulk search = %+v err=%v", page.Rows, err)
	}

	// One-step undo removes the whole import (delete triggers must also be intact).
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	st, _ = db.Stats(ctx)
	if st.Items != 0 || st.Pieces != 0 {
		t.Fatalf("stats after bulk undo = %+v", st)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "special-token-299"}); len(page.Rows) != 0 {
		t.Fatalf("FTS still finds undone import row: %+v", page.Rows)
	}

	// Ordinary writes after BulkAdd still fire the recreated INSERT trigger and the
	// update/delete triggers, and their own undo payloads still work.
	it, err := db.AddItem(ctx, Item{Name: "after bulk zzz-token", Bin: 1101, Qty: 4, Min: 1})
	if err != nil {
		t.Fatal(err)
	}
	page, err = db.Items(ctx, ItemQuery{Search: "zzz-token", Limit: 10})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].CID != it.CID {
		t.Fatalf("post-bulk insert FTS = %+v err=%v", page.Rows, err)
	}
	if _, err := db.UpdateItem(ctx, it.CID, map[string]any{"name": "renamed yyy-token"}); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "zzz-token", Limit: 10}); len(page.Rows) != 0 {
		t.Fatalf("old token still indexed after update: %+v", page.Rows)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "yyy-token", Limit: 10}); len(page.Rows) != 1 {
		t.Fatalf("new token not indexed after update: %+v", page.Rows)
	}
	if err := db.DeleteItem(ctx, it.CID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "yyy-token", Limit: 10}); len(page.Rows) != 1 {
		t.Fatalf("undo delete did not re-index item: %+v", page.Rows)
	}

	// DDL inside a failed transaction rolls back triggers too, so a crashed import
	// can never leave an unindexed database behind.
	if err := db.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DROP TRIGGER items_fts_ai`); err != nil {
			return err
		}
		return errors.New("simulated failure after drop")
	}); err == nil {
		t.Fatal("expected simulated tx failure")
	}
	it2, err := db.AddItem(ctx, Item{Name: "rollback xyz-token", Bin: 1102, Qty: 1})
	if err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "xyz-token", Limit: 10}); len(page.Rows) != 1 || page.Rows[0].CID != it2.CID {
		t.Fatalf("trigger not restored after rollback: %+v", page.Rows)
	}
}

func TestBackupPublishesOnlyVerifiedFile(t *testing.T) {
	db, ctx := openTestDB(t)
	if _, err := db.AddItem(ctx, Item{Name: "backup widget", Bin: 1101, Qty: 2}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()

	// Existing destination is never overwritten or clobbered by a temp file.
	existing := filepath.Join(dir, "existing.db")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := db.Backup(ctx, existing); err == nil {
		t.Fatal("backup over existing destination should fail")
	}
	if b, _ := os.ReadFile(existing); string(b) != "keep" {
		t.Fatalf("existing destination changed: %q", b)
	}

	// A canceled backup must leave neither the final file nor a temp sibling behind.
	dest := filepath.Join(dir, "canceled.db")
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := db.Backup(canceled, dest); err == nil {
		t.Fatal("backup with canceled context should fail")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("failed backup published final path: err=%v", err)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, "*.tmp-*")); len(leftovers) != 0 {
		t.Fatalf("failed backup left temp files: %v", leftovers)
	}

	// A good backup appears only at the final path, is valid, and leaves no temp.
	good := filepath.Join(dir, "good.db")
	if err := db.Backup(ctx, good); err != nil {
		t.Fatal(err)
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, "*.tmp-*")); len(leftovers) != 0 {
		t.Fatalf("successful backup left temp files: %v", leftovers)
	}
	bdb, err := OpenSQLite(good)
	if err != nil {
		t.Fatal(err)
	}
	defer bdb.Close()
	if p, err := bdb.Items(ctx, ItemQuery{}); err != nil || len(p.Rows) != 1 || p.Rows[0].Name != "backup widget" {
		t.Fatalf("backup contents = %+v err=%v", p.Rows, err)
	}
}

func TestItemCursorPagingIsStable(t *testing.T) {
	db, ctx := openTestDB(t)
	items := make([]Item, 0, 37)
	for i := 0; i < 37; i++ {
		items = append(items, Item{
			Name: fmt.Sprintf("widget %02d", i%5), // duplicate names exercise cid tiebreak
			Bin:  1101 + (i % 4),
			Qty:  i,
		})
	}
	if _, err := db.BulkAdd(ctx, items, "cursor"); err != nil {
		t.Fatal(err)
	}
	all, err := db.Items(ctx, ItemQuery{Sort: "bin", Limit: MaxLimit})
	if err != nil || len(all.Rows) != 37 || all.NextCursor != "" {
		t.Fatalf("all rows=%d next=%q err=%v", len(all.Rows), all.NextCursor, err)
	}
	var paged []Item
	cursor := ""
	for pages := 0; pages < 20; pages++ {
		page, err := db.Items(ctx, ItemQuery{Sort: "bin", Limit: 7, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 37 || len(page.Rows) > 7 {
			t.Fatalf("page rows=%d total=%d", len(page.Rows), page.Total)
		}
		paged = append(paged, page.Rows...)
		if page.NextCursor == "" {
			break
		}
		if page.NextCursor == cursor {
			t.Fatal("cursor did not advance")
		}
		cursor = page.NextCursor
	}
	if len(paged) != len(all.Rows) {
		t.Fatalf("paged %d rows, want %d", len(paged), len(all.Rows))
	}
	for i := range all.Rows {
		if paged[i].CID != all.Rows[i].CID {
			t.Fatalf("row %d: paged cid=%d, full cid=%d", i, paged[i].CID, all.Rows[i].CID)
		}
	}
	// Continuation pages can skip the count; cursor still finds the remaining rows.
	first, _ := db.Items(ctx, ItemQuery{Sort: "bin", Limit: 7})
	noCount, err := db.Items(ctx, ItemQuery{Sort: "bin", Limit: 7, Cursor: first.NextCursor, SkipCount: true})
	if err != nil || noCount.Total != 0 || noCount.NextCursor == "" || len(noCount.Rows) == 0 {
		t.Fatalf("skip-count page rows=%d total=%d next=%q err=%v", len(noCount.Rows), noCount.Total, noCount.NextCursor, err)
	}

	// Cursor paging is only valid for default shelf order (not desc/approx/other sort).
	for _, q := range []ItemQuery{
		{Cursor: "not-a-cursor"},
		{Cursor: "x", Desc: true},
		{Cursor: "x", Sort: "name"},
		{Cursor: "x", Approx: true},
	} {
		if _, err := db.Items(ctx, q); err == nil {
			t.Fatalf("Items(%+v) should reject cursor", q)
		}
	}
}

func TestConcurrentWritersQueueWithImmediateTransactions(t *testing.T) {
	db, ctx := openTestDB(t)
	it, err := db.AddItem(ctx, Item{Name: "shared stock", Bin: 1101, Qty: 0})
	if err != nil {
		t.Fatal(err)
	}
	const workers, per = 8, 25
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for g := 0; g < workers; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < per; i++ {
				if _, err := db.AdjustQty(ctx, it.CID, 1); err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	// Readers run alongside the writers; WAL snapshots should never error or block.
	readErrs := make(chan error, 1)
	go func() {
		for i := 0; i < workers*per; i++ {
			if _, err := db.Items(ctx, ItemQuery{Search: "shared", Limit: 10}); err != nil {
				readErrs <- err
				return
			}
			if _, err := db.Stats(ctx); err != nil {
				readErrs <- err
				return
			}
		}
		readErrs <- nil
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent writer failed: %v", err)
	}
	if err := <-readErrs; err != nil {
		t.Fatalf("concurrent reader failed: %v", err)
	}
	got, err := db.Item(ctx, it.CID)
	if err != nil {
		t.Fatal(err)
	}
	if want := workers * per; got.Qty != want {
		t.Fatalf("qty after concurrent stock = %d, want %d (lost update)", got.Qty, want)
	}
	page, err := db.Log(ctx, LogQuery{CID: &it.CID, Limit: 1000})
	if err != nil || page.Total != workers*per+1 { // +1 for the add entry
		t.Fatalf("log entries after concurrent stock = %d err=%v, want %d", page.Total, err, workers*per+1)
	}
}
