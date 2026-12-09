package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/iprodev/notifycenter/internal/ids"
)

// Push subscription kinds.
const (
	KindWebPush  = "webpush"
	KindFCM      = "fcm"
	KindTelegram = "telegram"
	KindWebhook  = "webhook"
	KindEmail    = "email"
)

// Delivery statuses.
const (
	DeliveryPending   = "pending"
	DeliveryDelivered = "delivered"
	DeliveryFailed    = "failed"
)

// Subscription is one device, browser or chat that receives push messages.
type Subscription struct {
	ID            string     `json:"id"`
	App           string     `json:"app"`
	Kind          string     `json:"kind"`
	Address       string     `json:"-"` // endpoint, FCM token, chat ID, webhook URL or email address
	Keys          string     `json:"-"` // Web Push keys or webhook settings as JSON
	User          string     `json:"user"`
	Owner         bool       `json:"owner"`
	Platform      string     `json:"platform"`
	Locale        string     `json:"locale"`
	Version       string     `json:"version"`
	Tags          []string   `json:"tags"`
	Label         string     `json:"label"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	LastSuccessAt *time.Time `json:"lastSuccessAt"`
	Failures      int        `json:"failures"`
	LastError     string     `json:"lastError"`
	// AllNotifications makes a webhook also get notifications that are not
	// sent as push.
	AllNotifications bool `json:"allNotifications,omitempty"`
	// Receives is what an owner device or chat gets when it is not what
	// its app says (delivery.ownerDevices): all, everyone or tests.
	Receives string `json:"receives,omitempty"`
}

const subCols = `id, app_id, kind, address, keys, user_id, owner, platform, locale, version, tags, label,
  created_at, updated_at, last_success_at, failures, last_error, all_notifications, receives`

func scanSub(row interface{ Scan(...any) error }) (Subscription, error) {
	var s Subscription
	var owner, all int
	var tags string
	var created, updated int64
	var success sql.NullInt64
	err := row.Scan(&s.ID, &s.App, &s.Kind, &s.Address, &s.Keys, &s.User, &owner, &s.Platform, &s.Locale,
		&s.Version, &tags, &s.Label, &created, &updated, &success, &s.Failures, &s.LastError, &all, &s.Receives)
	if errors.Is(err, sql.ErrNoRows) {
		return s, ErrNotFound
	}
	if err != nil {
		return s, err
	}
	s.Owner, s.AllNotifications = owner == 1, all == 1
	s.CreatedAt, s.UpdatedAt, s.LastSuccessAt = fromMS(created), fromMS(updated), fromNullMS(success)
	if json.Unmarshal([]byte(tags), &s.Tags) != nil || s.Tags == nil {
		s.Tags = []string{}
	}
	return s, nil
}

func scanSubs(rows *sql.Rows) ([]Subscription, error) {
	defer rows.Close()
	out := []Subscription{}
	for rows.Next() {
		s, err := scanSub(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// MaxUserDevices is how many browsers, app installs or Telegram chats of
// one kind a user can have. Registering one more removes the one that was
// least recently refreshed, so a reinstall never locks anyone out and a
// flood of fake tokens stays small.
const MaxUserDevices = 10

// UpsertSubscription creates a subscription, or updates the one with the
// same app, kind and address (a device that signs in as another user, or
// refreshes its keys).
func (s *Store) UpsertSubscription(ctx context.Context, sub Subscription) (Subscription, error) {
	now := ms(s.Now())
	if sub.Tags == nil {
		sub.Tags = []string{}
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO push_subscriptions(id, app_id, kind, address, keys, user_id, owner, platform, locale, version, tags, label, created_at, updated_at, all_notifications, receives)
VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(app_id, kind, address) DO UPDATE SET
  keys = excluded.keys, user_id = excluded.user_id, owner = excluded.owner, platform = excluded.platform,
  locale = excluded.locale, version = excluded.version, tags = excluded.tags, label = excluded.label,
  updated_at = excluded.updated_at, failures = 0, last_error = '', all_notifications = excluded.all_notifications,
  receives = CASE WHEN excluded.owner = 0 THEN '' WHEN excluded.receives <> '' THEN excluded.receives ELSE receives END`,
		"sub_"+ids.New(), sub.App, sub.Kind, sub.Address, sub.Keys, sub.User, boolInt(sub.Owner), sub.Platform,
		sub.Locale, sub.Version, mustJSON(sub.Tags), sub.Label, now, now, boolInt(sub.AllNotifications), sub.Receives)
	if err != nil {
		return Subscription{}, err
	}
	if sub.User != "" && !sub.Owner && sub.Kind != KindWebhook {
		if _, err := s.db.ExecContext(ctx, `
DELETE FROM push_subscriptions WHERE id IN (
  SELECT id FROM push_subscriptions WHERE app_id = ? AND user_id = ? AND kind = ? AND owner = 0
  ORDER BY updated_at DESC, id DESC LIMIT -1 OFFSET ?)`, sub.App, sub.User, sub.Kind, MaxUserDevices); err != nil {
			return Subscription{}, err
		}
	}
	return scanSub(s.db.QueryRowContext(ctx, `SELECT `+subCols+` FROM push_subscriptions WHERE app_id = ? AND kind = ? AND address = ?`,
		sub.App, sub.Kind, sub.Address))
}

