package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/model"
)

const notificationCols = `n.id, n.app_id, n.display, n.level, n.title, n.body, n.format, n.translations,
  n.image_url, n.actions, n.data, n.priority, n.dismissible, n.inbox, n.user_count, n.platforms,
  n.locales, n.tags, n.min_version, n.max_version, n.starts_at, n.ends_at, n.draft, n.archived_at,
  n.created_at, n.updated_at, n.url, n.push, n.pushed_at, n.push_sent, n.push_failed, n.push_opened, n.appearance,
  n.segment, n.automation, n.extra`

// options is the JSON kept in the extra column: what needs no column of
// its own.
type options struct {
	Variants  []model.Variant `json:"variants,omitempty"`
	Urgent    bool            `json:"urgent,omitempty"`
	TagsMatch string          `json:"tagsMatch,omitempty"`
}

func extraOf(in model.NotificationInput) string {
	return mustJSON(options{Variants: in.Variants, Urgent: in.Urgent, TagsMatch: in.Target.TagsMatch})
}

// stored is a notification row plus the columns the model does not expose.
type stored struct {
	model.Notification
	userCount  int
	pushSent   int
	pushFailed int
	pushOpened int
}

func scanNotification(row interface{ Scan(...any) error }, extra ...any) (stored, error) {
	var n stored
	var translations, actions, data, platforms, locales, tags, appearance, more string
	var dismissible, inbox, draft, push int
	var starts, created, updated int64
	var ends, archived, pushed sql.NullInt64
	dest := []any{
		&n.ID, &n.App, &n.Display, &n.Level, &n.Title, &n.Body, &n.Format, &translations,
		&n.ImageURL, &actions, &data, &n.Priority, &dismissible, &inbox, &n.userCount, &platforms,
		&locales, &tags, &n.Target.MinVersion, &n.Target.MaxVersion, &starts, &ends, &draft, &archived,
		&created, &updated, &n.URL, &push, &pushed, &n.pushSent, &n.pushFailed, &n.pushOpened, &appearance,
		&n.Target.Segment, &n.Automation, &more,
	}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return n, ErrNotFound
		}
		return n, err
	}
	n.Dismissible, n.Inbox, n.Draft, n.Push = dismissible == 1, inbox == 1, draft == 1, push == 1
	n.PushedAt = fromNullMS(pushed)
	n.StartsAt, n.CreatedAt, n.UpdatedAt = fromMS(starts), fromMS(created), fromMS(updated)
	n.EndsAt, n.ArchivedAt = fromNullMS(ends), fromNullMS(archived)
	n.Data = json.RawMessage(data)
	_ = json.Unmarshal([]byte(translations), &n.Translations)
	_ = json.Unmarshal([]byte(actions), &n.Actions)
	_ = json.Unmarshal([]byte(platforms), &n.Target.Platforms)
	_ = json.Unmarshal([]byte(locales), &n.Target.Locales)
	_ = json.Unmarshal([]byte(tags), &n.Target.Tags)
	_ = json.Unmarshal([]byte(appearance), &n.Appearance)
	var ex options
	_ = json.Unmarshal([]byte(more), &ex)
	n.Variants, n.Urgent, n.Target.TagsMatch = ex.Variants, ex.Urgent, ex.TagsMatch
	if n.Variants == nil {
		n.Variants = []model.Variant{}
	}
	if n.Translations == nil {
		n.Translations = map[string]model.Translation{}
	}
	if n.Actions == nil {
		n.Actions = []model.Action{}
	}
	for _, p := range []*[]string{&n.Target.Platforms, &n.Target.Locales, &n.Target.Tags} {
		if *p == nil {
			*p = []string{}
		}
	}
	n.Target.Users = []string{}
	return n, nil
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// CreateNotification stores a normalised input. When idemKey is not empty
// and the app already has a notification with that key, the existing one
// is returned with replayed set to true.
func (s *Store) CreateNotification(ctx context.Context, in model.NotificationInput, idemKey string) (n model.Notification, replayed bool, err error) {
	if idemKey != "" {
		var id string
		err := s.db.QueryRowContext(ctx,
			`SELECT id FROM notifications WHERE app_id = ? AND idempotency_key = ?`, in.App, idemKey).Scan(&id)
		if err == nil {
			n, err := s.GetNotification(ctx, id)
			return n, true, err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return n, false, err
		}
	}

	now := s.Now()
	id := ids.NewAt(now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return n, false, err
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM apps WHERE id = ?`, in.App).Scan(&exists); err != nil {
		return n, false, err
	}
	if exists == 0 {
		return n, false, &model.ValidationError{Fields: []model.FieldError{{Field: "app", Message: "app does not exist"}}}
	}

	var idem any
	if idemKey != "" {
		idem = idemKey
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO notifications(id, app_id, display, level, title, body, format, translations, image_url, actions, data,
  priority, dismissible, inbox, user_count, platforms, locales, tags, min_version, max_version, starts_at, ends_at,
  draft, archived_at, idempotency_key, created_at, updated_at, url, push, appearance, segment, automation, extra)
VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.App, in.Display, in.Level, in.Title, in.Body, in.Format, mustJSON(in.Translations), in.ImageURL,
		mustJSON(in.Actions), string(in.Data), in.Priority, boolInt(*in.Dismissible), boolInt(*in.Inbox),
		len(in.Target.Users), mustJSON(in.Target.Platforms), mustJSON(in.Target.Locales), mustJSON(in.Target.Tags),
		in.Target.MinVersion, in.Target.MaxVersion, ms(*in.StartsAt), nullMS(in.EndsAt), boolInt(in.Draft),
		idem, ms(now), ms(now), in.URL, boolInt(in.Push), mustJSON(in.Appearance), in.Target.Segment, in.Automation, extraOf(in))
	if err != nil {
		if isUnique(err) && idemKey != "" {
			// A concurrent request with the same key won the race.
			tx.Rollback()
			var existing string
			if err := s.db.QueryRowContext(ctx,
				`SELECT id FROM notifications WHERE app_id = ? AND idempotency_key = ?`, in.App, idemKey).Scan(&existing); err == nil {
				n, err := s.GetNotification(ctx, existing)
				return n, true, err
			}
		}
		return n, false, err
	}
	if err := insertUsers(ctx, tx, id, in.Target.Users); err != nil {
		return n, false, err
	}
	if err := tx.Commit(); err != nil {
		return n, false, err
	}
	n, err = s.GetNotification(ctx, id)
	return n, false, err
}

func insertUsers(ctx context.Context, tx *sql.Tx, id string, users []string) error {
	if len(users) == 0 {
		return nil
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO notification_users(notification_id, user_id) VALUES(?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, u := range users {
		if _, err := stmt.ExecContext(ctx, id, u); err != nil {
			return err
		}
	}
	return nil
}

// UpdateNotification replaces the content of a notification. The app it
// belongs to never changes.
func (s *Store) UpdateNotification(ctx context.Context, id string, in model.NotificationInput) (model.Notification, error) {
	now := s.Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Notification{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
UPDATE notifications SET display = ?, level = ?, title = ?, body = ?, format = ?, translations = ?, image_url = ?,
  actions = ?, data = ?, priority = ?, dismissible = ?, inbox = ?, user_count = CASE WHEN ? THEN user_count ELSE ? END,
  platforms = ?, locales = ?,
  tags = ?, min_version = ?, max_version = ?, starts_at = ?, ends_at = ?, draft = ?, updated_at = ?, url = ?, push = ?,
  appearance = ?, segment = ?, extra = ?
WHERE id = ?`,
		in.Display, in.Level, in.Title, in.Body, in.Format, mustJSON(in.Translations), in.ImageURL,
		mustJSON(in.Actions), string(in.Data), in.Priority, boolInt(*in.Dismissible), boolInt(*in.Inbox),
		boolInt(in.KeepUsers), len(in.Target.Users), mustJSON(in.Target.Platforms), mustJSON(in.Target.Locales), mustJSON(in.Target.Tags),
		in.Target.MinVersion, in.Target.MaxVersion, ms(*in.StartsAt), nullMS(in.EndsAt), boolInt(in.Draft),
		ms(now), in.URL, boolInt(in.Push), mustJSON(in.Appearance), in.Target.Segment, extraOf(in), id)
	if err != nil {
		return model.Notification{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.Notification{}, ErrNotFound
	}
	if !in.KeepUsers {
		if _, err := tx.ExecContext(ctx, `DELETE FROM notification_users WHERE notification_id = ?`, id); err != nil {
			return model.Notification{}, err
		}
		if err := insertUsers(ctx, tx, id, in.Target.Users); err != nil {
			return model.Notification{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return model.Notification{}, err
	}
	return s.GetNotification(ctx, id)
}

// SetArchived archives or restores a notification.
func (s *Store) SetArchived(ctx context.Context, id string, archived bool) (model.Notification, error) {
	now := ms(s.Now())
	var at any
	if archived {
		at = now
	}
	res, err := s.db.ExecContext(ctx, `UPDATE notifications SET archived_at = ?, updated_at = ? WHERE id = ?`, at, now, id)
	if err != nil {
		return model.Notification{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.Notification{}, ErrNotFound
	}
	return s.GetNotification(ctx, id)
}

// DeleteNotification deletes a notification and every user's state for it.
func (s *Store) DeleteNotification(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM notifications WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// GetNotification loads one notification with its target users and stats.
func (s *Store) GetNotification(ctx context.Context, id string) (model.Notification, error) {
	n, err := scanNotification(s.db.QueryRowContext(ctx, `SELECT `+notificationCols+` FROM notifications n WHERE n.id = ?`, id))
	if err != nil {
		return model.Notification{}, err
	}
	if n.Target.Segment != "" {
		// Sent to a segment: possibly many users; give the count.
		n.Target.SegmentUsers = n.userCount
	} else if n.userCount > 0 {
		rows, err := s.db.QueryContext(ctx, `SELECT user_id FROM notification_users WHERE notification_id = ? ORDER BY user_id`, id)
		if err != nil {
			return model.Notification{}, err
		}
		defer rows.Close()
		for rows.Next() {
			var u string
			if err := rows.Scan(&u); err != nil {
				return model.Notification{}, err
			}
			n.Target.Users = append(n.Target.Users, u)
		}
		if err := rows.Err(); err != nil {
			return model.Notification{}, err
		}
	}
	stats, err := s.stats(ctx, []string{id})
	if err != nil {
		return model.Notification{}, err
	}
	st := stats[id]
	st.PushSent, st.PushFailed, st.PushOpened = n.pushSent, n.pushFailed, n.pushOpened
	n.Stats = &st
	n.Status = n.StatusAt(s.Now())
	return n.Notification, nil
}

func (s *Store) stats(ctx context.Context, idList []string) (map[string]model.Stats, error) {
	out := make(map[string]model.Stats, len(idList))
	if len(idList) == 0 {
		return out, nil
	}
	args := make([]any, len(idList))
	for i, id := range idList {
		args[i] = id
		out[id] = model.Stats{}
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT notification_id, COUNT(seen_at), COUNT(read_at), COUNT(clicked_at), COUNT(dismissed_at)
FROM user_states WHERE notification_id IN (`+placeholders(len(idList))+`) GROUP BY notification_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var st model.Stats
		if err := rows.Scan(&id, &st.Seen, &st.Read, &st.Clicked, &st.Dismissed); err != nil {
			return nil, err
		}
		out[id] = st
	}
	return out, rows.Err()
}

// VariantStats counts unique users per interaction for each content of an
// A/B test, by variant (0 is the notification's own content).
func (s *Store) VariantStats(ctx context.Context, id string) (map[int]model.Stats, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT variant, COUNT(seen_at), COUNT(read_at), COUNT(clicked_at), COUNT(dismissed_at)
FROM user_states WHERE notification_id = ? GROUP BY variant`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]model.Stats{}
	for rows.Next() {
		var v int
		var st model.Stats
		if err := rows.Scan(&v, &st.Seen, &st.Read, &st.Clicked, &st.Dismissed); err != nil {
			return nil, err
		}
		out[v] = st
	}
	return out, rows.Err()
}

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat("?,", n-1) + "?"
}

// ListFilter selects notifications for the management API.
type ListFilter struct {
	App    string
	Status string // "", "all" or one of the model statuses
	Query  string
	Limit  int
	Cursor string
}

// ListNotifications returns notifications newest first with a cursor for
// the next page, which is empty on the last page.
func (s *Store) ListNotifications(ctx context.Context, f ListFilter) ([]model.Notification, string, error) {
	now := ms(s.Now())
	where := []string{"1=1"}
	args := []any{}
	if f.App != "" {
		where = append(where, "n.app_id = ?")
		args = append(args, f.App)
	}
	switch f.Status {
	case "", "all":
	case model.StatusArchived:
		where = append(where, "n.archived_at IS NOT NULL")
	case model.StatusDraft:
		where = append(where, "n.archived_at IS NULL AND n.draft = 1")
	case model.StatusScheduled:
		where = append(where, "n.archived_at IS NULL AND n.draft = 0 AND n.starts_at > ?")
		args = append(args, now)
	case model.StatusExpired:
		where = append(where, "n.archived_at IS NULL AND n.draft = 0 AND n.starts_at <= ? AND n.ends_at IS NOT NULL AND n.ends_at <= ?")
		args = append(args, now, now)
	case model.StatusActive:
		where = append(where, "n.archived_at IS NULL AND n.draft = 0 AND n.starts_at <= ? AND (n.ends_at IS NULL OR n.ends_at > ?)")
		args = append(args, now, now)
	default:
		return nil, "", &model.ValidationError{Fields: []model.FieldError{{Field: "status", Message: "unknown status"}}}
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
		where = append(where, `(n.title LIKE ? ESCAPE '\' OR n.body LIKE ? ESCAPE '\' OR n.id = ?)`)
		args = append(args, like, like, q)
	}
	if f.Cursor != "" {
		createdAt, id, err := decodeCursor(f.Cursor)
		if err != nil {
			return nil, "", &model.ValidationError{Fields: []model.FieldError{{Field: "cursor", Message: "is invalid"}}}
		}
		where = append(where, "(n.created_at < ? OR (n.created_at = ? AND n.id < ?))")
		args = append(args, createdAt, createdAt, id)
	}
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	args = append(args, limit+1)
	rows, err := s.db.QueryContext(ctx, `SELECT `+notificationCols+` FROM notifications n WHERE `+
		strings.Join(where, " AND ")+` ORDER BY n.created_at DESC, n.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	list := []stored{}
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, "", err
		}
		list = append(list, n)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(list) > limit {
		list = list[:limit]
		last := list[len(list)-1]
		next = encodeCursor(ms(last.CreatedAt), last.ID)
	}
	idList := make([]string, len(list))
	for i := range list {
		idList[i] = list[i].ID
	}
	stats, err := s.stats(ctx, idList)
	if err != nil {
		return nil, "", err
	}
	if err := s.attachUsers(ctx, list); err != nil {
		return nil, "", err
	}
	out := make([]model.Notification, len(list))
	nowT := s.Now()
	for i := range list {
		st := stats[list[i].ID]
		st.PushSent, st.PushFailed, st.PushOpened = list[i].pushSent, list[i].pushFailed, list[i].pushOpened
		list[i].Stats = &st
		list[i].Status = list[i].StatusAt(nowT)
		out[i] = list[i].Notification
	}
	return out, next, nil
}

func (s *Store) attachUsers(ctx context.Context, list []stored) error {
	var withUsers []any
	index := map[string]int{}
	for i := range list {
		if list[i].userCount > 0 {
			withUsers = append(withUsers, list[i].ID)
			index[list[i].ID] = i
		}
	}
	if len(withUsers) == 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT notification_id, user_id FROM notification_users WHERE notification_id IN (`+
		placeholders(len(withUsers))+`) ORDER BY notification_id, user_id`, withUsers...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, u string
		if err := rows.Scan(&id, &u); err != nil {
			return err
		}
		i := index[id]
		list[i].Target.Users = append(list[i].Target.Users, u)
	}
	return rows.Err()
}

func encodeCursor(createdAt int64, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(createdAt, 10) + ":" + id))
}

func decodeCursor(c string) (int64, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return 0, "", err
	}
	a, b, ok := strings.Cut(string(raw), ":")
	if !ok {
		return 0, "", fmt.Errorf("bad cursor")
	}
	v, err := strconv.ParseInt(a, 10, 64)
	return v, b, err
}

// Candidate is a live notification for one user together with that user's
// state. Targeting by platform, locale, tag and version is left to the
// caller.
type Candidate struct {
	model.Notification
	State model.UserState
}

// MaxCandidates caps how many live notifications one inbox request reads.
const MaxCandidates = 500

// Candidates returns the live notifications of an app addressed to
// everyone or to user, highest priority and newest first. Without
// includeTargeted, notifications aimed at specific users are left out.
func (s *Store) Candidates(ctx context.Context, app, user string, includeTargeted bool) ([]Candidate, error) {
	now := ms(s.Now())
	// Two cheap lookups instead of one scan: the app's notifications for
	// everyone, from their own index, and the user's own notifications,
	// through notification_users. CROSS JOIN fixes that order, so the cost
	// stays the same however many personal notifications other users have.
	rows, err := s.db.QueryContext(ctx, `
SELECT `+notificationCols+`, st.seen_at, st.read_at, st.clicked_at, st.dismissed_at FROM (
  SELECT * FROM notifications INDEXED BY idx_notifications_broadcast
  WHERE app_id = ?2 AND draft = 0 AND archived_at IS NULL AND user_count = 0
    AND starts_at <= ?3 AND (ends_at IS NULL OR ends_at > ?3)
  UNION ALL
  SELECT x.* FROM notification_users u CROSS JOIN notifications x ON x.id = u.notification_id
  WHERE ?5 AND u.user_id = ?1 AND x.app_id = ?2 AND x.draft = 0 AND x.archived_at IS NULL
    AND x.starts_at <= ?3 AND (x.ends_at IS NULL OR x.ends_at > ?3)
) n
LEFT JOIN user_states st ON st.notification_id = n.id AND st.user_id = ?1
ORDER BY n.priority DESC, n.starts_at DESC, n.id DESC
LIMIT ?4`, user, app, now, MaxCandidates, boolInt(includeTargeted))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Candidate{}
	for rows.Next() {
		var seen, read, clicked, dismissed sql.NullInt64
		n, err := scanNotification(rows, &seen, &read, &clicked, &dismissed)
		if err != nil {
			return nil, err
		}
		n.Status = model.StatusActive
		out = append(out, Candidate{
			Notification: n.Notification,
			State: model.UserState{
				Seen: seen.Valid, Read: read.Valid, Clicked: clicked.Valid, Dismissed: dismissed.Valid,
			},
		})
	}
	return out, rows.Err()
}

// Transition is an app whose live set changed because a notification
// started or ended.
type Transition struct {
	App string
	ID  string
}

// Transitions lists notifications that started or ended in (from, to].
func (s *Store) Transitions(ctx context.Context, from, to time.Time) ([]Transition, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT app_id, id FROM notifications INDEXED BY idx_notifications_starts
WHERE draft = 0 AND archived_at IS NULL AND starts_at > ?1 AND starts_at <= ?2
UNION
SELECT app_id, id FROM notifications INDEXED BY idx_notifications_ends
WHERE ends_at IS NOT NULL AND ends_at > ?1 AND ends_at <= ?2 AND draft = 0 AND archived_at IS NULL`,
		ms(from), ms(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Transition
	for rows.Next() {
		var t Transition
		if err := rows.Scan(&t.App, &t.ID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Retention says what Purge deletes. A zero time keeps that kind of data.
type Retention struct {
	Ended      time.Time // notifications archived or ended before this
	Personal   time.Time // notifications for specific users that started before this
	Deliveries time.Time // finished deliveries queued before this
}

// PurgeResult counts what Purge deleted.
type PurgeResult struct {
	Notifications int64
	Deliveries    int64
}

// purgeBatch keeps each delete short, so clients never wait long for the
// write lock.
const purgeBatch = 200

func (s *Store) deleteInBatches(ctx context.Context, query string, args ...any) (int64, error) {
	var total int64
	for {
		res, err := s.db.ExecContext(ctx, query, append(args, purgeBatch)...)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
		if n < purgeBatch || ctx.Err() != nil {
			return total, ctx.Err()
		}
	}
}

// PurgeData deletes old data as r says, and expired sessions.
func (s *Store) PurgeData(ctx context.Context, r Retention) (PurgeResult, error) {
	var out PurgeResult
	if !r.Ended.IsZero() {
		n, err := s.deleteInBatches(ctx, `DELETE FROM notifications WHERE rowid IN (
  SELECT rowid FROM notifications WHERE archived_at IS NOT NULL AND archived_at < ?1
  UNION SELECT rowid FROM notifications WHERE ends_at IS NOT NULL AND ends_at < ?1 LIMIT ?2)`, ms(r.Ended))
		out.Notifications += n
		if err != nil {
			return out, err
		}
	}
	if !r.Personal.IsZero() {
		// A personal notification that is still running (its end is ahead)
		// stays, however old its start.
		n, err := s.deleteInBatches(ctx, `DELETE FROM notifications WHERE rowid IN (
  SELECT rowid FROM notifications WHERE user_count > 0 AND starts_at < ?1 AND (ends_at IS NULL OR ends_at < ?2) LIMIT ?3)`,
			ms(r.Personal), ms(s.Now()))
		out.Notifications += n
		if err != nil {
			return out, err
		}
	}
	if !r.Deliveries.IsZero() {
		n, err := s.deleteInBatches(ctx, `DELETE FROM push_deliveries WHERE id IN (
  SELECT id FROM push_deliveries INDEXED BY idx_push_deliveries_created WHERE status <> 'pending' AND created_at < ?1 LIMIT ?2)`, ms(r.Deliveries))
		out.Deliveries = n
		if err != nil {
			return out, err
		}
	}
	// The dashboard looks back 90 days at most; older activity can go.
	if _, err := s.deleteInBatches(ctx, `DELETE FROM user_activity WHERE (app_id, user_id) IN (
  SELECT app_id, user_id FROM user_activity INDEXED BY idx_user_activity_seen WHERE last_seen < ?1 LIMIT ?2)`, ms(s.Now().AddDate(0, 0, -91))); err != nil {
		return out, err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, ms(s.Now()))
	return out, err
}

// Purge deletes notifications that were archived or ended before cutoff,
// and expired sessions.
func (s *Store) Purge(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := s.PurgeData(ctx, Retention{Ended: cutoff})
	return res.Notifications, err
}
