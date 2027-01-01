package store

import (
	"context"
	"errors"
	"sort"
	"testing"
)

func locMap(t *testing.T, db *SQLite, ctx context.Context, cid int64) map[int]int {
	t.Helper()
	locs, err := db.Locations(ctx, cid)
	if err != nil {
		t.Fatalf("Locations(%d): %v", cid, err)
	}
	out := map[int]int{}
	for _, l := range locs {
		out[l.Bin] = l.Qty
	}
	return out
}

func wantLoc(t *testing.T, got map[int]int, want map[int]int, label string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: locations=%v, want %v", label, got, want)
	}
	for bin, qty := range want {
		if got[bin] != qty {
			t.Fatalf("%s: locations=%v, want %v", label, got, want)
		}
	}
}

// assertLocationInvariants checks the multi-location source of truth: item
// rows mirror the sum/primary location and shelf_counts mirrors the aggregate
// of item_locations (the audit's split/primary drift blocker).
func assertLocationInvariants(t *testing.T, db *SQLite, ctx context.Context) {
	t.Helper()
	rows, err := db.db.QueryContext(ctx, `SELECT cid, bin, qty FROM items ORDER BY cid`)
	if err != nil {
		t.Fatal(err)
	}
	type itRow struct {
		cid, bin, qty int64
	}
	var items []itRow
	for rows.Next() {
		var r itRow
		if err := rows.Scan(&r.cid, &r.bin, &r.qty); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		items = append(items, r)
	}
	rows.Close()
	for _, it := range items {
		var sum, n, primaryQty int
		var primaryHit int
		if err := db.db.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(qty),0), COUNT(*) FROM item_locations WHERE cid=?`, it.cid).Scan(&sum, &n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			t.Fatalf("item %d has no locations", it.cid)
		}
		if int64(sum) != it.qty {
			t.Fatalf("item %d qty=%d locations sum=%d", it.cid, it.qty, sum)
		}
		_ = db.db.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(qty),0), COUNT(*) FROM item_locations WHERE cid=? AND bin=?`,
			it.cid, it.bin).Scan(&primaryQty, &primaryHit)
		if primaryHit == 0 {
			t.Fatalf("item %d primary bin %04d is not in locations", it.cid, it.bin)
		}
		if it.qty > 0 && primaryQty == 0 {
			t.Fatalf("item %d qty=%d but primary bin %04d empty", it.cid, it.qty, it.bin)
		}
	}
	var itemQty, itemCount int
	if err := db.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(qty),0), COUNT(*) FROM items`).Scan(&itemQty, &itemCount); err != nil {
		t.Fatal(err)
	}
	var shelfQty, shelfCount int
	if err := db.db.QueryRowContext(ctx,
		`SELECT COALESCE(SUM(qty),0), COALESCE(SUM(items),0) FROM shelf_counts`).Scan(&shelfQty, &shelfCount); err != nil {
		t.Fatal(err)
	}
	if shelfQty != itemQty || shelfCount != itemCount {
		t.Fatalf("shelf_counts qty/count=%d/%d, items=%d/%d", shelfQty, shelfCount, itemQty, itemCount)
	}
}

func TestM32MultiLocationSplitMoveUndo(t *testing.T) {
	db, ctx := openTestDB(t)
	it, err := db.AddItem(ctx, Item{Name: "M3 bolt", Bin: 1101, Qty: 10})
	if err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 10}, "initial")

	// Split 4 into another section; primary stays on the stocked home bin.
	if _, err := db.SplitStock(ctx, it.CID, 1202, 4); err != nil {
		t.Fatal(err)
	}
	got, _ := db.Item(ctx, it.CID)
	if got.Qty != 10 || got.Bin != 1101 {
		t.Fatalf("after split item=%+v", got)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 6, 1202: 4}, "after split")
	assertLocationInvariants(t, db, ctx)
	depts, _ := db.Depts(ctx)
	var d1qty, d1items int
	for _, d := range depts {
		if d.N == 1 {
			d1qty, d1items = d.Qty, d.Items
		}
	}
	if d1qty != 10 || d1items != 1 {
		t.Fatalf("dept1 after split = %d items %d pcs, want 1/10 (classification count)", d1items, d1qty)
	}

	// Take 7 consumes the primary 6 then 1 from the overflow bin and promotes it.
	if _, err := db.AdjustQty(ctx, it.CID, -7); err != nil {
		t.Fatal(err)
	}
	got, _ = db.Item(ctx, it.CID)
	if got.Qty != 3 || got.Bin != 1202 {
		t.Fatalf("after take item=%+v, want qty3 bin1202", got)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1202: 3}, "after take")
	assertLocationInvariants(t, db, ctx)
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 6, 1202: 4}, "undo take")
	got, _ = db.Item(ctx, it.CID)
	if got.Bin != 1101 || got.Qty != 10 {
		t.Fatalf("undo take item=%+v", got)
	}

	// Partial move from an overflow bin, and exact undo.
	if _, err := db.MoveStock(ctx, it.CID, 1202, 1301, 2); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 6, 1202: 2, 1301: 2}, "after move")
	assertLocationInvariants(t, db, ctx)
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 6, 1202: 4}, "undo move")

	// bin edit consolidates; undo restores the exact split.
	if _, err := db.UpdateItem(ctx, it.CID, map[string]any{"bin": 1501}); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1501: 10}, "move edit")
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 6, 1202: 4}, "undo move edit")
	got, _ = db.Item(ctx, it.CID)
	if got.Bin != 1101 || got.Qty != 10 {
		t.Fatalf("undo move edit item=%+v", got)
	}

	// qty edit shrinks overflow first, then primary; undo exact.
	if _, err := db.UpdateItem(ctx, it.CID, map[string]any{"qty": 7}); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 6, 1202: 1}, "qty edit")
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 6, 1202: 4}, "undo qty edit")

	// Count to a lower total and undo.
	if _, err := db.RecordCount(ctx, it.CID, 3, "shelf"); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 3}, "count")
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 6, 1202: 4}, "undo count")

	// Build consumes across the split and undo restores both bins.
	p, err := db.AddProject(ctx, "Bracket")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetBomLine(ctx, p.PID, it.CID, 8); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.BuildProject(ctx, p.PID, false); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1202: 2}, "build")
	assertLocationInvariants(t, db, ctx)
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 6, 1202: 4}, "undo build")

	// Delete + undo restores the split and the primary bin.
	if err := db.DeleteItem(ctx, it.CID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 6, 1202: 4}, "undo delete")
	got, _ = db.Item(ctx, it.CID)
	if got.Bin != 1101 || got.Qty != 10 {
		t.Fatalf("undo delete item=%+v", got)
	}

	// Merge combines distributions; undo restores both exact splits.
	dup, err := db.AddItem(ctx, Item{Name: "M3 bolt dup", Bin: 1202, Qty: 5})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MergeItems(ctx, it.CID, dup.CID); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 6, 1202: 9}, "merge")
	assertLocationInvariants(t, db, ctx)
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 6, 1202: 4}, "undo merge keep")
	wantLoc(t, locMap(t, db, ctx, dup.CID), map[int]int{1202: 5}, "undo merge drop")

	// A split itself undoes to the original one-bin placement.
	db2, ctx2 := openTestDB(t)
	x, _ := db2.AddItem(ctx2, Item{Name: "Washer", Bin: 1101, Qty: 10})
	if _, err := db2.SplitStock(ctx2, x.CID, 1202, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := db2.Undo(ctx2); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db2, ctx2, x.CID), map[int]int{1101: 10}, "undo split")
	assertLocationInvariants(t, db2, ctx2)
}

func TestM32RecursiveBOMCycleAndDeleteUndo(t *testing.T) {
	db, ctx := openTestDB(t)
	a, _ := db.AddItem(ctx, Item{Name: "Resistor", Bin: 1101, Qty: 20})
	b, _ := db.AddItem(ctx, Item{Name: "Capacitor", Bin: 1201, Qty: 10})
	sub, _ := db.AddProject(ctx, "Sub board")
	top, _ := db.AddProject(ctx, "Top assembly")
	if err := db.SetBomLine(ctx, sub.PID, a.CID, 2); err != nil {
		t.Fatal(err)
	}
	if err := db.SetBomLine(ctx, top.PID, b.CID, 1); err != nil {
		t.Fatal(err)
	}
	if err := db.SetProjectComponent(ctx, top.PID, sub.PID, 3); err != nil {
		t.Fatal(err)
	}
	lines, err := db.Bom(ctx, top.PID)
	if err != nil {
		t.Fatal(err)
	}
	needs := map[int64]int{}
	for _, l := range lines {
		needs[l.CID] = l.Need
	}
	if needs[a.CID] != 6 || needs[b.CID] != 1 {
		t.Fatalf("recursive needs=%v, want resistor 6 cap 1", needs)
	}
	// Self and cycle rejection.
	if err := db.SetProjectComponent(ctx, sub.PID, sub.PID, 1); err == nil {
		t.Fatal("self component should fail")
	}
	if err := db.SetProjectComponent(ctx, sub.PID, top.PID, 1); err == nil {
		t.Fatal("cycle component should fail")
	}
	if _, _, err := db.BuildProject(ctx, top.PID, false); err != nil {
		t.Fatal(err)
	}
	after, _ := db.Item(ctx, a.CID)
	afterB, _ := db.Item(ctx, b.CID)
	if after.Qty != 14 || afterB.Qty != 9 {
		t.Fatalf("after build resistor=%d cap=%d", after.Qty, afterB.Qty)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	after, _ = db.Item(ctx, a.CID)
	if after.Qty != 20 {
		t.Fatalf("undo build resistor=%d", after.Qty)
	}

	// Deleting the child project removes the parent link; undo restores link+BOM.
	if err := db.DeleteProject(ctx, sub.PID); err != nil {
		t.Fatal(err)
	}
	if comps, _ := db.ProjectComponents(ctx, top.PID); len(comps) != 0 {
		t.Fatalf("components after child delete = %+v", comps)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if comps, _ := db.ProjectComponents(ctx, top.PID); len(comps) != 1 || comps[0].ChildPID != sub.PID || comps[0].Qty != 3 {
		t.Fatalf("components after undo = %+v", comps)
	}
	lines, _ = db.Bom(ctx, top.PID)
	if len(lines) != 2 {
		t.Fatalf("top BOM after child undo = %+v", lines)
	}
	// Update component qty and undo.
	if err := db.SetProjectComponent(ctx, top.PID, sub.PID, 5); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	comps, _ := db.ProjectComponents(ctx, top.PID)
	if len(comps) != 1 || comps[0].Qty != 3 {
		t.Fatalf("component qty after undo = %+v", comps)
	}
	// Remove component and undo.
	if err := db.RemoveProjectComponent(ctx, top.PID, sub.PID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	comps, _ = db.ProjectComponents(ctx, top.PID)
	if len(comps) != 1 || comps[0].Qty != 3 {
		t.Fatalf("component after remove undo = %+v", comps)
	}
}

func TestM32AlternatesProjectDocsAndMigration(t *testing.T) {
	db, ctx := openTestDB(t)
	a, _ := db.AddItem(ctx, Item{Name: "10k 0805", Bin: 1101, Qty: 5})
	b, _ := db.AddItem(ctx, Item{Name: "10k 0603", Bin: 1102, Qty: 8})
	if err := db.AddAlternate(ctx, a.CID, b.CID); err != nil {
		t.Fatal(err)
	}
	if err := db.AddAlternate(ctx, a.CID, b.CID); err == nil {
		t.Fatal("duplicate alternate should fail")
	}
	if err := db.AddAlternate(ctx, a.CID, a.CID); err == nil {
		t.Fatal("self alternate should fail")
	}
	alts, err := db.Alternates(ctx, a.CID)
	if err != nil || len(alts) != 1 || alts[0].CID != b.CID {
		t.Fatalf("alternates=%+v err=%v", alts, err)
	}
	if err := db.RemoveAlternate(ctx, a.CID, b.CID); err != nil {
		t.Fatal(err)
	}
	if alts, _ := db.Alternates(ctx, a.CID); len(alts) != 0 {
		t.Fatalf("alternates after remove=%+v", alts)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if alts, _ := db.Alternates(ctx, a.CID); len(alts) != 1 {
		t.Fatalf("alternates after undo remove=%+v", alts)
	}
	// Deleting an item keeps its alternate links for undo (C-IDs never reuse).
	if err := db.DeleteItem(ctx, b.CID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if alts, _ := db.Alternates(ctx, a.CID); len(alts) != 1 || alts[0].CID != b.CID {
		t.Fatalf("alternates after item delete undo=%+v", alts)
	}

	p, _ := db.AddProject(ctx, "Controller")
	if _, err := db.AddProjectDoc(ctx, p.PID, "board.pdf", "application/pdf", []byte("%PDF-1.4 fake")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddProjectDoc(ctx, p.PID, "x.svg", "image/svg+xml", []byte("<svg/>")); err == nil {
		t.Fatal("active svg project doc should fail")
	}
	docs, err := db.ProjectDocs(ctx, p.PID)
	if err != nil || len(docs) != 1 || docs[0].PID != p.PID || docs[0].CID != 0 {
		t.Fatalf("docs=%+v err=%v", docs, err)
	}
	meta, data, err := db.Attachment(ctx, docs[0].ID)
	if err != nil || string(data) != "%PDF-1.4 fake" || meta.PID != p.PID {
		t.Fatalf("doc download meta=%+v data=%q err=%v", meta, data, err)
	}
	if err := db.DeleteAttachment(ctx, docs[0].ID); err != nil {
		t.Fatal(err)
	}
	if docs, _ := db.ProjectDocs(ctx, p.PID); len(docs) != 0 {
		t.Fatalf("docs after delete=%+v", docs)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	docs, _ = db.ProjectDocs(ctx, p.PID)
	if len(docs) != 1 || docs[0].Name != "board.pdf" {
		t.Fatalf("docs after undo delete=%+v", docs)
	}
	assertLocationInvariants(t, db, ctx)

	// Simulate a pre-M32 database: no item_locations, old schema version, and
	// verify reopen migrates/seeds rows and rebuilds shelf counters.
	if _, err := db.db.ExecContext(ctx, `DROP TRIGGER shelf_ai`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.ExecContext(ctx, `DROP TRIGGER shelf_ad`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.ExecContext(ctx, `DROP TRIGGER shelf_au`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.ExecContext(ctx, `DROP TABLE item_locations`); err != nil {
		t.Fatal(err)
	}
	// Also recreate the pre-M32 attachments table (no pid column) with one old
	// row so the v2->v3 ALTER path is exercised, not just the location seed.
	if _, err := db.db.ExecContext(ctx, `DROP TABLE attachments`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.ExecContext(ctx, `
		CREATE TABLE attachments (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  cid INTEGER NOT NULL,
		  name TEXT NOT NULL,
		  mime TEXT NOT NULL,
		  bytes INTEGER NOT NULL,
		  data BLOB NOT NULL,
		  added_at INTEGER NOT NULL
		)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.ExecContext(ctx,
		`INSERT INTO attachments(id,cid,name,mime,bytes,data,added_at) VALUES(99,?,?,?,?,?,?)`,
		a.CID, "old.pdf", "application/pdf", 3, []byte("pdf"), 123); err != nil {
		t.Fatal(err)
	}
	if _, err := db.db.ExecContext(ctx, `UPDATE meta SET value='2' WHERE key='schema_version'`); err != nil {
		t.Fatal(err)
	}
	path := db.Path()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenSQLite(path)
	if err != nil {
		t.Fatalf("reopen/migrate: %v", err)
	}
	defer reopened.Close()
	if v, _ := reopened.Meta(ctx, "schema_version"); v != "6" {
		t.Fatalf("schema_version after migration = %q", v)
	}
	ga := locMap(t, reopened, ctx, a.CID)
	gb := locMap(t, reopened, ctx, b.CID)
	if ga[1101] != 5 || gb[1102] != 8 {
		t.Fatalf("migrated locations a=%v b=%v", ga, gb)
	}
	assertLocationInvariants(t, reopened, ctx)
	if _, err := reopened.Locations(ctx, 9999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing item locations err=%v", err)
	}
	oldAtt, oldData, err := reopened.Attachment(ctx, 99)
	if err != nil || oldAtt.PID != 0 || oldAtt.CID != a.CID || string(oldData) != "pdf" {
		t.Fatalf("migrated old attachment = %+v data=%q err=%v", oldAtt, oldData, err)
	}
	// deterministic ordering for callers/tests
	locs, _ := reopened.Locations(ctx, a.CID)
	if !sort.SliceIsSorted(locs, func(i, j int) bool { return locs[i].Bin < locs[j].Bin }) {
		t.Fatalf("locations not bin-sorted: %+v", locs)
	}
}
