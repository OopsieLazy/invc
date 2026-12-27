package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const backupPrefix = "invc-backup-"

// Scheduled backups (serve / station --backup-dir): one consistent VACUUM INTO
// snapshot at startup and every interval, keeping the newest N verified copies.
// Only files named invc-backup-*.db are ever pruned; manual backups are untouched.
func (a *App) backupLoop(ctx context.Context, o serveOptions) {
	run := func() {
		if err := os.MkdirAll(o.backupDir, 0o700); err != nil {
			slog.Warn("scheduled backup dir", "dir", o.backupDir, "err", err)
			return
		}
		dest, err := nextBackupPath(o.backupDir, time.Now().UTC())
		if err != nil {
			slog.Warn("scheduled backup path", "dir", o.backupDir, "err", err)
			return
		}
		if err := a.St.Backup(ctx, dest); err != nil {
			slog.Warn("scheduled backup", "dir", o.backupDir, "err", err)
			return
		}
		if err := pruneBackups(o.backupDir, o.backupKeep); err != nil {
			slog.Warn("scheduled backup prune", "dir", o.backupDir, "err", err)
		}
	}
	run()
	t := time.NewTicker(o.backupInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

func nextBackupPath(dir string, now time.Time) (string, error) {
	base := backupPrefix + now.Format("20060102-150405")
	dest := filepath.Join(dir, base+".db")
	for i := 1; ; i++ {
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			return dest, nil
		}
		dest = filepath.Join(dir, fmt.Sprintf("%s-%d.db", base, i))
	}
}

func listBackups(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	type item struct {
		name string
		mod  time.Time
	}
	var items []item
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, backupPrefix) && strings.HasSuffix(name, ".db") {
			info, err := e.Info()
			if err != nil {
				return nil, err
			}
			items = append(items, item{name: name, mod: info.ModTime()})
		}
	}
	// Oldest first (modtime, then name) so pruning removes the oldest copies and
	// never touches manual/other backup files.
	sort.Slice(items, func(i, j int) bool {
		if !items[i].mod.Equal(items[j].mod) {
			return items[i].mod.Before(items[j].mod)
		}
		return items[i].name < items[j].name
	})
	names := make([]string, len(items))
	for i, it := range items {
		names[i] = it.name
	}
	return names, nil
}

func pruneBackups(dir string, keep int) error {
	if keep < 1 {
		keep = 1
	}
	names, err := listBackups(dir)
	if err != nil {
		return err
	}
	for len(names) > keep {
		if err := os.Remove(filepath.Join(dir, names[0])); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}
