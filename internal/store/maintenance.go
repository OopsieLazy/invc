package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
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
		err := tx.QueryRowContext(ctx, `SELECT qty, name FROM items WHERE cid=?`, cid).
			Scan(&expected, &name)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		if _, err := tx.ExecContext(ctx,
			`UPDATE items SET qty=?, counted_at=?, updated_at=? WHERE cid=?`,
			actual, now, now, cid); err != nil {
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
		undo, _ := json.Marshal(map[string]any{"cid": cid, "countBefore": expected})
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
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.ts, c.cid, COALESCE(i.name,'(deleted)'), c.expected, c.actual, c.scope
		  FROM countlog c
		  LEFT JOIN items i ON i.cid = c.cid
		 ORDER BY c.id DESC LIMIT ?`, limit)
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

// BulkUpdate applies many edits in one transaction and records them as ONE log entry.
//
// This is what `tidy apply` and the doctor's repairs run through: renaming 400 items
// has to be a single undoable action, not 400 of them, or backing the change out means
// pressing undo 400 times.
func (s *SQLite) BulkUpdate(ctx context.Context, patches []ItemPatch, what string) (int, error) {
	if len(patches) == 0 {
		return 0, nil
	}
	changed := 0
	err := s.tx(ctx, func(tx *sql.Tx) error {
		before := make([]Item, 0, len(patches))
		now := time.Now().UnixMilli()

		for _, p := range patches {
			cur, err := scanItem(tx.QueryRowContext(ctx,
				`SELECT `+itemCols+` FROM items WHERE cid=?`, p.CID))
			if errors.Is(err, sql.ErrNoRows) {
				continue // an item deleted since the scan is not an error, just skip it
			} else if err != nil {
				return err
			}
			norm, err := normalizeItemPatch(p.Patch)
			if err != nil {
				return err
			}

			cols := make([]string, 0, len(norm))
			for col := range norm {
				cols = append(cols, col)
			}
			if len(cols) == 0 {
				continue
			}
			sort.Strings(cols) // columns and values must stay paired
			sets := make([]string, 0, len(cols)+1)
			args := make([]any, 0, len(cols)+2)
			for _, c := range cols {
				sets = append(sets, c+"=?")
				args = append(args, norm[c])
			}
			sets = append(sets, "updated_at=?")
			args = append(args, now, p.CID)

			if _, err := tx.ExecContext(ctx,
				`UPDATE items SET `+strings.Join(sets, ",")+` WHERE cid=?`, args...); err != nil {
				return err
			}
			after, err := scanItem(tx.QueryRowContext(ctx,
				`SELECT `+itemCols+` FROM items WHERE cid=?`, p.CID))
			if err != nil {
				return err
			}
			hay, err := s.haystack(ctx, tx, after)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, p.CID); err != nil {
				return err
			}
			before = append(before, cur)
			changed++
		}

		if changed == 0 {
			return nil
		}
		undo, _ := json.Marshal(map[string]any{"bulkBefore": before})
		return appendLog(ctx, tx, "bulk",
			fmt.Sprintf("%s — %d item%s", what, changed, plural(changed)), nil, string(undo))
	})
	return changed, err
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

		merged := k
		merged.Qty = k.Qty + d.Qty
		if merged.Min < d.Min {
			merged.Min = d.Min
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
			merged.Notes = merged.Notes + " · " + d.Notes
		}

		now := time.Now().UnixMilli()
		if _, err := tx.ExecContext(ctx,
			`UPDATE items SET qty=?,min=?,value=?,pkg=?,part=?,supplier=?,source=?,link=?,notes=?,updated_at=?
			 WHERE cid=?`,
			merged.Qty, merged.Min, merged.Value, merged.Pkg, merged.Part,
			merged.Supplier, merged.Source, merged.Link, merged.Notes, now, keep); err != nil {
			return err
		}
		hay, err := s.haystack(ctx, tx, merged)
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

// Backup writes a consistent copy of the entire database to destPath.
//
// It uses SQLite's own VACUUM INTO rather than copying the file, because copying a
// live database can catch it mid-write and produce a backup that will not open. This
// is safe to run while the shop is scanning and taking stock.
func (s *SQLite) Backup(ctx context.Context, destPath string) error {
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, destPath); err != nil {
		return fmt.Errorf("backup to %s: %w", destPath, err)
	}
	// A backup that cannot be opened or fails SQLite integrity_check is not a
	// backup. Remove only the file VACUUM INTO just created on verification failure.
	if err := verifyBackup(ctx, destPath); err != nil {
		_ = os.Remove(destPath)
		return fmt.Errorf("backup verification failed for %s: %w", destPath, err)
	}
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

		rows, err := tx.QueryContext(ctx, `
			SELECT b.cid, i.name, i.bin, b.qty, i.qty, i.min
			  FROM bom b JOIN items i ON i.cid = b.cid
			 WHERE b.pid = ? ORDER BY i.bin`, pid)
		if err != nil {
			return err
		}
		var lines []BomLine
		for rows.Next() {
			var l BomLine
			if err := rows.Scan(&l.CID, &l.Name, &l.Bin, &l.Need, &l.Have, &l.Min); err != nil {
				rows.Close()
				return err
			}
			lines = append(lines, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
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

		now := time.Now().UnixMilli()
		type tookLine struct {
			CID int64 `json:"cid"`
			Qty int   `json:"qty"`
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
			if _, err := tx.ExecContext(ctx,
				`UPDATE items SET qty = qty - ?, updated_at = ? WHERE cid = ?`, n, now, l.CID); err != nil {
				return err
			}
			took = append(took, tookLine{CID: l.CID, Qty: n})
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