// SetReceives sets what an owner subscription gets; "" follows its app.
func (s *Store) SetReceives(ctx context.Context, id, receives string) (Subscription, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE push_subscriptions SET receives = ?, updated_at = ? WHERE id = ? AND owner = 1 AND kind <> 'webhook'`, receives, ms(s.Now()), id)
	if err != nil {
		return Subscription{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Subscription{}, ErrNotFound
	}
	return s.GetSubscription(ctx, id)
}

// GetSubscription loads one subscription.
func (s *Store) GetSubscription(ctx context.Context, id string) (Subscription, error) {
	return scanSub(s.db.QueryRowContext(ctx, `SELECT `+subCols+` FROM push_subscriptions WHERE id = ?`, id))
}

// DeleteSubscription removes a subscription. Its pending deliveries end
// as failed when their turn comes.
func (s *Store) DeleteSubscription(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteSubscriptionAddress removes the subscription with an address.
func (s *Store) DeleteSubscriptionAddress(ctx context.Context, app, kind, address string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE app_id = ? AND kind = ? AND address = ?`, app, kind, address)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ChatSubscriptions lists the Telegram subscriptions of one chat.
func (s *Store) ChatSubscriptions(ctx context.Context, chatID string) ([]Subscription, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+subCols+` FROM push_subscriptions WHERE kind = ? AND address = ? ORDER BY app_id`, KindTelegram, chatID)
	if err != nil {
		return nil, err
	}
	return scanSubs(rows)
}

