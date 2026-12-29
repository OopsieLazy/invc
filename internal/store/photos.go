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

// MaxPhotoBytes caps a stored component image. The station UI downscales to 640px
// JPEG before upload (typically well under 200 KiB); the CLI also enforces this so
// a stray camera original cannot bloat the SQLite file.
const MaxPhotoBytes = 8 << 20

// ValidPhotoMime accepts only browser-renderable raster images. SVG is refused on
// purpose because an active SVG document does not belong in an <img> attachment.
func ValidPhotoMime(mime string) bool {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return true
	}
	return false
}

type photoBlob struct {
	Mime string `json:"mime"`
	Data []byte `json:"data"`
}

// SetPhoto stores or replaces an item's picture in one transaction and logs it
// with an undo payload holding the previous photo (if any). Photos live in their
// own table so listing items never drags image bytes through memory.
func (s *SQLite) SetPhoto(ctx context.Context, cid int64, mime string, data []byte) error {
	if len(data) == 0 {
		return errors.New("photo is empty")
	}
	if len(data) > MaxPhotoBytes {
		return fmt.Errorf("photo is too large (%d bytes; max %d)", len(data), MaxPhotoBytes)
	}
	mime = strings.ToLower(strings.TrimSpace(mime))
	if mime == "" {
		mime = "image/jpeg"
	}
	if !ValidPhotoMime(mime) {
		return fmt.Errorf("unsupported photo type %q (use jpeg, png, webp or gif)", mime)
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		var name string
		err := tx.QueryRowContext(ctx, `SELECT name FROM items WHERE cid=?`, cid).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		var before *photoBlob
		var oldMime string
		var oldData []byte
		err = tx.QueryRowContext(ctx, `SELECT mime, data FROM photos WHERE cid=?`, cid).Scan(&oldMime, &oldData)
		if err == nil {
			before = &photoBlob{Mime: oldMime, Data: oldData}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		now := time.Now().UnixMilli()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO photos(cid,mime,data,added_at) VALUES(?,?,?,?)
			 ON CONFLICT(cid) DO UPDATE SET mime=excluded.mime, data=excluded.data, added_at=excluded.added_at`,
			cid, mime, data, now); err != nil {
			return err
		}
		verb := "attached"
		if before != nil {
			verb = "replaced"
		}
		undo, _ := json.Marshal(map[string]any{"cid": cid, "photoBefore": before})
		return appendLog(ctx, tx, "photo.set",
			fmt.Sprintf("%s photo for %s %s", verb, CIDStr(cid), name), &cid, string(undo))
	})
}

// Photo returns one item's stored picture. A photo for a deleted item is not
// served (the row remains so undo can restore the item with its image intact).
func (s *SQLite) Photo(ctx context.Context, cid int64) (string, []byte, error) {
	var mime string
	var data []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT p.mime, p.data FROM photos p JOIN items i ON i.cid=p.cid WHERE p.cid=?`, cid).
		Scan(&mime, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	return mime, data, err
}

// PhotoIDs lists which existing items have a stored picture. Asking for this
// list is cheap and lets the window show a photo/placeholder without probing
// raw image endpoints for every selected row.
func (s *SQLite) PhotoIDs(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.cid FROM photos p JOIN items i ON i.cid=p.cid ORDER BY p.cid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var cid int64
		if err := rows.Scan(&cid); err != nil {
			return nil, err
		}
		out = append(out, cid)
	}
	return out, rows.Err()
}

// DeletePhoto removes an item's picture and keeps the removed blob in the undo
// payload so one undo can restore it.
func (s *SQLite) DeletePhoto(ctx context.Context, cid int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var mime string
		var data []byte
		var name string
		err := tx.QueryRowContext(ctx,
			`SELECT p.mime, p.data, COALESCE(i.name,'(deleted)')
			   FROM photos p LEFT JOIN items i ON i.cid=p.cid WHERE p.cid=?`, cid).
			Scan(&mime, &data, &name)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM photos WHERE cid=?`, cid); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{
			"cid": cid, "photoBefore": photoBlob{Mime: mime, Data: data},
		})
		return appendLog(ctx, tx, "photo.del",
			fmt.Sprintf("removed photo from %s %s", CIDStr(cid), name), &cid, string(undo))
	})
}
