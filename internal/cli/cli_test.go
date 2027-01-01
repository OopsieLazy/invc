package cli

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"invc/internal/config"
	"invc/internal/store"
)

func testApp(t *testing.T) (*App, *store.SQLite) {
	t.Helper()
	t.Setenv("INVC_DATA_DIR", t.TempDir())
	db, err := store.OpenSQLite(filepath.Join(t.TempDir(), "cli.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var out bytes.Buffer
	app := New(db, config.Config{Operator: "tester"}, &out, strings.NewReader(""), false,
		"test", "source", config.DataDir())
	return app, db
}

func (a *App) buf() *bytes.Buffer { return a.Out.(*bytes.Buffer) }

func (a *App) runLine(t *testing.T, line string) (string, error) {
	t.Helper()
	a.buf().Reset()
	args, err := SplitArgs(line)
	if err != nil {
		t.Fatalf("split %q: %v", line, err)
	}
	err = a.Exec(args)
	return a.buf().String(), err
}

func TestAddSameNameBinStocksAndAmountCommands(t *testing.T) {
	a, db := testApp(t)
	ctx := a.ctx()

	if _, err := a.runLine(t, `add "10k resistor" x10 @1101`); err != nil {
		t.Fatal(err)
	}
	// Exact same normalized name in the same bin updates qty instead of duplicating.
	out, err := a.runLine(t, `add "10K RESISTOR" x5 @1101`)
	if err != nil || !strings.Contains(out, "C-001") || !strings.Contains(out, "qty 15") {
		t.Fatalf("duplicate add out=%q err=%v", out, err)
	}
	page, err := db.Items(ctx, store.ItemQuery{})
	if err != nil || page.Total != 1 {
		t.Fatalf("duplicate add created extra item: total=%d err=%v", page.Total, err)
	}
	// Undo of the stock-style add restores the old qty, not a deleted duplicate.
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if it, err := db.Item(ctx, 1); err != nil || it.Qty != 10 {
		t.Fatalf("undo duplicate add item=%+v err=%v", it, err)
	}
	// Explicit different bin still creates a separate item.
	if _, err := a.runLine(t, `add "10k resistor" x2 @1102`); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, store.ItemQuery{}); page.Total != 2 {
		t.Fatalf("different-bin add total=%d, want 2", page.Total)
	}
	// Without @bin, an exact matching item in the classified section is stocked.
	if _, err := a.runLine(t, `add "M3 bolt" x4`); err != nil {
		t.Fatal(err)
	}
	first, err := db.Items(ctx, store.ItemQuery{Search: "M3 bolt", Limit: 5})
	if err != nil || len(first.Rows) != 1 {
		t.Fatalf("first M3 bolt rows=%+v err=%v", first.Rows, err)
	}
	boltCID := first.Rows[0].CID
	out, err = a.runLine(t, `add "M3 bolt" x3`)
	if err != nil || !strings.Contains(out, "qty 7") {
		t.Fatalf("no-bin duplicate add out=%q err=%v", out, err)
	}
	if bolt, err := db.Item(ctx, boltCID); err != nil || bolt.Qty != 7 {
		t.Fatalf("no-bin duplicate bolt=%+v err=%v", bolt, err)
	}
	// Updates on an existing stock item: stock adds, edit qty sets exact.
	if _, err := a.runLine(t, `add "ESP32 DevKit" x2 @1601`); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, `stock "esp32 devkit" 3`); err != nil || !strings.Contains(out, "qty 5") {
		t.Fatalf("stock by unique name out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, `edit "ESP32 DevKit" qty=25`); err != nil || !strings.Contains(out, "qty 25") {
		t.Fatalf("edit qty by unique name out=%q err=%v", out, err)
	}
	// Ambiguous name stays a clear error instead of guessing the wrong item.
	if _, err := a.runLine(t, `stock "10k resistor" 1`); err == nil || !strings.Contains(err.Error(), "matches 2 items") {
		t.Fatalf("ambiguous name err=%v", err)
	}
}

func TestAddSameNameDifferentClassificationDoesNotMerge(t *testing.T) {
	a, db := testApp(t)
	ctx := a.ctx()

	if _, err := a.runLine(t, `add "sensor board" x3 @3201 --dept 1 --section 4`); err != nil {
		t.Fatal(err)
	}
	// Same name and physical bin but a different explicit classification must
	// create a separate item instead of merging qty into C-001.
	out, err := a.runLine(t, `add "sensor board" x2 @3201 --dept 2 --section 1`)
	if err != nil || !strings.Contains(out, "C-002") || !strings.Contains(out, "qty 2") {
		t.Fatalf("different classification add out=%q err=%v", out, err)
	}
	page, err := db.Items(ctx, store.ItemQuery{})
	if err != nil || page.Total != 2 {
		t.Fatalf("items after different classification add total=%d err=%v", page.Total, err)
	}
	// Matching the explicit classification merges into the right item.
	out, err = a.runLine(t, `add "sensor board" x5 @3201 --dept 2 --section 1`)
	if err != nil || !strings.Contains(out, "C-002") || !strings.Contains(out, "qty 7") {
		t.Fatalf("matching classification add out=%q err=%v", out, err)
	}
	if page, _ := db.Items(ctx, store.ItemQuery{}); page.Total != 2 {
		t.Fatalf("matching classification created duplicate total=%d", page.Total)
	}
	if got, _ := db.Item(ctx, 1); got.Qty != 3 || got.Dept() != 1 || got.Section() != 4 {
		t.Fatalf("C-001 changed unexpectedly: %+v dept/sec=%d/%d", got, got.Dept(), got.Section())
	}
	// Same name/bin with no explicit flags derives dept 3/section 2 from bin
	// 3201, so it also stays separate from the explicitly classified items.
	out, err = a.runLine(t, `add "sensor board" x1 @3201`)
	if err != nil || !strings.Contains(out, "C-003") || !strings.Contains(out, "qty 1") {
		t.Fatalf("default classification add out=%q err=%v", out, err)
	}
	if got, _ := db.Item(ctx, 3); got.Dept() != 3 || got.Section() != 2 {
		t.Fatalf("C-003 class=%d/%d, want 3/2", got.Dept(), got.Section())
	}
}

func TestClassificationIndependentOfPhysicalBin(t *testing.T) {
	a, db := testApp(t)
	ctx := a.ctx()

	// Classified dept 1 / section 4 but physically in dept 3's bin 3201.
	out, err := a.runLine(t, `add "sensor board" x3 @3201 --dept 1 --section 4 --min 1`)
	if err != nil || !strings.Contains(out, "3201") || !strings.Contains(out, "qty 3") {
		t.Fatalf("classified add out=%q err=%v", out, err)
	}
	it, err := db.Item(ctx, 1)
	if err != nil || it.Bin != 3201 || it.Dept() != 1 || it.Section() != 4 {
		t.Fatalf("stored item=%+v dept/sec=%d/%d err=%v", it, it.Dept(), it.Section(), err)
	}
	out, err = a.runLine(t, "info C-001")
	if err != nil || !strings.Contains(out, "bin      3201") || !strings.Contains(out, "class    1 / 4") {
		t.Fatalf("info out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "list 14"); err != nil || !strings.Contains(out, "sensor board") {
		t.Fatalf("list classified section out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "list 32"); err != nil || strings.Contains(out, "sensor board") {
		t.Fatalf("list physical bin's section should not include item: %q err=%v", out, err)
	}
	// Adding the same classified item without @bin reuses the classified section.
	out, err = a.runLine(t, `add "sensor board" x2`)
	if err != nil || !strings.Contains(out, "C-001") || !strings.Contains(out, "qty 5") {
		t.Fatalf("no-bin classified duplicate out=%q err=%v", out, err)
	}
	// Reclassify without moving the bin; undo restores the old classification.
	out, err = a.runLine(t, "edit C-001 dept=2 section=1")
	if err != nil || !strings.Contains(out, "C-001") {
		t.Fatalf("edit classification out=%q err=%v", out, err)
	}
	if it, _ := db.Item(ctx, 1); it.Bin != 3201 || it.Dept() != 2 || it.Section() != 1 {
		t.Fatalf("after edit item=%+v dept/sec=%d/%d", it, it.Dept(), it.Section())
	}
	if out, err := a.runLine(t, "list 21"); err != nil || !strings.Contains(out, "sensor board") {
		t.Fatalf("list new classified section out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "list 14"); err != nil || strings.Contains(out, "sensor board") {
		t.Fatalf("list old classified section should not include item: %q err=%v", out, err)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if it, _ := db.Item(ctx, 1); it.Dept() != 1 || it.Section() != 4 || it.Bin != 3201 {
		t.Fatalf("undo edit item=%+v dept/sec=%d/%d", it, it.Dept(), it.Section())
	}
	if _, err := a.runLine(t, "redo"); err != nil {
		t.Fatal(err)
	}
	if it, _ := db.Item(ctx, 1); it.Dept() != 2 || it.Section() != 1 {
		t.Fatalf("redo edit item=%+v dept/sec=%d/%d", it, it.Dept(), it.Section())
	}
	// No-bin add with explicit classification files into that department/section.
	out, err = a.runLine(t, `add "odd part" x1 --dept 2 --section 1`)
	if err != nil || !strings.Contains(out, "2101") {
		t.Fatalf("explicit classification add out=%q err=%v", out, err)
	}
	// CSV export/import preserves classification independent of bin.
	exportFile := filepath.Join(t.TempDir(), "classified.csv")
	if _, err := a.runLine(t, "export "+exportFile); err != nil {
		t.Fatal(err)
	}
	a2, _ := testApp(t)
	if out, err := a2.runLine(t, "import "+exportFile); err != nil || !strings.Contains(out, "imported 2 items") {
		t.Fatalf("classified import out=%q err=%v", out, err)
	}
	page, _ := a2.St.Items(a2.ctx(), store.ItemQuery{Search: "sensor board", Limit: 5})
	if len(page.Rows) != 1 || page.Rows[0].Bin != 3201 || page.Rows[0].Dept() != 2 || page.Rows[0].Section() != 1 {
		t.Fatalf("round-tripped classified item=%+v", page.Rows)
	}
}

func TestCLIWorkflowCRUDProjectsScanLabels(t *testing.T) {
	a, db := testApp(t)
	ctx := a.ctx()

	out, err := a.runLine(t, `add "10k resistor" x50`)
	if err != nil || !strings.Contains(out, "C-001") || !strings.Contains(out, "1101") {
		t.Fatalf("add output=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, `add "ESP32 DevKit" x2 @1601 --min 2 --value "3.3V"`); err != nil {
		t.Fatal(err)
	}
	// take, clamp, undo
	if out, err := a.runLine(t, "take C-001 5"); err != nil || !strings.Contains(out, "qty 45") {
		t.Fatalf("take out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	it, _ := db.Item(ctx, 1)
	if it.Qty != 50 {
		t.Fatalf("undo take qty=%d", it.Qty)
	}
	// take by unique bin ref
	if out, err := a.runLine(t, "take 1101 2"); err != nil || !strings.Contains(out, "qty 48") {
		t.Fatalf("take by bin out=%q err=%v", out, err)
	}
	// search, info, low
	if out, err := a.runLine(t, "find resistor"); err != nil || !strings.Contains(out, "C-001") {
		t.Fatalf("find out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "info C-002"); err != nil || !strings.Contains(out, "ESP32 DevKit") || !strings.Contains(out, "1601") {
		t.Fatalf("info out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "low"); err != nil || !strings.Contains(out, "C-002") {
		t.Fatalf("low out=%q err=%v", out, err)
	}
	// who attribution: `who` persists locally and stamps subsequent writes
	if _, err := a.runLine(t, "who dave"); err != nil {
		t.Fatal(err)
	}
	if a.Cfg.Operator != "dave" {
		t.Fatalf("operator = %q", a.Cfg.Operator)
	}
	if _, err := a.runLine(t, "stock C-002 2"); err != nil {
		t.Fatal(err)
	}
	logPage, _ := db.Log(ctx, store.LogQuery{Limit: 1})
	if len(logPage.Rows) == 0 || logPage.Rows[0].Operator != "dave" {
		t.Fatalf("latest log operator = %+v", logPage.Rows)
	}
	// del + undo restores same cid
	if _, err := a.runLine(t, "del C-001"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Item(ctx, 1); err == nil {
		t.Fatal("item still exists after del")
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if it, err := db.Item(ctx, 1); err != nil || it.Qty != 48 || it.Name != "10k resistor" {
		t.Fatalf("restored=%+v err=%v", it, err)
	}

	// projects and atomic build
	if out, err := a.runLine(t, "project new drone"); err != nil || !strings.Contains(out, "P-001") {
		t.Fatalf("project new out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, `project add drone C-001 2`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, `project add drone C-002 1`); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "project drone"); err != nil || !strings.Contains(out, "ready: 2/2 lines (100%)") {
		t.Fatalf("project report out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "build drone"); err != nil || !strings.Contains(out, "took 3 pieces") {
		t.Fatalf("build out=%q err=%v", out, err)
	}
	it1, _ := db.Item(ctx, 1)
	it2, _ := db.Item(ctx, 2)
	if it1.Qty != 46 || it2.Qty != 3 {
		t.Fatalf("after build qty1=%d qty2=%d", it1.Qty, it2.Qty)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	it1, _ = db.Item(ctx, 1)
	it2, _ = db.Item(ctx, 2)
	if it1.Qty != 48 || it2.Qty != 4 {
		t.Fatalf("after build undo qty1=%d qty2=%d", it1.Qty, it2.Qty)
	}
	// shortage refuses and leaves stock untouched
	if _, err := a.runLine(t, `project add drone C-002 99`); err != nil {
		t.Fatal(err)
	}
	out, err = a.runLine(t, "build drone")
	if err == nil || !strings.Contains(out, "not enough stock") {
		t.Fatalf("shortage build err=%v out=%q", err, out)
	}
	it2, _ = db.Item(ctx, 2)
	if it2.Qty != 4 {
		t.Fatalf("shortage build consumed stock: qty=%d", it2.Qty)
	}
	if _, err := a.runLine(t, "undo"); err != nil { // undo BOM line change
		t.Fatal(err)
	}
	// project delete + undo
	if _, err := a.runLine(t, "project del drone"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "project list"); err != nil || !strings.Contains(out, "drone") {
		t.Fatalf("project list after undo out=%q err=%v", out, err)
	}

	// scan resolves bin codes and applies actions
	if out, err := a.runLine(t, "scan INV:1601"); err != nil || !strings.Contains(out, "ESP32 DevKit") {
		t.Fatalf("scan bin out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "scan --action take --qty 2 C-002"); err != nil || !strings.Contains(out, "now qty 2") {
		t.Fatalf("scan take out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "scan --action count --actual 7 C-002"); err != nil || !strings.Contains(out, "counted") {
		t.Fatalf("scan count out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "scan INV:9999"); err != nil || !strings.Contains(out, "empty") {
		t.Fatalf("scan empty bin out=%q err=%v", out, err)
	}

	// labels HTML contains a QR SVG for each bin
	labelFile := filepath.Join(t.TempDir(), "labels.html")
	if out, err := a.runLine(t, "labels -o "+labelFile); err != nil || !strings.Contains(out, "wrote") {
		t.Fatalf("labels out=%q err=%v", out, err)
	}
	html, err := os.ReadFile(labelFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "<svg") || !strings.Contains(string(html), "INV") || strings.Count(string(html), `class="lbl"`) != 2 {
		t.Fatalf("unexpected labels HTML (%d bytes)", len(html))
	}

	// export then import into a fresh database (round trip)
	exportFile := filepath.Join(t.TempDir(), "export.csv")
	if _, err := a.runLine(t, "export "+exportFile); err != nil {
		t.Fatal(err)
	}
	rows, err := readCSVFile(exportFile)
	if err != nil || len(rows) != 3 || rows[0][0] != "cid" || rows[1][1] != "10k resistor" {
		t.Fatalf("export rows=%v err=%v", rows, err)
	}
	a2, _ := testApp(t)
	if out, err := a2.runLine(t, "template"); err != nil || !strings.HasPrefix(out, "name,bin,qty,min") {
		t.Fatalf("template out=%q err=%v", out, err)
	}
	importFile := filepath.Join(t.TempDir(), "in.csv")
	content := "name,bin,qty,min,value,pkg,part,supplier,source,link,notes\n" +
		"Bolt M3,,4,2,,,,\nCapacitor 100µF,1201,10,2,100uF,0805,,,,\n"
	if err := os.WriteFile(importFile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := a2.runLine(t, "import "+importFile); err != nil || !strings.Contains(out, "imported 2 items") {
		t.Fatalf("import out=%q err=%v", out, err)
	}
	page, _ := a2.St.Items(a2.ctx(), store.ItemQuery{Sort: "bin"})
	if len(page.Rows) != 2 {
		t.Fatalf("imported rows = %+v", page.Rows)
	}
	byName := map[string]store.Item{}
	for _, row := range page.Rows {
		byName[row.Name] = row
	}
	if byName["Bolt M3"].Bin != 2101 || byName["Bolt M3"].Min != 2 || byName["Capacitor 100µF"].Value != "100uF" {
		t.Fatalf("imported rows = %+v", page.Rows)
	}
	if out, err := a2.runLine(t, "undo"); err != nil || !strings.Contains(out, "undid") || !strings.Contains(out, "imported 2 items") {
		t.Fatalf("import undo out=%q err=%v", out, err)
	}
	page, _ = a2.St.Items(a2.ctx(), store.ItemQuery{})
	if len(page.Rows) != 0 {
		t.Fatalf("import undo left %d rows", len(page.Rows))
	}

	// doctor detects duplicates and merge fixes them (undoable)
	_, _ = a.runLine(t, `add "10k resistor" x1 @1102`)
	if out, err := a.runLine(t, "doctor"); err != nil || !strings.Contains(out, "duplicate") {
		t.Fatalf("doctor out=%q err=%v", out, err)
	}
}

func readCSVFile(path string) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return csv.NewReader(f).ReadAll()
}

func TestCSVGuardRoundTripItemLabelsAndBackup(t *testing.T) {
	a, db := testApp(t)
	tricky := []store.Item{
		{Name: "=SUM(A1)", Bin: 1101, Qty: 1, Value: "-5V", Notes: "@cmd"},
		{Name: "'=literal", Bin: 1102, Qty: 2, Notes: "'hello"},
	}
	for _, it := range tricky {
		if _, err := db.AddItem(a.ctx(), it); err != nil {
			t.Fatal(err)
		}
	}
	exportFile := filepath.Join(t.TempDir(), "guarded.csv")
	if _, err := a.runLine(t, "export "+exportFile); err != nil {
		t.Fatal(err)
	}
	rows, err := readCSVFile(exportFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("csv rows = %d", len(rows))
	}
	// formula triggers are prefixed; a literal leading apostrophe is doubled
	if rows[1][1] != "'=SUM(A1)" || rows[1][5] != "'-5V" || rows[1][11] != "'@cmd" {
		t.Fatalf("guarded row = %#v", rows[1])
	}
	if rows[2][1] != "''=literal" {
		t.Fatalf("apostrophe row = %#v", rows[2])
	}
	// import round-trips the exact original text
	a2, _ := testApp(t)
	if _, err := a2.runLine(t, "import "+exportFile); err != nil {
		t.Fatal(err)
	}
	page, _ := a2.St.Items(a2.ctx(), store.ItemQuery{Sort: "bin"})
	if len(page.Rows) != 2 || page.Rows[0].Name != "=SUM(A1)" || page.Rows[0].Value != "-5V" ||
		page.Rows[0].Notes != "@cmd" || page.Rows[1].Name != "'=literal" || page.Rows[1].Notes != "'hello" {
		t.Fatalf("round-tripped rows = %+v", page.Rows)
	}

	// optional item labels use C-### QR payloads
	labelFile := filepath.Join(t.TempDir(), "item-labels.html")
	if out, err := a.runLine(t, "labels --items -o "+labelFile); err != nil || !strings.Contains(out, "wrote 2 item labels") {
		t.Fatalf("item labels out=%q err=%v", out, err)
	}
	html, err := os.ReadFile(labelFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(html), `class="lbl"`) != 2 || !strings.Contains(string(html), "C-001") || !strings.Contains(string(html), "C-002") || !strings.Contains(string(html), "<svg") {
		t.Fatalf("unexpected item labels HTML")
	}

	// default backup writes timestamped, integrity-checked copy beside the db
	out, err := a.runLine(t, "backup")
	if err != nil || !strings.Contains(out, "backup written to") || !strings.Contains(out, "-backup-") {
		t.Fatalf("backup out=%q err=%v", out, err)
	}
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(db.Path()), "cli-backup-*.db"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("backup files = %v err=%v", matches, err)
	}
	backupDB, err := store.OpenSQLite(matches[0])
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	defer backupDB.Close()
	bpage, _ := backupDB.Items(a2.ctx(), store.ItemQuery{})
	if len(bpage.Rows) != 2 {
		t.Fatalf("backup rows = %d", len(bpage.Rows))
	}
}

func TestCLIRepositoryAndRenderingEdgeCases(t *testing.T) {
	a, _ := testApp(t)
	// unknown command is a search, never an error
	if out, err := a.runLine(t, "10k resistor"); err != nil || !strings.Contains(out, "no matches") {
		t.Fatalf("unknown-as-search out=%q err=%v", out, err)
	}
	// piped REPL executes lines and stops at exit
	a.In = strings.NewReader("add \"widget\" x2\nlist\nexit\nadd never\n")
	a.IsTTY = false
	a.buf().Reset()
	if err := a.RunREPL(); err != nil {
		t.Fatal(err)
	}
	out := a.buf().String()
	if !strings.Contains(out, "C-001") || strings.Contains(out, "never") {
		t.Fatalf("repl out=%q", out)
	}
	// invalid inputs fail clearly
	for _, line := range []string{"add", "take C-001 0", "edit C-001 bin=abc", "move C-001 10000", "del C-999"} {
		if _, err := a.runLine(t, line); err == nil {
			t.Errorf("%q should have failed", line)
		}
	}
	// save/load config round trip stays under INVC_DATA_DIR
	if _, err := a.runLine(t, "config server https://example.com/invc/"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil || cfg.ServerURL != "https://example.com/invc" {
		t.Fatalf("saved config = %+v err=%v", cfg, err)
	}
	if _, err := a.runLine(t, "config server ftp://bad"); err == nil {
		t.Fatal("ftp server URL should fail")
	}
}

func TestPhotoAttachReplaceRemoveUndo(t *testing.T) {
	a, db := testApp(t)
	ctx := a.ctx()
	if _, err := a.runLine(t, `add "photo widget" x2 @1101`); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "photo C-001"); err != nil || !strings.Contains(out, "has no photo") {
		t.Fatalf("photo none out=%q err=%v", out, err)
	}
	dir := t.TempDir()
	p1 := filepath.Join(dir, "one.png")
	p2 := filepath.Join(dir, "two.png")
	img1 := append([]byte("\x89PNG\r\n\x1a\n"), []byte("first-photo-bytes")...)
	img2 := append([]byte("\x89PNG\r\n\x1a\n"), []byte("second-photo-bytes")...)
	if err := os.WriteFile(p1, img1, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, img2, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "photo C-001 "+p1); err != nil || !strings.Contains(out, "photo attached to C-001") {
		t.Fatalf("photo attach out=%q err=%v", out, err)
	}
	mime, data, err := db.Photo(ctx, 1)
	if err != nil || mime != "image/png" || string(data) != string(img1) {
		t.Fatalf("stored photo mime=%q len=%d err=%v", mime, len(data), err)
	}
	if out, err := a.runLine(t, "photo C-001"); err != nil || !strings.Contains(out, "image/png") || !strings.Contains(out, "photo") {
		t.Fatalf("photo status out=%q err=%v", out, err)
	}
	if ids, err := db.PhotoIDs(ctx); err != nil || len(ids) != 1 || ids[0] != 1 {
		t.Fatalf("photo ids after attach = %v err=%v", ids, err)
	}
	// undo remove
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Photo(ctx, 1); err == nil {
		t.Fatal("undo should remove newly attached photo")
	}
	// attach, replace, undo restores previous bytes
	if _, err := a.runLine(t, "photo C-001 "+p1); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, "photo C-001 "+p2); err != nil {
		t.Fatal(err)
	}
	if _, data, _ := db.Photo(ctx, 1); string(data) != string(img2) {
		t.Fatalf("replace did not store second image: %d", len(data))
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if _, data, _ := db.Photo(ctx, 1); string(data) != string(img1) {
		t.Fatalf("undo replace did not restore first image: %d", len(data))
	}
	// remove and undo restore photo
	if out, err := a.runLine(t, "photo C-001 rm"); err != nil || !strings.Contains(out, "photo removed") {
		t.Fatalf("photo remove out=%q err=%v", out, err)
	}
	if _, _, err := db.Photo(ctx, 1); err == nil {
		t.Fatal("photo still present after rm")
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if _, data, _ := db.Photo(ctx, 1); string(data) != string(img1) {
		t.Fatal("undo remove did not restore image")
	}
	// deleting the item hides its photo, undo restores both item and image.
	if _, err := a.runLine(t, "del C-001"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Photo(ctx, 1); err == nil {
		t.Fatal("photo for deleted item should not be served")
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if _, data, err := db.Photo(ctx, 1); err != nil || string(data) != string(img1) {
		t.Fatalf("delete undo lost photo: len=%d err=%v", len(data), err)
	}
	// invalid photo type and missing item fail clearly.
	bad := filepath.Join(dir, "text.txt")
	if err := os.WriteFile(bad, []byte("not an image at all"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, "photo C-001 "+bad); err == nil || !strings.Contains(err.Error(), "unsupported photo type") {
		t.Fatalf("bad photo type err=%v", err)
	}
	if _, err := a.runLine(t, "photo C-999 "+p1); err == nil {
		t.Fatal("missing item photo should fail")
	}
}

func TestSettingsListGetSet(t *testing.T) {
	a, db := testApp(t)
	ctx := a.ctx()
	out, err := a.runLine(t, "settings")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"shop_name =", "operator = tester", "ui.prompt = {operator}@{shop}>", "ui.page_size = 100",
		"ui.title = Command Prompt - INVC", "ui.color.bg = #000000",
		"dept.0 = GENERAL / CONSUMABLES", "dept.9 = TOOLS / MACHINES",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("settings output missing %q:\n%s", want, out)
		}
	}
	if out, err := a.runLine(t, "settings set shop_name Corner Shop"); err != nil || !strings.Contains(out, "shop_name = Corner Shop") {
		t.Fatalf("set shop_name out=%q err=%v", out, err)
	}
	if v, _ := db.Meta(ctx, "shop_name"); v != "Corner Shop" {
		t.Fatalf("meta shop_name = %q", v)
	}
	if out, err := a.runLine(t, `settings set dept.0 "SHOP CONSUMABLES"`); err != nil || !strings.Contains(out, "dept.0 = SHOP CONSUMABLES") {
		t.Fatalf("set dept.0 out=%q err=%v", out, err)
	}
	if v, err := a.runLine(t, "settings get dept.0"); err != nil || strings.TrimSpace(v) != "SHOP CONSUMABLES" {
		t.Fatalf("get dept.0 out=%q err=%v", v, err)
	}
	depts, _ := db.Depts(ctx)
	found := false
	for _, d := range depts {
		if d.N == 0 && d.Label == "SHOP CONSUMABLES" {
			found = true
		}
	}
	if !found {
		t.Fatal("settings set dept.0 did not rename department in store")
	}
	if _, err := a.runLine(t, "settings set operator dave"); err != nil || a.Cfg.Operator != "dave" {
		t.Fatalf("operator=%q err=%v", a.Cfg.Operator, err)
	}
	for key, val := range map[string]string{
		"ui.page_size": "250", "ui.prompt": "$", "ui.title": "Shop CMD",
		"ui.color.bg": "#111111", "ui.color.green": "#abc",
	} {
		if _, err := a.runLine(t, "settings set "+key+" "+val); err != nil {
			t.Fatalf("set %s=%s: %v", key, val, err)
		}
		if got, err := a.runLine(t, "settings get "+key); err != nil || strings.TrimSpace(got) != val {
			t.Fatalf("get %s = %q err=%v, want %q", key, got, err, val)
		}
	}
	for _, line := range []string{
		"settings set ui.page_size 5",
		"settings set ui.color.bg blue",
		"settings set ui.prompt",
		"settings set ui.prompt " + strings.Repeat("x", 81),
		"settings set dept.10 NOPE",
		"settings set dept.1",
		"settings set unknown.key value",
		"settings get unknown.key",
	} {
		if _, err := a.runLine(t, line); err == nil {
			t.Errorf("%q should fail", line)
		}
	}
	if out, err := a.runLine(t, "settings show"); err != nil || !strings.Contains(out, "shop_name = Corner Shop") || !strings.Contains(out, "ui.color.bg = #111111") {
		t.Fatalf("settings show out=%q err=%v", out, err)
	}
}

func TestQRMatrix(t *testing.T) {
	if qrMatrix("this payload is much too long") != nil {
		t.Fatal("payload >14 bytes should be rejected")
	}
	for _, payload := range []string{"INV:1101", "INV:9999", "INV:0000", "INV:1", "C-001", "C-1234"} {
		m := qrMatrix(payload)
		if m == nil || len(m) != 21 || len(m[0]) != 21 {
			t.Fatalf("%q matrix shape wrong", payload)
		}
		// finder pattern at top-left: outer ring dark, inner 3x3 dark, separator white
		for i := 0; i < 7; i++ {
			for j := 0; j < 7; j++ {
				on := i == 0 || i == 6 || j == 0 || j == 6 || (i >= 2 && i <= 4 && j >= 2 && j <= 4)
				want := 0
				if on {
					want = 1
				}
				if m[i][j] != want {
					t.Fatalf("%q finder[%d][%d]=%d want %d", payload, i, j, m[i][j], want)
				}
			}
		}
		if m[7][7] != 0 || m[8][8] == -1 {
			t.Fatalf("%q separator/format not set", payload)
		}
		if qrSVG(payload) == "" || !strings.Contains(qrSVG(payload), "<svg") {
			t.Fatalf("%q svg empty", payload)
		}
	}
	if qrMatrix("INV:1101")[13][13] != qrMatrix("INV:1101")[13][13] {
		t.Fatal("non-deterministic QR")
	}
}

func TestLookAndCheckZorkWords(t *testing.T) {
	a, db := testApp(t)
	ctx := a.ctx()
	if _, err := a.runLine(t, `add "10k resistor" x50 @1101`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, `add "ceramic cap" x5 @1101`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, `add "ESP32 DevKit" x2 @1601 --min 2`); err != nil {
		t.Fatal(err)
	}

	// look: shelves map, item info, scopes, bins, search and aliases.
	for _, line := range []string{"look", "look around", "look about", "look map"} {
		out, err := a.runLine(t, line)
		if err != nil || !strings.Contains(out, "ELECTRICAL") || !strings.Contains(out, "TOOLS") {
			t.Fatalf("%q out=%q err=%v", line, out, err)
		}
	}
	for _, line := range []string{"look C-001", "look at C-001", "look at the C-001", "examine C-001", "inspect C-001", "x C-001", "look up C-001"} {
		out, err := a.runLine(t, line)
		if err != nil || !strings.Contains(out, "10k resistor") || !strings.Contains(out, "bin      1101") {
			t.Fatalf("%q out=%q err=%v", line, out, err)
		}
	}
	if out, err := a.runLine(t, "look 1"); err != nil || !strings.Contains(out, "10k resistor") || !strings.Contains(out, "ESP32 DevKit") {
		t.Fatalf("look dept out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "look 16"); err != nil || !strings.Contains(out, "ESP32 DevKit") {
		t.Fatalf("look section out=%q err=%v", out, err)
	}
	for _, line := range []string{"look 1601", "look in bin 1601", "look in drawer 1601", "look at bin 1601"} {
		out, err := a.runLine(t, line)
		if err != nil || !strings.Contains(out, "bin 1601") || !strings.Contains(out, "ESP32 DevKit") {
			t.Fatalf("%q out=%q err=%v", line, out, err)
		}
	}
	if out, err := a.runLine(t, "look 1101"); err != nil || !strings.Contains(out, "10k resistor") || !strings.Contains(out, "ceramic cap") {
		t.Fatalf("look multi bin out=%q err=%v", out, err)
	}
	for _, line := range []string{"look 10k resistor", "look for 10k", "look up 10k resistor", "look at the 10k resistor"} {
		out, err := a.runLine(t, line)
		if err != nil || !strings.Contains(out, "C-001") || !strings.Contains(out, "10k resistor") {
			t.Fatalf("%q out=%q err=%v", line, out, err)
		}
	}
	if out, err := a.runLine(t, "look up INV:1601"); err != nil || !strings.Contains(out, "ESP32 DevKit") {
		t.Fatalf("look scan code out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "look at"); err == nil {
		t.Fatal("look at without a target should fail")
	}

	// check: read-only audit, low/health summaries, optional count and aliases.
	out, err := a.runLine(t, "check C-003")
	if err != nil || !strings.Contains(out, "stock    2 pcs") || !strings.Contains(out, "min 2") || !strings.Contains(out, "LOW") || !strings.Contains(out, "counted  never") || !strings.Contains(out, "counts   none recorded") {
		t.Fatalf("check C-003 out=%q err=%v", out, err)
	}
	if it, _ := db.Item(ctx, 3); it.Qty != 2 || it.CountedAt != nil {
		t.Fatalf("check read-only changed item: %+v", it)
	}
	for _, line := range []string{"check", "check low", "check all"} {
		out, err := a.runLine(t, line)
		if err != nil || !strings.Contains(out, "ESP32 DevKit") || !strings.Contains(out, "LOW") {
			t.Fatalf("%q out=%q err=%v", line, out, err)
		}
	}
	if out, err := a.runLine(t, "check health"); err != nil || !strings.Contains(out, "health: OK") {
		t.Fatalf("check health out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "check bin 1101"); err != nil || !strings.Contains(out, "bin 1101") || !strings.Contains(out, "10k resistor") || !strings.Contains(out, "ceramic cap") {
		t.Fatalf("check multi bin out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "check bin 1101 5"); err == nil || !strings.Contains(err.Error(), "name a C-ID") {
		t.Fatalf("check multi bin actual err=%v", err)
	}
	if out, err := a.runLine(t, "check 1601 9"); err != nil || !strings.Contains(out, "counted C-003 ESP32 DevKit: 9 (was 2)") {
		t.Fatalf("check bin actual out=%q err=%v", out, err)
	}
	if it, _ := db.Item(ctx, 3); it.Qty != 9 || it.CountedAt == nil {
		t.Fatalf("check actual did not persist: %+v", it)
	}
	if out, err := a.runLine(t, "check C-003"); err != nil || !strings.Contains(out, "stock    9 pcs") || !strings.Contains(out, "counts:") || !strings.Contains(out, "expected 2, actual 9  (+7)") {
		t.Fatalf("check C-003 after count out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "verify on the C-003"); err != nil || !strings.Contains(out, "ESP32 DevKit") || !strings.Contains(out, "counts:") {
		t.Fatalf("verify alias out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "check on C-003 4"); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "check C-003"); err != nil || !strings.Contains(out, "stock    4 pcs") || !strings.Contains(out, "expected 9, actual 4  (-5)") || !strings.Contains(out, "expected 2, actual 9") {
		t.Fatalf("check history out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "check 10k resistor"); err != nil || !strings.Contains(out, "10k resistor") || !strings.Contains(out, "stock    50 pcs") {
		t.Fatalf("check by name out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "check 10k resistor 47"); err != nil || !strings.Contains(out, "counted C-001 10k resistor: 47 (was 50)") {
		t.Fatalf("check by name actual out=%q err=%v", out, err)
	}
	if it, _ := db.Item(ctx, 1); it.Qty != 47 {
		t.Fatalf("check by name actual qty=%d", it.Qty)
	}
	// check's count is transactional/undoable like count.
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if it, _ := db.Item(ctx, 1); it.Qty != 50 {
		t.Fatalf("undo check count qty=%d, want 50", it.Qty)
	}
	if _, err := a.runLine(t, "check C-002 -1"); err == nil || !strings.Contains(err.Error(), "non-negative") {
		t.Fatalf("negative actual err=%v", err)
	}
	if _, err := a.runLine(t, "check C-999"); err == nil {
		t.Fatal("check missing item should fail")
	}
	if _, err := a.runLine(t, `add "widget alpha" x1 @1201`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, `add "widget beta" x1 @1202`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, "check widget"); err == nil || !strings.Contains(err.Error(), "matches 2 items") {
		t.Fatalf("ambiguous check err=%v", err)
	}
	if out, err := a.runLine(t, "check 9999"); err != nil || !strings.Contains(out, "empty") {
		t.Fatalf("check empty bin out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "check 9999 1"); err == nil {
		t.Fatal("check actual on empty bin should fail")
	}
}