// DeleteChatSubscriptions removes a chat's subscriptions. Owner links,
// which the admin made, stay unless includeOwner is set.
func (s *Store) DeleteChatSubscriptions(ctx context.Context, chatID string, includeOwner bool) (int64, error) {
	q := `DELETE FROM push_subscriptions WHERE kind = ? AND address = ?`
	if !includeOwner {
		q += ` AND owner = 0`
	}
	res, err := s.db.ExecContext(ctx, q, KindTelegram, chatID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// MoveChat updates subscriptions after a Telegram group got a new ID.
func (s *Store) MoveChat(ctx context.Context, from, to string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE OR REPLACE push_subscriptions SET address = ?, updated_at = ? WHERE kind = ? AND address = ?`,
		to, ms(s.Now()), KindTelegram, from)
	return err
}

// AppSubscriptions lists every subscription of an app.
func (s *Store) AppSubscriptions(ctx context.Context, app string) ([]Subscription, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+subCols+` FROM push_subscriptions WHERE app_id = ? ORDER BY owner DESC, created_at DESC`, app)
	if err != nil {
		return nil, err
	}
	return scanSubs(rows)
}

// UserSubscriptions lists the devices and chats of one user of an app.
func (s *Store) UserSubscriptions(ctx context.Context, app, user string) ([]Subscription, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+subCols+` FROM push_subscriptions WHERE app_id = ? AND user_id = ? AND owner = 0 ORDER BY created_at DESC`, app, user)
	if err != nil {
		return nil, err
	}
	return scanSubs(rows)
}

// DeleteUserSubscriptions removes every device and chat of one user, for
// example when the account is deleted.
func (s *Store) DeleteUserSubscriptions(ctx context.Context, app, user string) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE app_id = ? AND user_id = ? AND owner = 0`, app, user)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PushCounts counts the subscriptions of an app by kind.
type PushCounts struct {
	WebPush  int `json:"webpush"`
	FCM      int `json:"fcm"`
	Telegram int `json:"telegram"`
	Webhook  int `json:"webhook"`
	Email    int `json:"email"`
	Owner    int `json:"owner"`
	Users    int `json:"users"`
	Pending  int `json:"pending"`
}

// PushCounts returns subscription and queue counts for an app.
func (s *Store) PushCounts(ctx context.Context, app string) (PushCounts, error) {
	var c PushCounts
	err := s.db.QueryRowContext(ctx, `
SELECT
  COALESCE(SUM(kind = 'webpush'), 0), COALESCE(SUM(kind = 'fcm'), 0), COALESCE(SUM(kind = 'telegram'), 0),
  COALESCE(SUM(kind = 'webhook'), 0), COALESCE(SUM(kind = 'email' AND owner = 0), 0), COALESCE(SUM(owner), 0),
  COUNT(DISTINCT CASE WHEN owner = 0 THEN user_id END)
FROM push_subscriptions WHERE app_id = ?`, app).Scan(&c.WebPush, &c.FCM, &c.Telegram, &c.Webhook, &c.Email, &c.Owner, &c.Users)
	if err != nil {
		return c, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM push_deliveries WHERE app_id = ? AND status = 'pending'`, app).Scan(&c.Pending)
	return c, err
}

// PendingPush lists notifications that should be sent out now but were
// not queued yet: ones marked for push, and in apps with webhooks that take
// every notification, the others too. A webhook only gets notifications
// that start after it was added.
func (s *Store) PendingPush(ctx context.Context, limit int) ([]string, error) {
	now := ms(s.Now())
	// The second part only looks at apps with such webhooks, and only at
	// notifications that started after the webhook was added.
	rows, err := s.db.QueryContext(ctx, `
SELECT id FROM (
  SELECT id, starts_at FROM notifications INDEXED BY idx_notifications_push
  WHERE push = 1 AND pushed_at IS NULL AND starts_at <= ?1
    AND draft = 0 AND archived_at IS NULL AND (ends_at IS NULL OR ends_at > ?1)
  UNION
  SELECT n.id, n.starts_at FROM push_subscriptions w INDEXED BY idx_push_subs_all CROSS JOIN notifications n INDEXED BY idx_notifications_unpushed
    ON n.app_id = w.app_id AND n.pushed_at IS NULL AND n.starts_at >= w.created_at AND n.starts_at <= ?1
  WHERE w.kind = 'webhook' AND w.all_notifications = 1
    AND n.draft = 0 AND n.archived_at IS NULL AND (n.ends_at IS NULL OR n.ends_at > ?1)
)
ORDER BY starts_at LIMIT ?2`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// EnqueuePush queues a notification for the given subscriptions and marks
// it as sent out, so it is never queued twice.
func (s *Store) EnqueuePush(ctx context.Context, notificationID string, subs []Subscription) error {
	now := ms(s.Now())
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE notifications SET pushed_at = ? WHERE id = ? AND pushed_at IS NULL`, now, notificationID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil // already queued by someone else
	}
	stmt, err := tx.PrepareContext(ctx, `
INSERT OR IGNORE INTO push_deliveries(notification_id, app_id, subscription_id, kind, user_id, owner, label, platform, next_at, created_at)
VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, sub := range subs {
		if _, err := stmt.ExecContext(ctx, notificationID, sub.App, sub.ID, sub.Kind, sub.User, boolInt(sub.Owner), sub.Label, sub.Platform, now, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PushJob is one queued delivery.
type PushJob struct {
	ID             int64
	NotificationID string
	SubscriptionID string
	Attempts       int
}

// DueJobs returns deliveries whose time has come: the Telegram ones, which
// go through their own rate-limited queue, or all others.
func (s *Store) DueJobs(ctx context.Context, limit int, telegram bool) ([]PushJob, error) {
	kinds := "'webpush', 'fcm', 'webhook', 'email'"
	if telegram {
		kinds = "'telegram'"
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT id, notification_id, subscription_id, attempts FROM push_deliveries
WHERE status = 'pending' AND kind IN (`+kinds+`) AND next_at <= ? ORDER BY next_at, id LIMIT ?`, ms(s.Now()), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PushJob
	for rows.Next() {
		var j PushJob
		if err := rows.Scan(&j.ID, &j.NotificationID, &j.SubscriptionID, &j.Attempts); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// finish ends a delivery as failed and counts it on the notification.
func finishFailed(ctx context.Context, tx *sql.Tx, job PushJob, errText string, attempt bool) error {
	inc := 0
	if attempt {
		inc = 1
	}
	res, err := tx.ExecContext(ctx, `UPDATE push_deliveries SET status = 'failed', next_at = NULL, attempts = attempts + ?, error = ? WHERE id = ? AND status = 'pending'`,
		inc, clip(errText, 500), job.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE notifications SET push_failed = push_failed + 1 WHERE id = ?`, job.NotificationID)
	return err
}

// DropJob ends a delivery whose subscription no longer exists.
func (s *Store) DropJob(ctx context.Context, job PushJob, reason string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := finishFailed(ctx, tx, job, reason, false); err != nil {
		return err
	}
	return tx.Commit()
}

// JobDelivered records a successful delivery.
func (s *Store) JobDelivered(ctx context.Context, job PushJob) error {
	now := ms(s.Now())
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE push_deliveries SET status = 'delivered', next_at = NULL, attempts = attempts + 1, delivered_at = ?, error = '' WHERE id = ? AND status = 'pending'`, now, job.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE push_subscriptions SET last_success_at = ?, failures = 0, last_error = '' WHERE id = ?`, []any{now, job.SubscriptionID}},
		{`UPDATE notifications SET push_sent = push_sent + 1 WHERE id = ?`, []any{job.NotificationID}},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// JobFailed records a delivery that will not be retried. When count is
// set the subscription's failure counter grows; it returns the new count.
func (s *Store) JobFailed(ctx context.Context, job PushJob, errText string, count bool) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := finishFailed(ctx, tx, job, errText, true); err != nil {
		return 0, err
	}
	inc := 0
	if count {
		inc = 1
	}
	if _, err := tx.ExecContext(ctx, `UPDATE push_subscriptions SET failures = failures + ?, last_error = ? WHERE id = ?`, inc, clip(errText, 500), job.SubscriptionID); err != nil {
		return 0, err
	}
	var failures int
	err = tx.QueryRowContext(ctx, `SELECT failures FROM push_subscriptions WHERE id = ?`, job.SubscriptionID).Scan(&failures)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	return failures, tx.Commit()
}

// JobGone records that the subscription no longer exists and deletes it.
// Its other pending deliveries end as failed too.
func (s *Store) JobGone(ctx context.Context, job PushJob, errText string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if errText == "" {
		errText = "the device or chat is gone"
	}
	if err := finishFailed(ctx, tx, job, errText, true); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE id = ?`, job.SubscriptionID); err != nil {
		return err
	}
	return tx.Commit()
}

// DeferJob moves a delivery to a later time without counting an attempt,
// to keep within a rate limit.
func (s *Store) DeferJob(ctx context.Context, job PushJob, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE push_deliveries SET next_at = ? WHERE id = ? AND status = 'pending'`, ms(at), job.ID)
	return err
}

// HoldJob moves a delivery to a later time and says why, without counting
// an attempt: quiet hours.
func (s *Store) HoldJob(ctx context.Context, job PushJob, at time.Time, note string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE push_deliveries SET next_at = ?, error = ? WHERE id = ? AND status = 'pending'`, ms(at), clip(note, 500), job.ID)
	return err
}

// PushedToUser counts the notifications of app, other than except, that
// were pushed to user since a time: at least one of their devices or chats
// got each.
func (s *Store) PushedToUser(ctx context.Context, app, user, except string, since time.Time) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
SELECT COUNT(DISTINCT notification_id) FROM push_deliveries INDEXED BY idx_push_deliveries_user
WHERE app_id = ? AND user_id = ? AND user_id <> '' AND status = 'delivered' AND delivered_at >= ? AND notification_id <> ?`,
		app, user, ms(since), except).Scan(&n)
	return n, err
}

// RetryJob schedules another attempt.
func (s *Store) RetryJob(ctx context.Context, job PushJob, at time.Time, errText string) error {
	errText = clip(errText, 500)
	_, err := s.db.ExecContext(ctx, `UPDATE push_deliveries SET attempts = attempts + 1, next_at = ?, error = ? WHERE id = ? AND status = 'pending'`, ms(at), errText, job.ID)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE push_subscriptions SET last_error = ? WHERE id = ?`, errText, job.SubscriptionID)
	return err
}

// Delivery is one push message to one device, chat or webhook.
type Delivery struct {
	ID             int64      `json:"id"`
	NotificationID string     `json:"notification"`
	App            string     `json:"app"`
	SubscriptionID string     `json:"subscription"`
	Kind           string     `json:"kind"`
	User           string     `json:"user"`
	Owner          bool       `json:"owner"`
	Label          string     `json:"label"`
	Platform       string     `json:"platform"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	Error          string     `json:"error"`
	CreatedAt      time.Time  `json:"createdAt"`
	DeliveredAt    *time.Time `json:"deliveredAt"`
	OpenedAt       *time.Time `json:"openedAt"`
}

const deliveryCols = `id, notification_id, app_id, subscription_id, kind, user_id, owner, label, platform, status, attempts, error, created_at, delivered_at, opened_at`

func scanDelivery(row interface{ Scan(...any) error }) (Delivery, error) {
	var d Delivery
	var owner int
	var created int64
	var delivered, opened sql.NullInt64
	err := row.Scan(&d.ID, &d.NotificationID, &d.App, &d.SubscriptionID, &d.Kind, &d.User, &owner, &d.Label, &d.Platform,
		&d.Status, &d.Attempts, &d.Error, &created, &delivered, &opened)
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	d.Owner = owner == 1
	d.CreatedAt, d.DeliveredAt, d.OpenedAt = fromMS(created), fromNullMS(delivered), fromNullMS(opened)
	return d, err
}

// GetDelivery loads one delivery.
func (s *Store) GetDelivery(ctx context.Context, id int64) (Delivery, error) {
	return scanDelivery(s.db.QueryRowContext(ctx, `SELECT `+deliveryCols+` FROM push_deliveries WHERE id = ?`, id))
}

// MarkOpened records that a push message was opened. first is true the
// first time; later opens change nothing.
func (s *Store) MarkOpened(ctx context.Context, id int64) (d Delivery, first bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return d, false, err
	}
	defer tx.Rollback()
	now := ms(s.Now())
	res, err := tx.ExecContext(ctx, `UPDATE push_deliveries SET opened_at = ? WHERE id = ? AND opened_at IS NULL`, now, id)
	if err != nil {
		return d, false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE notifications SET push_opened = push_opened + 1 WHERE id = (SELECT notification_id FROM push_deliveries WHERE id = ?)`, id); err != nil {
			return d, false, err
		}
	}
	d, err = scanDelivery(tx.QueryRowContext(ctx, `SELECT `+deliveryCols+` FROM push_deliveries WHERE id = ?`, id))
	if err != nil {
		return d, false, err
	}
	return d, n > 0, tx.Commit()
}

