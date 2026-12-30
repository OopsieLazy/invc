package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// Alternates returns the substitute items explicitly linked from cid.
func (s *SQLite) Alternates(ctx context.Context, cid int64) ([]Item, error) {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM items WHERE cid=?`, cid).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, ErrNotFound
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+itemCols+`
		  FROM items
		 WHERE cid IN (SELECT alt_cid FROM item_alternates WHERE cid=?)
		 ORDER BY name COLLATE NOCASE, cid`, cid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *SQLite) AddAlternate(ctx context.Context, cid, alt int64) error {
	if cid == alt {
		return errors.New("an item cannot be its own alternate")
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var name, altName string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM items WHERE cid=?`, cid).Scan(&name); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT name FROM items WHERE cid=?`, alt).Scan(&altName); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		var exists int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM item_alternates WHERE cid=? AND alt_cid=?`, cid, alt).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			return fmt.Errorf("%s is already an alternate for %s", CIDStr(alt), CIDStr(cid))
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO item_alternates(cid,alt_cid) VALUES(?,?)`, cid, alt); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{"cid": cid, "alt": alt})
		return appendLog(ctx, tx, "alt.add",
			fmt.Sprintf("alternate %s %s added for %s %s", CIDStr(alt), altName, CIDStr(cid), name),
			&cid, string(undo))
	})
}

func (s *SQLite) RemoveAlternate(ctx context.Context, cid, alt int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM item_alternates WHERE cid=? AND alt_cid=?`, cid, alt).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return ErrNotFound
		}
		var altName string
		tx.QueryRowContext(ctx, `SELECT name FROM items WHERE cid=?`, alt).Scan(&altName)
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM item_alternates WHERE cid=? AND alt_cid=?`, cid, alt); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{"cid": cid, "alt": alt})
		return appendLog(ctx, tx, "alt.del",
			fmt.Sprintf("alternate %s %s removed from %s", CIDStr(alt), altName, CIDStr(cid)),
			&cid, string(undo))
	})
}
