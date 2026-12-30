package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestM32CLIMultiLocationSubassembliesAlternatesDocs(t *testing.T) {
	a, db := testApp(t)
	if _, err := a.runLine(t, `add "M3 bolt" x10 @1101`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, `add "M3 nut" x8 @1102`); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "split C-001 1202 4"); err != nil || !strings.Contains(out, "split 4 x C-001") {
		t.Fatalf("split out=%q err=%v", out, err)
	}
	out, err := a.runLine(t, "locations C-001")
	if err != nil || !strings.Contains(out, "1101") || !strings.Contains(out, "6") || !strings.Contains(out, "1202") || !strings.Contains(out, "4") {
		t.Fatalf("locations out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "info C-001"); err != nil || !strings.Contains(out, "locations 1101=6  1202=4") {
		t.Fatalf("info locations out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "move C-001 1301 2"); err != nil || !strings.Contains(out, "moved 2 x C-001") {
		t.Fatalf("move qty out=%q err=%v", out, err)
	}
	if locs, _ := db.Locations(a.ctx(), 1); len(locs) != 3 {
		t.Fatalf("locations after move = %+v", locs)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if locs, _ := db.Locations(a.ctx(), 1); len(locs) != 2 {
		t.Fatalf("locations after undo move = %+v", locs)
	}

	// Alternates (variants/substitutes): add/list/remove/undo.
	if out, err := a.runLine(t, "alternate add C-001 C-002"); err != nil || !strings.Contains(out, "now an alternate") {
		t.Fatalf("alternate add out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "alternate C-001"); err != nil || !strings.Contains(out, "C-002") {
		t.Fatalf("alternate list out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "alternate add C-001 C-001"); err == nil {
		t.Fatal("self alternate should fail")
	}
	if out, err := a.runLine(t, "alternate rm C-001 C-002"); err != nil || !strings.Contains(out, "removed alternate") {
		t.Fatalf("alternate rm out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "alternate C-001"); err != nil || !strings.Contains(out, "C-002") {
		t.Fatalf("alternate after undo out=%q err=%v", out, err)
	}

	// Subassembly BOM recursion, cycle rejection, link/unlink undo.
	if _, err := a.runLine(t, `project new "Top"`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, `project new "Sub"`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, `project add "Sub" C-001 2`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, `project add "Top" C-002 1`); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, `project component "Top" "Sub" 2`); err != nil || !strings.Contains(out, "uses 2 x subassembly") {
		t.Fatalf("component out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, `project component "Sub" "Top" 1`); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("cycle error=%v", err)
	}
	if out, err := a.runLine(t, `project "Top"`); err != nil ||
		!strings.Contains(out, "subassemblies:") || !strings.Contains(out, "2 x P-002 Sub") ||
		!strings.Contains(out, "need 4") || !strings.Contains(out, "need 1") {
		t.Fatalf("project top report out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, `project unlink "Top" "Sub"`); err != nil || !strings.Contains(out, "removed subassembly") {
		t.Fatalf("unlink out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, `project "Top"`); err != nil || strings.Contains(out, "subassemblies:") {
		t.Fatalf("project after unlink out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, `project "Top"`); err != nil || !strings.Contains(out, "subassemblies:") {
		t.Fatalf("project after undo unlink out=%q err=%v", out, err)
	}

	// Project docs/gallery (same attachment allowlist/size and undo).
	doc := filepath.Join(t.TempDir(), "board.pdf")
	if err := os.WriteFile(doc, []byte("%PDF-1.4\nboard drawing\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, `project doc "Top" `+doc); err != nil || !strings.Contains(out, "doc #") || !strings.Contains(out, "application/pdf") {
		t.Fatalf("project doc add out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, `project doc "Top"`); err != nil || !strings.Contains(out, "board.pdf") {
		t.Fatalf("project doc list out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, `project "Top"`); err != nil || !strings.Contains(out, "docs: 1") {
		t.Fatalf("project report docs out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, `project doc "Top" rm 1`); err != nil || !strings.Contains(out, "removed") {
		t.Fatalf("project doc rm out=%q err=%v", out, err)
	}
	if docs, _ := db.ProjectDocs(a.ctx(), 1); len(docs) != 0 {
		t.Fatalf("docs after rm = %+v", docs)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if docs, _ := db.ProjectDocs(a.ctx(), 1); len(docs) != 1 || docs[0].Name != "board.pdf" {
		t.Fatalf("docs after undo = %+v", docs)
	}
}