// DeliveryCounts summarises deliveries.
type DeliveryCounts struct {
	Total     int `json:"total"`
	Pending   int `json:"pending"`
	Delivered int `json:"delivered"`
	Failed    int `json:"failed"`
	Opened    int `json:"opened"`
}

// DeliveryReport counts the deliveries of a notification in total and per
// kind (webpush, fcm, telegram, webhook). The counts are kept up to date by
// triggers, so this is a few rows however large the push was. pruned is
// true when the per-device log has been cleaned up and only counts remain.
func (s *Store) DeliveryReport(ctx context.Context, notificationID string) (total DeliveryCounts, byKind map[string]DeliveryCounts, pruned bool, err error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT kind, total, pending, delivered, failed, opened FROM delivery_counts WHERE notification_id = ?`, notificationID)
	if err != nil {
		return total, nil, false, err
	}
	defer rows.Close()
	byKind = map[string]DeliveryCounts{}
	for rows.Next() {
		var kind string
		var c DeliveryCounts
		if err := rows.Scan(&kind, &c.Total, &c.Pending, &c.Delivered, &c.Failed, &c.Opened); err != nil {
			return total, nil, false, err
		}
		if c.Total == 0 {
			continue
		}
		byKind[kind] = c
		total.Total += c.Total
		total.Pending += c.Pending
		total.Delivered += c.Delivered
		total.Failed += c.Failed
		total.Opened += c.Opened
	}
	if err := rows.Err(); err != nil {
		return total, nil, false, err
	}
	if total.Total > 0 {
		var any int
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM push_deliveries INDEXED BY idx_push_deliveries_notification WHERE notification_id = ?)`, notificationID).Scan(&any); err != nil {
			return total, nil, false, err
		}
		pruned = any == 0
	}
	return total, byKind, pruned, nil
}

