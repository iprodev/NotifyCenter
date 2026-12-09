package analytics

import (
	"context"
	"fmt"

	"github.com/iprodev/notifycenter/internal/model"
)

// Props returns the properties of a user of app.
func (s *Store) Props(ctx context.Context, app, user string) (map[string]string, error) {
	out := map[string]string{}
	if user == "" {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM props WHERE app_id = ? AND user_id = ?`, app, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// TypedProps returns the properties of a user of app as they were given:
// text, numbers and booleans.
func (s *Store) TypedProps(ctx context.Context, app, user string) (map[string]any, error) {
	out := map[string]any{}
	if user == "" {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT key, value, kind FROM props WHERE app_id = ? AND user_id = ?`, app, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p model.Prop
		var k string
		if err := rows.Scan(&k, &p.Text, &p.Kind); err != nil {
			return nil, err
		}
		out[k] = p.Value()
	}
	return out, rows.Err()
}

// ErrTooManyProps means a user would have more properties than allowed.
var ErrTooManyProps = fmt.Errorf("a user can have at most %d properties", model.MaxProps)

// SetProps stores and removes properties of a user and returns all of
// them, as TypedProps does.
func (s *Store) SetProps(ctx context.Context, app, user string, set map[string]model.Prop, remove []string) (map[string]any, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	now := ms(s.Now())
	for _, k := range remove {
		if _, err := tx.ExecContext(ctx, `DELETE FROM props WHERE app_id = ? AND user_id = ? AND key = ?`, app, user, k); err != nil {
			return nil, err
		}
	}
	for k, v := range set {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO props(app_id, user_id, key, value, kind, updated_at) VALUES(?, ?, ?, ?, ?, ?)
ON CONFLICT(app_id, user_id, key) DO UPDATE SET value = excluded.value, kind = excluded.kind, updated_at = excluded.updated_at`,
			app, user, k, v.Text, v.Kind, now); err != nil {
			return nil, err
		}
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM props WHERE app_id = ? AND user_id = ?`, app, user).Scan(&count); err != nil {
		return nil, err
	}
	if count > model.MaxProps {
		return nil, ErrTooManyProps
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.TypedProps(ctx, app, user)
}
