package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/model"
)

const appCols = `id, name, public_key, secret_hint, allowed_origins, signing_secret, require_signature, fcm_credentials, created_at, updated_at, appearance, analytics, delivery, smtp`

func newPublicKey() string     { return ids.Token("pk_", 24) }
func newSecretKey() string     { return ids.Token("sk_", 40) }
func newSigningSecret() string { return ids.Token("us_", 40) }

func hint(secret string) string { return secret[len(secret)-4:] }

func scanApp(row interface{ Scan(...any) error }) (model.App, error) {
	var a model.App
	var origins, fcm, appearance, analytics, delivery, smtp string
	var requireSig int
	var created, updated int64
	if err := row.Scan(&a.ID, &a.Name, &a.PublicKey, &a.SecretHint, &origins, &a.SigningSecret, &requireSig, &fcm, &created, &updated, &appearance, &analytics, &delivery, &smtp); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return a, ErrNotFound
		}
		return a, err
	}
	a.CreatedAt, a.UpdatedAt = fromMS(created), fromMS(updated)
	a.RequireSignedUsers = requireSig == 1
	if err := json.Unmarshal([]byte(appearance), &a.Appearance); err != nil || a.Appearance == nil {
		a.Appearance = model.AppAppearance{}
	}
	_ = json.Unmarshal([]byte(analytics), &a.Analytics)
	_ = json.Unmarshal([]byte(delivery), &a.Delivery)
	if a.Delivery.Email == "" {
		a.Delivery.Email = model.EmailFallback
	}
	if a.Delivery.OwnerDevices == "" {
		a.Delivery.OwnerDevices = model.OwnerAll // apps from before the setting
	}
	if a.Analytics.AttributionHours == 0 {
		a.Analytics.AttributionHours = model.DefaultAttributionHours
	}
	if err := json.Unmarshal([]byte(origins), &a.AllowedOrigins); err != nil || a.AllowedOrigins == nil {
		a.AllowedOrigins = []string{}
	}
	if fcm != "" {
		var info struct {
			ProjectID   string `json:"project_id"`
			ClientEmail string `json:"client_email"`
		}
		_ = json.Unmarshal([]byte(fcm), &info)
		a.FCM = model.AppFCM{Configured: true, ProjectID: info.ProjectID, ClientEmail: info.ClientEmail}
	}
	if smtp != "" {
		var c struct {
			Host, Security, Username, Password, From, FromName string
			Port                                               int
		}
		if json.Unmarshal([]byte(smtp), &c) == nil && c.Host != "" {
			a.SMTP = model.AppSMTP{
				Configured: true, Host: c.Host, Port: c.Port, Security: c.Security, Username: c.Username,
				HasPassword: c.Password != "", From: c.From, FromName: c.FromName,
			}
		}
	}
	return a, nil
}

// CreateApp creates an app and returns it with its secret key, which is
// only ever available at this point.
func (s *Store) CreateApp(ctx context.Context, in model.AppInput) (model.App, string, error) {
	now := ms(s.Now())
	secret := newSecretKey()
	origins, _ := json.Marshal(in.AllowedOrigins)
	// New apps require signed user IDs unless asked otherwise: without
	// them anyone with the public key can read any user's inbox.
	requireSig := in.RequireSignedUsers == nil || *in.RequireSignedUsers
	// New apps send the owner's devices only notifications for everyone,
	// not one for each user an automation reminds.
	delivery := model.AppDelivery{Email: model.EmailFallback}
	if in.Delivery != nil {
		delivery = *in.Delivery
	}
	if delivery.OwnerDevices == "" {
		delivery.OwnerDevices = model.OwnerEveryone
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO apps(id, name, public_key, secret_hash, secret_hint, allowed_origins, signing_secret, require_signature, created_at, updated_at, appearance, analytics, delivery)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.ID, in.Name, newPublicKey(), ids.Hash(secret), hint(secret), string(origins), newSigningSecret(), boolInt(requireSig), now, now,
		appearanceJSON(in.Appearance), analyticsJSON(in.Analytics), deliveryJSON(&delivery))
	if err != nil {
		if isUnique(err) {
			return model.App{}, "", ErrConflict
		}
		return model.App{}, "", err
	}
	app, err := s.GetApp(ctx, in.ID)
	return app, secret, err
}

