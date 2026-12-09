// Package analytics counts page views, visits and events of websites and
// apps, without cookies. Raw hits are kept for a while; daily counters are
// kept for good.
package analytics

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"hash/fnv"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // pure Go SQLite driver
)

// Store is the analytics database. It lives in its own file, so heavy
// page-view traffic never waits on the notification database.
type Store struct {
	db  *sql.DB
	Now func() time.Time
}

const schemaID = 0x4E430301 // "NC" analytics 1

var migrations = []string{`
-- Every page view and event, kept for NC_ANALYTICS_DAYS.
CREATE TABLE hits (
  id           INTEGER PRIMARY KEY,
  app_id       TEXT NOT NULL,
  ts           INTEGER NOT NULL,
  kind         INTEGER NOT NULL,            -- 0 page view, 1 event
  name         TEXT NOT NULL DEFAULT '',    -- event name
  visitor      TEXT NOT NULL,               -- daily hash, or the user ID
  user_id      TEXT NOT NULL DEFAULT '',    -- known users only
  session      INTEGER NOT NULL,
  path         TEXT NOT NULL DEFAULT '',
  source       TEXT NOT NULL DEFAULT '',
  medium       TEXT NOT NULL DEFAULT '',
  campaign     TEXT NOT NULL DEFAULT '',
  device       TEXT NOT NULL DEFAULT '',
  browser      TEXT NOT NULL DEFAULT '',
  os           TEXT NOT NULL DEFAULT '',
  country      TEXT NOT NULL DEFAULT '',
  props        TEXT NOT NULL DEFAULT '',
  value        REAL,
  notification TEXT NOT NULL DEFAULT ''     -- the notification a conversion is credited to
);
CREATE INDEX hits_app_ts ON hits(app_id, ts);
CREATE INDEX hits_ts ON hits(ts);
CREATE INDEX hits_user ON hits(app_id, user_id, ts) WHERE user_id <> '';
CREATE INDEX hits_event ON hits(app_id, name, ts) WHERE kind = 1;
CREATE INDEX hits_page_user ON hits(app_id, path, ts) WHERE kind = 0 AND user_id <> '';
CREATE INDEX hits_notification ON hits(notification) WHERE notification <> '';

-- Totals per app and day. visitors is a HyperLogLog sketch.
CREATE TABLE daily (
  app_id    TEXT NOT NULL,
  day       TEXT NOT NULL,
  pageviews INTEGER NOT NULL DEFAULT 0,
  sessions  INTEGER NOT NULL DEFAULT 0,
  bounces   INTEGER NOT NULL DEFAULT 0,
  events    INTEGER NOT NULL DEFAULT 0,
  visitors  BLOB,
  PRIMARY KEY (app_id, day)
) WITHOUT ROWID;

-- Counts per app, dimension, day and value: pages, entry pages, sources,
-- campaigns, devices, browsers, systems, countries and events.
CREATE TABLE daily_dim (
  app_id   TEXT NOT NULL,
  dim      TEXT NOT NULL,
  day      TEXT NOT NULL,
  value    TEXT NOT NULL,
  hits     INTEGER NOT NULL DEFAULT 0,
  sessions INTEGER NOT NULL DEFAULT 0,
  amount   REAL NOT NULL DEFAULT 0,
  PRIMARY KEY (app_id, dim, day, value)
) WITHOUT ROWID;

-- Known users: when they came first and last.
CREATE TABLE users (
  app_id     TEXT NOT NULL,
  user_id    TEXT NOT NULL,
  first_seen INTEGER NOT NULL,
  last_seen  INTEGER NOT NULL,
  sessions   INTEGER NOT NULL DEFAULT 0,
  pageviews  INTEGER NOT NULL DEFAULT 0,
  events     INTEGER NOT NULL DEFAULT 0,
  platform   TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (app_id, user_id)
) WITHOUT ROWID;
CREATE INDEX users_last ON users(app_id, last_seen);
CREATE INDEX users_first ON users(app_id, first_seen);

-- Daily secrets for the visitor hash. Old ones are deleted, so a hash can
-- never be traced back to an address.
CREATE TABLE salts (
  day  TEXT PRIMARY KEY,
  salt BLOB NOT NULL
) WITHOUT ROWID;
`, `
-- Events credited to the notification the user clicked before them.
CREATE TABLE conversions (
  app_id       TEXT NOT NULL,
  notification TEXT NOT NULL,
  name         TEXT NOT NULL,
  count        INTEGER NOT NULL DEFAULT 0,
  amount       REAL NOT NULL DEFAULT 0,
  last_at      INTEGER NOT NULL,
  PRIMARY KEY (notification, name)
) WITHOUT ROWID;
CREATE INDEX conversions_app ON conversions(app_id);
`, `
-- The same, per content of an A/B test (variant 0 is the notification's own).
CREATE TABLE variant_conversions (
  app_id       TEXT NOT NULL,
  notification TEXT NOT NULL,
  variant      INTEGER NOT NULL,
  name         TEXT NOT NULL,
  count        INTEGER NOT NULL DEFAULT 0,
  amount       REAL NOT NULL DEFAULT 0,
  last_at      INTEGER NOT NULL,
  PRIMARY KEY (notification, variant, name)
) WITHOUT ROWID;
CREATE INDEX variant_conversions_app ON variant_conversions(app_id);
`, `
-- What you tell about your users: name, plan and so on. Notifications use
-- them in {{placeholders}} and segments filter by them.
CREATE TABLE props (
  app_id     TEXT NOT NULL,
  user_id    TEXT NOT NULL,
  key        TEXT NOT NULL,
  value      TEXT NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (app_id, user_id, key)
) WITHOUT ROWID;
CREATE INDEX props_value ON props(app_id, key, value);
`, `
-- What a property was given as: '' text, 'number' or 'boolean'.
ALTER TABLE props ADD COLUMN kind TEXT NOT NULL DEFAULT '';
`}

// Open opens or creates the analytics database at path.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	if f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600); err == nil {
		f.Close()
	}
	q := url.Values{}
	for _, p := range []string{"busy_timeout(10000)", "journal_mode(WAL)", "synchronous(NORMAL)",
		"cache_size(-16000)", "temp_store(MEMORY)", "mmap_size(268435456)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	s := &Store{db: db, Now: time.Now}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Snapshot writes a consistent copy of the database to path, which must
// not exist yet.
func (s *Store) Snapshot(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

func (s *Store) migrate(ctx context.Context) error {
	var current, appID int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return err
	}
	if err := s.db.QueryRowContext(ctx, "PRAGMA application_id").Scan(&appID); err != nil {
		return err
	}
	if current > 0 && appID != schemaID {
		return errors.New("analytics.db belongs to something else; move it away")
	}
	if current > len(migrations) {
		return fmt.Errorf("analytics schema version %d is newer than this build supports", current)
	}
	for v := current; v < len(migrations); v++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migrations[v]); err != nil {
			tx.Rollback()
			return fmt.Errorf("analytics migration %d: %w", v+1, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d; PRAGMA application_id = %d", v+1, schemaID)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func ms(t time.Time) int64                 { return t.UnixMilli() }
func dayOf(t time.Time) string             { return t.UTC().Format("2006-01-02") }
func parseDay(d string) (time.Time, error) { return time.Parse("2006-01-02", d) }

// hash64 is a stable 64-bit hash with well mixed bits, for the sketches.
func hash64(s string) uint64 {
	f := fnv.New64a()
	f.Write([]byte(s))
	x := f.Sum64()
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}
