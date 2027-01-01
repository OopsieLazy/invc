package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ── cycle count ─────────────────────────────────────────────────────────────

// RecordCount books the result of physically counting a bin. It writes the corrected
// quantity, stamps the item as counted, and keeps the discrepancy in the count history
// — all in one transaction, so a count can never be half-recorded.
//
// A count that MATCHES is still recorded. "We checked and it was right" is exactly the
// evidence an audit trail exists to provide.
func (s *SQLite) RecordCount(ctx context.Context, cid int64, actual int, scope string) (Item, error) {
	if actual < 0 {
		return Item{}, fmt.Errorf("a counted quantity cannot be negative")
	}
	var out Item
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var expected int
		var name string
		var bin int
		err := tx.QueryRowContext(ctx, `SELECT qty, name, bin FROM items WHERE cid=?`, cid).
			Scan(&expected, &name, &bin)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		beforeLocs, err := loadLocations(ctx, tx, cid)
		if err != nil {
			return err
		}
		if len(beforeLocs) == 0 {
			beforeLocs = []ItemLocation{{CID: cid, Bin: bin, Qty: expected}}
		}
		locs := resizeLocations(beforeLocs, bin, actual)
		if err := setItemLocations(ctx, tx, cid, bin, locs, true); err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		if _, err := tx.ExecContext(ctx,
			`UPDATE items SET counted_at=?, updated_at=? WHERE cid=?`, now, now, cid); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO countlog(ts,cid,expected,actual,scope) VALUES(?,?,?,?,?)`,
			now, cid, expected, actual, scope); err != nil {
			return err
		}
		text := fmt.Sprintf("counted %s: %d (was %d)", name, actual, expected)
		if actual == expected {
			text = fmt.Sprintf("counted %s: %d, matched", name, actual)
		}
		undo, _ := json.Marshal(map[string]any{
			"cid": cid, "countBefore": expected, "locations": beforeLocs, "primary": bin,
		})
		return appendLog(ctx, tx, "count", text, &cid, string(undo))
	})
	if err != nil {
		return out, err
	}
	return s.Item(ctx, cid)
}

// CountLog returns the most recent count results, newest first.
func (s *SQLite) CountLog(ctx context.Context, limit int) ([]CountEntry, error) {
	if limit <= 0 || limit > MaxLimit {
		limit = 100
	}
	return s.countLog(ctx, `
		SELECT c.id, c.ts, c.cid, COALESCE(i.name,'(deleted)'), c.expected, c.actual, c.scope
		  FROM countlog c
		  LEFT JOIN items i ON i.cid = c.cid
		 ORDER BY c.id DESC LIMIT ?`, limit)
}

// CountLogFor returns one item's cycle-count history, newest first. The
// (cid, ts) index keeps item checks quick even when the shop-wide countlog has
// years of entries.
func (s *SQLite) CountLogFor(ctx context.Context, cid int64, limit int) ([]CountEntry, error) {
	if limit <= 0 || limit > MaxLimit {
		limit = 20
	}
	return s.countLog(ctx, `
		SELECT c.id, c.ts, c.cid, COALESCE(i.name,'(deleted)'), c.expected, c.actual, c.scope
		  FROM countlog c
		  LEFT JOIN items i ON i.cid = c.cid
		 WHERE c.cid = ?
		 ORDER BY c.ts DESC, c.id DESC LIMIT ?`, cid, limit)
}

func (s *SQLite) countLog(ctx context.Context, query string, args ...any) ([]CountEntry, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []CountEntry{}
	for rows.Next() {
		var e CountEntry
		if err := rows.Scan(&e.ID, &e.TS, &e.CID, &e.Name, &e.Expected, &e.Actual, &e.Scope); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// MergeItems folds a duplicate into the item being kept: their quantities add up, any
// empty field on the survivor is filled from the duplicate, every BOM line pointing at
// the duplicate is repointed, and the duplicate is removed. One transaction, one undo.
func (s *SQLite) MergeItems(ctx context.Context, keep, drop int64) error {
	if keep == drop {
		return fmt.Errorf("cannot merge an item into itself")
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		k, err := scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, keep))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		d, err := scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, drop))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}

		keepLocs, err := loadLocations(ctx, tx, keep)
		if err != nil {
			return err
		}
		if len(keepLocs) == 0 {
			keepLocs = []ItemLocation{{CID: keep, Bin: k.Bin, Qty: k.Qty}}
		}
		dropLocs, err := loadLocations(ctx, tx, drop)
		if err != nil {
			return err
		}
		if len(dropLocs) == 0 {
			dropLocs = []ItemLocation{{CID: drop, Bin: d.Bin, Qty: d.Qty}}
		}

		merged := k
		merged.Qty = k.Qty + d.Qty
		if merged.Min < d.Min {
			merged.Min = d.Min
		}
		if merged.CostCents == 0 {
			merged.CostCents = d.CostCents
		}
		// the survivor keeps what it has; blanks are filled from the duplicate
		fill := func(dst *string, src string) {
			if strings.TrimSpace(*dst) == "" {
				*dst = src
			}
		}
		fill(&merged.Value, d.Value)
		fill(&merged.Pkg, d.Pkg)
		fill(&merged.Part, d.Part)
		fill(&merged.Supplier, d.Supplier)
		fill(&merged.Source, d.Source)
		fill(&merged.Link, d.Link)
		if strings.TrimSpace(merged.Notes) == "" {
			merged.Notes = d.Notes
		} else if strings.TrimSpace(d.Notes) != "" && merged.Notes != d.Notes {
			merged.Notes = merged.Notes + " | " + d.Notes
		}

		now := time.Now().UnixMilli()
		classDept, classSec := classValues(merged)
		if _, err := tx.ExecContext(ctx,
			`UPDATE items SET class_dept=?,class_sec=?,qty=?,min=?,cost_cents=?,value=?,pkg=?,part=?,supplier=?,source=?,link=?,notes=?,updated_at=?
			 WHERE cid=?`,
			classDept, classSec, merged.Qty, merged.Min, merged.CostCents, merged.Value, merged.Pkg, merged.Part,
			merged.Supplier, merged.Source, merged.Link, merged.Notes, now, keep); err != nil {
			return err
		}
		combined := append(append([]ItemLocation{}, keepLocs...), dropLocs...)
		if err := setItemLocations(ctx, tx, keep, k.Bin, combined, false); err != nil {
			return err
		}
		var fresh Item
		if fresh, err = scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, keep)); err != nil {
			return err
		}
		hay, err := s.haystack(ctx, tx, fresh)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, keep); err != nil {
			return err
		}

		// Snapshot both sides' exact BOM lines before touching anything so undo
		// restores a project that referenced both items exactly, including the
		// survivor's originally-lower need that the merge keeps via MAX(qty).
		keepBom, err := mergeBomLines(ctx, tx, keep)
		if err != nil {
			return err
		}
		dropBom, err := mergeBomLines(ctx, tx, drop)
		if err != nil {
			return err
		}

		// Repoint BOM lines. A project that referenced BOTH keeps the larger need,
		// because the two lines are now the same part.
		for _, l := range dropBom {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO bom(pid,cid,qty) VALUES(?,?,?)
				 ON CONFLICT(pid,cid) DO UPDATE SET qty=MAX(bom.qty, excluded.qty)`,
				l.PID, keep, l.Qty); err != nil {
				return err
			}
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM items WHERE cid=?`, drop); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{
			"mergeKeepBefore": k, "item": d, "cid": drop,
			"mergeKeepBom": keepBom, "mergeDropBom": dropBom,
			"mergeKeepLocations": keepLocs, "mergeDropLocations": dropLocs,
		})
		return appendLog(ctx, tx, "merge",
			fmt.Sprintf("merged %s into %s (qty %d)", CIDStr(drop), CIDStr(keep), merged.Qty),
			&keep, string(undo))
	})
}

// mergeBomLine is one project's BOM row for an item, kept for exact merge undo.
type mergeBomLine struct {
	PID int64 `json:"pid"`
	Qty int   `json:"qty"`
}

func mergeBomLines(ctx context.Context, tx *sql.Tx, cid int64) ([]mergeBomLine, error) {
	rows, err := tx.QueryContext(ctx, `SELECT pid, qty FROM bom WHERE cid=? ORDER BY pid`, cid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	lines := []mergeBomLine{}
	for rows.Next() {
		var l mergeBomLine
		if err := rows.Scan(&l.PID, &l.Qty); err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	return lines, rows.Err()
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// ── backup ──────────────────────────────────────────────────────────────────

// Backup writes a consistent, verified copy of the entire database to destPath.
//
// It uses SQLite's own VACUUM INTO rather than copying the file, because copying a
// live database can catch it mid-write and produce a backup that will not open. This
// is safe to run while the shop is scanning and taking stock.
//
// The snapshot is written to a hidden sibling temp file, verified with
// integrity_check, then renamed into place. A watcher or scheduled backup list never
// sees a half-written or unverified `invc-backup-*.db` at the final path.
func (s *SQLite) Backup(ctx context.Context, destPath string) error {
	if _, err := os.Stat(destPath); err == nil {
		return fmt.Errorf("backup destination %s already exists", destPath)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("check backup destination %s: %w", destPath, err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(destPath), filepath.Base(destPath)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create backup temp file: %w", err)
	}
	tmpName := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("create backup temp file: %w", err)
	}
	// VACUUM INTO requires a path that does not exist yet.
	if err := os.Remove(tmpName); err != nil {
		return fmt.Errorf("prepare backup temp path: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, tmpName); err != nil {
		return fmt.Errorf("backup to %s: %w", destPath, err)
	}
	if err := verifyBackup(ctx, tmpName); err != nil {
		return fmt.Errorf("backup verification failed for %s: %w", destPath, err)
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		return fmt.Errorf("publish backup %s: %w", destPath, err)
	}
	cleanup = false
	return nil
}

func verifyBackup(ctx context.Context, path string) error {
	dsn := "file:" + url.PathEscape(path) + "?mode=ro"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("integrity_check returned %q", result)
	}
	return nil
}

// Path reports where the live database file lives.
func (s *SQLite) Path() string { return s.path }

// ── build ───────────────────────────────────────────────────────────────────

// BuildProject consumes a project's BOM from stock in ONE transaction with ONE log
// entry, and marks the project as building.
//
// It exists because doing it as a loop of AdjustQty calls produced a separate log entry
// per part plus another for the status — so `undo` after a build reversed only the
// status change and left the parts off the shelf. A build is one decision by one person
// and has to reverse as one.
//
// partial=false refuses unless every line can be filled; partial=true takes what is
// there. Either way it reports what it actually took.
func (s *SQLite) BuildProject(ctx context.Context, pid int64, partial bool) (taken int, short []BomLine, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM projects WHERE pid=?`, pid).
			Scan(&name); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}

		lines, err := expandBom(ctx, tx, pid)
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			return fmt.Errorf("%s has no parts yet", name)
		}

		short = nil
		for _, l := range lines {
			if l.Have < l.Need {
				short = append(short, l)
			}
		}
		if len(short) > 0 && !partial {
			return errShort
		}

		type tookLine struct {
			CID       int64          `json:"cid"`
			Qty       int            `json:"qty"`
			Locations []ItemLocation `json:"locations,omitempty"`
			Primary   int            `json:"primary,omitempty"`
		}
		var took []tookLine
		taken = 0
		for _, l := range lines {
			n := l.Need
			if n > l.Have {
				n = l.Have
			}
			if n <= 0 {
				continue
			}
			var bin int
			if err := tx.QueryRowContext(ctx, `SELECT bin FROM items WHERE cid=?`, l.CID).Scan(&bin); err != nil {
				return err
			}
			beforeLocs, err := loadLocations(ctx, tx, l.CID)
			if err != nil {
				return err
			}
			if len(beforeLocs) == 0 {
				beforeLocs = []ItemLocation{{CID: l.CID, Bin: bin, Qty: l.Have}}
			}
			afterLocs := consumeLocations(beforeLocs, bin, n)
			if err := setItemLocations(ctx, tx, l.CID, bin, afterLocs, true); err != nil {
				return err
			}
			took = append(took, tookLine{CID: l.CID, Qty: n, Locations: beforeLocs, Primary: bin})
			taken += n
		}

		var statusBefore string
		tx.QueryRowContext(ctx, `SELECT status FROM projects WHERE pid=?`, pid).Scan(&statusBefore)
		if _, err := tx.ExecContext(ctx, `UPDATE projects SET status='building' WHERE pid=?`, pid); err != nil {
			return err
		}

		undo, _ := json.Marshal(map[string]any{
			"buildTook": took, "pid": pid, "buildStatus": statusBefore,
		})
		word := "built"
		if len(short) > 0 {
			word = "part-built"
		}
		return appendLog(ctx, tx, "build",
			fmt.Sprintf("%s %s — took %d piece%s across %d line%s",
				word, name, taken, plural(taken), len(took), plural(len(took))),
			nil, string(undo))
	})
	return taken, short, err
}

// ErrShortStock is the sentinel a build returns when stock is missing. It is
// exported so the HTTP remote Store can recreate the same error across the wire.
var ErrShortStock = errors.New("not enough stock")

// errShort signals that a build was refused for lack of stock. The caller turns it into
// the shortage list the user sees.
var errShort = ErrShortStock

// ErrShort reports whether a build failed because parts were missing.
func ErrShort(err error) bool { return errors.Is(err, errShort) }
