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

func scanReminder(sc interface{ Scan(...any) error }) (Reminder, error) {
	var r Reminder
	err := sc.Scan(&r.ID, &r.CID, &r.Text, &r.DueAt, &r.DoneAt, &r.NotifiedAt, &r.CreatedAt, &r.Operator)
	return r, err
}

const reminderCols = `id,cid,text,due_at,done_at,notified_at,created_at,operator`

func (s *SQLite) Reminders(ctx context.Context, includeDone bool) ([]Reminder, error) {
	q := `SELECT ` + reminderCols + ` FROM reminders`
	if !includeDone {
		q += ` WHERE done_at IS NULL`
	}
	q += ` ORDER BY due_at, id`
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reminder{}
	for rows.Next() {
		r, err := scanReminder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *SQLite) DueReminders(ctx context.Context, now int64) ([]Reminder, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+reminderCols+` FROM reminders
		  WHERE done_at IS NULL AND due_at <= ? AND notified_at IS NULL ORDER BY due_at, id`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reminder{}
	for rows.Next() {
		r, err := scanReminder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *SQLite) AddReminder(ctx context.Context, text string, dueAt int64, cid *int64) (Reminder, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Reminder{}, errors.New("reminder text is required")
	}
	if len(text) > 500 {
		return Reminder{}, errors.New("reminder text is too long (max 500)")
	}
	if dueAt <= 0 {
		dueAt = time.Now().UnixMilli()
	}
	now := time.Now().UnixMilli()
	r := Reminder{CID: cid, Text: text, DueAt: dueAt, CreatedAt: now, Operator: OperatorFrom(ctx)}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if cid != nil {
			var exists int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM items WHERE cid=?`, *cid).Scan(&exists); err != nil {
				return err
			}
			if exists == 0 {
				return ErrNotFound
			}
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO reminders(cid,text,due_at,created_at,operator) VALUES(?,?,?,?,?)`,
			cid, text, dueAt, now, r.Operator)
		if err != nil {
			return err
		}
		r.ID, err = res.LastInsertId()
		if err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{"id": r.ID})
		return appendLog(ctx, tx, "remind.add", fmt.Sprintf("added reminder %d: %s", r.ID, text), cid, string(undo))
	})
	return r, err
}

func (s *SQLite) DoneReminder(ctx context.Context, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var done sql.NullInt64
		err := tx.QueryRowContext(ctx, `SELECT done_at FROM reminders WHERE id=?`, id).Scan(&done)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if done.Valid {
			return nil
		}
		now := time.Now().UnixMilli()
		if _, err := tx.ExecContext(ctx, `UPDATE reminders SET done_at=? WHERE id=?`, now, id); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{"id": id})
		return appendLog(ctx, tx, "remind.done", fmt.Sprintf("completed reminder %d", id), nil, string(undo))
	})
}

func (s *SQLite) MarkReminderNotified(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE reminders SET notified_at=? WHERE id=? AND notified_at IS NULL`,
		time.Now().UnixMilli(), id)
	return err
}

func (s *SQLite) PushSubscriptions(ctx context.Context) ([]PushSubscription, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT endpoint,p256dh,auth,created_at FROM push_subscriptions ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PushSubscription{}
	for rows.Next() {
		var sub PushSubscription
		if err := rows.Scan(&sub.Endpoint, &sub.P256DH, &sub.Auth, &sub.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

func (s *SQLite) SavePushSubscription(ctx context.Context, sub PushSubscription) error {
	sub.Endpoint = strings.TrimSpace(sub.Endpoint)
	if sub.Endpoint == "" || len(sub.Endpoint) > 2048 || len(sub.P256DH) > 512 || len(sub.Auth) > 256 {
		return errors.New("invalid push subscription")
	}
	if !strings.HasPrefix(sub.Endpoint, "https://") && !strings.HasPrefix(sub.Endpoint, "http://127.0.0.1") && !strings.HasPrefix(sub.Endpoint, "http://localhost") {
		return errors.New("push endpoint must be https")
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO push_subscriptions(endpoint,p256dh,auth,created_at) VALUES(?,?,?,?)
		 ON CONFLICT(endpoint) DO UPDATE SET p256dh=excluded.p256dh, auth=excluded.auth`,
		sub.Endpoint, sub.P256DH, sub.Auth, time.Now().UnixMilli())
	return err
}

func (s *SQLite) DeletePushSubscription(ctx context.Context, endpoint string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint=?`, endpoint)
	return err
}
