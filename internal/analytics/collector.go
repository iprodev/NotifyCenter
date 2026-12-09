package analytics

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// Kinds of hits.
const (
	KindPageview = "pageview"
	KindEvent    = "event"
)

// SessionTimeout ends a visit after this long without a hit.
const SessionTimeout = 30 * time.Minute

// Input is one page view or event as a client reports it, with what the
// server knows about the request.
type Input struct {
	App      string
	Kind     string // pageview or event
	Name     string // event name
	URL      string // the page; only its path and UTM parameters are kept
	Referrer string
	Props    json.RawMessage
	Value    *float64
	// Visitor counts unique visitors: a known user's ID, or a hash that
	// changes every day. User is set only for known users.
	Visitor string
	User    string
	Agent   Agent
	Country string
	// Notification is the notification a conversion is credited to. Arm
	// is 0 unless it is an A/B test: then 1 is its own content, 2 the
	// first variant and so on.
	Notification string
	Arm          int
	// NoSession is for events reported by a server: they do not start or
	// extend visits.
	NoSession bool
}

// hit is an Input after enrichment, ready to store.
type hit struct {
	app, kind, name, visitor, user, path string
	source, medium, campaign             string
	device, browser, os, country, props  string
	notification                         string
	arm                                  int
	value                                *float64
	at                                   time.Time
	session                              uint64
	newSession, unbounce                 bool
}

type session struct {
	id                       uint64
	last                     time.Time
	day                      string
	pages                    int
	source, medium, campaign string
}

// Collector takes hits from requests and writes them in batches.
type Collector struct {
	store *Store
	log   *slog.Logger
	Now   func() time.Time

	mu       sync.Mutex
	buf      []hit
	sessions map[string]*session

	saltMu sync.Mutex
	salts  map[string][]byte

	sketches map[string]*HLL // flusher only

	kick      chan struct{}
	MaxBuffer int
	dropped   atomic.Int64
}

// NewCollector returns a collector that writes to st.
func NewCollector(st *Store, log *slog.Logger) *Collector {
	return &Collector{
		store: st, log: log, Now: time.Now,
		sessions: map[string]*session{}, salts: map[string][]byte{}, sketches: map[string]*HLL{},
		kick: make(chan struct{}, 1), MaxBuffer: 200000,
	}
}

// Dropped counts hits lost because the buffer was full.
func (c *Collector) Dropped() int64 { return c.dropped.Load() }

// AnonymousVisitor returns the visitor ID of someone who is not signed in:
// a hash of the app, the address and the browser with a secret that
// changes every day. It identifies nobody and cannot be linked across days.
func (c *Collector) AnonymousVisitor(ctx context.Context, app, ip, userAgent string) (string, error) {
	salt, err := c.salt(ctx, dayOf(c.Now()))
	if err != nil {
		return "", err
	}
	m := hmac.New(sha256.New, salt)
	m.Write([]byte(app + "\x00" + ip + "\x00" + userAgent))
	return "h:" + hex.EncodeToString(m.Sum(nil)[:10]), nil
}

func (c *Collector) salt(ctx context.Context, day string) ([]byte, error) {
	c.saltMu.Lock()
	defer c.saltMu.Unlock()
	if s, ok := c.salts[day]; ok {
		return s, nil
	}
	fresh := make([]byte, 32)
	rand.Read(fresh)
	if _, err := c.store.db.ExecContext(ctx, `INSERT INTO salts(day, salt) VALUES(?, ?) ON CONFLICT(day) DO NOTHING`, day, fresh); err != nil {
		return nil, err
	}
	var s []byte
	if err := c.store.db.QueryRowContext(ctx, `SELECT salt FROM salts WHERE day = ?`, day).Scan(&s); err != nil {
		return nil, err
	}
	for d := range c.salts {
		if d < day {
			delete(c.salts, d)
		}
	}
	c.salts[day] = s
	return s, nil
}