// DeliveryFilter selects deliveries of a notification.
type DeliveryFilter struct {
	Status string // pending, delivered, failed, opened or empty for all
	Kind   string
	User   string
	Limit  int
	Cursor int64 // last ID of the previous page
}

// ListDeliveries lists the deliveries of a notification, newest first.
func (s *Store) ListDeliveries(ctx context.Context, notificationID string, f DeliveryFilter) ([]Delivery, int64, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	q := `SELECT ` + deliveryCols + ` FROM push_deliveries WHERE notification_id = ?`
	args := []any{notificationID}
	switch f.Status {
	case DeliveryPending, DeliveryDelivered, DeliveryFailed:
		q += ` AND status = ?`
		args = append(args, f.Status)
	case "opened":
		q += ` AND opened_at IS NOT NULL`
	}
	if f.Kind != "" {
		q += ` AND kind = ?`
		args = append(args, f.Kind)
	}
	if f.User != "" {
		q += ` AND user_id = ?`
		args = append(args, f.User)
	}
	if f.Cursor > 0 {
		q += ` AND id < ?`
		args = append(args, f.Cursor)
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, f.Limit+1)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Delivery{}
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, d)
	}
	var next int64
	if len(out) > f.Limit {
		out = out[:f.Limit]
		next = out[len(out)-1].ID
	}
	return out, next, rows.Err()
}

