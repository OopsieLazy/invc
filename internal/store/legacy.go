package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ImportLegacyItems restores an old INVOS export into an EMPTY inventory while
// preserving its C-IDs (printed labels already carry them). It is one transaction
// and one undoable log entry, so `undo` removes the whole legacy import.
func (s *SQLite) ImportLegacyItems(ctx context.Context, items []Item, source string) (int, error) {
	if len(items) == 0 {
		return 0, errors.New("nothing to import")
	}
	seen := map[int64]bool{}
	for i, it := range items {
		if err := validateItem(it); err != nil {
			return 0, fmt.Errorf("row %d: %w", i+1, err)
		}
		if it.CID <= 0 {
			return 0, fmt.Errorf("row %d has no usable C-ID", i+1)
		}
		if seen[it.CID] {
			return 0, fmt.Errorf("row %d repeats C-%04d", i+1, it.CID)
		}
		seen[it.CID] = true
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM items`).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			return errors.New("legacy import requires an empty inventory (start with a fresh database)")
		}
		labels, err := loadLabels(ctx, tx)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		ins, err := tx.PrepareContext(ctx,
			`INSERT INTO items(cid,name,norm,bin,class_dept,class_sec,qty,min,cost_cents,value,pkg,part,supplier,source,link,notes,created_at,updated_at,counted_at)
			 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
		if err != nil {
			return err
		}
		defer ins.Close()
		var minCID, maxCID int64
		for _, it := range items {
			if minCID == 0 || it.CID < minCID {
				minCID = it.CID
			}
			if it.CID > maxCID {
				maxCID = it.CID
			}
		}
		for _, it := range items {
			hay := Norm(strings.Join([]string{
				it.Name, it.Value, it.Pkg, it.Part, it.Notes,
				fmt.Sprintf("bin %d", it.Bin), CIDStr(it.CID),
				labels[fmt.Sprintf("d%d", it.Dept())],
				labels[fmt.Sprintf("%d%d", it.Dept(), it.Section())],
			}, " "))
			classDept, classSec := classValues(it)
			created := it.CreatedAt
			if created <= 0 {
				created = now
			}
			updated := it.UpdatedAt
			if updated <= 0 {
				updated = now
			}
			if _, err := ins.ExecContext(ctx, it.CID, it.Name, hay, it.Bin, classDept, classSec, it.Qty, it.Min,
				it.CostCents, it.Value, it.Pkg, it.Part, it.Supplier, it.Source, it.Link, it.Notes,
				created, updated, it.CountedAt); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO item_locations(cid,bin,qty) VALUES(?,?,?)`, it.CID, it.Bin, it.Qty); err != nil {
				return err
			}
		}
		// Keep the AUTOINCREMENT high-water mark at the highest legacy C-ID so the
		// next new part never reuses an old label.
		_, _ = tx.ExecContext(ctx,
			`INSERT INTO sqlite_sequence(name,seq) SELECT 'items', ? WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name='items')`, maxCID)
		_, _ = tx.ExecContext(ctx,
			`UPDATE sqlite_sequence SET seq = MAX(seq, ?) WHERE name='items'`, maxCID)
		undo, _ := json.Marshal(map[string]any{"from": minCID, "to": maxCID})
		if err := appendLog(ctx, tx, "import.legacy",
			fmt.Sprintf("imported %d legacy items (%s)", len(items), source), nil, string(undo)); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(items), nil
}