// Add takes one hit. It never blocks on the database.
func (c *Collector) Add(in Input) {
	now := c.Now()
	h := hit{
		app: in.App, kind: in.Kind, name: clip(in.Name, 80), visitor: in.Visitor, user: in.User,
		device: in.Agent.Device, browser: in.Agent.Browser, os: in.Agent.OS, country: in.Country,
		notification: in.Notification, arm: in.Arm, value: in.Value, at: now,
	}
	if len(in.Props) > 0 && string(in.Props) != "null" && string(in.Props) != "{}" {
		h.props = string(in.Props)
	}
	page, src := parsePage(in.URL, in.Referrer)
	h.path = page

	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.buf) >= c.MaxBuffer {
		c.dropped.Add(1)
		return
	}
	if !in.NoSession {
		key := in.App + "\x00" + in.Visitor
		s := c.sessions[key]
		day := dayOf(now)
		// A visit ends after half an hour without a hit, at midnight UTC,
		// and when the visitor comes back from a new source or campaign.
		fresh := s == nil || now.Sub(s.last) > SessionTimeout || s.day != day ||
			(src.external && (src.source != s.source || src.campaign != s.campaign))
		if fresh && in.Kind == KindPageview {
			var b [8]byte
			rand.Read(b[:])
			s = &session{id: binary.LittleEndian.Uint64(b[:]) >> 1, day: day, source: src.source, medium: src.medium, campaign: src.campaign}
			c.sessions[key] = s
			h.newSession = true
		}
		if s != nil && (!fresh || h.newSession) {
			s.last = now
			h.session, h.source, h.medium, h.campaign = s.id, s.source, s.medium, s.campaign
			if in.Kind == KindPageview {
				s.pages++
				h.unbounce = s.pages == 2
			}
		}
	}
	c.buf = append(c.buf, h)
	if len(c.buf) >= 1000 {
		select {
		case c.kick <- struct{}{}:
		default:
		}
	}
}

// Forget drops the visit the collector remembers for a visitor, so hits
// after a user's statistics were deleted start a new one.
func (c *Collector) Forget(app, visitor string) {
	c.mu.Lock()
	delete(c.sessions, app+"\x00"+visitor)
	c.mu.Unlock()
}

// Current counts visitors with a hit in the last five minutes.
func (c *Collector) Current(app string) int {
	since := c.Now().Add(-5 * time.Minute)
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for k, s := range c.sessions {
		if s.last.After(since) && strings.HasPrefix(k, app+"\x00") {
			n++
		}
	}
	return n
}

// Run writes hits every second until ctx ends, then writes what is left.
func (c *Collector) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	sweep := time.NewTicker(time.Minute)
	defer sweep.Stop()
	for {
		select {
		case <-ctx.Done():
			if err := c.Flush(context.Background()); err != nil {
				c.log.Warn("analytics: last write", "error", err)
			}
			return
		case <-sweep.C:
			c.sweep()
		case <-tick.C:
		case <-c.kick:
		}
		if err := c.Flush(ctx); err != nil && ctx.Err() == nil {
			c.log.Warn("analytics: write", "error", err)
		}
	}
}

func (c *Collector) sweep() {
	cutoff := c.Now().Add(-SessionTimeout)
	c.mu.Lock()
	for k, s := range c.sessions {
		if s.last.Before(cutoff) {
			delete(c.sessions, k)
		}
	}
	c.mu.Unlock()
	today := dayOf(c.Now().Add(-24 * time.Hour))
	for k := range c.sketches {
		if k[strings.IndexByte(k, 0)+1:] < today {
			delete(c.sketches, k)
		}
	}
}

type dayKey struct{ app, day string }
type dimKey struct{ app, dim, day, value string }
type dayAgg struct{ pageviews, sessions, bounces, events int }
type dimAgg struct {
	hits, sessions int
	amount         float64
}
type userKey struct{ app, user string }
type convKey struct {
	app, notification, name string
	arm                     int
}
type convAgg struct {
	count  int
	amount float64
	last   time.Time
}
type userAgg struct {
	first, last                 time.Time
	sessions, pageviews, events int
	platform                    string
}

