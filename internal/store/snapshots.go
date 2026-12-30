package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// SnapshotInfo is the sidecar metadata for a verified SQLite snapshot file.
type SnapshotInfo struct {
	File          string `json:"file"`
	Name          string `json:"name,omitempty"`
	CreatedAt     int64  `json:"created_at"`
	Bytes         int64  `json:"bytes"`
	SHA256        string `json:"sha256"`
	SchemaVersion string `json:"schema_version"`
}

// RollbackResult reports the snapshot applied and the mandatory safety copy.
type RollbackResult struct {
	Snapshot     SnapshotInfo `json:"snapshot"`
	Safety       SnapshotInfo `json:"safety"`
	SafetyPath   string       `json:"safety_path"`
	RestoredPath string       `json:"restored_path"`
}

// SnapshotDir is the per-user/DataDir snapshot folder.
func SnapshotDir(dataDir string) string { return filepath.Join(dataDir, "snapshots") }

func sha256File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// VerifyDatabaseFile checks that path is a readable, intact INVC SQLite file
// without applying migrations or writing anything.
func VerifyDatabaseFile(path string) (schemaVersion string, err error) {
	dsn := "file:" + url.PathEscape(path) + "?mode=ro&_pragma=query_only(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return "", err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&result); err != nil {
		return "", fmt.Errorf("integrity_check: %w", err)
	}
	if result != "ok" {
		return "", fmt.Errorf("integrity_check returned %q", result)
	}
	if err := db.QueryRow(`SELECT value FROM meta WHERE key='schema_version'`).Scan(&schemaVersion); err != nil {
		return "", fmt.Errorf("not an INVC database (schema_version missing): %w", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM items`).Scan(&n); err != nil {
		return "", fmt.Errorf("not an INVC database (items table unreadable): %w", err)
	}
	return schemaVersion, nil
}

func readSidecar(path string) (SnapshotInfo, bool) {
	data, err := os.ReadFile(path + ".json")
	if err != nil {
		return SnapshotInfo{}, false
	}
	var info SnapshotInfo
	if json.Unmarshal(data, &info) != nil {
		return SnapshotInfo{}, false
	}
	return info, true
}

func writeSidecar(path string, info SnapshotInfo) error {
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".json.tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path+".json"); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func snapshotSlug(name string) string {
	name = strings.TrimSpace(strings.ToLower(name))
	var b strings.Builder
	lastDash := false
	for _, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-'
		if ok {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
		if b.Len() >= 40 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// SnapshotCreate writes a consistent verified copy via the supplied backup
// callback (normally Store.Backup) into dir and records its SHA-256/schema.
func SnapshotCreate(ctx context.Context, dir, name string, backup func(context.Context, string) error) (SnapshotInfo, error) {
	if backup == nil {
		return SnapshotInfo{}, errors.New("snapshot needs a backup function")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return SnapshotInfo{}, err
	}
	now := time.Now().UTC()
	base := "snap-" + now.Format("20060102-150405")
	if slug := snapshotSlug(name); slug != "" {
		base += "-" + slug
	}
	dest := filepath.Join(dir, base+".db")
	for i := 1; ; i++ {
		if _, err := os.Stat(dest); os.IsNotExist(err) {
			break
		} else if err != nil && !os.IsNotExist(err) {
			return SnapshotInfo{}, err
		}
		dest = filepath.Join(dir, fmt.Sprintf("%s-%d.db", base, i))
	}
	if err := backup(ctx, dest); err != nil {
		_ = os.Remove(dest)
		return SnapshotInfo{}, err
	}
	info, err := VerifySnapshotFile(dest, nil)
	if err != nil {
		_ = os.Remove(dest)
		_ = os.Remove(dest + ".json")
		return SnapshotInfo{}, err
	}
	info.Name = strings.TrimSpace(name)
	info.CreatedAt = now.UnixMilli()
	if err := writeSidecar(dest, info); err != nil {
		_ = os.Remove(dest)
		return SnapshotInfo{}, err
	}
	return info, nil
}

// VerifySnapshotFile verifies integrity and (when expected metadata is known)
// the recorded SHA-256/byte length of a snapshot.
func VerifySnapshotFile(path string, expected *SnapshotInfo) (SnapshotInfo, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return SnapshotInfo{}, err
	}
	if fi.IsDir() {
		return SnapshotInfo{}, fmt.Errorf("%s is a directory", path)
	}
	if expected == nil {
		if sc, ok := readSidecar(path); ok {
			expected = &sc
		}
	}
	sum, n, err := sha256File(path)
	if err != nil {
		return SnapshotInfo{}, err
	}
	if expected != nil {
		if expected.SHA256 != "" && !strings.EqualFold(expected.SHA256, sum) {
			return SnapshotInfo{}, fmt.Errorf("snapshot checksum mismatch (want %s, got %s)", expected.SHA256, sum)
		}
		if expected.Bytes > 0 && expected.Bytes != n {
			return SnapshotInfo{}, fmt.Errorf("snapshot size mismatch (want %d, got %d)", expected.Bytes, n)
		}
	}
	schema, err := VerifyDatabaseFile(path)
	if err != nil {
		return SnapshotInfo{}, err
	}
	info := SnapshotInfo{File: filepath.Base(path), Bytes: n, SHA256: sum, SchemaVersion: schema}
	if expected != nil {
		info.Name = expected.Name
		info.CreatedAt = expected.CreatedAt
	}
	return info, nil
}

// SnapshotList lists snapshot files in dir newest first, using sidecars when
// present and reading metadata from the database file otherwise.
func SnapshotList(dir string) ([]SnapshotInfo, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []SnapshotInfo{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []SnapshotInfo{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "snap-") && !strings.HasPrefix(name, "safety-") {
			continue
		}
		path := filepath.Join(dir, name)
		if sc, ok := readSidecar(path); ok && sc.File == name {
			if sc.Bytes == 0 {
				if fi, err := e.Info(); err == nil {
					sc.Bytes = fi.Size()
				}
			}
			out = append(out, sc)
			continue
		}
		if fi, err := e.Info(); err == nil {
			out = append(out, SnapshotInfo{File: name, Bytes: fi.Size(), CreatedAt: fi.ModTime().UnixMilli()})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].File > out[j].File
	})
	return out, nil
}

// ResolveSnapshot finds a snapshot by explicit path or by name/file inside dir.
func ResolveSnapshot(dir, ref string) (string, SnapshotInfo, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", SnapshotInfo{}, errors.New("which snapshot? give its name or file")
	}
	candidates := []string{}
	if st, err := os.Stat(ref); err == nil && !st.IsDir() {
		candidates = append(candidates, ref)
	} else {
		candidates = append(candidates, filepath.Join(dir, ref))
		if !strings.HasSuffix(ref, ".db") {
			candidates = append(candidates, filepath.Join(dir, ref+".db"))
		}
	}
	if list, err := SnapshotList(dir); err == nil {
		for _, sc := range list {
			if sc.Name == ref || sc.File == ref || strings.TrimSuffix(sc.File, ".db") == ref {
				p := filepath.Join(dir, sc.File)
				return p, sc, nil
			}
		}
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			info, _ := readSidecar(c)
			info.File = filepath.Base(c)
			return c, info, nil
		}
	}
	return "", SnapshotInfo{}, fmt.Errorf("snapshot %q not found in %s", ref, dir)
}

func openSQLiteFile(path string) (*sql.DB, error) {
	dsn := "file:" + url.PathEscape(path) + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	return sql.Open("sqlite", dsn)
}

// backupDatabaseFile makes a consistent VACUUM INTO copy of a closed/quiet
// SQLite path for rollback safety, verifying the result before publishing it.
func backupDatabaseFile(ctx context.Context, src, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("backup destination %s already exists", dest)
	} else if !os.IsNotExist(err) {
		return err
	}
	db, err := openSQLiteFile(src)
	if err != nil {
		return err
	}
	defer db.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".invc-safety-*.db")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Remove(tmpName); err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, tmpName); err != nil {
		return fmt.Errorf("safety backup: %w", err)
	}
	if _, err := VerifyDatabaseFile(tmpName); err != nil {
		return fmt.Errorf("safety backup verification: %w", err)
	}
	if err := os.Rename(tmpName, dest); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// RollbackOffline replaces a stopped local database with a verified snapshot.
// It refuses when WAL/SHM sidecars exist (station likely running), takes a
// mandatory verified safety copy of the current DB, atomically swaps the file,
// and verifies the restored database; failure restores the safety copy.
func RollbackOffline(ctx context.Context, dbPath, snapDir, ref string) (RollbackResult, error) {
	if strings.TrimSpace(dbPath) == "" {
		return RollbackResult{}, errors.New("database path is empty")
	}
	if _, err := os.Stat(dbPath); err != nil {
		return RollbackResult{}, fmt.Errorf("live database %s: %w", dbPath, err)
	}
	for _, suf := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Stat(dbPath + suf); err == nil {
			return RollbackResult{}, fmt.Errorf("database sidecar %s exists: stop the station and close every INVC process before rollback", filepath.Base(dbPath+suf))
		}
	}
	snapPath, snapInfo, err := ResolveSnapshot(snapDir, ref)
	if err != nil {
		return RollbackResult{}, err
	}
	verified, err := VerifySnapshotFile(snapPath, &snapInfo)
	if err != nil {
		return RollbackResult{}, fmt.Errorf("snapshot verification failed: %w", err)
	}
	if err := os.MkdirAll(snapDir, 0o700); err != nil {
		return RollbackResult{}, err
	}
	now := time.Now().UTC()
	safetyPath := filepath.Join(snapDir, "safety-"+now.Format("20060102-150405")+"-pre-rollback.db")
	for i := 1; ; i++ {
		if _, err := os.Stat(safetyPath); os.IsNotExist(err) {
			break
		}
		safetyPath = filepath.Join(snapDir, fmt.Sprintf("safety-%s-pre-rollback-%d.db", now.Format("20060102-150405"), i))
	}
	if err := backupDatabaseFile(ctx, dbPath, safetyPath); err != nil {
		return RollbackResult{}, fmt.Errorf("pre-rollback safety backup failed: %w", err)
	}
	safetyInfo, err := VerifySnapshotFile(safetyPath, nil)
	if err != nil {
		return RollbackResult{}, fmt.Errorf("pre-rollback safety backup verification failed: %w", err)
	}
	safetyInfo.Name = "pre-rollback safety"
	safetyInfo.CreatedAt = now.UnixMilli()
	if err := writeSidecar(safetyPath, safetyInfo); err != nil {
		return RollbackResult{}, err
	}

	// Copy the verified snapshot beside the live DB, then atomically replace.
	liveInfo, _ := os.Stat(dbPath)
	perm := os.FileMode(0o600)
	if liveInfo != nil {
		perm = liveInfo.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(dbPath), ".invc-rollback-*.db")
	if err != nil {
		return RollbackResult{}, err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(nil); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return RollbackResult{}, err
	}
	_ = tmp.Close()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	src, err := os.Open(snapPath)
	if err != nil {
		return RollbackResult{}, err
	}
	out, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		_ = src.Close()
		return RollbackResult{}, err
	}
	_, copyErr := io.Copy(out, src)
	syncErr := out.Sync()
	closeErr := out.Close()
	_ = src.Close()
	if copyErr != nil || syncErr != nil || closeErr != nil {
		return RollbackResult{}, errors.Join(copyErr, syncErr, closeErr)
	}
	_ = os.Chmod(tmpPath, perm)
	if _, err := VerifyDatabaseFile(tmpPath); err != nil {
		return RollbackResult{}, fmt.Errorf("staged rollback verification failed: %w", err)
	}
	if err := os.Rename(tmpPath, dbPath); err != nil {
		return RollbackResult{}, fmt.Errorf("replace live database: %w", err)
	}
	cleanup = false
	if _, err := VerifyDatabaseFile(dbPath); err != nil {
		// Best effort automatic restore of the safety copy.
		_ = os.Remove(dbPath)
		if rerr := os.Rename(safetyPath, dbPath); rerr != nil {
			if cp, oerr := os.Open(safetyPath); oerr == nil {
				if w, werr := os.Create(dbPath); werr == nil {
					_, _ = io.Copy(w, cp)
					_ = w.Close()
				}
				_ = cp.Close()
			}
		}
		return RollbackResult{}, fmt.Errorf("restored database failed verification (%v); safety backup at %s", err, safetyPath)
	}
	return RollbackResult{
		Snapshot: verified, Safety: safetyInfo, SafetyPath: safetyPath, RestoredPath: dbPath,
	}, nil
}
