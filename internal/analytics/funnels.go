package analytics

import (
	"context"
	"strings"
	"time"

	"github.com/iprodev/notifycenter/internal/model"
)

// maxFunnelVisitors bounds the memory of one funnel: visitors who took the
// first step after this many are not followed.
const maxFunnelVisitors = 1_000_000

// FunnelResult is how many visitors reached each step of a funnel.
type FunnelResult struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Visitors[i] took steps 0..i, each after the one before.
	Visitors []int `json:"visitors"`
	// Truncated is set when there were too many visitors to follow them all.
	Truncated bool `json:"truncated,omitempty"`
}

// Funnel counts the visitors who took the steps in order between from and
// to (UTC days, inclusive). A signed-in user counts once over the whole
// period; an anonymous visitor only within one day, as their identity
// changes every day.
func (s *Store) Funnel(ctx context.Context, app string, steps []model.FunnelStep, from, to time.Time) (FunnelResult, error) {
	from, to = from.UTC().Truncate(24*time.Hour), to.UTC().Truncate(24*time.Hour)
	res := FunnelResult{From: dayOf(from), To: dayOf(to), Visitors: make([]int, len(steps))}
	if len(steps) == 0 {
		return res, nil
	}
	// Only the hits that can be a step are read, in the order they happened.
	var conds []string
	args := []any{app, ms(from), ms(to.Add(24 * time.Hour))}
	for _, st := range steps {
		switch {
		case st.Type == model.StepEvent:
			conds = append(conds, `(kind = 1 AND name = ?)`)
			args = append(args, st.Event)
		case st.Match == "prefix":
			conds = append(conds, `(kind = 0 AND path >= ? AND path < ?)`)
			args = append(args, st.Path, st.Path+"\U0010FFFF")
		default:
			conds = append(conds, `(kind = 0 AND path = ?)`)
			args = append(args, st.Path)
		}
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT visitor, kind, name, path FROM hits INDEXED BY hits_app_ts
WHERE app_id = ? AND ts >= ? AND ts < ? AND (`+strings.Join(conds, " OR ")+`)
ORDER BY ts, id`, args...)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	matches := func(st model.FunnelStep, kind int, name, path string) bool {
		switch {
		case st.Type == model.StepEvent:
			return kind == 1 && name == st.Event
		case kind != 0:
			return false
		case st.Match == "prefix":
			return strings.HasPrefix(path, st.Path)
		}
		return path == st.Path
	}
	done := map[string]int{} // steps each visitor has taken
	for rows.Next() {
		var visitor, name, path string
		var kind int
		if err := rows.Scan(&visitor, &kind, &name, &path); err != nil {
			return res, err
		}
		n, known := done[visitor]
		if n >= len(steps) {
			continue
		}
		if !matches(steps[n], kind, name, path) {
			continue
		}
		if !known && len(done) >= maxFunnelVisitors {
			res.Truncated = true
			continue
		}
		done[visitor] = n + 1
		res.Visitors[n]++
	}
	return res, rows.Err()
}

// Cohort is the users first seen in one week, and how many of them came
// back in each week after.
type Cohort struct {
	Start string `json:"start"` // first day of the week
	Users int    `json:"users"`
	// Returned[0] is the week they were first seen (everyone), Returned[1]
	// the week after, and so on up to the current week.
	Returned []int `json:"returned"`
}

// Retention returns the cohorts of the last weeks (1 to 26), oldest first.
// Only known users count; weeks are seven days ending today.
func (s *Store) Retention(ctx context.Context, app string, weeks int) ([]Cohort, error) {
	weeks = min(max(weeks, 1), 26)
	const week = int64(7 * 24 * time.Hour / time.Millisecond)
	end := s.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	base := ms(end) - int64(weeks)*week
	out := make([]Cohort, weeks)
	for i := range out {
		out[i].Start = dayOf(time.UnixMilli(base + int64(i)*week))
		out[i].Returned = make([]int, weeks-i)
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT (first_seen - ?1) / ?2, COUNT(*) FROM users INDEXED BY users_first
WHERE app_id = ?3 AND first_seen >= ?1 GROUP BY 1`, base, week, app)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c int64
		var n int
		if err := rows.Scan(&c, &n); err != nil {
			rows.Close()
			return nil, err
		}
		if c >= 0 && int(c) < weeks {
			out[c].Users = n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.db.QueryContext(ctx, `
SELECT (u.first_seen - ?1) / ?2, (h.ts - ?1) / ?2, COUNT(DISTINCT u.user_id)
FROM users u INDEXED BY users_first
JOIN hits h INDEXED BY hits_user ON h.app_id = u.app_id AND h.user_id = u.user_id AND h.user_id <> '' AND h.ts >= u.first_seen
WHERE u.app_id = ?3 AND u.first_seen >= ?1
GROUP BY 1, 2`, base, week, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c, w int64
		var n int
		if err := rows.Scan(&c, &w, &n); err != nil {
			return nil, err
		}
		if c >= 0 && int(c) < weeks && w >= c && int(w) < weeks {
			out[c].Returned[w-c] = n
		}
	}
	return out, rows.Err()
}

// DimRows returns every value of one dimension (see Dimensions) between
// from and to, most first, up to limit.
func (s *Store) DimRows(ctx context.Context, app, dim string, from, to time.Time, limit int) ([]Row, error) {
	order := "sessions"
	if dim == "page" || dim == "event" || dim == "conversion" {
		order = "hits"
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT value, SUM(hits), SUM(sessions), SUM(amount) FROM daily_dim
WHERE app_id = ? AND dim = ? AND day >= ? AND day <= ?
GROUP BY value ORDER BY SUM(`+order+`) DESC, value LIMIT ?`, app, dim, dayOf(from), dayOf(to), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var row Row
		if err := rows.Scan(&row.Value, &row.Hits, &row.Sessions, &row.Amount); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// Days returns the daily totals between from and to.
func (s *Store) Days(ctx context.Context, app string, from, to time.Time) ([]Day, error) {
	_, days, err := s.totals(ctx, app, from, to, true)
	return days, err
}
