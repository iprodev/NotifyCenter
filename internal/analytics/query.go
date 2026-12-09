package analytics

import (
	"context"
	"database/sql"
	"time"
)

// Totals sums a period.
type Totals struct {
	Visitors        int     `json:"visitors"`
	Pageviews       int     `json:"pageviews"`
	Sessions        int     `json:"sessions"`
	Events          int     `json:"events"`
	BounceRate      float64 `json:"bounceRate"`      // share of visits with one page view
	PagesPerSession float64 `json:"pagesPerSession"` // page views per visit
}

// Day is one day of a report.
type Day struct {
	Day       string `json:"day"`
	Visitors  int    `json:"visitors"`
	Pageviews int    `json:"pageviews"`
	Sessions  int    `json:"sessions"`
	Events    int    `json:"events"`
}

// Row is one line of a top list: a page, a source, a browser…
type Row struct {
	Value    string  `json:"value"`
	Hits     int     `json:"hits"`     // page views, or events for the events list
	Sessions int     `json:"sessions"` // visits that started there, or came that way
	Amount   float64 `json:"amount,omitempty"`
}

// Report is what the analytics page shows for an app and a period.
type Report struct {
	App      string           `json:"app"`
	From     string           `json:"from"`
	To       string           `json:"to"`
	Totals   Totals           `json:"totals"`
	Previous Totals           `json:"previous"` // the period of the same length just before
	Days     []Day            `json:"days"`
	Lists    map[string][]Row `json:"lists"`
	Current  int              `json:"current"` // visitors in the last five minutes
	Users    UserCounts       `json:"users"`
	// Titles names the notifications in the conversion list.
	Titles map[string]string `json:"titles,omitempty"`
}

// Conversion counts the events credited to one notification.
type Conversion struct {
	Name   string  `json:"name"`
	Count  int     `json:"count"`
	Amount float64 `json:"amount"`
}

// Conversions returns the events credited to a notification, most first.
func (s *Store) Conversions(ctx context.Context, notification string) ([]Conversion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, count, amount FROM conversions WHERE notification = ? ORDER BY count DESC, name`, notification)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Conversion{}
	for rows.Next() {
		var c Conversion
		if err := rows.Scan(&c.Name, &c.Count, &c.Amount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// VariantConversions returns the events credited to each content of an A/B
// test, by variant (0 is the notification's own content).
func (s *Store) VariantConversions(ctx context.Context, notification string) (map[int][]Conversion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT variant, name, count, amount FROM variant_conversions WHERE notification = ? ORDER BY count DESC, name`, notification)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int][]Conversion{}
	for rows.Next() {
		var v int
		var c Conversion
		if err := rows.Scan(&v, &c.Name, &c.Count, &c.Amount); err != nil {
			return nil, err
		}
		out[v] = append(out[v], c)
	}
	return out, rows.Err()
}

// UserCounts counts known (signed-in) users.
type UserCounts struct {
	Active int `json:"active"` // seen in the period
	New    int `json:"new"`    // first seen in the period
	Total  int `json:"total"`
}

// Dimensions of the top lists, and what they are ordered by.
var Dimensions = []string{"page", "entry", "source", "medium", "campaign", "device", "browser", "os", "country", "event", "conversion"}

// Report sums the days from..to (UTC, inclusive) of app.
func (s *Store) Report(ctx context.Context, app string, from, to time.Time, limit int) (Report, error) {
	from, to = from.UTC().Truncate(24*time.Hour), to.UTC().Truncate(24*time.Hour)
	r := Report{App: app, From: dayOf(from), To: dayOf(to), Lists: map[string][]Row{}}
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	var err error
	if r.Totals, r.Days, err = s.totals(ctx, app, from, to, true); err != nil {
		return r, err
	}
	span := to.Sub(from) + 24*time.Hour
	if r.Previous, _, err = s.totals(ctx, app, from.Add(-span), from.Add(-24*time.Hour), false); err != nil {
		return r, err
	}
	for _, dim := range Dimensions {
		order := "sessions"
		if dim == "page" || dim == "event" || dim == "conversion" {
			order = "hits"
		}
		rows, err := s.db.QueryContext(ctx, `
SELECT value, SUM(hits), SUM(sessions), SUM(amount) FROM daily_dim
WHERE app_id = ? AND dim = ? AND day >= ? AND day <= ?
GROUP BY value ORDER BY SUM(`+order+`) DESC, value LIMIT ?`, app, dim, r.From, r.To, limit)
		if err != nil {
			return r, err
		}
		list := []Row{}
		for rows.Next() {
			var row Row
			if err := rows.Scan(&row.Value, &row.Hits, &row.Sessions, &row.Amount); err != nil {
				rows.Close()
				return r, err
			}
			list = append(list, row)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return r, err
		}
		r.Lists[dim] = list
	}
	fromMS, toMS := ms(from), ms(to.Add(24*time.Hour))
	err = s.db.QueryRowContext(ctx, `
SELECT (SELECT COUNT(*) FROM users INDEXED BY users_last WHERE app_id = ?1 AND last_seen >= ?2),
       (SELECT COUNT(*) FROM users INDEXED BY users_first WHERE app_id = ?1 AND first_seen >= ?2 AND first_seen < ?3),
       (SELECT COUNT(*) FROM users WHERE app_id = ?1)`, app, fromMS, toMS).Scan(&r.Users.Active, &r.Users.New, &r.Users.Total)
	return r, err
}

