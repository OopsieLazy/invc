package cli

import (
	"strings"
	"testing"
)

func TestM34CLIFieldsTagsAndSearch(t *testing.T) {
	a, _ := testApp(t)
	if _, err := a.runLine(t, `add "Reel holder" x1 @1101`); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "field"); err != nil || !strings.Contains(out, "no custom fields") {
		t.Fatalf("field list empty out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "field add material Material"); err != nil || !strings.Contains(out, "material = Material") {
		t.Fatalf("field add out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "field list"); err != nil || !strings.Contains(out, "Material") {
		t.Fatalf("field list out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "field set C-001 material PLA"); err != nil || !strings.Contains(out, "material = PLA") {
		t.Fatalf("field set out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "field show C-001"); err != nil || !strings.Contains(out, "Material") || !strings.Contains(out, "PLA") {
		t.Fatalf("field show out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "field C-001"); err != nil || !strings.Contains(out, "PLA") {
		t.Fatalf("field C-001 out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "find PLA"); err != nil || !strings.Contains(out, "C-001") {
		t.Fatalf("find field value out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "tag C-001 add #Needs-Review"); err != nil || !strings.Contains(out, "needs-review") {
		t.Fatalf("tag add out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "tag C-001"); err != nil || !strings.Contains(out, "needs-review") {
		t.Fatalf("tag list out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "find needs-review"); err != nil || !strings.Contains(out, "C-001") {
		t.Fatalf("find tag out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "tag C-001 add bad tag"); err == nil {
		t.Fatal("space tag should fail")
	}
	if out, err := a.runLine(t, "tag C-001 rm needs-review"); err != nil || !strings.Contains(out, "removed tag") {
		t.Fatalf("tag rm out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "find needs-review"); err != nil || strings.Contains(out, "C-001") {
		t.Fatalf("find removed tag out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "find needs-review"); err != nil || !strings.Contains(out, "C-001") {
		t.Fatalf("find after undo tag remove out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "redo"); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "find needs-review"); err != nil || strings.Contains(out, "C-001") {
		t.Fatalf("find after redo tag remove out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "field rm C-001 material"); err != nil || !strings.Contains(out, "cleared field") {
		t.Fatalf("field rm out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "find PLA"); err != nil || strings.Contains(out, "C-001") {
		t.Fatalf("find cleared field out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "find PLA"); err != nil || !strings.Contains(out, "C-001") {
		t.Fatalf("find after undo field clear out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "field add material Filament"); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "find Filament"); err != nil || !strings.Contains(out, "C-001") {
		t.Fatalf("find renamed field label out=%q err=%v", out, err)
	}
}
