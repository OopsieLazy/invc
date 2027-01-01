package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

func queryItemTx(ctx context.Context, tx *sql.Tx, cid int64) (Item, error) {
	return scanItem(tx.QueryRowContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid=?`, cid))
}

func captureItemsRange(ctx context.Context, tx *sql.Tx, from, to int64) ([]Item, []ItemLocation, error) {
	rows, err := tx.QueryContext(ctx, `SELECT `+itemCols+` FROM items WHERE cid BETWEEN ? AND ? ORDER BY cid`, from, to)
	if err != nil {
		return nil, nil, err
	}
	var items []Item
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			rows.Close()
			return nil, nil, err
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	lrows, err := tx.QueryContext(ctx,
		`SELECT cid, bin, qty FROM item_locations WHERE cid BETWEEN ? AND ? ORDER BY cid, bin`, from, to)
	if err != nil {
		return nil, nil, err
	}
	var locs []ItemLocation
	for lrows.Next() {
		var l ItemLocation
		if err := lrows.Scan(&l.CID, &l.Bin, &l.Qty); err != nil {
			lrows.Close()
			return nil, nil, err
		}
		locs = append(locs, l)
	}
	lrows.Close()
	return items, locs, lrows.Err()
}

func insertItemWithCID(ctx context.Context, tx *sql.Tx, it Item) error {
	now := time.Now().UnixMilli()
	upd := it.UpdatedAt
	if upd <= 0 {
		upd = now
	}
	classDept, classSec := classValues(it)
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO items(cid,name,norm,bin,class_dept,class_sec,qty,min,cost_cents,value,pkg,part,supplier,source,link,notes,created_at,updated_at,counted_at)
		 VALUES(?, ?, '', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		it.CID, it.Name, it.Bin, classDept, classSec, it.Qty, it.Min, it.CostCents, it.Value, it.Pkg, it.Part,
		it.Supplier, it.Source, it.Link, it.Notes, it.CreatedAt, upd, it.CountedAt); err != nil {
		return err
	}
	return nil
}

func (s *SQLite) updateItemAll(ctx context.Context, tx *sql.Tx, it Item) error {
	classDept, classSec := classValues(it)
	if _, err := tx.ExecContext(ctx,
		`UPDATE items SET name=?,bin=?,class_dept=?,class_sec=?,qty=?,min=?,cost_cents=?,value=?,pkg=?,part=?,
		        supplier=?,source=?,link=?,notes=?,updated_at=? WHERE cid=?`,
		it.Name, it.Bin, classDept, classSec, it.Qty, it.Min, it.CostCents, it.Value, it.Pkg, it.Part,
		it.Supplier, it.Source, it.Link, it.Notes, time.Now().UnixMilli(), it.CID); err != nil {
		return err
	}
	hay, err := s.haystack(ctx, tx, it)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, it.CID)
	return err
}

// captureRedo snapshots the post-mutation state before Undo reverses it. The
// snapshot uses the same logPayload shape and is stored in log.redo.
func (s *SQLite) captureRedo(ctx context.Context, tx *sql.Tx, op string, p *logPayload) ([]byte, error) {
	enc := func(v logPayload) ([]byte, error) { return json.Marshal(v) }
	switch op {
	case "field.def":
		var label string
		var createdAt int64
		err := tx.QueryRowContext(ctx, `SELECT label, created_at FROM custom_fields WHERE key=?`, p.FieldKey).Scan(&label, &createdAt)
		existed := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		return enc(logPayload{FieldKey: p.FieldKey, FieldAfter: label, FieldAfterExisted: existed, FieldCreatedAt: createdAt})
	case "field.set":
		var value string
		err := tx.QueryRowContext(ctx, `SELECT value FROM item_fields WHERE cid=? AND key=?`, p.CID, p.FieldKey).Scan(&value)
		existed := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		return enc(logPayload{CID: p.CID, FieldKey: p.FieldKey, FieldAfter: value, FieldAfterExisted: existed})
	case "tag.add", "tag.del":
		return enc(logPayload{CID: p.CID, Tag: p.Tag})
	case "token.add":
		var t apiTokenRow
		err := tx.QueryRowContext(ctx,
			`SELECT id,name,role,token_hash,created_at,revoked_at FROM api_tokens WHERE id=?`, p.TokenID).
			Scan(&t.ID, &t.Name, &t.Role, &t.Hash, &t.CreatedAt, &t.RevokedAt)
		if err != nil {
			return nil, err
		}
		return enc(logPayload{TokenAfter: &t})
	case "token.revoke":
		var revoked sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT revoked_at FROM api_tokens WHERE id=?`, p.TokenID).Scan(&revoked); err != nil {
			return nil, err
		}
		return enc(logPayload{TokenID: p.TokenID, TokenRevokedAt: revoked.Int64})
	case "alt.add", "alt.del":
		return enc(logPayload{CID: p.CID, AltCID: p.AltCID})
	case "stock.move":
		it, err := queryItemTx(ctx, tx, p.CID)
		if err != nil {
			return nil, err
		}
		locs, err := loadLocations(ctx, tx, p.CID)
		if err != nil {
			return nil, err
		}
		return enc(logPayload{CID: p.CID, Locations: locs, LocationPrimary: it.Bin})
	case "proj.comp.set":
		var qty int
		err := tx.QueryRowContext(ctx,
			`SELECT qty FROM project_components WHERE parent_pid=? AND child_pid=?`, p.CompParent, p.CompChild).Scan(&qty)
		existed := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		return enc(logPayload{CompParent: p.CompParent, CompChild: p.CompChild,
			CompAfterQty: qty, CompAfterExisted: existed})
	case "proj.comp.del":
		return enc(logPayload{CompParent: p.CompParent, CompChild: p.CompChild})
	case "attach.add":
		var b attachmentBlob
		err := tx.QueryRowContext(ctx,
			`SELECT id,cid,pid,name,mime,bytes,data,added_at FROM attachments WHERE id=?`, p.AttachmentID).
			Scan(&b.ID, &b.CID, &b.PID, &b.Name, &b.Mime, &b.Bytes, &b.Data, &b.AddedAt)
		if err != nil {
			return nil, err
		}
		return enc(logPayload{AttachmentAfter: &b})
	case "attach.del":
		id := p.AttachmentID
		if p.AttachmentBefore != nil {
			id = p.AttachmentBefore.ID
		}
		return enc(logPayload{AttachmentID: id})
	case "remind.add":
		r, err := scanReminder(tx.QueryRowContext(ctx,
			`SELECT `+reminderCols+` FROM reminders WHERE id=?`, p.ReminderID))
		if err != nil {
			return nil, err
		}
		return enc(logPayload{ReminderAfter: &r})
	case "remind.done":
		var done sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT done_at FROM reminders WHERE id=?`, p.ReminderID).Scan(&done); err != nil {
			return nil, err
		}
		var donePtr *int64
		if done.Valid {
			v := done.Int64
			donePtr = &v
		}
		return enc(logPayload{ReminderID: p.ReminderID, ReminderDoneAt: donePtr})
	case "add":
		it, err := queryItemTx(ctx, tx, p.CID)
		if err != nil {
			return nil, err
		}
		locs, err := loadLocations(ctx, tx, p.CID)
		if err != nil {
			return nil, err
		}
		return enc(logPayload{Item: &it, Locations: locs, LocationPrimary: it.Bin})
	case "del":
		return enc(logPayload{CID: p.CID})
	case "build":
		var out []struct {
			CID       int64          `json:"cid"`
			Qty       int            `json:"qty"`
			Locations []ItemLocation `json:"locations,omitempty"`
			Primary   int            `json:"primary,omitempty"`
		}
		for _, b := range p.BuildTook {
			it, err := queryItemTx(ctx, tx, b.CID)
			if err != nil {
				return nil, err
			}
			locs, err := loadLocations(ctx, tx, b.CID)
			if err != nil {
				return nil, err
			}
			out = append(out, struct {
				CID       int64          `json:"cid"`
				Qty       int            `json:"qty"`
				Locations []ItemLocation `json:"locations,omitempty"`
				Primary   int            `json:"primary,omitempty"`
			}{CID: b.CID, Qty: b.Qty, Locations: locs, Primary: it.Bin})
		}
		var status string
		tx.QueryRowContext(ctx, `SELECT status FROM projects WHERE pid=?`, p.PID).Scan(&status)
		lp := logPayload{PID: p.PID, BuildStatus: status}
		lp.BuildTook = out
		return enc(lp)
	case "count":
		it, err := queryItemTx(ctx, tx, p.CID)
		if err != nil {
			return nil, err
		}
		locs, err := loadLocations(ctx, tx, p.CID)
		if err != nil {
			return nil, err
		}
		return enc(logPayload{CID: p.CID, Locations: locs, LocationPrimary: it.Bin, CountedAt: it.CountedAt})
	case "photo.set":
		var b photoBlob
		if err := tx.QueryRowContext(ctx, `SELECT mime,data FROM photos WHERE cid=?`, p.CID).Scan(&b.Mime, &b.Data); err != nil {
			return nil, err
		}
		return enc(logPayload{CID: p.CID, PhotoAfter: &b})
	case "photo.del":
		return enc(logPayload{CID: p.CID})
	case "bulk":
		var after []Item
		for _, b := range p.BulkBefore {
			it, err := queryItemTx(ctx, tx, b.CID)
			if err != nil {
				return nil, err
			}
			after = append(after, it)
		}
		return enc(logPayload{BulkAfter: after})
	case "merge":
		keepCID := p.MergeKeepBefore.CID
		keep, err := queryItemTx(ctx, tx, keepCID)
		if err != nil {
			return nil, err
		}
		locs, err := loadLocations(ctx, tx, keepCID)
		if err != nil {
			return nil, err
		}
		return enc(logPayload{Item: &keep, CID: p.CID, Locations: locs, LocationPrimary: keep.Bin,
			MergeDropBom: p.MergeDropBom})
	case "proj.add", "proj.edit":
		pr, err := scanProjectRowTx(ctx, tx, p.PID)
		if err != nil {
			return nil, err
		}
		return enc(logPayload{PID: p.PID, ProjAfter: &pr})
	case "proj.del":
		if p.ProjGone == nil {
			return nil, errors.New("missing project snapshot")
		}
		return enc(logPayload{PID: p.ProjGone.PID})
	case "bom.set":
		var qty int
		err := tx.QueryRowContext(ctx, `SELECT qty FROM bom WHERE pid=? AND cid=?`, p.PID, p.CID).Scan(&qty)
		existed := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		return enc(logPayload{PID: p.PID, CID: p.CID, BomAfterQty: qty, BomAfterExisted: existed})
	case "bom.del":
		return enc(logPayload{PID: p.PID, CID: p.CID})
	case "import", "import.legacy":
		items, locs, err := captureItemsRange(ctx, tx, p.From, p.To)
		if err != nil {
			return nil, err
		}
		return enc(logPayload{From: p.From, To: p.To, ImportItems: items, ImportLocations: locs})
	case "take", "stock":
		it, err := queryItemTx(ctx, tx, p.CID)
		if err != nil {
			return nil, err
		}
		locs, err := loadLocations(ctx, tx, p.CID)
		if err != nil {
			return nil, err
		}
		return enc(logPayload{CID: p.CID, Locations: locs, LocationPrimary: it.Bin})
	case "edit":
		it, err := queryItemTx(ctx, tx, p.CID)
		if err != nil {
			return nil, err
		}
		locs, err := loadLocations(ctx, tx, p.CID)
		if err != nil {
			return nil, err
		}
		return enc(logPayload{Item: &it, Locations: locs, LocationPrimary: it.Bin})
	}
	return nil, fmt.Errorf("no redo capture handler for op %q", op)
}

func scanProjectRowTx(ctx context.Context, tx *sql.Tx, pid int64) (Project, error) {
	var p Project
	err := tx.QueryRowContext(ctx,
		`SELECT pid,name,notes,status,created_at,active FROM projects WHERE pid=?`, pid).
		Scan(&p.PID, &p.Name, &p.Notes, &p.Status, &p.CreatedAt, &p.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// Redo reapplies the oldest undone mutation carrying a captured redo snapshot
// (the inverse of the last Undo), in one transaction.
func (s *SQLite) Redo(ctx context.Context) (LogEntry, error) {
	var e LogEntry
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var payload string
		err := tx.QueryRowContext(ctx,
			`SELECT id, ts, op, text, cid, redo
			   FROM log WHERE undone=1 AND redo IS NOT NULL
			  ORDER BY id ASC LIMIT 1`).
			Scan(&e.ID, &e.TS, &e.Op, &e.Text, &e.CID, &payload)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		var p logPayload
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return fmt.Errorf("redo payload for log %d is unreadable: %w", e.ID, err)
		}
		switch e.Op {
		case "field.def":
			if p.FieldAfterExisted {
				_, err = tx.ExecContext(ctx,
					`INSERT INTO custom_fields(key,label,created_at) VALUES(?,?,?)
					 ON CONFLICT(key) DO UPDATE SET label=excluded.label`,
					p.FieldKey, p.FieldAfter, p.FieldCreatedAt)
			} else {
				_, err = tx.ExecContext(ctx, `DELETE FROM custom_fields WHERE key=?`, p.FieldKey)
			}
			if err == nil {
				err = s.reindexFieldTx(ctx, tx, p.FieldKey)
			}
		case "field.set":
			if p.FieldAfterExisted {
				_, err = tx.ExecContext(ctx,
					`INSERT INTO item_fields(cid,key,value) VALUES(?,?,?)
					 ON CONFLICT(cid,key) DO UPDATE SET value=excluded.value`,
					p.CID, p.FieldKey, p.FieldAfter)
			} else {
				_, err = tx.ExecContext(ctx, `DELETE FROM item_fields WHERE cid=? AND key=?`, p.CID, p.FieldKey)
			}
			if err == nil {
				err = s.reindexItemTx(ctx, tx, p.CID)
			}
		case "tag.add":
			_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO item_tags(cid,tag) VALUES(?,?)`, p.CID, p.Tag)
			if err == nil {
				err = s.reindexItemTx(ctx, tx, p.CID)
			}
		case "tag.del":
			_, err = tx.ExecContext(ctx, `DELETE FROM item_tags WHERE cid=? AND tag=?`, p.CID, p.Tag)
			if err == nil {
				err = s.reindexItemTx(ctx, tx, p.CID)
			}
		case "token.add":
			if p.TokenAfter == nil {
				return errors.New("redo token.add: missing token snapshot")
			}
			t := *p.TokenAfter
			_, err = tx.ExecContext(ctx,
				`INSERT OR REPLACE INTO api_tokens(id,name,role,token_hash,created_at,revoked_at) VALUES(?,?,?,?,?,?)`,
				t.ID, t.Name, t.Role, t.Hash, t.CreatedAt, t.RevokedAt)
		case "token.revoke":
			if p.TokenRevokedAt > 0 {
				_, err = tx.ExecContext(ctx, `UPDATE api_tokens SET revoked_at=? WHERE id=?`, p.TokenRevokedAt, p.TokenID)
			} else {
				_, err = tx.ExecContext(ctx, `UPDATE api_tokens SET revoked_at=? WHERE id=?`, time.Now().UnixMilli(), p.TokenID)
			}
		case "alt.add":
			_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO item_alternates(cid,alt_cid) VALUES(?,?)`, p.CID, p.AltCID)
		case "alt.del":
			_, err = tx.ExecContext(ctx, `DELETE FROM item_alternates WHERE cid=? AND alt_cid=?`, p.CID, p.AltCID)
		case "stock.move":
			err = setItemLocations(ctx, tx, p.CID, p.LocationPrimary, p.Locations, true)
		case "proj.comp.set":
			if p.CompAfterExisted {
				_, err = tx.ExecContext(ctx,
					`INSERT INTO project_components(parent_pid,child_pid,qty) VALUES(?,?,?)
					 ON CONFLICT(parent_pid,child_pid) DO UPDATE SET qty=excluded.qty`,
					p.CompParent, p.CompChild, p.CompAfterQty)
			} else {
				_, err = tx.ExecContext(ctx,
					`DELETE FROM project_components WHERE parent_pid=? AND child_pid=?`, p.CompParent, p.CompChild)
			}
		case "proj.comp.del":
			_, err = tx.ExecContext(ctx, `DELETE FROM project_components WHERE parent_pid=? AND child_pid=?`, p.CompParent, p.CompChild)
		case "attach.add":
			if p.AttachmentAfter == nil {
				return errors.New("redo attach.add: missing attachment snapshot")
			}
			b := *p.AttachmentAfter
			_, err = tx.ExecContext(ctx,
				`INSERT OR REPLACE INTO attachments(id,cid,pid,name,mime,bytes,data,added_at) VALUES(?,?,?,?,?,?,?,?)`,
				b.ID, b.CID, b.PID, b.Name, b.Mime, b.Bytes, b.Data, b.AddedAt)
		case "attach.del":
			_, err = tx.ExecContext(ctx, `DELETE FROM attachments WHERE id=?`, p.AttachmentID)
		case "remind.add":
			if p.ReminderAfter == nil {
				return errors.New("redo remind.add: missing reminder snapshot")
			}
			r := *p.ReminderAfter
			_, err = tx.ExecContext(ctx,
				`INSERT OR REPLACE INTO reminders(id,cid,text,due_at,done_at,notified_at,created_at,operator) VALUES(?,?,?,?,?,?,?,?)`,
				r.ID, r.CID, r.Text, r.DueAt, r.DoneAt, r.NotifiedAt, r.CreatedAt, r.Operator)
		case "remind.done":
			_, err = tx.ExecContext(ctx, `UPDATE reminders SET done_at=? WHERE id=?`, p.ReminderDoneAt, p.ReminderID)
		case "add":
			if p.Item == nil {
				return errors.New("redo add: missing item snapshot")
			}
			if err = insertItemWithCID(ctx, tx, *p.Item); err == nil {
				hay, herr := s.haystack(ctx, tx, *p.Item)
				if herr != nil {
					err = herr
				} else if _, err = tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, p.Item.CID); err == nil {
					err = setItemLocations(ctx, tx, p.Item.CID, p.Item.Bin, p.Locations, false)
				}
			}
			// make generated columns/pointers consistent for older payloads
		case "del":
			_, err = tx.ExecContext(ctx, `DELETE FROM items WHERE cid=?`, p.CID)
		case "build":
			for _, b := range p.BuildTook {
				if err != nil {
					break
				}
				err = setItemLocations(ctx, tx, b.CID, b.Primary, b.Locations, true)
			}
			if err == nil && p.BuildStatus != "" {
				_, err = tx.ExecContext(ctx, `UPDATE projects SET status=? WHERE pid=?`, p.BuildStatus, p.PID)
			}
		case "count":
			err = setItemLocations(ctx, tx, p.CID, p.LocationPrimary, p.Locations, true)
			if err == nil {
				_, err = tx.ExecContext(ctx, `UPDATE items SET counted_at=? WHERE cid=?`, p.CountedAt, p.CID)
			}
		case "photo.set":
			if p.PhotoAfter == nil {
				return errors.New("redo photo.set: missing photo snapshot")
			}
			_, err = tx.ExecContext(ctx,
				`INSERT INTO photos(cid,mime,data,added_at) VALUES(?,?,?,?)
				 ON CONFLICT(cid) DO UPDATE SET mime=excluded.mime, data=excluded.data, added_at=excluded.added_at`,
				p.CID, p.PhotoAfter.Mime, p.PhotoAfter.Data, time.Now().UnixMilli())
		case "photo.del":
			_, err = tx.ExecContext(ctx, `DELETE FROM photos WHERE cid=?`, p.CID)
		case "bulk":
			for _, b := range p.BulkAfter {
				if err != nil {
					break
				}
				err = s.updateItemAll(ctx, tx, b)
				if err == nil {
					err = setSingleLocation(ctx, tx, b.CID, b.Bin, b.Qty)
				}
			}
		case "merge":
			if p.Item == nil {
				return errors.New("redo merge: missing survivor snapshot")
			}
			keep := *p.Item
			if err = s.updateItemAll(ctx, tx, keep); err == nil {
				err = setItemLocations(ctx, tx, keep.CID, keep.Bin, p.Locations, true)
			}
			if err == nil {
				for _, l := range p.MergeDropBom {
					if _, err = tx.ExecContext(ctx,
						`INSERT INTO bom(pid,cid,qty) VALUES(?,?,?)
						 ON CONFLICT(pid,cid) DO UPDATE SET qty=MAX(bom.qty, excluded.qty)`,
						l.PID, keep.CID, l.Qty); err != nil {
						break
					}
				}
			}
			if err == nil {
				_, err = tx.ExecContext(ctx, `DELETE FROM items WHERE cid=?`, p.CID)
			}
		case "proj.add":
			if p.ProjAfter == nil {
				return errors.New("redo proj.add: missing project snapshot")
			}
			pr := *p.ProjAfter
			_, err = tx.ExecContext(ctx,
				`INSERT INTO projects(pid,name,notes,status,created_at,active) VALUES(?,?,?,?,?,?)`,
				pr.PID, pr.Name, pr.Notes, pr.Status, pr.CreatedAt, pr.Active)
		case "proj.edit":
			if p.ProjAfter == nil {
				return errors.New("redo proj.edit: missing project snapshot")
			}
			pr := *p.ProjAfter
			_, err = tx.ExecContext(ctx,
				`UPDATE projects SET name=?, notes=?, status=? WHERE pid=?`,
				pr.Name, pr.Notes, pr.Status, pr.PID)
		case "proj.del":
			if _, err = tx.ExecContext(ctx,
				`DELETE FROM project_components WHERE parent_pid=? OR child_pid=?`, p.PID, p.PID); err == nil {
				_, err = tx.ExecContext(ctx, `DELETE FROM projects WHERE pid=?`, p.PID)
			}
		case "bom.set":
			if p.BomAfterExisted {
				_, err = tx.ExecContext(ctx,
					`INSERT INTO bom(pid,cid,qty) VALUES(?,?,?)
					 ON CONFLICT(pid,cid) DO UPDATE SET qty=excluded.qty`, p.PID, p.CID, p.BomAfterQty)
			} else {
				_, err = tx.ExecContext(ctx, `DELETE FROM bom WHERE pid=? AND cid=?`, p.PID, p.CID)
			}
		case "bom.del":
			_, err = tx.ExecContext(ctx, `DELETE FROM bom WHERE pid=? AND cid=?`, p.PID, p.CID)
		case "import", "import.legacy":
			for _, it := range p.ImportItems {
				if err != nil {
					break
				}
				if err = insertItemWithCID(ctx, tx, it); err != nil {
					break
				}
				hay, herr := s.haystack(ctx, tx, it)
				if herr != nil {
					err = herr
					break
				}
				if _, err = tx.ExecContext(ctx, `UPDATE items SET norm=? WHERE cid=?`, hay, it.CID); err != nil {
					break
				}
			}
			if err == nil {
				byItem := map[int64][]ItemLocation{}
				for _, l := range p.ImportLocations {
					byItem[l.CID] = append(byItem[l.CID], l)
				}
				for _, it := range p.ImportItems {
					if err != nil {
						break
					}
					locs := byItem[it.CID]
					if locs == nil {
						locs = []ItemLocation{{Bin: it.Bin, Qty: it.Qty}}
					}
					err = setItemLocations(ctx, tx, it.CID, it.Bin, locs, false)
				}
			}
		case "take", "stock":
			err = setItemLocations(ctx, tx, p.CID, p.LocationPrimary, p.Locations, true)
		case "edit":
			if p.Item == nil {
				return errors.New("redo edit: missing item snapshot")
			}
			it := *p.Item
			err = s.updateItemAll(ctx, tx, it)
			if err == nil {
				err = setItemLocations(ctx, tx, it.CID, it.Bin, p.Locations, true)
			}
		default:
			return fmt.Errorf("no redo handler for op %q (log %d)", e.Op, e.ID)
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE log SET undone=0, redo=NULL WHERE id=?`, e.ID); err != nil {
			return err
		}
		e.Undone = false
		return nil
	})
	return e, err
}