// GetApp loads an app with its notification counts.
func (s *Store) GetApp(ctx context.Context, id string) (model.App, error) {
	app, err := scanApp(s.db.QueryRowContext(ctx, `SELECT `+appCols+` FROM apps WHERE id = ?`, id))
	if err != nil {
		return app, err
	}
	counts, err := s.appCounts(ctx)
	if err != nil {
		return app, err
	}
	app.Counts = counts[app.ID]
	return app, nil
}

// AppByPublicKey finds the app a client key belongs to.
func (s *Store) AppByPublicKey(ctx context.Context, key string) (model.App, error) {
	return scanApp(s.db.QueryRowContext(ctx, `SELECT `+appCols+` FROM apps WHERE public_key = ?`, key))
}

// AppBySecret finds the app a secret key belongs to.
func (s *Store) AppBySecret(ctx context.Context, secret string) (model.App, error) {
	return scanApp(s.db.QueryRowContext(ctx, `SELECT `+appCols+` FROM apps WHERE secret_hash = ?`, ids.Hash(secret)))
}

// ListApps returns every app, ordered by name.
func (s *Store) ListApps(ctx context.Context) ([]model.App, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+appCols+` FROM apps ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	apps := []model.App{}
	for rows.Next() {
		a, err := scanApp(rows)
		if err != nil {
			return nil, err
		}
		apps = append(apps, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	counts, err := s.appCounts(ctx)
	if err != nil {
		return nil, err
	}
	for i := range apps {
		apps[i].Counts = counts[apps[i].ID]
	}
	return apps, nil
}

// appCounts counts the notifications of each app by status. Totals come
// from app_counts, which triggers keep; the counts that depend on the
// clock come from short index ranges, so the cost does not grow with the
// number of notifications.
func (s *Store) appCounts(ctx context.Context) (map[string]model.AppCounts, error) {
	return s.statusCounts(ctx, "")
}

func (s *Store) statusCounts(ctx context.Context, app string) (map[string]model.AppCounts, error) {
	now := ms(s.Now())
	filter, args := "", []any{now}
	if app != "" {
		filter, args = " WHERE c.app_id = ?2", append(args, app)
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT c.app_id, c.total, c.live, c.draft,
  (SELECT COUNT(*) FROM notifications n INDEXED BY idx_notifications_live
   WHERE n.app_id = c.app_id AND n.draft = 0 AND n.archived_at IS NULL AND n.starts_at > ?1),
  (SELECT COUNT(*) FROM notifications n INDEXED BY idx_notifications_ended
   WHERE n.app_id = c.app_id AND n.draft = 0 AND n.archived_at IS NULL AND n.ends_at IS NOT NULL AND n.ends_at <= ?1)
FROM app_counts c`+filter, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]model.AppCounts{}
	for rows.Next() {
		var id string
		var c model.AppCounts
		var live, ended int
		if err := rows.Scan(&id, &c.Total, &live, &c.Draft, &c.Scheduled, &ended); err != nil {
			return nil, err
		}
		c.Active = max(0, live-c.Scheduled-ended)
		out[id] = c
	}
	return out, rows.Err()
}

