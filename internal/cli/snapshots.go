package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"invc/internal/store"
)

// cmdSnapshot manages verified SQLite snapshots under DataDir/snapshots.
//
//	snapshot [name]             create snapshot (default name optional)
//	snapshots / snapshot list   list snapshots
//	snapshot verify <name|file> verify checksum + integrity + schema
func (a *App) cmdSnapshot(args []string) error {
	if strings.HasPrefix(a.St.Path(), "http://") || strings.HasPrefix(a.St.Path(), "https://") {
		return errors.New("snapshots must be created on the station holding the database")
	}
	dir := store.SnapshotDir(a.DataDir)
	if len(args) == 0 || strings.EqualFold(args[0], "list") || strings.EqualFold(args[0], "ls") {
		list, err := store.SnapshotList(dir)
		if err != nil {
			return err
		}
		if len(list) == 0 {
			a.printf("no snapshots in %s — create one with: snapshot [name]\n", dir)
			return nil
		}
		for _, s := range list {
			sha := s.SHA256
			if len(sha) > 12 {
				sha = sha[:12]
			}
			a.printf("%s  %-24s  schema %-2s  %8d bytes  %s\n",
				s.File, s.Name, s.SchemaVersion, s.Bytes, sha)
		}
		return nil
	}
	if strings.EqualFold(args[0], "verify") || strings.EqualFold(args[0], "check") {
		if len(args) != 2 {
			return errors.New("usage: snapshot verify <name|file>")
		}
		path, info, err := store.ResolveSnapshot(dir, args[1])
		if err != nil {
			return err
		}
		verified, err := store.VerifySnapshotFile(path, &info)
		if err != nil {
			return err
		}
		a.printf("snapshot OK: %s  schema %s  %d bytes  sha256 %s\n",
			verified.File, verified.SchemaVersion, verified.Bytes, verified.SHA256)
		return nil
	}
	if strings.EqualFold(args[0], "create") || strings.EqualFold(args[0], "add") {
		args = args[1:]
	}
	if len(args) > 1 {
		return errors.New("usage: snapshot [name] | snapshots | snapshot verify <name|file>")
	}
	name := ""
	if len(args) == 1 {
		name = args[0]
	}
	info, err := store.SnapshotCreate(a.ctx(), dir, name, a.St.Backup)
	if err != nil {
		return err
	}
	a.printf("snapshot created: %s  schema %s  %d bytes  sha256 %s\n",
		info.File, info.SchemaVersion, info.Bytes, info.SHA256)
	ref := info.Name
	if ref == "" {
		ref = info.File
	}
	a.printf("verify with: snapshot verify %s\n", ref)
	return nil
}

// RunRollbackOffline is called by main before opening the database, because a
// rollback must replace the closed file and must never race a live WAL.
func RunRollbackOffline(dbPath, dataDir string, args []string, out io.Writer) error {
	yes := false
	var ref string
	for _, a := range args {
		switch a {
		case "--yes", "-yes", "--force", "-force":
			yes = true
		default:
			if strings.HasPrefix(a, "-") {
				return fmt.Errorf("unknown rollback option %q", a)
			}
			if ref != "" {
				return errors.New("usage: invc rollback <snapshot> --yes")
			}
			ref = a
		}
	}
	if ref == "" {
		return errors.New("usage: invc -db <db> rollback <snapshot> --yes (offline; stop the station first)")
	}
	if !yes {
		return errors.New("rollback replaces the live database; stop the station and pass --yes to confirm")
	}
	res, err := store.RollbackOffline(context.Background(), dbPath, store.SnapshotDir(dataDir), ref)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "rolled back %s from snapshot %s\n", res.RestoredPath, res.Snapshot.File)
	fmt.Fprintf(out, "safety backup: %s (verified, %d bytes)\n", res.SafetyPath, res.Safety.Bytes)
	fmt.Fprintln(out, "the restored database passed integrity_check and schema verification")
	return nil
}