// Flush writes the buffered hits and updates the counters in one
// transaction.
func (c *Collector) Flush(ctx context.Context) error {
	c.mu.Lock()
	batch := c.buf
	c.buf = nil
	c.mu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	days := map[dayKey]*dayAgg{}
	dims := map[dimKey]*dimAgg{}
	users := map[userKey]*userAgg{}
	convs := map[convKey]*convAgg{}
	visitors := map[dayKey][]string{}
	addDim := func(app, dim, day, value string, hits, sessions int, amount float64) {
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
	for _, h := range batch {
		day := dayOf(h.at)
		dk := dayKey{h.app, day}
		d := days[dk]
		if d == nil {
			d = &dayAgg{}
			days[dk] = d
		}
		visitors[dk] = append(visitors[dk], h.visitor)
		ns := 0
		if h.newSession {
			ns = 1
			d.sessions++
			d.bounces++
		}
		if h.unbounce {
			d.bounces--
		}
		if h.kind == KindPageview {
			d.pageviews++
			addDim(h.app, "page", day, h.path, 1, 0, 0)
			if h.newSession {
				addDim(h.app, "entry", day, h.path, 0, 1, 0)
			}
			addDim(h.app, "source", day, h.source, 1, ns, 0)
			if h.medium != "" {
				addDim(h.app, "medium", day, h.medium, 1, ns, 0)
			}
			if h.campaign != "" {
				addDim(h.app, "campaign", day, h.campaign, 1, ns, 0)
			}
			addDim(h.app, "device", day, h.device, 1, ns, 0)
			addDim(h.app, "browser", day, h.browser, 1, ns, 0)
			addDim(h.app, "os", day, h.os, 1, ns, 0)
			addDim(h.app, "country", day, h.country, 1, ns, 0)
		} else {
			d.events++
			amount := 0.0
			if h.value != nil {
				amount = *h.value
			}
			addDim(h.app, "event", day, h.name, 1, 0, amount)
			if h.notification != "" {
				addDim(h.app, "conversion", day, h.notification, 1, 0, amount)
				ck := convKey{h.app, h.notification, h.name, h.arm}
				cv := convs[ck]
				if cv == nil {
					cv = &convAgg{}
					convs[ck] = cv
				}
				cv.count++
				cv.amount += amount
				cv.last = h.at
			}
		}
		if h.user != "" {
			uk := userKey{h.app, h.user}
			u := users[uk]
			if u == nil {
				u = &userAgg{first: h.at}
				users[uk] = u
			}
			u.last = h.at
			u.sessions += ns
			if h.kind == KindPageview {
				u.pageviews++
				u.platform = h.os
			} else {
				u.events++
			}
		}
	}

	tx, err := c.store.db.BeginTx(ctx, nil)
	if err != nil {
		c.requeue(batch)
		return err
	}
	defer tx.Rollback()
	if err := c.write(ctx, tx, batch, days, dims, users, convs, visitors); err != nil {
		c.requeue(batch)
		return err
	}
	if err := tx.Commit(); err != nil {
		c.requeue(batch)
		return err
	}
	return nil
}

// requeue puts a batch back after a failed write, so a busy moment loses
// nothing. Sketches may have counted its visitors already; that is fine.
func (c *Collector) requeue(batch []hit) {
	c.mu.Lock()
	if len(c.buf)+len(batch) <= c.MaxBuffer {
		c.buf = append(batch, c.buf...)
	} else {
		c.dropped.Add(int64(len(batch)))
	}
	c.mu.Unlock()
}

func (c *Collector) write(ctx context.Context, tx *sql.Tx, batch []hit, days map[dayKey]*dayAgg, dims map[dimKey]*dimAgg,
	users map[userKey]*userAgg, convs map[convKey]*convAgg, visitors map[dayKey][]string) error {
	ins, err := tx.PrepareContext(ctx, `INSERT INTO hits(app_id, ts, kind, name, visitor, user_id, session, path, source, medium, campaign,
  device, browser, os, country, props, value, notification) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer ins.Close()
	for _, h := range batch {
		kind := 0
		if h.kind == KindEvent {
			kind = 1
		}
		if _, err := ins.ExecContext(ctx, h.app, ms(h.at), kind, h.name, h.visitor, h.user, int64(h.session), h.path, h.source, h.medium,
			h.campaign, h.device, h.browser, h.os, h.country, h.props, h.value, h.notification); err != nil {
			return err
		}
	}

	for k, d := range days {
		sk := k.app + "\x00" + k.day
		sketch := c.sketches[sk]
		if sketch == nil {
			var blob []byte
			err := tx.QueryRowContext(ctx, `SELECT visitors FROM daily WHERE app_id = ? AND day = ?`, k.app, k.day).Scan(&blob)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if sketch, err = UnmarshalHLL(blob); err != nil {
				sketch = &HLL{}
			}
			c.sketches[sk] = sketch
		}
		for _, v := range visitors[k] {
			sketch.Add(hash64(v))
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO daily(app_id, day, pageviews, sessions, bounces, events, visitors) VALUES(?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(app_id, day) DO UPDATE SET pageviews = pageviews + excluded.pageviews, sessions = sessions + excluded.sessions,
  bounces = bounces + excluded.bounces, events = events + excluded.events, visitors = excluded.visitors`,
			k.app, k.day, d.pageviews, d.sessions, d.bounces, d.events, sketch.MarshalBinary()); err != nil {
			return err
		}
	}

	dimStmt, err := tx.PrepareContext(ctx, `
INSERT INTO daily_dim(app_id, dim, day, value, hits, sessions, amount) VALUES(?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(app_id, dim, day, value) DO UPDATE SET hits = hits + excluded.hits, sessions = sessions + excluded.sessions,
  amount = amount + excluded.amount`)
	if err != nil {
		return err
	}
	defer dimStmt.Close()
	for k, a := range dims {
		if _, err := dimStmt.ExecContext(ctx, k.app, k.dim, k.day, k.value, a.hits, a.sessions, a.amount); err != nil {
			return err
		}
	}

	userStmt, err := tx.PrepareContext(ctx, `
INSERT INTO users(app_id, user_id, first_seen, last_seen, sessions, pageviews, events, platform) VALUES(?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(app_id, user_id) DO UPDATE SET last_seen = MAX(last_seen, excluded.last_seen), sessions = sessions + excluded.sessions,
  pageviews = pageviews + excluded.pageviews, events = events + excluded.events,
  platform = CASE WHEN excluded.platform <> '' THEN excluded.platform ELSE platform END`)
	if err != nil {
		return err
	}
	defer userStmt.Close()
	for k, u := range users {
		if _, err := userStmt.ExecContext(ctx, k.app, k.user, ms(u.first), ms(u.last), u.sessions, u.pageviews, u.events, u.platform); err != nil {
			return err
		}
	}
	for k, cv := range convs {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO conversions(app_id, notification, name, count, amount, last_at) VALUES(?, ?, ?, ?, ?, ?)
ON CONFLICT(notification, name) DO UPDATE SET count = count + excluded.count, amount = amount + excluded.amount,
  last_at = MAX(last_at, excluded.last_at)`, k.app, k.notification, k.name, cv.count, cv.amount, ms(cv.last)); err != nil {
			return err
		}
		if k.arm > 0 {
			if _, err := tx.ExecContext(ctx, `
INSERT INTO variant_conversions(app_id, notification, variant, name, count, amount, last_at) VALUES(?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(notification, variant, name) DO UPDATE SET count = count + excluded.count, amount = amount + excluded.amount,
  last_at = MAX(last_at, excluded.last_at)`, k.app, k.notification, k.arm-1, k.name, cv.count, cv.amount, ms(cv.last)); err != nil {
				return err
			}
		}
	}
	return nil
}

type source struct {
	source, medium, campaign string
	external                 bool
}

// PagePath returns the path a page URL is counted under.
func PagePath(raw string) string {
	p, _ := parsePage(raw, "")
	return p
}

// parsePage returns the path of a page URL, and where the visitor came
// from: UTM parameters first, then the referrer's host when it is another
// site.
func parsePage(raw, referrer string) (string, source) {
	var src source
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "/", src
	}
	path := u.EscapedPath()
	if p, err := url.PathUnescape(path); err == nil {
		path = p
	}
	if path == "" {
		path = "/"
	}
	if len(path) > 1 {
		path = strings.TrimRight(path, "/")
	}
	path = clip(path, 300)
	q := u.Query()
	src.source = clip(strings.ToLower(strings.TrimSpace(q.Get("utm_source"))), 100)
	src.medium = clip(strings.ToLower(strings.TrimSpace(q.Get("utm_medium"))), 100)
	src.campaign = clip(strings.TrimSpace(q.Get("utm_campaign")), 100)
	if src.source == "" {
		src.source = clip(strings.ToLower(strings.TrimSpace(q.Get("ref"))), 100)
	}
	if ru, err := url.Parse(strings.TrimSpace(referrer)); err == nil && ru.Host != "" {
		host := strings.TrimPrefix(strings.ToLower(ru.Hostname()), "www.")
		if host != strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") {
			if src.source == "" {
				src.source = host
			}
			if src.medium == "" {
				src.medium = "referral"
			}
		}
	}
	src.external = src.source != "" || src.campaign != ""
	return path, src
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
