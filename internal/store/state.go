package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/model"
)

// Event is one interaction a client reports.
type Event struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

// EventUnread clears the read mark of a notification.
const EventUnread = "unread"

// ValidEventType reports whether t is an event clients may send.
func ValidEventType(t string) bool {
	switch t {
	case model.EventSeen, model.EventRead, model.EventClick, model.EventDismiss, EventUnread:
		return true
	}
	return false
}

// RecordEvents stores interactions of user with notifications of app.
// Events for notifications of other apps are ignored. Each timestamp keeps
// its first value; reading, clicking and dismissing also count as seeing,
// and clicking counts as reading. It returns how many events applied.
func (s *Store) RecordEvents(ctx context.Context, app, user string, events []Event) (int, error) {
	if len(events) == 0 {
		return 0, nil
	}
	now := ms(s.Now())
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	upsert, err := tx.PrepareContext(ctx, `
INSERT INTO user_states(notification_id, user_id, app_id, seen_at, read_at, clicked_at, dismissed_at, variant)
SELECT n.id, ?1, n.app_id, ?3, ?4, ?5, ?6, ?8 % (COALESCE(json_array_length(n.extra, '$.variants'), 0) + 1) FROM notifications n
WHERE n.id = ?2 AND n.app_id = ?7
  AND (n.user_count = 0 OR EXISTS (SELECT 1 FROM notification_users u WHERE u.notification_id = n.id AND u.user_id = ?1))
ON CONFLICT(notification_id, user_id) DO UPDATE SET
  seen_at      = COALESCE(user_states.seen_at, excluded.seen_at),
  read_at      = COALESCE(user_states.read_at, excluded.read_at),
  clicked_at   = COALESCE(user_states.clicked_at, excluded.clicked_at),
  dismissed_at = COALESCE(user_states.dismissed_at, excluded.dismissed_at)`)
	if err != nil {
		return 0, err
	}
	defer upsert.Close()
	applied := 0
	for _, ev := range events {
		var res sql.Result
		if ev.Type == EventUnread {
			res, err = tx.ExecContext(ctx,
				`UPDATE user_states SET read_at = NULL WHERE notification_id = ? AND user_id = ? AND app_id = ?`, ev.ID, user, app)
		} else {
			var seen, read, clicked, dismissed any = now, nil, nil, nil
			switch ev.Type {
			case model.EventRead:
				read = now
			case model.EventClick:
				read, clicked = now, now
			case model.EventDismiss:
				dismissed = now
			}
			// The same split as model.Notification.VariantOf.
			res, err = upsert.ExecContext(ctx, user, ev.ID, seen, read, clicked, dismissed, app, int64(model.VariantHash(ev.ID, user)))
		}
		if err != nil {
			return 0, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			applied++
		}
	}
	return applied, tx.Commit()
}

// CreateSession starts a panel session and returns its token. member is
// the ID of the member who signed in; empty for the owner.
func (s *Store) CreateSession(ctx context.Context, ttl time.Duration, userAgent, member string) (string, time.Time, error) {
	token := ids.Token("", 48)
	now := s.Now()
	expires := now.Add(ttl)
	if len(userAgent) > 300 {
		userAgent = userAgent[:300]
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions(token_hash, created_at, expires_at, user_agent, member_id) VALUES(?, ?, ?, ?, ?)`,
		ids.Hash(token), ms(now), ms(expires), userAgent, member)
	return token, expires, err
}

// SessionMember reports whether token belongs to a live session, and whose
// it is: the member's ID, or empty for the owner.
func (s *Store) SessionMember(ctx context.Context, token string) (bool, string, error) {
	if token == "" {
		return false, "", nil
	}
	var expires int64
	var member string
	err := s.db.QueryRowContext(ctx, `SELECT expires_at, member_id FROM sessions WHERE token_hash = ?`, ids.Hash(token)).Scan(&expires, &member)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	return expires > ms(s.Now()), member, nil
}

// DeleteSession ends one session.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, ids.Hash(token))
	return err
}

// DeleteSessions ends every session of the owner, for example after a
// password change.
func (s *Store) DeleteSessions(ctx context.Context) error {
	return s.DeleteMemberSessions(ctx, "")
}

// DeleteMemberSessions ends every session of one member; the owner's when
// member is empty.
func (s *Store) DeleteMemberSessions(ctx context.Context, member string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE member_id = ?`, member)
	return err
}

