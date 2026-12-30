package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// apiTokenRow is the full internal row (including the hash) used for redo
// capture/restore; the plaintext secret is never stored.
type apiTokenRow struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Hash      string `json:"hash"`
	CreatedAt int64  `json:"created_at"`
	RevokedAt *int64 `json:"revoked_at,omitempty"`
}

func validTokenRole(role string) bool {
	switch role {
	case "readonly", "editor", "admin":
		return true
	}
	return false
}

func cleanTokenName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("token name is required")
	}
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
		if b.Len() >= 80 {
			break
		}
	}
	name = strings.TrimSpace(b.String())
	if name == "" {
		return "", errors.New("token name is required")
	}
	return name, nil
}

func tokenHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newTokenSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "invc_" + base64.RawURLEncoding.EncodeToString(buf), nil
}

func (s *SQLite) APITokens(ctx context.Context) ([]APIToken, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, role, created_at, revoked_at FROM api_tokens ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIToken{}
	for rows.Next() {
		var t APIToken
		if err := rows.Scan(&t.ID, &t.Name, &t.Role, &t.CreatedAt, &t.RevokedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateAPIToken creates a named scoped credential and returns the plaintext
// secret exactly once. Only its SHA-256 hash is stored.
func (s *SQLite) CreateAPIToken(ctx context.Context, name, role string) (APIToken, string, error) {
	name, err := cleanTokenName(name)
	if err != nil {
		return APIToken{}, "", err
	}
	role = strings.ToLower(strings.TrimSpace(role))
	if !validTokenRole(role) {
		return APIToken{}, "", fmt.Errorf("role must be readonly, editor or admin (got %q)", role)
	}
	secret, err := newTokenSecret()
	if err != nil {
		return APIToken{}, "", err
	}
	var out APIToken
	err = s.tx(ctx, func(tx *sql.Tx) error {
		now := time.Now().UnixMilli()
		res, err := tx.ExecContext(ctx,
			`INSERT INTO api_tokens(name,role,token_hash,created_at) VALUES(?,?,?,?)`,
			name, role, tokenHash(secret), now)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		out = APIToken{ID: id, Name: name, Role: role, CreatedAt: now}
		undo, _ := json.Marshal(map[string]any{"tokenID": id})
		return appendLog(ctx, tx, "token.add",
			fmt.Sprintf("created API token %d %q (%s)", id, name, role), nil, string(undo))
	})
	return out, secret, err
}

// RevokeAPIToken disables a token immediately (revoked_at is set, row kept for audit).
func (s *SQLite) RevokeAPIToken(ctx context.Context, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var name string
		var revoked *int64
		err := tx.QueryRowContext(ctx, `SELECT name, revoked_at FROM api_tokens WHERE id=?`, id).
			Scan(&name, &revoked)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if revoked != nil {
			return fmt.Errorf("API token %d is already revoked", id)
		}
		now := time.Now().UnixMilli()
		if _, err := tx.ExecContext(ctx,
			`UPDATE api_tokens SET revoked_at=? WHERE id=?`, now, id); err != nil {
			return err
		}
		undo, _ := json.Marshal(map[string]any{"tokenID": id})
		return appendLog(ctx, tx, "token.revoke",
			fmt.Sprintf("revoked API token %d %q", id, name), nil, string(undo))
	})
}

// AuthenticateToken resolves a plaintext bearer token to an active scoped token.
// Missing/revoked/unknown values return ErrNotFound (the HTTP layer maps it to 401).
func (s *SQLite) AuthenticateToken(ctx context.Context, raw string) (APIToken, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return APIToken{}, ErrNotFound
	}
	var t APIToken
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, role, created_at, revoked_at
		   FROM api_tokens
		  WHERE token_hash=? AND revoked_at IS NULL`, tokenHash(raw)).
		Scan(&t.ID, &t.Name, &t.Role, &t.CreatedAt, &t.RevokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return APIToken{}, ErrNotFound
	}
	return t, err
}
