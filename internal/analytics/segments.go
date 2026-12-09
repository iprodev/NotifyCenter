package analytics

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/iprodev/notifycenter/internal/model"
)

// segmentSQL builds a query for the users of app that match rules. Only
// known users count: those with an ID in the statistics.
func (s *Store) segmentSQL(app string, rules model.SegmentRules) (string, []any) {
	now := s.Now()
	var parts []string
	var args []any
	since := func(days int) int64 { return ms(now.AddDate(0, 0, -days)) }
	all := `SELECT user_id FROM users WHERE app_id = ?`
	for _, c := range rules.Conditions {
		var q string
		var a []any
		switch c.Type {
		case model.CondActive:
			q, a = `SELECT user_id FROM users INDEXED BY users_last WHERE app_id = ? AND last_seen >= ?`, []any{app, since(c.Days)}
		case model.CondInactive:
			q, a = `SELECT user_id FROM users INDEXED BY users_last WHERE app_id = ? AND last_seen < ?`, []any{app, since(c.Days)}
		case model.CondNew:
			q, a = `SELECT user_id FROM users INDEXED BY users_first WHERE app_id = ? AND first_seen >= ?`, []any{app, since(c.Days)}
		case model.CondVisited, model.CondNotVisited:
			path := `path = ?`
			pa := []any{c.Path}
			if c.Match == "prefix" {
				path = `path >= ? AND path < ?`
				pa = []any{c.Path, c.Path + "\U0010FFFF"}
			}
			q = `SELECT DISTINCT user_id FROM hits INDEXED BY hits_page_user WHERE app_id = ? AND kind = 0 AND user_id <> '' AND ` + path + ` AND ts >= ?`
			a = append(append([]any{app}, pa...), since(c.Days))
			if c.Type == model.CondNotVisited {
				q, a = all+` EXCEPT `+q, append([]any{app}, a...)
			}
		case model.CondDid, model.CondDidNot:
			min := c.Min
			if min < 1 {
				min = 1
			}
			ev, ea := eventWhere(c.EventFilter())
			q = `SELECT user_id FROM hits INDEXED BY hits_event WHERE app_id = ? AND kind = 1 AND ` + ev + ` AND ts >= ? AND user_id <> ''
GROUP BY user_id HAVING COUNT(*) >= ?`
			a = append(append([]any{app}, ea...), since(c.Days), min)
			if c.Type == model.CondDidNot {
				q, a = all+` EXCEPT `+q, append([]any{app}, a...)
			}
		case model.CondProp:
			// Everyone the app knows: seen in the statistics or told about.
			known := `SELECT user_id FROM users WHERE app_id = ? UNION SELECT user_id FROM props WHERE app_id = ?`
			has := `SELECT user_id FROM props WHERE app_id = ? AND key = ?`
			switch c.Op {
			case "is":
				q, a = has+` AND value = ?`, []any{app, c.Key, c.Value}
			case "isNot":
				q, a = known+` EXCEPT `+has+` AND value = ?`, []any{app, app, app, c.Key, c.Value}
			case "contains":
				q, a = has+` AND instr(lower(value), lower(?)) > 0`, []any{app, c.Key, c.Value}
			case "gt", "lt":
				// Numbers, and text that is a number; never true or false.
				op := ">"
				if c.Op == "lt" {
					op = "<"
				}
				n, _ := strconv.ParseFloat(c.Value, 64)
				q, a = has+` AND kind <> 'boolean' AND nc_num(value) `+op+` ?`, []any{app, c.Key, n}
			case "exists":
				q, a = has, []any{app, c.Key}
			case "notExists":
				q, a = known+` EXCEPT `+has, []any{app, app, app, c.Key}
			default:
				continue
			}
		default:
			continue
		}
		parts = append(parts, `SELECT * FROM (`+q+`)`)
		args = append(args, a...)
	}
	op := ` INTERSECT `
	if rules.Match == "any" {
		op = ` UNION `
	}
	return strings.Join(parts, op), args
}

// SegmentUsers returns up to limit users of app that match rules, and how
// many match in total.
func (s *Store) SegmentUsers(ctx context.Context, app string, rules model.SegmentRules, limit int) ([]string, int, error) {
	q, args := s.segmentSQL(app, rules)
	if q == "" {
		return nil, 0, nil
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (`+q+`)`, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		return nil, total, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT user_id FROM (`+q+`) ORDER BY user_id LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var users []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}
	return users, total, rows.Err()
}

// UserSeen is a known user and when they were last seen.
type UserSeen struct {
	User     string
	LastSeen time.Time
}

// LapsedUsers returns users of app last seen between from and to: those
// who became inactive in that window.
func (s *Store) LapsedUsers(ctx context.Context, app string, from, to time.Time, limit int) ([]UserSeen, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, last_seen FROM users INDEXED BY users_last
WHERE app_id = ? AND last_seen >= ? AND last_seen < ? ORDER BY last_seen LIMIT ?`, app, ms(from), ms(to), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserSeen
	for rows.Next() {
		var u UserSeen
		var last int64
		if err := rows.Scan(&u.User, &last); err != nil {
			return nil, err
		}
		u.LastSeen = time.UnixMilli(last).UTC()
		out = append(out, u)
	}
	return out, rows.Err()
}

// DidSince reports whether user of app did an event of f after since. The
// event that started an automation at since is not one of them, even when
// it matches f.
func (s *Store) DidSince(ctx context.Context, app, user string, f model.EventFilter, since time.Time) (bool, error) {
	ev, ea := eventWhere(f)
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM hits INDEXED BY hits_user
WHERE app_id = ? AND user_id = ? AND user_id <> '' AND ts > ? AND kind = 1 AND `+ev+`)`,
		append([]any{app, user, ms(since)}, ea...)...).Scan(&n)
	return n == 1, err
}
