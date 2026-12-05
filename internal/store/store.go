// Package store keeps everything in one SQLite database.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // pure Go SQLite driver
)

// Errors returned by the store.
var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("already exists")
)

// Store wraps the database.
type Store struct {
	db  *sql.DB
	Now func() time.Time
}

// Open opens or creates the database at path and migrates it.
func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create data directory: %w", err)
		}
	}
	if err := private(path); err != nil {
		return nil, err
	}
	q := url.Values{}
	// WAL lets reads go on while one connection writes; NORMAL sync is safe
	// with WAL. Each connection keeps up to 16 MB of pages, and the file is
	// memory-mapped so connections share what the OS caches.
	for _, p := range []string{"busy_timeout(10000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(NORMAL)",
		"cache_size(-16000)", "temp_store(MEMORY)", "mmap_size(268435456)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(8)
	db.SetConnMaxIdleTime(5 * time.Minute)
	s := &Store{db: db, Now: time.Now}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	_ = s.Optimize(context.Background())
	return s, nil
}

// private makes the database readable by its owner only: it holds the
// secrets of every app, the Firebase keys and the bot token. SQLite gives
// the -wal and -shm files the mode of the main file.
func private(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	f.Close()
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		if st, err := os.Stat(p); err == nil && st.Mode().Perm()&0o077 != 0 {
			if err := os.Chmod(p, 0o600); err != nil {
				return fmt.Errorf("restrict database permissions: %w", err)
			}
		}
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error {
	var one int
	return s.db.QueryRowContext(ctx, "SELECT 1").Scan(&one)
}

// schemaID marks databases made with this schema series, in SQLite's
// application_id. Databases from development builds before it carry 0.
const schemaID = 0x4E430201 // "NC" 2.1

// migrations holds the schema. Add changes as new entries at the end; the
// database records how many it has applied.
var migrations = []string{
	// 1: the schema
	`
CREATE TABLE meta (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
) WITHOUT ROWID;

CREATE TABLE apps (
  id                TEXT PRIMARY KEY,
  name              TEXT NOT NULL,
  public_key        TEXT NOT NULL UNIQUE,
  secret_hash       TEXT NOT NULL UNIQUE,
  secret_hint       TEXT NOT NULL,
  signing_secret    TEXT NOT NULL,
  require_signature INTEGER NOT NULL DEFAULT 0,
  fcm_credentials   TEXT NOT NULL DEFAULT '',
  allowed_origins   TEXT NOT NULL DEFAULT '[]',
  created_at        INTEGER NOT NULL,
  updated_at        INTEGER NOT NULL
);

CREATE TABLE notifications (
  id              TEXT PRIMARY KEY,
  app_id          TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
  display         TEXT NOT NULL,
  level           TEXT NOT NULL,
  title           TEXT NOT NULL,
  body            TEXT NOT NULL,
  format          TEXT NOT NULL,
  translations    TEXT NOT NULL,
  image_url       TEXT NOT NULL,
  url             TEXT NOT NULL DEFAULT '',
  actions         TEXT NOT NULL,
  data            TEXT NOT NULL,
  priority        INTEGER NOT NULL,
  dismissible     INTEGER NOT NULL,
  inbox           INTEGER NOT NULL,
  user_count      INTEGER NOT NULL,
  platforms       TEXT NOT NULL,
  locales         TEXT NOT NULL,
  tags            TEXT NOT NULL,
  min_version     TEXT NOT NULL,
  max_version     TEXT NOT NULL,
  starts_at       INTEGER NOT NULL,
  ends_at         INTEGER,
  draft           INTEGER NOT NULL,
  archived_at     INTEGER,
  push            INTEGER NOT NULL DEFAULT 0,
  pushed_at       INTEGER,
  push_sent       INTEGER NOT NULL DEFAULT 0,
  push_failed     INTEGER NOT NULL DEFAULT 0,
  push_opened     INTEGER NOT NULL DEFAULT 0,
  idempotency_key TEXT,
  created_at      INTEGER NOT NULL,
  updated_at      INTEGER NOT NULL
);
-- Live notifications per app (counts, lists).
CREATE INDEX idx_notifications_live      ON notifications(app_id, starts_at) WHERE draft = 0 AND archived_at IS NULL;
-- Notifications for everyone: the shared part of every inbox. Notifications
-- for specific users are found through notification_users instead, so an
-- inbox does not slow down as personal notifications pile up.
CREATE INDEX idx_notifications_broadcast ON notifications(app_id, starts_at) WHERE draft = 0 AND archived_at IS NULL AND user_count = 0;
-- Notifications starting or ending now (schedule watcher).
CREATE INDEX idx_notifications_starts    ON notifications(starts_at) WHERE draft = 0 AND archived_at IS NULL;
CREATE INDEX idx_notifications_ends      ON notifications(ends_at) WHERE ends_at IS NOT NULL;
-- Retention.
CREATE INDEX idx_notifications_archived  ON notifications(archived_at) WHERE archived_at IS NOT NULL;
CREATE INDEX idx_notifications_personal  ON notifications(starts_at) WHERE user_count > 0;
CREATE INDEX idx_notifications_created   ON notifications(created_at, id);
CREATE INDEX idx_notifications_app       ON notifications(app_id, created_at, id);
-- Waiting to be pushed, and not yet looked at for webhooks.
CREATE INDEX idx_notifications_push      ON notifications(starts_at) WHERE push = 1 AND pushed_at IS NULL;
CREATE INDEX idx_notifications_unpushed  ON notifications(app_id, starts_at) WHERE pushed_at IS NULL;
CREATE UNIQUE INDEX idx_notifications_idem ON notifications(app_id, idempotency_key) WHERE idempotency_key IS NOT NULL;

CREATE TABLE notification_users (
  notification_id TEXT NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
  user_id         TEXT NOT NULL,
  PRIMARY KEY (notification_id, user_id)
) WITHOUT ROWID;
CREATE INDEX idx_notification_users_user ON notification_users(user_id);

CREATE TABLE user_states (
  notification_id TEXT NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
  user_id         TEXT NOT NULL,
  app_id          TEXT NOT NULL,
  seen_at         INTEGER,
  read_at         INTEGER,
  clicked_at      INTEGER,
  dismissed_at    INTEGER,
  PRIMARY KEY (notification_id, user_id)
) WITHOUT ROWID;
CREATE INDEX idx_user_states_app ON user_states(app_id);

CREATE TABLE sessions (
  token_hash TEXT PRIMARY KEY,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  user_agent TEXT NOT NULL
) WITHOUT ROWID;

CREATE TABLE api_keys (
  id           TEXT PRIMARY KEY,
  app_id       TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
  name         TEXT NOT NULL,
  hash         TEXT NOT NULL UNIQUE,
  hint         TEXT NOT NULL,
  scopes       TEXT NOT NULL,
  created_at   INTEGER NOT NULL,
  expires_at   INTEGER,
  last_used_at INTEGER,
  revoked_at   INTEGER
);
CREATE INDEX idx_api_keys_app ON api_keys(app_id);

CREATE TABLE push_subscriptions (
  id                TEXT PRIMARY KEY,
  app_id            TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
  kind              TEXT NOT NULL,
  address           TEXT NOT NULL,
  keys              TEXT NOT NULL DEFAULT '',
  user_id           TEXT NOT NULL DEFAULT '',
  owner             INTEGER NOT NULL DEFAULT 0,
  platform          TEXT NOT NULL DEFAULT '',
  locale            TEXT NOT NULL DEFAULT '',
  version           TEXT NOT NULL DEFAULT '',
  tags              TEXT NOT NULL DEFAULT '[]',
  label             TEXT NOT NULL DEFAULT '',
  all_notifications INTEGER NOT NULL DEFAULT 0,
  created_at        INTEGER NOT NULL,
  updated_at        INTEGER NOT NULL,
  last_success_at   INTEGER,
  failures          INTEGER NOT NULL DEFAULT 0,
  last_error        TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX idx_push_subs_address ON push_subscriptions(app_id, kind, address);
CREATE INDEX idx_push_subs_user ON push_subscriptions(app_id, user_id);
-- Webhooks that take every notification (checked every few seconds).
CREATE INDEX idx_push_subs_all ON push_subscriptions(app_id) WHERE kind = 'webhook' AND all_notifications = 1;

-- One row per push message to one device, chat or webhook.
CREATE TABLE push_deliveries (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  notification_id TEXT NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
  app_id          TEXT NOT NULL,
  subscription_id TEXT NOT NULL,
  kind            TEXT NOT NULL,
  user_id         TEXT NOT NULL DEFAULT '',
  owner           INTEGER NOT NULL DEFAULT 0,
  label           TEXT NOT NULL DEFAULT '',
  platform        TEXT NOT NULL DEFAULT '',
  status          TEXT NOT NULL DEFAULT 'pending',
  attempts        INTEGER NOT NULL DEFAULT 0,
  next_at         INTEGER,
  error           TEXT NOT NULL DEFAULT '',
  created_at      INTEGER NOT NULL,
  delivered_at    INTEGER,
  opened_at       INTEGER
);
CREATE UNIQUE INDEX idx_push_deliveries_unique       ON push_deliveries(notification_id, subscription_id);
CREATE INDEX idx_push_deliveries_notification ON push_deliveries(notification_id, id);
CREATE INDEX idx_push_deliveries_due          ON push_deliveries(kind, next_at) WHERE status = 'pending';
CREATE INDEX idx_push_deliveries_app          ON push_deliveries(app_id) WHERE status = 'pending';
CREATE INDEX idx_push_deliveries_created      ON push_deliveries(created_at) WHERE status <> 'pending';

CREATE TABLE telegram_links (
  code       TEXT PRIMARY KEY,
  app_id     TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
  user_id    TEXT NOT NULL,
  locale     TEXT NOT NULL DEFAULT '',
  expires_at INTEGER NOT NULL
) WITHOUT ROWID;
`,
	// 2: display settings per notification, and defaults per app
	`
ALTER TABLE notifications ADD COLUMN appearance TEXT NOT NULL DEFAULT '{}';
ALTER TABLE apps ADD COLUMN appearance TEXT NOT NULL DEFAULT '{}';
`,
}

// ErrOldSchema means the database was made by a development build whose
// schema this one cannot read.
var ErrOldSchema = errors.New("this database was made by an earlier development build of NotifyCenter; " +
	"move it away (it is a single file) and start again with an empty data directory")

func (s *Store) migrate(ctx context.Context) error {
	var current, appID int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if err := s.db.QueryRowContext(ctx, "PRAGMA application_id").Scan(&appID); err != nil {
		return fmt.Errorf("read schema id: %w", err)
	}
	if current > 0 && appID != schemaID {
		return ErrOldSchema
	}
	if current > len(migrations) {
		return fmt.Errorf("database schema version %d is newer than this build supports (%d); upgrade NotifyCenter", current, len(migrations))
	}
	for v := current; v < len(migrations); v++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migrations[v]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", v+1, err)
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

// Optimize keeps the query planner's statistics up to date. It is cheap
// and meant to run now and then, e.g. hourly.
func (s *Store) Optimize(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "PRAGMA optimize")
	return err
}

// GetMeta reads a setting. It returns "" when the key is unset.
func (s *Store) GetMeta(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetMeta stores a setting.
func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
	return err
}

func ms(t time.Time) int64 { return t.UnixMilli() }

func fromMS(v int64) time.Time { return time.UnixMilli(v).UTC() }

func nullMS(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixMilli()
}

func fromNullMS(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := fromMS(v.Int64)
	return &t
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
