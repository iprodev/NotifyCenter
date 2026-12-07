package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// emailHash identifies an address without keeping it.
func emailHash(address string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(address))))
	return hex.EncodeToString(sum[:16])
}

// SetUserEmail makes sub's address the one email address of its user. An
// address another user had moves to this one.
func (s *Store) SetUserEmail(ctx context.Context, sub Subscription) (Subscription, error) {
	sub.Kind, sub.Owner = KindEmail, false
	if _, err := s.db.ExecContext(ctx, `
DELETE FROM push_subscriptions WHERE app_id = ? AND user_id = ? AND kind = ? AND owner = 0 AND address <> ?`,
		sub.App, sub.User, KindEmail, sub.Address); err != nil {
		return Subscription{}, err
	}
	return s.UpsertSubscription(ctx, sub)
}

// UserEmail returns the email subscription of a user, or ErrNotFound.
func (s *Store) UserEmail(ctx context.Context, app, user string) (Subscription, error) {
	return scanSub(s.db.QueryRowContext(ctx, `
SELECT `+subCols+` FROM push_subscriptions WHERE app_id = ? AND user_id = ? AND kind = ? AND owner = 0
ORDER BY updated_at DESC LIMIT 1`, app, user, KindEmail))
}

// DeleteUserEmail removes the email address of a user.
func (s *Store) DeleteUserEmail(ctx context.Context, app, user string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE app_id = ? AND user_id = ? AND kind = ? AND owner = 0`, app, user, KindEmail)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// EmailOptOut removes every subscription of an address in an app and
// remembers that it does not want email.
func (s *Store) EmailOptOut(ctx context.Context, app, address string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE app_id = ? AND kind = ? AND address = ?`, app, KindEmail, address); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO email_optouts(app_id, address, created_at) VALUES(?, ?, ?)`,
		app, emailHash(address), ms(s.Now())); err != nil {
		return err
	}
	return tx.Commit()
}

// EmailOptedOut reports whether an address unsubscribed from an app.
func (s *Store) EmailOptedOut(ctx context.Context, app, address string) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM email_optouts WHERE app_id = ? AND address = ?)`, app, emailHash(address)).Scan(&found)
	return found, err
}

// ClearEmailOptOut forgets that an address unsubscribed, after its owner
// asked for email again.
func (s *Store) ClearEmailOptOut(ctx context.Context, app, address string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM email_optouts WHERE app_id = ? AND address = ?`, app, emailHash(address))
	return err
}
