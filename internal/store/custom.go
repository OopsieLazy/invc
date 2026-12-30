package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

func normalizeFieldKey(raw string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(raw))
	if key == "" || len(key) > 32 {
		return "", errors.New("field key must be 1-32 characters")
	}
	for i, r := range key {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-'
		if !ok || (i == 0 && !(r >= 'a' && r <= 'z')) {
			return "", fmt.Errorf("field key %q must start with a letter and use only a-z, 0-9, _ or -", raw)
		}
	}
	return key, nil
}

func cleanFieldLabel(raw string) (string, error) {
	label := strings.TrimSpace(raw)
	if label == "" {
		return "", errors.New("field label is required")
	}
	var b strings.Builder
	for _, r := range label {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	label = strings.TrimSpace(b.String())
	if label == "" {
		return "", errors.New("field label is required")
	}
	if utf8.RuneCountInString(label) > 80 {
		return "", errors.New("field label is too long (max 80 characters)")
	}
	return label, nil
}

func cleanFieldValue(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if utf8.RuneCountInString(value) > 500 {
		return "", errors.New("field value is too long (max 500 characters)")
	}
	return value, nil
}

func normalizeTag(raw string) (string, error) {
	tag := strings.ToLower(strings.TrimSpace(raw))
	tag = strings.TrimPrefix(tag, "#")
	if tag == "" {
		return "", errors.New("tag is required")
	}
	if utf8.RuneCountInString(tag) > 40 {
		return "", errors.New("tag is too long (max 40 characters)")
	}
	for _, r := range tag {
		if r <= 0x20 || r == 0x7f {
			return "", fmt.Errorf("tag %q cannot contain spaces or control characters", raw)
		}
	}
	return tag, nil
}

func itemExistsTx(ctx context.Context, tx *sql.Tx, cid int64) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM items WHERE cid=?`, cid).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// reindexItemTx rebuilds an item's search haystack after field/tag changes.
func (s *SQLite) reindexItemTx(ctx context.Context, tx *sql.Tx, cid int64) error {
	it, err := scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, cid))
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	hay, err := s.haystack(ctx, tx, it)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, cid)
	return err
}

// reindexFieldTx rebuilds haystacks for every item using a field definition
// (used when a label changes or a definition is restored/removed).
func (s *SQLite) reindexFieldTx(ctx context.Context, tx *sql.Tx, key string) error {
	rows, err := tx.QueryContext(ctx, `SELECT cid FROM item_fields WHERE key=? ORDER BY cid`, key)
	if err != nil {
		return err
	}
	var cids []int64
	for rows.Next() {
		var cid int64
		if err := rows.Scan(&cid); err != nil {
			rows.Close()
			return err
		}
		cids = append(cids, cid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, cid := range cids {
		if err := s.reindexItemTx(ctx, tx, cid); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLite) CustomFields(ctx context.Context) ([]CustomField, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT key, label, created_at FROM custom_fields ORDER BY label COLLATE NOCASE, key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CustomField{}
	for rows.Next() {
		var f CustomField
		if err := rows.Scan(&f.Key, &f.Label, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *SQLite) SetCustomField(ctx context.Context, key, label string) error {
	key, err := normalizeFieldKey(key)
	if err != nil {
		return err
	}
	label, err = cleanFieldLabel(label)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var before string
		err := tx.QueryRowContext(ctx, `SELECT label FROM custom_fields WHERE key=?`, key).Scan(&before)
		existed := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if existed && before == label {
			return nil
		}
		now := time.Now().UnixMilli()
		if existed {
			if _, err := tx.ExecContext(ctx, `UPDATE custom_fields SET label=? WHERE key=?`, label, key); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO custom_fields(key,label,created_at) VALUES(?,?,?)`, key, label, now); err != nil {
				return err
			}
		}
		if err := s.reindexFieldTx(ctx, tx, key); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{
			"fieldKey": key, "fieldLabel": label, "fieldExisted": existed, "fieldBefore": before,
		})
		verb := "defined"
		if existed {
			verb = "renamed"
		}
		return appendLog(ctx, tx, "field.def",
			fmt.Sprintf("%s custom field %s (%q)", verb, key, label), nil, string(undo))
	})
}