// UpdateApp changes the name, allowed origins and settings of an app.
// Settings left nil keep their value.
func (s *Store) UpdateApp(ctx context.Context, id string, in model.AppInput) (model.App, error) {
	origins, _ := json.Marshal(in.AllowedOrigins)
	var appearance, analytics, delivery any
	if in.Delivery != nil {
		delivery = deliveryJSON(in.Delivery)
	}
	if in.Appearance != nil {
		appearance = appearanceJSON(in.Appearance)
	}
	if in.Analytics != nil {
		analytics = analyticsJSON(in.Analytics)
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE apps SET name = ?, allowed_origins = ?, require_signature = COALESCE(?, require_signature),
		 appearance = COALESCE(?, appearance), analytics = COALESCE(?, analytics), delivery = COALESCE(?, delivery), updated_at = ? WHERE id = ?`,
		in.Name, string(origins), boolPtr(in.RequireSignedUsers), appearance, analytics, delivery, ms(s.Now()), id)
	if err != nil {
		return model.App{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.App{}, ErrNotFound
	}
	return s.GetApp(ctx, id)
}

// RotateSecret replaces the secret key of an app and returns the new one.
func (s *Store) RotateSecret(ctx context.Context, id string) (model.App, string, error) {
	secret := newSecretKey()
	res, err := s.db.ExecContext(ctx,
		`UPDATE apps SET secret_hash = ?, secret_hint = ?, updated_at = ? WHERE id = ?`,
		ids.Hash(secret), hint(secret), ms(s.Now()), id)
	if err != nil {
		return model.App{}, "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.App{}, "", ErrNotFound
	}
	app, err := s.GetApp(ctx, id)
	return app, secret, err
}

// RotatePublicKey replaces the client key of an app. Clients using the old
// key stop working.
func (s *Store) RotatePublicKey(ctx context.Context, id string) (model.App, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE apps SET public_key = ?, updated_at = ? WHERE id = ?`, newPublicKey(), ms(s.Now()), id)
	if err != nil {
		return model.App{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.App{}, ErrNotFound
	}
	return s.GetApp(ctx, id)
}

// DeleteApp deletes an app with all its notifications and their state.
func (s *Store) DeleteApp(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_states WHERE app_id = ?`, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM apps WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func boolPtr(b *bool) any {
	if b == nil {
		return nil
	}
	return boolInt(*b)
}

// RotateSigningSecret replaces the secret your backend signs user IDs
// with. Signatures made with the old secret stop working.
func (s *Store) RotateSigningSecret(ctx context.Context, id string) (model.App, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE apps SET signing_secret = ?, updated_at = ? WHERE id = ?`, newSigningSecret(), ms(s.Now()), id)
	if err != nil {
		return model.App{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.App{}, ErrNotFound
	}
	return s.GetApp(ctx, id)
}

// SetFCMCredentials stores the Firebase service account JSON of an app,
// or removes it when credentials is empty.
func (s *Store) SetFCMCredentials(ctx context.Context, id, credentials string) (model.App, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE apps SET fcm_credentials = ?, updated_at = ? WHERE id = ?`, credentials, ms(s.Now()), id)
	if err != nil {
		return model.App{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.App{}, ErrNotFound
	}
	return s.GetApp(ctx, id)
}

// SetAppSMTP stores the mail server settings of an app as JSON, or removes
// them when settings is empty.
func (s *Store) SetAppSMTP(ctx context.Context, id, settings string) (model.App, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE apps SET smtp = ?, updated_at = ? WHERE id = ?`, settings, ms(s.Now()), id)
	if err != nil {
		return model.App{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.App{}, ErrNotFound
	}
	return s.GetApp(ctx, id)
}

// AppSMTP returns the stored mail server settings of an app, password
// included, or "" when it has none.
func (s *Store) AppSMTP(ctx context.Context, id string) (string, error) {
	var c string
	err := s.db.QueryRowContext(ctx, `SELECT smtp FROM apps WHERE id = ?`, id).Scan(&c)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return c, err
}

// FCMCredentials returns the stored service account JSON of an app, or "".
func (s *Store) FCMCredentials(ctx context.Context, id string) (string, error) {
	var c string
	err := s.db.QueryRowContext(ctx, `SELECT fcm_credentials FROM apps WHERE id = ?`, id).Scan(&c)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return c, err
}

func appearanceJSON(a model.AppAppearance) string {
	if a == nil {
		return "{}"
	}
	return mustJSON(a)
}

func analyticsJSON(a *model.AppAnalytics) string {
	if a == nil {
		return "{}"
	}
	return mustJSON(a)
}

func deliveryJSON(d *model.AppDelivery) string {
	if d == nil {
		return "{}"
	}
	return mustJSON(d)
}

func isForeignKey(err error) bool {
	return err != nil && strings.Contains(err.Error(), "FOREIGN KEY constraint failed")
}
