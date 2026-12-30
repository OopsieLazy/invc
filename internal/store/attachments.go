package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"
)

const MaxAttachmentBytes = 8 << 20

// AttachmentAllowedMime is a deliberately conservative allowlist for workshop
// datasheets/drawings/archives. No HTML/SVG/executables (active or dangerous
// content); unknown binaries can use text/plain or zip.
func AttachmentAllowedMime(m string) bool {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "image/jpeg", "image/png", "image/webp", "image/gif",
		"application/pdf", "text/plain", "text/csv", "application/json",
		"application/zip", "application/octet-stream":
		return true
	}
	return false
}

func cleanAttachmentName(name string) (string, error) {
	name = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(name, "\\", "/"), "\x00", ""))
	name = path.Base(name)
	if name == "" || name == "." || name == "/" {
		return "", errors.New("attachment filename is required")
	}
	if len(name) > 200 {
		name = name[:200]
	}
	return name, nil
}

func (s *SQLite) Attachments(ctx context.Context, cid int64) ([]Attachment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT a.id,a.cid,a.name,a.mime,a.bytes,a.added_at
		   FROM attachments a JOIN items i ON i.cid=a.cid
		  WHERE a.cid=? ORDER BY a.id`, cid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.ID, &a.CID, &a.Name, &a.Mime, &a.Bytes, &a.AddedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *SQLite) Attachment(ctx context.Context, id int64) (Attachment, []byte, error) {
	var a Attachment
	var data []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT a.id,a.cid,a.name,a.mime,a.bytes,a.added_at,a.data
		   FROM attachments a JOIN items i ON i.cid=a.cid WHERE a.id=?`, id).
		Scan(&a.ID, &a.CID, &a.Name, &a.Mime, &a.Bytes, &a.AddedAt, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return a, nil, ErrNotFound
	}
	return a, data, err
}

func (s *SQLite) AddAttachment(ctx context.Context, cid int64, name, mime string, data []byte) (Attachment, error) {
	var a Attachment
	name, err := cleanAttachmentName(name)
	if err != nil {
		return a, err
	}
	if len(data) == 0 {
		return a, errors.New("attachment is empty")
	}
	if len(data) > MaxAttachmentBytes {
		return a, fmt.Errorf("attachment is too large (%d bytes; max %d)", len(data), MaxAttachmentBytes)
	}
	mime = strings.ToLower(strings.TrimSpace(mime))
	if !AttachmentAllowedMime(mime) {
		return a, fmt.Errorf("unsupported attachment type %q", mime)
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM items WHERE cid=?`, cid).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return ErrNotFound
		}
		now := time.Now().UnixMilli()
		res, err := tx.ExecContext(ctx,
			`INSERT INTO attachments(cid,name,mime,bytes,data,added_at) VALUES(?,?,?,?,?,?)`,
			cid, name, mime, len(data), data, now)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		a = Attachment{ID: id, CID: cid, Name: name, Mime: mime, Bytes: len(data), AddedAt: now}
		undo, _ := json.Marshal(map[string]any{"attachmentID": id})
		return appendLog(ctx, tx, "attach.add",
			fmt.Sprintf("attached %s to %s (%d bytes)", name, CIDStr(cid), len(data)), &cid, string(undo))
	})
	return a, err
}

type attachmentBlob struct {
	ID      int64  `json:"id"`
	CID     int64  `json:"cid"`
	Name    string `json:"name"`
	Mime    string `json:"mime"`
	Bytes   int    `json:"bytes"`
	AddedAt int64  `json:"added_at"`
	Data    []byte `json:"data"`
}

func (s *SQLite) DeleteAttachment(ctx context.Context, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var b attachmentBlob
		err := tx.QueryRowContext(ctx,
			`SELECT id,cid,name,mime,bytes,data,added_at FROM attachments WHERE id=?`, id).
			Scan(&b.ID, &b.CID, &b.Name, &b.Mime, &b.Bytes, &b.Data, &b.AddedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM attachments WHERE id=?`, id); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{"attachmentBefore": b})
		return appendLog(ctx, tx, "attach.del",
			fmt.Sprintf("removed attachment %s from %s", b.Name, CIDStr(b.CID)), &b.CID, string(undo))
	})
}
