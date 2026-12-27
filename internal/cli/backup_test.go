package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"invc/internal/store"
)

func TestScheduledBackupLoopAndPrune(t *testing.T) {
	a, db := testApp(t)
	if _, err := db.AddItem(a.ctx(), store.Item{Name: "Backed up widget", Bin: 1101, Qty: 3}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	// An unrelated file in the backup dir must never be pruned.
	if err := os.WriteFile(filepath.Join(dir, "manual.db"), []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		a.backupLoop(ctx, serveOptions{backupDir: dir, backupInterval: time.Hour, backupKeep: 2})
		close(done)
	}()
	deadline := time.Now().Add(3 * time.Second)
	var names []string
	for {
		var err error
		names, err = listBackups(dir)
		if err == nil && len(names) >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("scheduled backup did not appear")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	if len(names) != 1 || !strings.HasPrefix(names[0], backupPrefix) {
		t.Fatalf("backups = %v", names)
	}
	backupDB, err := store.OpenSQLite(filepath.Join(dir, names[0]))
	if err != nil {
		t.Fatalf("open scheduled backup: %v", err)
	}
	defer backupDB.Close()
	page, err := backupDB.Items(context.Background(), store.ItemQuery{})
	if err != nil || len(page.Rows) != 1 || page.Rows[0].Name != "Backed up widget" {
		t.Fatalf("backup contents = %+v err=%v", page.Rows, err)
	}

	// Seed older/newer fake scheduled backups by modtime: prune keeps newest N.
	base := time.Now().Add(-3 * time.Hour)
	oldNames := []string{"invc-backup-20200101-000001.db", "invc-backup-20200101-000002.db", "invc-backup-20200101-000003.db"}
	for i, n := range oldNames {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, []byte("fake"), 0o644); err != nil {
			t.Fatal(err)
		}
		mt := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	// Make the real backup newest so pruning removes the fake oldest ones.
	realTime := time.Now()
	_ = os.Chtimes(filepath.Join(dir, names[0]), realTime, realTime)
	if err := pruneBackups(dir, 2); err != nil {
		t.Fatal(err)
	}
	left, err := listBackups(dir)
	if err != nil || len(left) != 2 {
		t.Fatalf("after prune backups = %v err=%v", left, err)
	}
	if left[0] != oldNames[2] || left[1] != names[0] {
		t.Fatalf("kept = %v, want newest fake + real", left)
	}
	if _, err := os.Stat(filepath.Join(dir, "manual.db")); err != nil {
		t.Fatalf("manual file was pruned: %v", err)
	}
}

func TestNextBackupPathCollisionSuffix(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	p1, err := nextBackupPath(dir, now)
	if err != nil || !strings.HasSuffix(p1, "invc-backup-20261226-120000.db") {
		t.Fatalf("p1=%q err=%v", p1, err)
	}
	if err := os.WriteFile(p1, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	p2, err := nextBackupPath(dir, now)
	if err != nil || !strings.HasSuffix(p2, "invc-backup-20261226-120000-1.db") {
		t.Fatalf("p2=%q err=%v", p2, err)
	}
}