// Overview summarises all apps, or one app when app is not empty.
type Overview struct {
	Apps      int              `json:"apps"`
	Active    int              `json:"active"`
	Scheduled int              `json:"scheduled"`
	Draft     int              `json:"draft"`
	Total     int              `json:"total"`
	Users     int              `json:"users"`
	Period    model.Stats      `json:"period"`
	Days      []model.DayCount `json:"days"`
}

// Overview counts notifications by status and interactions per day over
// the last days days.
func (s *Store) Overview(ctx context.Context, app string, days int) (Overview, error) {
	var o Overview
	now := s.Now().UTC()
	counts, err := s.statusCounts(ctx, app)
	if err != nil {
		return o, err
	}
	for _, c := range counts {
		o.Active += c.Active
		o.Scheduled += c.Scheduled
		o.Draft += c.Draft
		o.Total += c.Total
	}
	if app != "" {
		o.Apps = 1
	} else if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM apps`).Scan(&o.Apps); err != nil {
		return o, err
	}

	if days <= 0 || days > 90 {
		days = 14
	}
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(days - 1))
	args := []any{start.Format("2006-01-02")}
	filter := ""
	if app != "" {
		filter, args = " AND app_id = ?2", append(args, app)
	}
	// Interactions come from the daily counters, a few rows per app.
	rows, err := s.db.QueryContext(ctx, `
SELECT day, SUM(seen), SUM(read), SUM(clicked), SUM(dismissed) FROM daily_stats
WHERE day >= ?1`+filter+` GROUP BY day`, args...)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	byDay := map[string]model.DayCount{}
	for rows.Next() {
		var dc model.DayCount
		if err := rows.Scan(&dc.Day, &dc.Seen, &dc.Read, &dc.Clicked, &dc.Dismissed); err != nil {
			return o, err
		}
		byDay[dc.Day] = dc
	}
	if err := rows.Err(); err != nil {
		return o, err
	}
	o.Days = make([]model.DayCount, days)
	for i := range days {
		day := start.AddDate(0, 0, i).Format("2006-01-02")
		dc := byDay[day]
		dc.Day = day
		o.Days[i] = dc
		o.Period.Seen += dc.Seen
		o.Period.Read += dc.Read
		o.Period.Clicked += dc.Clicked
		o.Period.Dismissed += dc.Dismissed
	}

	// Users who saw something in the period. User IDs belong to an app, so
	// over all apps the counts of each app are added up.
	uargs := []any{ms(start)}
	ufilter := ""
	if app != "" {
		ufilter, uargs = " AND a.id = ?2", append(uargs, app)
	}
	err = s.db.QueryRowContext(ctx, `
SELECT COALESCE(SUM((SELECT COUNT(*) FROM user_activity u WHERE u.app_id = a.id AND u.last_seen >= ?1)), 0)
FROM apps a WHERE 1`+ufilter, uargs...).Scan(&o.Users)
	return o, err
}

func itoa(n int) string {
	return string(rune('0' + n))
}

// LastClick returns the notification of app that user clicked last, at or
// after since, or "" when there is none. arm is 0 unless that notification
// is an A/B test; then it is 1 for its own content, 2 for the first
// variant and so on.
func (s *Store) LastClick(ctx context.Context, app, user string, since time.Time) (id string, arm int, err error) {
	var variant, variants int
	err = s.db.QueryRowContext(ctx, `
SELECT st.notification_id, st.variant, COALESCE(json_array_length(n.extra, '$.variants'), 0)
FROM user_states st INDEXED BY idx_user_states_clicks JOIN notifications n ON n.id = st.notification_id
WHERE st.app_id = ? AND st.user_id = ? AND st.clicked_at IS NOT NULL AND st.clicked_at >= ?
ORDER BY st.clicked_at DESC LIMIT 1`, app, user, ms(since)).Scan(&id, &variant, &variants)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, nil
	}
	if variants > 0 {
		arm = variant + 1
	}
	return id, arm, err
}
