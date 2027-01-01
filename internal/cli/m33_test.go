package cli

import (
	"bytes"
	"strings"
	"testing"

	"invc/internal/store"
)

func TestM33CLIRedoTokenSnapshotAndRollback(t *testing.T) {
	a, db := testApp(t)
	if _, err := a.runLine(t, `add "Redo part" x5 @1101`); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "undo"); err != nil || !strings.Contains(out, "undid:") {
		t.Fatalf("undo out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "redo"); err != nil || !strings.Contains(out, "redid:") {
		t.Fatalf("redo out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "redo"); err != nil || !strings.Contains(out, "nothing to redo") {
		t.Fatalf("second redo out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "take C-001 1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.runLine(t, "stock C-001 2"); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "redo"); err != nil || !strings.Contains(out, "nothing to redo") {
		t.Fatalf("redo after new mutation out=%q err=%v", out, err)
	}

	// token add/list/revoke/undo (secret shown once; list never shows it).
	out, err := a.runLine(t, "token add laptop --role editor")
	if err != nil || !strings.Contains(out, "secret (shown once") || !strings.Contains(out, "invc_") {
		t.Fatalf("token add out=%q err=%v", out, err)
	}
	secretStart := strings.Index(out, "invc_")
	secret := strings.TrimSpace(out[secretStart:])
	if len(secret) < 20 {
		t.Fatalf("bad token secret %q", secret)
	}
	if out, err := a.runLine(t, "token list"); err != nil || !strings.Contains(out, "editor") || !strings.Contains(out, "laptop") || strings.Contains(out, secret) {
		t.Fatalf("token list out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "token revoke 1"); err != nil {
		t.Fatal(err)
	}
	if out, err := a.runLine(t, "token list"); err != nil || !strings.Contains(out, "revoked") {
		t.Fatalf("token list after revoke out=%q err=%v", out, err)
	}
	if _, err := a.runLine(t, "undo"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AuthenticateToken(a.ctx(), secret); err != nil {
		t.Fatalf("token after undo revoke: %v", err)
	}
	if _, err := a.runLine(t, "token add bad --role root"); err == nil {
		t.Fatal("bad role should error")
	}

	// snapshots + verify
	out, err = a.runLine(t, "snapshot before-test")
	if err != nil || !strings.Contains(out, "snapshot created:") || !strings.Contains(out, "schema 6") {
		t.Fatalf("snapshot create out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "snapshots"); err != nil || !strings.Contains(out, "before-test") {
		t.Fatalf("snapshots out=%q err=%v", out, err)
	}
	if out, err := a.runLine(t, "snapshot verify before-test"); err != nil || !strings.Contains(out, "snapshot OK") {
		t.Fatalf("snapshot verify out=%q err=%v", out, err)
	}

	// Offline rollback: requires --yes, refuses while db open, then replaces after close.
	if _, err := a.runLine(t, `add "After snapshot" x2 @1102`); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := RunRollbackOffline(db.Path(), a.DataDir, []string{"before-test"}, &buf); err == nil {
		t.Fatal("rollback without --yes should fail")
	}
	if err := RunRollbackOffline(db.Path(), a.DataDir, []string{"before-test", "--yes"}, &buf); err == nil {
		t.Fatal("rollback while DB open should fail (WAL sidecar or lock)")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := RunRollbackOffline(db.Path(), a.DataDir, []string{"before-test", "--yes"}, &buf); err != nil {
		t.Fatalf("offline rollback failed: %v (out=%s)", err, buf.String())
	}
	if !strings.Contains(buf.String(), "rolled back") || !strings.Contains(buf.String(), "safety backup") {
		t.Fatalf("rollback output=%q", buf.String())
	}
	if !strings.Contains(buf.String(), "passed integrity_check") {
		t.Fatalf("rollback output missing verification: %q", buf.String())
	}
	restored, err := store.OpenSQLite(db.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	page, err := restored.Items(a.ctx(), store.ItemQuery{Search: "After snapshot"})
	if err != nil || len(page.Rows) != 0 {
		t.Fatalf("rolled back db still has post-snapshot item: %+v err=%v", page.Rows, err)
	}
	page, _ = restored.Items(a.ctx(), store.ItemQuery{Search: "Redo part"})
	if len(page.Rows) != 1 {
		t.Fatalf("rolled back db missing snapshot item: %+v", page.Rows)
	}
}
