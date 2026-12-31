package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestRevisionTracksMutationsUndoRedoAndSettings(t *testing.T) {
	ctx := context.Background()
	db, err := OpenSQLite(filepath.Join(t.TempDir(), "rev.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r0, err := db.Revision(ctx)
	if err != nil {
		t.Fatal(err)
	}
	it, err := db.AddItem(ctx, Item{Name: "resistor", Bin: 1101, Qty: 5, Min: 1})
	if err != nil {
		t.Fatal(err)
	}
	r1, _ := db.Revision(ctx)
	if r1 <= r0 {
		t.Fatalf("add did not bump revision: %d -> %d", r0, r1)
	}
	if _, err := db.AdjustQty(ctx, it.CID, -2); err != nil {
		t.Fatal(err)
	}
	r2, _ := db.Revision(ctx)
	if r2 <= r1 {
		t.Fatalf("take did not bump revision: %d -> %d", r1, r2)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	r3, _ := db.Revision(ctx)
	if r3 <= r2 {
		t.Fatalf("undo did not bump revision: %d -> %d", r2, r3)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	r4, _ := db.Revision(ctx)
	if r4 <= r3 {
		t.Fatalf("redo did not bump revision: %d -> %d", r3, r4)
	}
	if err := db.SetMeta(ctx, "shop_name", "Test Shop"); err != nil {
		t.Fatal(err)
	}
	r5, _ := db.Revision(ctx)
	if r5 <= r4 {
		t.Fatalf("SetMeta did not bump revision: %d -> %d", r4, r5)
	}
}

func TestRevisionMigratesExistingDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "rev.db")
	db, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.ExecContext(ctx, `DROP TRIGGER IF EXISTS sync_log_ai; DROP TRIGGER IF EXISTS sync_log_au; DROP TABLE IF EXISTS sync_state`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	before, err := reopened.Revision(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.AddItem(ctx, Item{Name: "wire", Bin: 1102, Qty: 1}); err != nil {
		t.Fatal(err)
	}
	after, err := reopened.Revision(ctx)
	if err != nil || after <= before {
		t.Fatalf("reopened revision did not bump: %d -> %d err=%v", before, after, err)
	}
}