func (s *Store) totals(ctx context.Context, app string, from, to time.Time, withDays bool) (Totals, []Day, error) {
	var t Totals
	rows, err := s.db.QueryContext(ctx, `
SELECT day, pageviews, sessions, bounces, events, visitors FROM daily
WHERE app_id = ? AND day >= ? AND day <= ? ORDER BY day`, app, dayOf(from), dayOf(to))
	if err != nil {
		return t, nil, err
	}
	defer rows.Close()
	byDay := map[string]Day{}
	all := &HLL{}
	bounces := 0
	for rows.Next() {
		var d Day
		var b int
		var blob []byte
		if err := rows.Scan(&d.Day, &d.Pageviews, &d.Sessions, &b, &d.Events, &blob); err != nil {
			return t, nil, err
		}
		if h, err := UnmarshalHLL(blob); err == nil {
			d.Visitors = h.Count()
			all.Merge(h)
		}
		t.Pageviews += d.Pageviews
		t.Sessions += d.Sessions
		t.Events += d.Events
		bounces += b
		byDay[d.Day] = d
	}
	if err := rows.Err(); err != nil {
		return t, nil, err
	}
	t.Visitors = all.Count()
	if t.Sessions > 0 {
		t.BounceRate = round2(float64(bounces) / float64(t.Sessions))
		t.PagesPerSession = round2(float64(t.Pageviews) / float64(t.Sessions))
	}
	if !withDays {
		return t, nil, nil
	}
	var days []Day
	for d := from.UTC().Truncate(24 * time.Hour); !d.After(to); d = d.Add(24 * time.Hour) {
		day := byDay[dayOf(d)]
		day.Day = dayOf(d)
		days = append(days, day)
	}
	return t, days, nil
}

func round2(f float64) float64 { return float64(int(f*100+0.5)) / 100 }

// PurgeResult counts what a cleanup removed.
type PurgeResult struct{ Hits int64 }

// Purge deletes hits from before cutoff in small batches, daily counters
// older than two years, and old visitor-hash secrets.
func (s *Store) Purge(ctx context.Context, cutoff time.Time) (PurgeResult, error) {
	var out PurgeResult
	if !cutoff.IsZero() {
		for {
			res, err := s.db.ExecContext(ctx, `DELETE FROM hits WHERE id IN (SELECT id FROM hits INDEXED BY hits_ts WHERE ts < ? LIMIT 500)`, ms(cutoff))
			if err != nil {
				return out, err
			}
			n, _ := res.RowsAffected()
			out.Hits += n
			if n < 500 || ctx.Err() != nil {
				break
			}
		}
	}
	old := dayOf(s.Now().AddDate(-2, 0, 0))
	if _, err := s.db.ExecContext(ctx, `DELETE FROM daily_dim WHERE day < ?`, old); err != nil {
		return out, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM daily WHERE day < ?`, old); err != nil {
		return out, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE last_seen < ?`, ms(s.Now().AddDate(-2, 0, 0))); err != nil {
		return out, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM variant_conversions WHERE last_at < ?`, ms(s.Now().AddDate(-2, 0, 0))); err != nil {
		return out, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM conversions WHERE last_at < ?`, ms(s.Now().AddDate(-2, 0, 0))); err != nil {
		return out, err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM salts WHERE day < ?`, dayOf(s.Now().Add(-24*time.Hour)))
	return out, err
}

// DeleteApp removes everything recorded for an app.
func (s *Store) DeleteApp(ctx context.Context, app string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range []string{"hits", "daily", "daily_dim", "users", "conversions", "variant_conversions", "props"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+t+` WHERE app_id = ?`, app); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteUser removes a known user's hits and profile, for example when the
// account is deleted. Counters keep their numbers.
func (s *Store) DeleteUser(ctx context.Context, app, user string) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := subtractUser(ctx, tx, app, user); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM hits WHERE app_id = ? AND user_id = ?`, app, user)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE app_id = ? AND user_id = ?`, app, user); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM props WHERE app_id = ? AND user_id = ?`, app, user); err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

