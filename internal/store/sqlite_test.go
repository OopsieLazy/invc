package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func openTestDB(t *testing.T) (*SQLite, context.Context) {
	t.Helper()
	db, err := OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, context.Background()
}

func TestCRUDUndoPermanentIDsAndOperator(t *testing.T) {
	db, ctx := openTestDB(t)
	who := WithOperator(ctx, "dave")
	it, err := db.AddItem(who, Item{Name: "Resistor 10k", Bin: 1101, Qty: 10, Min: 2})
	if err != nil {
		t.Fatal(err)
	}
	if it.CID != 1 {
		t.Fatalf("first cid = %d, want 1", it.CID)
	}
	if it.Dept() != 1 || it.Section() != 1 {
		t.Fatalf("dept/section = %d/%d, want 1/1", it.Dept(), it.Section())
	}
	// take + undo puts stock back (store clamps at zero for take)
	it, err = db.AdjustQty(ctx, it.CID, -4)
	if err != nil || it.Qty != 6 {
		t.Fatalf("after take qty=%d err=%v", it.Qty, err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	it, _ = db.Item(ctx, it.CID)
	if it.Qty != 10 {
		t.Fatalf("undo take qty = %d, want 10", it.Qty)
	}
	// edit + undo
	it, err = db.UpdateItem(ctx, it.CID, map[string]any{"bin": 1202, "qty": 7})
	if err != nil || it.Bin != 1202 || it.Qty != 7 {
		t.Fatalf("after edit bin=%d qty=%d err=%v", it.Bin, it.Qty, err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	it, _ = db.Item(ctx, it.CID)
	if it.Bin != 1101 || it.Qty != 10 {
		t.Fatalf("undo edit bin=%d qty=%d, want 1101/10", it.Bin, it.Qty)
	}
	// delete then undo restores the SAME cid and fields
	before := it
	if err := db.DeleteItem(ctx, it.CID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Item(ctx, it.CID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted item still present: %v", err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	restored, err := db.Item(ctx, it.CID)
	if err != nil || restored.CID != before.CID || restored.Name != before.Name || restored.Bin != before.Bin || restored.Qty != before.Qty {
		t.Fatalf("restored = %+v err=%v", restored, err)
	}
	// IDs are never reused even after delete
	tmp, err := db.AddItem(ctx, Item{Name: "temp", Bin: 1101, Qty: 1})
	if err != nil {
		t.Fatal(err)
	}
	if tmp.CID <= it.CID {
		t.Fatalf("new cid %d reused/behind %d", tmp.CID, it.CID)
	}
	if err := db.DeleteItem(ctx, tmp.CID); err != nil {
		t.Fatal(err)
	}
	next, err := db.AddItem(ctx, Item{Name: "next", Bin: 1101, Qty: 1})
	if err != nil {
		t.Fatal(err)
	}
	if next.CID <= tmp.CID {
		t.Fatalf("cid %d reused after delete of %d", next.CID, tmp.CID)
	}

	// attributed log
	page, err := db.Log(ctx, LogQuery{Operator: "DAVE", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total == 0 {
		t.Fatal("expected attributed log entries for dave (case-insensitive)")
	}
	for _, e := range page.Rows {
		if e.Operator != "dave" {
			t.Fatalf("filtered log has operator %q", e.Operator)
		}
	}
}

func TestDeweyBinsSearchAndLayout(t *testing.T) {
	db, ctx := openTestDB(t)
	b1, err := db.NextFreeBin(ctx, 1, 1)
	if err != nil || b1 != 1101 {
		t.Fatalf("next free bin = %d err=%v, want 1101", b1, err)
	}
	_, _ = db.AddItem(ctx, Item{Name: "Resistor 10kΩ", Bin: 1101, Qty: 5})
	b2, err := db.NextFreeBin(ctx, 1, 1)
	if err != nil || b2 != 1102 {
		t.Fatalf("second next free bin = %d err=%v, want 1102", b2, err)
	}
	_, _ = db.AddItem(ctx, Item{Name: "Capacitor 100µF", Bin: 1201, Qty: 3, Min: 3})

	// normalization: typing plain keyboard equivalents finds unit characters
	for _, q := range []string{"10kohm", "100uf", "resistor", "RESISTOR"} {
		page, err := db.Items(ctx, ItemQuery{Search: q})
		if err != nil || len(page.Rows) == 0 {
			t.Fatalf("search %q found %d rows, err=%v", q, len(page.Rows), err)
		}
	}
	depts, err := db.Depts(ctx)
	if err != nil || len(depts) != 10 {
		t.Fatalf("depts len=%d err=%v", len(depts), err)
	}
	if depts[1].Items != 2 || depts[1].Qty != 8 {
		t.Fatalf("dept 1 counters = %+v, want 2 items/8 pcs", depts[1])
	}
	// low stock includes qty <= min
	page, err := db.Items(ctx, ItemQuery{LowSet: true})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].Bin != 1201 {
		t.Fatalf("low query = %+v err=%v", page.Rows, err)
	}
	// rename shelf, then search by shelf label finds the item in it
	if err := db.SetSection(ctx, "11", "PRECISION RESISTORS"); err != nil {
		t.Fatal(err)
	}
	page, err = db.Items(ctx, ItemQuery{Search: "precision"})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].CID != 1 {
		t.Fatalf("search by section label rows=%d err=%v", len(page.Rows), err)
	}
	// renaming a non-empty section to empty is refused
	if err := db.SetSection(ctx, "11", ""); err == nil {
		t.Fatal("expected refusal clearing non-empty section")
	}
	if err := db.SetDept(ctx, 1, "ELECTRONICS"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMeta(ctx, "shop_name", "Test Shop"); err != nil {
		t.Fatal(err)
	}
	if v, err := db.Meta(ctx, "shop_name"); err != nil || v != "Test Shop" {
		t.Fatalf("meta = %q err=%v", v, err)
	}
}

func TestProjectBuildIsAtomicAndOneUndo(t *testing.T) {
	db, ctx := openTestDB(t)
	a, _ := db.AddItem(ctx, Item{Name: "ESP32", Bin: 1601, Qty: 3})
	b, _ := db.AddItem(ctx, Item{Name: "Resistor 10kΩ", Bin: 1101, Qty: 10})
	p, err := db.AddProject(ctx, "Drone")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetBomLine(ctx, p.PID, a.CID, 2); err != nil {
		t.Fatal(err)
	}
	if err := db.SetBomLine(ctx, p.PID, b.CID, 20); err != nil {
		t.Fatal(err)
	}
	logBefore, _ := db.Log(ctx, LogQuery{Limit: 100})
	taken, short, err := db.BuildProject(ctx, p.PID, false)
	if !ErrShort(err) || taken != 0 || len(short) != 1 || short[0].CID != b.CID {
		t.Fatalf("short build taken=%d short=%+v err=%v", taken, short, err)
	}
	// nothing changed on refusal
	gotA, _ := db.Item(ctx, a.CID)
	gotP, _ := db.Project(ctx, p.PID)
	if gotA.Qty != 3 || gotP.Status != "planning" {
		t.Fatalf("refused build changed state: qty=%d status=%s", gotA.Qty, gotP.Status)
	}
	logAfter, _ := db.Log(ctx, LogQuery{Limit: 100})
	if logAfter.Total != logBefore.Total {
		t.Fatalf("refused build wrote log entries (%d -> %d)", logBefore.Total, logAfter.Total)
	}
	// partial build takes only what is available, then undo restores everything
	// and the status in one step.
	taken, short, err = db.BuildProject(ctx, p.PID, true)
	if err != nil || taken != 12 || len(short) != 1 {
		t.Fatalf("partial build taken=%d short=%+v err=%v", taken, short, err)
	}
	gotA, _ = db.Item(ctx, a.CID)
	gotB, _ := db.Item(ctx, b.CID)
	gotP, _ = db.Project(ctx, p.PID)
	if gotA.Qty != 1 || gotB.Qty != 0 || gotP.Status != "building" {
		t.Fatalf("after partial build a=%d b=%d status=%s", gotA.Qty, gotB.Qty, gotP.Status)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	gotA, _ = db.Item(ctx, a.CID)
	gotB, _ = db.Item(ctx, b.CID)
	gotP, _ = db.Project(ctx, p.PID)
	if gotA.Qty != 3 || gotB.Qty != 10 || gotP.Status != "planning" {
		t.Fatalf("after one undo a=%d b=%d status=%s", gotA.Qty, gotB.Qty, gotP.Status)
	}
	// full build after restocking, then one undo
	_, _ = db.UpdateItem(ctx, b.CID, map[string]any{"qty": 30})
	taken, short, err = db.BuildProject(ctx, p.PID, false)
	if err != nil || taken != 22 || len(short) != 0 {
		t.Fatalf("full build taken=%d short=%+v err=%v", taken, short, err)
	}
	gotB, _ = db.Item(ctx, b.CID)
	if gotB.Qty != 10 {
		t.Fatalf("after build b qty=%d, want 10", gotB.Qty)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	gotB, _ = db.Item(ctx, b.CID)
	if gotB.Qty != 30 {
		t.Fatalf("after build undo b qty=%d, want 30", gotB.Qty)
	}
}

func TestBulkAddDeleteCountBackupAndMerge(t *testing.T) {
	db, ctx := openTestDB(t)
	items := []Item{{Name: "A", Bin: 1101, Qty: 2}, {Name: "B", Bin: 1102, Qty: 3}}
	n, err := db.BulkAdd(ctx, items, "test.csv")
	if err != nil || n != 2 {
		t.Fatalf("bulk add n=%d err=%v", n, err)
	}
	page, _ := db.Items(ctx, ItemQuery{Sort: "bin"})
	if len(page.Rows) != 2 || page.Rows[0].CID != 1 || page.Rows[1].CID != 2 {
		t.Fatalf("bulk rows = %+v", page.Rows)
	}
	// undo bulk import removes the whole block in one step
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	page, _ = db.Items(ctx, ItemQuery{})
	if len(page.Rows) != 0 {
		t.Fatalf("after bulk undo rows = %d", len(page.Rows))
	}
	// count logs discrepancy and undo restores qty
	it, _ := db.AddItem(ctx, Item{Name: "Widget", Bin: 1101, Qty: 9})
	if _, err := db.RecordCount(ctx, it.CID, 7, "shelf"); err != nil {
		t.Fatal(err)
	}
	cl, _ := db.CountLog(ctx, 10)
	if len(cl) != 1 || cl[0].Expected != 9 || cl[0].Actual != 7 {
		t.Fatalf("countlog = %+v", cl)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	it, _ = db.Item(ctx, it.CID)
	if it.Qty != 9 {
		t.Fatalf("undo count qty=%d, want 9", it.Qty)
	}
	// merge adds quantities and undo restores both rows/ids
	dup, _ := db.AddItem(ctx, Item{Name: "Widget", Bin: 1102, Qty: 4})
	if err := db.MergeItems(ctx, it.CID, dup.CID); err != nil {
		t.Fatal(err)
	}
	kept, _ := db.Item(ctx, it.CID)
	if kept.Qty != 13 {
		t.Fatalf("merged qty=%d, want 13", kept.Qty)
	}
	if _, err := db.Item(ctx, dup.CID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("dropped item still exists: %v", err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Item(ctx, dup.CID); err != nil {
		t.Fatalf("undo merge did not restore dropped id: %v", err)
	}
	// backup is a usable copy
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := db.Backup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	bdb, err := OpenSQLite(backup)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	defer bdb.Close()
	bpage, err := bdb.Items(ctx, ItemQuery{})
	if err != nil || len(bpage.Rows) != 2 {
		t.Fatalf("backup rows=%d err=%v", len(bpage.Rows), err)
	}
	if err := db.MergeItems(ctx, 1, 1); err == nil {
		t.Fatal("merging item into itself should fail")
	}
}
