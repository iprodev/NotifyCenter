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

// ErrTooManyProps means a user would have more properties than allowed.
var ErrTooManyProps = fmt.Errorf("a user can have at most %d properties", model.MaxProps)

// SetProps stores and removes properties of a user and returns all of
// them.
func (s *Store) SetProps(ctx context.Context, app, user string, set map[string]string, remove []string) (map[string]string, error) {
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
INSERT INTO props(app_id, user_id, key, value, updated_at) VALUES(?, ?, ?, ?, ?)
ON CONFLICT(app_id, user_id, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, app, user, k, v, now); err != nil {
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
	return s.Props(ctx, app, user)
}