// CreateTelegramLink stores a one-time code that links a Telegram chat to
// a user when it is sent to the bot with /start.
func (s *Store) CreateTelegramLink(ctx context.Context, app, user, locale string, ttl time.Duration) (string, time.Time, error) {
	now := s.Now()
	code := ids.Token("", 24)
	expires := now.Add(ttl)
	if _, err := s.db.ExecContext(ctx, `DELETE FROM telegram_links WHERE expires_at < ?`, ms(now)); err != nil {
		return "", time.Time{}, err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO telegram_links(code, app_id, user_id, locale, expires_at) VALUES(?, ?, ?, ?, ?)`,
		code, app, user, locale, ms(expires))
	return code, expires, err
}

// ConsumeTelegramLink uses up a link code.
func (s *Store) ConsumeTelegramLink(ctx context.Context, code string) (app, user, locale string, err error) {
	var expires int64
	err = s.db.QueryRowContext(ctx, `DELETE FROM telegram_links WHERE code = ? RETURNING app_id, user_id, locale, expires_at`, code).
		Scan(&app, &user, &locale, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", ErrNotFound
	}
	if err != nil {
		return "", "", "", err
	}
	if expires < ms(s.Now()) {
		return "", "", "", ErrNotFound
	}
	return app, user, locale, nil
}

// AppName returns the name of an app, or its ID when it has none.
func (s *Store) AppName(ctx context.Context, id string) string {
	var name string
	if err := s.db.QueryRowContext(ctx, `SELECT name FROM apps WHERE id = ?`, id).Scan(&name); err != nil || name == "" {
		return id
	}
	return name
}
