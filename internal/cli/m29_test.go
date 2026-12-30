package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestM29XLSXReportLegacyTutorial(t *testing.T) {
	dir := t.TempDir()
	a, db := testApp(t)
	_ = db
	for _, line := range []string{
		`add "Resistor 10k" x50 @1101 --min 10 --cost 0.05`,
		`add "ESP32 DevKit" x2 @1601 --min 2 --cost 12.50`,
	} {
		if _, err := a.runLine(t, line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}
	out, err := a.runLine(t, "report")
	if err != nil || !strings.Contains(out, "valuation $27.50") || !strings.Contains(out, "BY SUPPLIER") || !strings.Contains(out, "C-002") {
		t.Fatalf("report=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "tutorial"); err != nil || !strings.Contains(out, "one-minute tour") {
		t.Fatalf("tutorial=%q err=%v", out, err)
	}
	xlsxPath := filepath.Join(dir, "inv.xlsx")
	if out, err := a.runLine(t, "export "+xlsxPath); err != nil || !strings.Contains(out, "xlsx") {
		t.Fatalf("xlsx export out=%q err=%v", out, err)
	}
	// Fresh app/database importing the xlsx keeps cost and value separate.
	a2, _ := testApp(t)
	if out, err := a2.runLine(t, "import "+xlsxPath); err != nil || !strings.Contains(out, "imported 2 items") {
		t.Fatalf("xlsx import out=%q err=%v", out, err)
	}
	if out, err := a2.runLine(t, "report"); err != nil || !strings.Contains(out, "valuation $27.50") {
		t.Fatalf("imported report=%q err=%v", out, err)
	}
	// Legacy dry-run writes nothing; confirm preserves C-ID; undo removes all.
	legacyPath := filepath.Join(dir, "legacy.json")
	if err := os.WriteFile(legacyPath, []byte(`{"items":[{"cid":42,"name":"legacy part","bin":1201,"qty":7,"min":2}],"projects":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a3, _ := testApp(t)
	if out, err := a3.runLine(t, "import legacy "+legacyPath); err != nil || !strings.Contains(out, "nothing written") || !strings.Contains(out, "C-042") {
		t.Fatalf("legacy preview out=%q err=%v", out, err)
	}
	if out, err := a3.runLine(t, "stats"); err != nil || !strings.Contains(out, "0 items") {
		t.Fatalf("preview mutated store: %q err=%v", out, err)
	}
	if out, err := a3.runLine(t, "import legacy "+legacyPath+" confirm"); err != nil || !strings.Contains(out, "imported 1 legacy item") {
		t.Fatalf("legacy confirm out=%q err=%v", out, err)
	}
	if out, err := a3.runLine(t, "info C-042"); err != nil || !strings.Contains(out, "legacy part") {
		t.Fatalf("legacy item info=%q err=%v", out, err)
	}
	if out, err := a3.runLine(t, "undo"); err != nil || !strings.Contains(out, "undid: imported 1 legacy items") {
		t.Fatalf("legacy undo out=%q err=%v", out, err)
	}
	if out, err := a3.runLine(t, "stats"); err != nil || !strings.Contains(out, "0 items") {
		t.Fatalf("legacy undo left items: %q err=%v", out, err)
	}
}

func TestCode128LabelsAndScanWatch(t *testing.T) {
	a, _ := testApp(t)
	if _, err := a.runLine(t, `add "10k resistor" x5 @1101`); err != nil {
		t.Fatal(err)
	}
	out, err := a.runLine(t, "labels 11 --barcode both --size 70x35")
	if err != nil || !strings.Contains(out, `class="bc"`) || !strings.Contains(out, "width:70.0mm") || !strings.Contains(out, "Code128 barcode") || !strings.Contains(out, "role=\"img\" aria-label=\"QR bin label\"") {
		t.Fatalf("labels both out=%q err=%v", out[:min(len(out), 300)], err)
	}
	out, err = a.runLine(t, "labels 11 --barcode code128")
	if err != nil || strings.Contains(out, "QR bin label") || !strings.Contains(out, `class="bc"`) {
		t.Fatalf("labels code128 out=%q err=%v", out[:min(len(out), 300)], err)
	}
	if _, err := a.runLine(t, "labels --barcode nope"); err == nil {
		t.Fatal("bad barcode mode should error")
	}
	a.In = strings.NewReader("INV:1101\nINV:1601\n")
	if out, err := a.runLine(t, "scan --watch --action info"); err != nil || !strings.Contains(out, "10k resistor") || !strings.Contains(out, "bin 1101") {
		t.Fatalf("scan --watch out=%q err=%v", out, err)
	}
}

func TestSelfSignedCertGeneration(t *testing.T) {
	dir := t.TempDir()
	cert, key, err := ensureSelfSignedCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := certStillValid(cert, key); !ok {
		t.Fatal("generated cert is not valid")
	}
	cert2, key2, err := ensureSelfSignedCert(dir)
	if err != nil || cert2 != cert || key2 != key {
		t.Fatalf("reuse failed: %s %s %v", cert2, key2, err)
	}
}
