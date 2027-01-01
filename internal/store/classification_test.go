package store

import (
	"context"
	"path/filepath"
	"testing"
)

func deptCounts(t *testing.T, db *SQLite, ctx context.Context) map[int]Dept {
	t.Helper()
	depts, err := db.Depts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	out := map[int]Dept{}
	for _, d := range depts {
		out[d.N] = d
	}
	return out
}

func TestExplicitClassificationSeparateFromBinAndUndo(t *testing.T) {
	db, ctx := openTestDB(t)

	// Classified as dept 1 / section 4 but physically stored in bin 3201
	// (whose digits would normally mean dept 3 / section 2).
	mixed := Item{Name: "Mixed bin sensor", Bin: 3201, Qty: 6, Min: 1}
	mixed.SetClassification(1, 4)
	it, err := db.AddItem(ctx, mixed)
	if err != nil {
		t.Fatal(err)
	}
	if it.Dept() != 1 || it.Section() != 4 || it.Bin != 3201 {
		t.Fatalf("mixed item = %+v dept/sec=%d/%d", it, it.Dept(), it.Section())
	}
	// Another item in the same physical bin with default classification (dept 3/2).
	other, err := db.AddItem(ctx, Item{Name: "Metal bracket", Bin: 3201, Qty: 4})
	if err != nil {
		t.Fatal(err)
	}
	if other.Dept() != 3 || other.Section() != 2 {
		t.Fatalf("default classification = %d/%d, want 3/2", other.Dept(), other.Section())
	}

	// Home/department counters group by classification, not physical bin.
	counts := deptCounts(t, db, ctx)
	if counts[1].Items != 1 || counts[1].Qty != 6 {
		t.Fatalf("dept1 counts = %+v, want 1 item / 6 pcs", counts[1])
	}
	if counts[3].Items != 1 || counts[3].Qty != 4 {
		t.Fatalf("dept3 counts = %+v, want 1 item / 4 pcs", counts[3])
	}
	secs, err := db.Sections(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	foundSec := false
	for _, s := range secs {
		if s.Code == "14" {
			foundSec = s.Items == 1
		}
	}
	if !foundSec {
		t.Fatalf("section 14 count wrong: %+v", secs)
	}

	// Filtering by dept/sec follows classification; bin filter stays physical.
	page, err := db.Items(ctx, ItemQuery{Search: "Mixed bin", Dept: intPtr(1), Sec: intPtr(4)})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].CID != it.CID {
		t.Fatalf("classified dept query = %+v err=%v", page.Rows, err)
	}
	page, err = db.Items(ctx, ItemQuery{Search: "Mixed bin", Dept: intPtr(3)})
	if err != nil || len(page.Rows) != 0 {
		t.Fatalf("dept3 query should not include classified dept1 item: %+v", page.Rows)
	}
	page, err = db.Items(ctx, ItemQuery{Bin: intPtr(3201)})
	if err != nil || len(page.Rows) != 2 {
		t.Fatalf("physical bin query rows=%d err=%v, want 2", len(page.Rows), err)
	}
	// Search includes the explicit classification labels too.
	page, err = db.Items(ctx, ItemQuery{Search: "sensors"})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].CID != it.CID {
		t.Fatalf("classification label search = %+v err=%v", page.Rows, err)
	}

	// Clearing a classified section is refused while the item is classified there.
	if err := db.SetSection(ctx, "14", ""); err == nil {
		t.Fatal("expected refusal clearing section occupied by classified item")
	}

	// Reclassify without moving the physical bin; counts and search move too.
	updated, err := db.UpdateItem(ctx, it.CID, map[string]any{"dept": 2, "section": 1})
	if err != nil || updated.Dept() != 2 || updated.Section() != 1 || updated.Bin != 3201 {
		t.Fatalf("reclassified = %+v err=%v", updated, err)
	}
	counts = deptCounts(t, db, ctx)
	if counts[1].Items != 0 || counts[2].Items != 1 || counts[2].Qty != 6 {
		t.Fatalf("counts after reclassify d1=%+v d2=%+v", counts[1], counts[2])
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "sensors"}); len(page.Rows) != 0 {
		t.Fatalf("old classification label still indexed: %+v", page.Rows)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "bolts"}); len(page.Rows) != 1 || page.Rows[0].CID != it.CID {
		t.Fatalf("new classification label not indexed: %+v", page.Rows)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	back, _ := db.Item(ctx, it.CID)
	if back.Dept() != 1 || back.Section() != 4 || back.Bin != 3201 {
		t.Fatalf("undo reclassify = %+v dept/sec=%d/%d", back, back.Dept(), back.Section())
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	again, _ := db.Item(ctx, it.CID)
	if again.Dept() != 2 || again.Section() != 1 || again.Bin != 3201 {
		t.Fatalf("redo reclassify = %+v dept/sec=%d/%d", again, again.Dept(), again.Section())
	}

	// Moving physical stock keeps classification; deleting and undoing restores it.
	moved, err := db.UpdateItem(ctx, it.CID, map[string]any{"bin": 4101})
	if err != nil || moved.Bin != 4101 || moved.Dept() != 2 || moved.Section() != 1 {
		t.Fatalf("physical move changed classification: %+v err=%v", moved, err)
	}
	if err := db.DeleteItem(ctx, it.CID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	restored, _ := db.Item(ctx, it.CID)
	if restored.Bin != 4101 || restored.Dept() != 2 || restored.Section() != 1 {
		t.Fatalf("delete undo lost classification: %+v dept/sec=%d/%d", restored, restored.Dept(), restored.Section())
	}
	assertLocationInvariants(t, db, ctx)
}

func TestBulkAddExplicitClassificationCounter(t *testing.T) {
	db, ctx := openTestDB(t)
	items := []Item{
		{Name: "bulk classified one", Bin: 3201, Qty: 2},
		{Name: "bulk classified two", Bin: 3202, Qty: 3},
	}
	items[0].SetClassification(1, 4)
	items[1].SetClassification(1, 4)
	if n, err := db.BulkAdd(ctx, items, "classification.csv"); err != nil || n != 2 {
		t.Fatalf("BulkAdd n=%d err=%v", n, err)
	}
	counts := deptCounts(t, db, ctx)
	if counts[1].Items != 2 || counts[1].Qty != 5 || counts[3].Items != 0 {
		t.Fatalf("bulk classification counts d1=%+v d3=%+v", counts[1], counts[3])
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	counts = deptCounts(t, db, ctx)
	if counts[1].Items != 0 || counts[1].Qty != 0 {
		t.Fatalf("bulk undo left counts d1=%+v", counts[1])
	}
}

func TestClassificationMigrationFromV5BackfillsFromBin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v5.db")
	db, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := db.AddItem(ctx, Item{Name: "legacy resistor", Bin: 1101, Qty: 7}); err != nil {
		t.Fatal(err)
	}
	// Remove the v6 classification columns/triggers/indexes to simulate a v5 DB.
	for _, stmt := range []string{
		`DROP TRIGGER shelf_ai`,
		`DROP TRIGGER shelf_ad`,
		`DROP TRIGGER shelf_au`,
		`DROP INDEX idx_items_class_order`,
		`DROP INDEX idx_items_class_sec`,
		`ALTER TABLE items DROP COLUMN class_dept`,
		`ALTER TABLE items DROP COLUMN class_sec`,
		`UPDATE meta SET value='5' WHERE key='schema_version'`,
	} {
		if _, err := db.db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenSQLite(path)
	if err != nil {
		t.Fatalf("reopen v5: %v", err)
	}
	defer reopened.Close()
	if v, _ := reopened.Meta(ctx, "schema_version"); v != "6" {
		t.Fatalf("schema_version=%q, want 6", v)
	}
	it, err := reopened.Item(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if it.Dept() != 1 || it.Section() != 1 {
		t.Fatalf("migrated classification=%d/%d, want 1/1", it.Dept(), it.Section())
	}
	if counts := deptCounts(t, reopened, ctx); counts[1].Items != 1 || counts[1].Qty != 7 {
		t.Fatalf("migrated dept counts=%+v", counts[1])
	}
	// The migrated database accepts an explicit classification immediately.
	it2, err := reopened.AddItem(ctx, Item{Name: "new mixed", Bin: 3201, Qty: 1, ClassDept: intPtr(1), ClassSec: intPtr(4)})
	if err != nil || it2.Dept() != 1 || it2.Section() != 4 {
		t.Fatalf("post-migration add = %+v err=%v", it2, err)
	}
	if counts := deptCounts(t, reopened, ctx); counts[1].Items != 2 || counts[1].Qty != 8 {
		t.Fatalf("post-migration dept counts=%+v", counts[1])
	}
}