// subtractUser takes a user's page views and events out of the daily
// totals, counted the way the collector added them: page views, events,
// visits, bounces, pages, entry pages, sources, campaigns, devices,
// browsers, systems, countries, event counts and amounts, and the
// conversions credited to notifications. A user's visits are theirs alone
// (they are kept per visitor, and a signed-in user is counted by ID).
// What cannot be told apart stays: the daily count of unique visitors is a
// sketch that cannot forget one visitor, conversions per A/B content do
// not record the content, and days whose raw hits were already deleted
// (NC_ANALYTICS_DAYS) are anonymous totals.
func subtractUser(ctx context.Context, tx *sql.Tx, app, user string) error {
	rows, err := tx.QueryContext(ctx, `SELECT ts, kind, name, session, path, source, medium, campaign, device, browser, os, country,
  COALESCE(value, 0), notification FROM hits WHERE app_id = ? AND user_id = ? ORDER BY ts, id`, app, user)
	if err != nil {
		return err
	}
	type visit struct {
		day   string
		pages int
	}
	type convKey struct{ notification, name string }
	days := map[string]*dayAgg{}
	dims := map[dimKey]*dimAgg{}
	convs := map[convKey]*convAgg{}
	visits := map[int64]*visit{}
	addDim := func(dim, day, value string, hits, sessions int, amount float64) {
		k := dimKey{app, dim, day, value}
		a := dims[k]
		if a == nil {
			a = &dimAgg{}
			dims[k] = a
		}
		a.hits += hits
		a.sessions += sessions
		a.amount += amount
	}
	for rows.Next() {
		var ts, session int64
		var kind int
		var name, path, source, medium, campaign, device, browser, os, country, notification string
		var value float64
		if err := rows.Scan(&ts, &kind, &name, &session, &path, &source, &medium, &campaign, &device, &browser, &os, &country,
			&value, &notification); err != nil {
			rows.Close()
			return err
		}
		day := dayOf(time.UnixMilli(ts))
		d := days[day]
		if d == nil {
			d = &dayAgg{}
			days[day] = d
		}
		if kind == 1 {
			d.events++
			addDim("event", day, name, 1, 0, value)
			if notification != "" {
				addDim("conversion", day, notification, 1, 0, value)
				ck := convKey{notification, name}
				if convs[ck] == nil {
					convs[ck] = &convAgg{}
				}
				convs[ck].count++
				convs[ck].amount += value
			}
			continue
		}
		// A visit starts with its first page view; a second one makes it
		// no longer a bounce.
		ns := 0
		if session != 0 {
			v := visits[session]
			if v == nil {
				v = &visit{day: day}
				visits[session] = v
				ns = 1
				d.sessions++
				d.bounces++
				addDim("entry", day, path, 0, 1, 0)
			}
			if v.pages++; v.pages == 2 {
				days[v.day].bounces--
			}
		}
		d.pageviews++
		addDim("page", day, path, 1, 0, 0)
		addDim("source", day, source, 1, ns, 0)
		if medium != "" {
			addDim("medium", day, medium, 1, ns, 0)
		}
		if campaign != "" {
			addDim("campaign", day, campaign, 1, ns, 0)
		}
		addDim("device", day, device, 1, ns, 0)
		addDim("browser", day, browser, 1, ns, 0)
		addDim("os", day, os, 1, ns, 0)
		addDim("country", day, country, 1, ns, 0)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for day, d := range days {
		if _, err := tx.ExecContext(ctx, `UPDATE daily SET pageviews = MAX(0, pageviews - ?), sessions = MAX(0, sessions - ?),
  bounces = MAX(0, bounces - ?), events = MAX(0, events - ?) WHERE app_id = ? AND day = ?`,
			d.pageviews, d.sessions, d.bounces, d.events, app, day); err != nil {
			return err
		}
	}
	for k, a := range dims {
		if _, err := tx.ExecContext(ctx, `UPDATE daily_dim SET hits = MAX(0, hits - ?), sessions = MAX(0, sessions - ?), amount = amount - ?
WHERE app_id = ? AND dim = ? AND day = ? AND value = ?`, a.hits, a.sessions, a.amount, k.app, k.dim, k.day, k.value); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM daily_dim WHERE app_id = ? AND dim = ? AND day = ? AND value = ?
  AND hits = 0 AND sessions = 0 AND ABS(amount) < 1e-9`, k.app, k.dim, k.day, k.value); err != nil {
			return err
		}
	}
	for k, c := range convs {
		if _, err := tx.ExecContext(ctx, `UPDATE conversions SET count = MAX(0, count - ?), amount = amount - ? WHERE notification = ? AND name = ? AND app_id = ?`,
			c.count, c.amount, k.notification, k.name, app); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM conversions WHERE notification = ? AND name = ? AND app_id = ? AND count = 0`,
			k.notification, k.name, app); err != nil {
			return err
		}
	}
	return nil
}
