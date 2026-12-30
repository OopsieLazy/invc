package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAttachmentsAddListUndo(t *testing.T) {
	a, db := testApp(t)
	if _, err := a.runLine(t, `add "10k resistor" x5 @1101`); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pdf := filepath.Join(dir, "datasheet.pdf")
	if err := os.WriteFile(pdf, []byte("%PDF-1.4\nfake datasheet bytes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "attach C-001 "+pdf); err != nil || !strings.Contains(out, "attachment #1 datasheet.pdf") {
		t.Fatalf("attach add out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "attach C-001"); err != nil || !strings.Contains(out, "datasheet.pdf") || !strings.Contains(out, "application/pdf") {
		t.Fatalf("attach list out=%q err=%v", out, err)
	}
	list, err := db.Attachments(a.ctx(), 1)
	if err != nil || len(list) != 1 || list[0].Bytes == 0 {
		t.Fatalf("store attachments = %+v err=%v", list, err)
	}
	if out, err := a.runLine(t, "undo"); err != nil || !strings.Contains(out, "undid: attached datasheet.pdf") {
		t.Fatalf("undo add out=%q err=%v", out, err)
	}
	if list, _ := db.Attachments(a.ctx(), 1); len(list) != 0 {
		t.Fatalf("undo left attachments: %+v", list)
	}
	// Re-add then delete + undo restores blob.
	if _, err := a.runLine(t, "attach C-001 "+pdf); err != nil {
		t.Fatal(err)
	}
	list, _ = db.Attachments(a.ctx(), 1)
	if len(list) != 1 {
		t.Fatalf("re-add failed: %+v", list)
	}
	id := list[0].ID
	if out, err := a.runLine(t, "attach C-001 rm "+itoa(id)); err != nil || !strings.Contains(out, "removed") {
		t.Fatalf("attach rm out=%q err=%v", out, err)
	}
	if list, _ := db.Attachments(a.ctx(), 1); len(list) != 0 {
		t.Fatalf("delete left attachments: %+v", list)
	}
	if out, err := a.runLine(t, "undo"); err != nil || !strings.Contains(out, "undid: removed attachment") {
		t.Fatalf("undo delete out=%q err=%v", out, err)
	}
	list, _ = db.Attachments(a.ctx(), 1)
	if len(list) != 1 {
		t.Fatalf("undo delete did not restore: %+v", list)
	}
	_, data, err := db.Attachment(a.ctx(), list[0].ID)
	if err != nil || !strings.HasPrefix(string(data), "%PDF-1.4") {
		t.Fatalf("restored attachment data=%q err=%v", string(data), err)
	}
	// Disallowed active content type rejected.
	html := filepath.Join(dir, "evil.html")
	_ = os.WriteFile(html, []byte("<html><script>alert(1)</script></html>"), 0o600)
	if _, err := a.runLine(t, "attach C-001 "+html); err == nil {
		t.Fatal("html attachment should be rejected (octet-stream allowlist does not sniff html)")
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
