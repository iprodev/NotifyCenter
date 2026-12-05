package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/model"
)

const keyCols = `id, app_id, name, hint, scopes, created_at, expires_at, last_used_at, revoked_at`

func scanKey(row interface{ Scan(...any) error }) (model.APIKey, error) {
	var k model.APIKey
	var scopes string
	var created int64
	var expires, used, revoked sql.NullInt64
	if err := row.Scan(&k.ID, &k.App, &k.Name, &k.Hint, &scopes, &created, &expires, &used, &revoked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return k, ErrNotFound
		}
		return k, err
	}
	k.CreatedAt = fromMS(created)
	k.ExpiresAt, k.LastUsedAt, k.RevokedAt = fromNullMS(expires), fromNullMS(used), fromNullMS(revoked)
	if err := json.Unmarshal([]byte(scopes), &k.Scopes); err != nil || k.Scopes == nil {
		k.Scopes = []string{}
	}
	return k, nil
}

// CreateKey creates a scoped key for an app and returns it with its token,
// which is only available at this point.
func (s *Store) CreateKey(ctx context.Context, app string, in model.KeyInput) (model.APIKey, string, error) {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM apps WHERE id = ?`, app).Scan(&exists); err != nil {
		return model.APIKey{}, "", err
	}
	if exists == 0 {
		return model.APIKey{}, "", ErrNotFound
	}
	now := s.Now()
	token := newSecretKey()
	id := "key_" + ids.NewAt(now)
	var expires any
	if in.ExpiresInDays > 0 {
		expires = ms(now.Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour))
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO api_keys(id, app_id, name, hash, hint, scopes, created_at, expires_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		id, app, in.Name, ids.Hash(token), hint(token), mustJSON(in.Scopes), ms(now), expires)
	if err != nil {
		return model.APIKey{}, "", err
	}
	k, err := scanKey(s.db.QueryRowContext(ctx, `SELECT `+keyCols+` FROM api_keys WHERE id = ?`, id))
	return k, token, err
}

// ListKeys returns the keys of an app, newest first.
func (s *Store) ListKeys(ctx context.Context, app string) ([]model.APIKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+keyCols+` FROM api_keys WHERE app_id = ? ORDER BY created_at DESC, id DESC`, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.APIKey{}
	for rows.Next() {
		k, err := scanKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// RevokeKey stops a key from working.
func (s *Store) RevokeKey(ctx context.Context, app, id string) (model.APIKey, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE api_keys SET revoked_at = COALESCE(revoked_at, ?) WHERE id = ? AND app_id = ?`, ms(s.Now()), id, app)
	if err != nil {
		return model.APIKey{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.APIKey{}, ErrNotFound
	}
	return scanKey(s.db.QueryRowContext(ctx, `SELECT `+keyCols+` FROM api_keys WHERE id = ?`, id))
}

// KeyByToken finds the key a token belongs to, active or not.
func (s *Store) KeyByToken(ctx context.Context, token string) (model.APIKey, error) {
	return scanKey(s.db.QueryRowContext(ctx, `SELECT `+keyCols+` FROM api_keys WHERE hash = ?`, ids.Hash(token)))
}

// TouchKey records that a key was used.
func (s *Store) TouchKey(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE api_keys SET last_used_at = ? WHERE id = ?`, ms(s.Now()), id)
	return err
}