func (s *SQLite) ItemFields(ctx context.Context, cid int64) ([]ItemField, error) {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM items WHERE cid=?`, cid).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, ErrNotFound
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT f.key, COALESCE(cf.label, f.key), f.value
		   FROM item_fields f LEFT JOIN custom_fields cf ON cf.key=f.key
		  WHERE f.cid=? ORDER BY COALESCE(cf.label, f.key) COLLATE NOCASE, f.key`, cid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ItemField{}
	for rows.Next() {
		var f ItemField
		if err := rows.Scan(&f.Key, &f.Label, &f.Value); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *SQLite) SetItemField(ctx context.Context, cid int64, key, value string) error {
	key, err := normalizeFieldKey(key)
	if err != nil {
		return err
	}
	value, err = cleanFieldValue(value)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := itemExistsTx(ctx, tx, cid); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM custom_fields WHERE key=?`, key).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("unknown field %q (define it first: field add %s %q)", key, key, key)
		}
		var before string
		err := tx.QueryRowContext(ctx, `SELECT value FROM item_fields WHERE cid=? AND key=?`, cid, key).Scan(&before)
		existed := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if value == "" {
			if !existed {
				return nil
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM item_fields WHERE cid=? AND key=?`, cid, key); err != nil {
				return err
			}
		} else {
			if existed && before == value {
				return nil
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO item_fields(cid,key,value) VALUES(?,?,?)
				 ON CONFLICT(cid,key) DO UPDATE SET value=excluded.value`, cid, key, value); err != nil {
				return err
			}
		}
		if err := s.reindexItemTx(ctx, tx, cid); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{
			"cid": cid, "fieldKey": key, "fieldExisted": existed, "fieldBefore": before,
		})
		text := fmt.Sprintf("cleared field %s on %s", key, CIDStr(cid))
		if value != "" {
			text = fmt.Sprintf("set field %s=%s on %s", key, value, CIDStr(cid))
		}
		return appendLog(ctx, tx, "field.set", text, &cid, string(undo))
	})
}

func (s *SQLite) Tags(ctx context.Context, cid int64) ([]string, error) {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM items WHERE cid=?`, cid).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, ErrNotFound
	}
	rows, err := s.db.QueryContext(ctx, `SELECT tag FROM item_tags WHERE cid=? ORDER BY tag`, cid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		out = append(out, tag)
	}
	return out, rows.Err()
}

func (s *SQLite) AddTag(ctx context.Context, cid int64, raw string) error {
	tag, err := normalizeTag(raw)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := itemExistsTx(ctx, tx, cid); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM item_tags WHERE cid=? AND tag=?`, cid, tag).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("%s is already tagged %q", CIDStr(cid), tag)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO item_tags(cid,tag) VALUES(?,?)`, cid, tag); err != nil {
			return err
		}
		if err := s.reindexItemTx(ctx, tx, cid); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{"cid": cid, "tag": tag})
		return appendLog(ctx, tx, "tag.add",
			fmt.Sprintf("tagged %s with %s", CIDStr(cid), tag), &cid, string(undo))
	})
}

func (s *SQLite) RemoveTag(ctx context.Context, cid int64, raw string) error {
	tag, err := normalizeTag(raw)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := itemExistsTx(ctx, tx, cid); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM item_tags WHERE cid=? AND tag=?`, cid, tag)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if err := s.reindexItemTx(ctx, tx, cid); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{"cid": cid, "tag": tag})
		return appendLog(ctx, tx, "tag.del",
			fmt.Sprintf("removed tag %s from %s", tag, CIDStr(cid)), &cid, string(undo))
	})
}
