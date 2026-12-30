package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestM33RedoBasicsAndBranching(t *testing.T) {
	db, ctx := openTestDB(t)
	it, err := db.AddItem(ctx, Item{Name: "Redo resistor", Bin: 1101, Qty: 10})
	if err != nil {
		t.Fatal(err)
	}
	// Undo add removes item + locations; redo restores same CID/data.
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Item(ctx, it.CID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("item still present after undo add: %v", err)
	}
	re, err := db.Redo(ctx)
	if err != nil || re.Undone {
		t.Fatalf("redo add = %+v err=%v", re, err)
	}
	got, err := db.Item(ctx, it.CID)
	if err != nil || got.Name != "Redo resistor" || got.Qty != 10 {
		t.Fatalf("redo add item=%+v err=%v", got, err)
	}
	wantLoc(t, locMap(t, db, ctx, it.CID), map[int]int{1101: 10}, "redo add")
	if _, err := db.Redo(ctx); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty redo err=%v", err)
	}

	// Multiple undo then redo runs oldest undone first (B then C).
	if _, err := db.UpdateItem(ctx, it.CID, map[string]any{"value": "10k"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AdjustQty(ctx, it.CID, -3); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil { // take
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil { // edit
		t.Fatal(err)
	}
	if got, _ := db.Item(ctx, it.CID); got.Qty != 10 || got.Value != "" {
		t.Fatalf("after two undos item=%+v", got)
	}
	// redo edit first, then take
	re, err = db.Redo(ctx)
	if err != nil || re.Op != "edit" {
		t.Fatalf("first redo = %+v err=%v", re, err)
	}
	if got, _ := db.Item(ctx, it.CID); got.Value != "10k" || got.Qty != 10 {
		t.Fatalf("after redo edit item=%+v", got)
	}
	re, err = db.Redo(ctx)
	if err != nil || re.Op != "take" {
		t.Fatalf("second redo = %+v err=%v", re, err)
	}
	if got, _ := db.Item(ctx, it.CID); got.Qty != 7 {
		t.Fatalf("after redo take item=%+v", got)
	}
	// Branching: undo take, then a new mutation clears redo.
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AdjustQty(ctx, it.CID, 5); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Redo(ctx); !errors.Is(err, ErrNotFound) {
		t.Fatalf("redo after branch err=%v, want ErrNotFound", err)
	}
	if got, _ := db.Item(ctx, it.CID); got.Qty != 15 {
		t.Fatalf("branch qty=%d, want 15", got.Qty)
	}
}

func TestM33RedoLocationsBuildCountMergeAndDelete(t *testing.T) {
	db, ctx := openTestDB(t)
	a, _ := db.AddItem(ctx, Item{Name: "Bolt", Bin: 1101, Qty: 10})
	b, _ := db.AddItem(ctx, Item{Name: "Nut", Bin: 1201, Qty: 8})
	// split + move + take + undo/redo each
	if _, err := db.SplitStock(ctx, a.CID, 1202, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := db.MoveStock(ctx, a.CID, 1202, 1301, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AdjustQty(ctx, a.CID, -7); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, a.CID), map[int]int{1202: 1, 1301: 2}, "take split")
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, a.CID), map[int]int{1101: 6, 1202: 2, 1301: 2}, "undo take")
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, a.CID), map[int]int{1202: 1, 1301: 2}, "redo take")
	if _, err := db.Undo(ctx); err != nil { // take again
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil { // move
		t.Fatal(err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, a.CID), map[int]int{1101: 6, 1202: 2, 1301: 2}, "redo move")
	assertLocationInvariants(t, db, ctx)

	// count -> undo -> redo
	if _, err := db.RecordCount(ctx, b.CID, 3, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := db.Item(ctx, b.CID); got.Qty != 8 {
		t.Fatalf("undo count qty=%d", got.Qty)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	gotB, _ := db.Item(ctx, b.CID)
	if gotB.Qty != 3 || gotB.CountedAt == nil {
		t.Fatalf("redo count item=%+v", gotB)
	}

	// build (recursive not needed here) -> undo -> redo consumes and restores split
	p, _ := db.AddProject(ctx, "Thing")
	if err := db.SetBomLine(ctx, p.PID, a.CID, 5); err != nil {
		t.Fatal(err)
	}
	if err := db.SetBomLine(ctx, p.PID, b.CID, 1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.BuildProject(ctx, p.PID, false); err != nil {
		t.Fatal(err)
	}
	beforeBuildA := map[int]int{1101: 1, 1202: 2, 1301: 2}
	beforeBuildB := map[int]int{1201: 2}
	wantLoc(t, locMap(t, db, ctx, a.CID), beforeBuildA, "after build A")
	wantLoc(t, locMap(t, db, ctx, b.CID), beforeBuildB, "after build B")
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, a.CID), map[int]int{1101: 6, 1202: 2, 1301: 2}, "undo build A")
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	wantLoc(t, locMap(t, db, ctx, a.CID), beforeBuildA, "redo build A")
	wantLoc(t, locMap(t, db, ctx, b.CID), beforeBuildB, "redo build B")
	if proj, _ := db.Project(ctx, p.PID); proj.Status != "building" {
		t.Fatalf("redo build status=%q", proj.Status)
	}

	// delete item -> undo -> redo delete
	dup, _ := db.AddItem(ctx, Item{Name: "Temp", Bin: 1501, Qty: 2})
	if err := db.DeleteItem(ctx, dup.CID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Item(ctx, dup.CID); err != nil {
		t.Fatalf("undo delete missing: %v", err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Item(ctx, dup.CID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("redo delete still exists: %v", err)
	}

	// merge -> undo -> redo
	m1, _ := db.AddItem(ctx, Item{Name: "Dup1", Bin: 1601, Qty: 4})
	m2, _ := db.AddItem(ctx, Item{Name: "Dup2", Bin: 1602, Qty: 3})
	if err := db.MergeItems(ctx, m1.CID, m2.CID); err != nil {
		t.Fatal(err)
	}
	if got, _ := db.Item(ctx, m1.CID); got.Qty != 7 {
		t.Fatalf("merged qty=%d", got.Qty)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatalf("redo merge: %v", err)
	}
	if got, _ := db.Item(ctx, m1.CID); got.Qty != 7 {
		t.Fatalf("redo merge qty=%d", got.Qty)
	}
	if _, err := db.Item(ctx, m2.CID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("redo merge drop exists: %v", err)
	}
}

func TestM33RedoProjectsExtrasImportsAndTokens(t *testing.T) {
	db, ctx := openTestDB(t)
	item, _ := db.AddItem(ctx, Item{Name: "Widget", Bin: 1101, Qty: 6})
	alt, _ := db.AddItem(ctx, Item{Name: "Alt", Bin: 1102, Qty: 2})
	// alternates
	if err := db.AddAlternate(ctx, item.CID, alt.CID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if alts, _ := db.Alternates(ctx, item.CID); len(alts) != 0 {
		t.Fatalf("undo alt add = %+v", alts)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if alts, _ := db.Alternates(ctx, item.CID); len(alts) != 1 {
		t.Fatalf("redo alt add = %+v", alts)
	}

	// attachments + photo + reminder
	if _, err := db.AddAttachment(ctx, item.CID, "doc.pdf", "application/pdf", []byte("%PDF")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if list, _ := db.Attachments(ctx, item.CID); len(list) != 0 {
		t.Fatalf("undo attach add = %+v", list)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if list, _ := db.Attachments(ctx, item.CID); len(list) != 1 || list[0].Name != "doc.pdf" {
		t.Fatalf("redo attach add = %+v", list)
	}
	if err := db.SetPhoto(ctx, item.CID, "image/png", []byte("PNGDATA")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Photo(ctx, item.CID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("undo photo set err=%v", err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, data, err := db.Photo(ctx, item.CID); err != nil || string(data) != "PNGDATA" {
		t.Fatalf("redo photo data=%q err=%v", data, err)
	}
	rm, _ := db.AddReminder(ctx, "check shelf", 1234567890, &item.CID)
	if err := db.DoneReminder(ctx, rm.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil { // undo done
		t.Fatal(err)
	}
	if _, err := db.Redo(ctx); err != nil { // redo done
		t.Fatal(err)
	}
	list, _ := db.Reminders(ctx, true)
	if len(list) != 1 || list[0].DoneAt == nil {
		t.Fatalf("redo reminder done = %+v", list)
	}
	if _, err := db.Undo(ctx); err != nil { // undo done again
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil { // undo add
		t.Fatal(err)
	}
	if list, _ := db.Reminders(ctx, true); len(list) != 0 {
		t.Fatalf("undo reminder add = %+v", list)
	}
	if _, err := db.Redo(ctx); err != nil { // redo add
		t.Fatal(err)
	}
	if list, _ := db.Reminders(ctx, true); len(list) != 1 || list[0].Text != "check shelf" {
		t.Fatalf("redo reminder add = %+v", list)
	}

	// project edit/add/delete, BOM, components, project docs
	p, _ := db.AddProject(ctx, "Board")
	if err := db.SetBomLine(ctx, p.PID, item.CID, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := db.UpdateProject(ctx, p.PID, map[string]any{"name": "Board v2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatalf("redo proj edit: %v", err)
	}
	if got, _ := db.Project(ctx, p.PID); got.Name != "Board v2" {
		t.Fatalf("redo proj edit name=%q", got.Name)
	}
	if _, err := db.AddProjectDoc(ctx, p.PID, "sch.pdf", "application/pdf", []byte("%PDF2")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if docs, _ := db.ProjectDocs(ctx, p.PID); len(docs) != 0 {
		t.Fatalf("undo proj doc=%+v", docs)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if docs, _ := db.ProjectDocs(ctx, p.PID); len(docs) != 1 {
		t.Fatalf("redo proj doc=%+v", docs)
	}
	sub, _ := db.AddProject(ctx, "Sub")
	if err := db.SetProjectComponent(ctx, p.PID, sub.PID, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if comps, _ := db.ProjectComponents(ctx, p.PID); len(comps) != 0 {
		t.Fatalf("undo component=%+v", comps)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if comps, _ := db.ProjectComponents(ctx, p.PID); len(comps) != 1 || comps[0].Qty != 3 {
		t.Fatalf("redo component=%+v", comps)
	}
	// Delete project then undo/redo.
	if err := db.DeleteProject(ctx, p.PID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Project(ctx, p.PID); err != nil {
		t.Fatalf("undo project delete: %v", err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Project(ctx, p.PID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("redo project delete: %v", err)
	}

	// token add/revoke undo/redo
	tok, secret, err := db.CreateAPIToken(ctx, "laptop", "editor")
	if err != nil || secret == "" {
		t.Fatalf("create token tok=%+v secret=%q err=%v", tok, secret, err)
	}
	if err := db.RevokeAPIToken(ctx, tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil { // undo revoke
		t.Fatal(err)
	}
	if _, err := db.AuthenticateToken(ctx, secret); err != nil {
		t.Fatalf("authenticate after undo revoke: %v", err)
	}
	if _, err := db.Redo(ctx); err != nil { // redo revoke
		t.Fatal(err)
	}
	if _, err := db.AuthenticateToken(ctx, secret); !errors.Is(err, ErrNotFound) {
		t.Fatalf("authenticate after redo revoke err=%v", err)
	}
	if _, err := db.Undo(ctx); err != nil { // undo revoke
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil { // undo token add
		t.Fatal(err)
	}
	if _, err := db.AuthenticateToken(ctx, secret); !errors.Is(err, ErrNotFound) {
		t.Fatalf("undo token add still authenticates: %v", err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AuthenticateToken(ctx, secret); err != nil {
		t.Fatalf("redo token add authentication: %v", err)
	}

	// bulk import undo/redo
	db2, ctx2 := openTestDB(t)
	n, err := db2.BulkAdd(ctx2, []Item{{Name: "Bulk1", Bin: 1101, Qty: 3}, {Name: "Bulk2", Bin: 1102, Qty: 4}}, "test.csv")
	if err != nil || n != 2 {
		t.Fatalf("bulk add n=%d err=%v", n, err)
	}
	if _, err := db2.Undo(ctx2); err != nil {
		t.Fatal(err)
	}
	if page, _ := db2.Items(ctx2, ItemQuery{}); len(page.Rows) != 0 {
		t.Fatalf("undo bulk left items=%d", len(page.Rows))
	}
	if _, err := db2.Redo(ctx2); err != nil {
		t.Fatal(err)
	}
	page, _ := db2.Items(ctx2, ItemQuery{Sort: "bin"})
	if len(page.Rows) != 2 || page.Rows[0].Name != "Bulk1" || page.Rows[1].Name != "Bulk2" || page.Rows[0].CID != 1 || page.Rows[1].CID != 2 {
		t.Fatalf("redo bulk rows=%+v", page.Rows)
	}
	assertLocationInvariants(t, db2, ctx2)
}

func TestM33SnapshotsVerifyAndOfflineRollback(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "live.db")
	db, err := OpenSQLite(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := db.AddItem(ctx, Item{Name: "Before rollback", Bin: 1101, Qty: 5}); err != nil {
		t.Fatal(err)
	}
	snapDir := SnapshotDir(t.TempDir())
	info, err := SnapshotCreate(ctx, snapDir, "before", db.Backup)
	if err != nil {
		t.Fatalf("snapshot create: %v", err)
	}
	if info.SHA256 == "" || info.SchemaVersion != "4" || info.Bytes <= 0 {
		t.Fatalf("snapshot info=%+v", info)
	}
	if list, _ := SnapshotList(snapDir); len(list) != 1 || list[0].File != info.File {
		t.Fatalf("snapshot list=%+v", list)
	}
	if verified, err := VerifySnapshotFile(filepath.Join(snapDir, info.File), &info); err != nil || verified.SchemaVersion != "4" {
		t.Fatalf("verify snapshot = %+v err=%v", verified, err)
	}
	// Add a second item after the snapshot, then close cleanly for offline rollback.
	if _, err := db.AddItem(ctx, Item{Name: "After snapshot", Bin: 1102, Qty: 2}); err != nil {
		t.Fatal(err)
	}
	// While the DB handle is open, WAL sidecars make rollback refuse.
	if _, err := RollbackOffline(ctx, dbPath, snapDir, info.File); err == nil {
		t.Fatal("rollback should refuse while database is open/WAL sidecars exist")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	res, err := RollbackOffline(ctx, dbPath, snapDir, info.Name)
	if err != nil {
		t.Fatalf("rollback offline: %v", err)
	}
	if res.Snapshot.File != info.File || res.SafetyPath == "" || res.Safety.Bytes <= 0 {
		t.Fatalf("rollback result=%+v", res)
	}
	// Restored DB must contain only the snapshot's state.
	db2, err := OpenSQLite(dbPath)
	if err != nil {
		t.Fatalf("open restored: %v", err)
	}
	page, _ := db2.Items(ctx, ItemQuery{Sort: "bin"})
	if len(page.Rows) != 1 || page.Rows[0].Name != "Before rollback" {
		t.Fatalf("restored rows=%+v", page.Rows)
	}
	_ = db2.Close()
	// Safety backup must hold the pre-rollback state (both items).
	safetyDB, err := OpenSQLite(res.SafetyPath)
	if err != nil {
		t.Fatalf("open safety: %v", err)
	}
	spage, _ := safetyDB.Items(ctx, ItemQuery{Sort: "bin"})
	if len(spage.Rows) != 2 || spage.Rows[1].Name != "After snapshot" {
		t.Fatalf("safety rows=%+v", spage.Rows)
	}
	_ = safetyDB.Close()
	// Tampered snapshot fails verification and rollback leaves live DB untouched.
	snapPath := filepath.Join(snapDir, info.File)
	if err := os.WriteFile(snapPath, []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifySnapshotFile(snapPath, &info); err == nil {
		t.Fatal("tampered snapshot verified")
	}
	if _, err := RollbackOffline(ctx, dbPath, snapDir, info.File); err == nil {
		t.Fatal("rollback of tampered snapshot should fail")
	}
}

func TestM33RedoDeleteBranchesAndLegacyImport(t *testing.T) {
	db, ctx := openTestDB(t)
	it, _ := db.AddItem(ctx, Item{Name: "Branch item", Bin: 1101, Qty: 4})
	alt, _ := db.AddItem(ctx, Item{Name: "Other item", Bin: 1102, Qty: 1})

	// attach add/delete/undo/redo
	at, err := db.AddAttachment(ctx, it.CID, "a.pdf", "application/pdf", []byte("%PDF-A"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteAttachment(ctx, at.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatalf("redo attach del: %v", err)
	}
	if list, _ := db.Attachments(ctx, it.CID); len(list) != 0 {
		t.Fatalf("redo attach del left %+v", list)
	}

	// photo set/delete/undo/redo
	if err := db.SetPhoto(ctx, it.CID, "image/png", []byte("PNG-B")); err != nil {
		t.Fatal(err)
	}
	if err := db.DeletePhoto(ctx, it.CID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatalf("redo photo del: %v", err)
	}
	if _, _, err := db.Photo(ctx, it.CID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("redo photo del left photo: %v", err)
	}

	// alternate remove -> undo -> redo
	if err := db.AddAlternate(ctx, it.CID, alt.CID); err != nil {
		t.Fatal(err)
	}
	if err := db.RemoveAlternate(ctx, it.CID, alt.CID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if alts, _ := db.Alternates(ctx, it.CID); len(alts) != 0 {
		t.Fatalf("redo alt del left %+v", alts)
	}

	// project BOM/component/doc delete branches
	p, _ := db.AddProject(ctx, "P1")
	sub, _ := db.AddProject(ctx, "P2")
	if err := db.SetBomLine(ctx, p.PID, it.CID, 2); err != nil {
		t.Fatal(err)
	}
	if err := db.RemoveBomLine(ctx, p.PID, it.CID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatalf("redo bom del: %v", err)
	}
	if bom, _ := db.Bom(ctx, p.PID); len(bom) != 0 {
		t.Fatalf("redo bom del left %+v", bom)
	}
	if err := db.SetProjectComponent(ctx, p.PID, sub.PID, 2); err != nil {
		t.Fatal(err)
	}
	if err := db.RemoveProjectComponent(ctx, p.PID, sub.PID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatalf("redo component del: %v", err)
	}
	if comps, _ := db.ProjectComponents(ctx, p.PID); len(comps) != 0 {
		t.Fatalf("redo component del left %+v", comps)
	}
	doc, err := db.AddProjectDoc(ctx, p.PID, "p.pdf", "application/pdf", []byte("%PDF-P"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteAttachment(ctx, doc.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatalf("redo project doc del: %v", err)
	}
	if docs, _ := db.ProjectDocs(ctx, p.PID); len(docs) != 0 {
		t.Fatalf("redo project doc del left %+v", docs)
	}

	// legacy import undo/redo keeps original C-IDs and locations
	db2, ctx2 := openTestDB(t)
	n, err := db2.ImportLegacyItems(ctx2, []Item{{CID: 42, Name: "Legacy", Bin: 1201, Qty: 7}, {CID: 43, Name: "Legacy2", Bin: 1202, Qty: 2}}, "legacy.json")
	if err != nil || n != 2 {
		t.Fatalf("legacy import n=%d err=%v", n, err)
	}
	if _, err := db2.Undo(ctx2); err != nil {
		t.Fatal(err)
	}
	if page, _ := db2.Items(ctx2, ItemQuery{}); len(page.Rows) != 0 {
		t.Fatalf("undo legacy left %d items", len(page.Rows))
	}
	if _, err := db2.Redo(ctx2); err != nil {
		t.Fatalf("redo legacy import: %v", err)
	}
	page, _ := db2.Items(ctx2, ItemQuery{Sort: "bin"})
	if len(page.Rows) != 2 || page.Rows[0].CID != 42 || page.Rows[0].Qty != 7 || page.Rows[1].CID != 43 {
		t.Fatalf("redo legacy rows=%+v", page.Rows)
	}
	assertLocationInvariants(t, db2, ctx2)
}
