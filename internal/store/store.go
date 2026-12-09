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
	"strings"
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
	// 2: display settings, and counters that keep the dashboard fast
	`
ALTER TABLE notifications ADD COLUMN appearance TEXT NOT NULL DEFAULT '{}';
ALTER TABLE apps ADD COLUMN appearance TEXT NOT NULL DEFAULT '{}';

-- The triggers below never use OR IGNORE or ON CONFLICT: inside a trigger
-- those give way to the conflict handling of the statement that fired it.

-- Notification counts per app, kept by triggers. Counts that depend on the
-- clock (scheduled, ended) come from small index ranges instead.
CREATE TABLE app_counts (
  app_id TEXT PRIMARY KEY REFERENCES apps(id) ON DELETE CASCADE,
  total  INTEGER NOT NULL DEFAULT 0,
  live   INTEGER NOT NULL DEFAULT 0, -- not a draft and not archived
  draft  INTEGER NOT NULL DEFAULT 0  -- drafts that are not archived
) WITHOUT ROWID;
INSERT INTO app_counts(app_id, total, live, draft)
  SELECT app_id, COUNT(*), SUM(draft = 0 AND archived_at IS NULL), SUM(draft = 1 AND archived_at IS NULL)
  FROM notifications GROUP BY app_id;
CREATE INDEX idx_notifications_ended ON notifications(app_id, ends_at) WHERE draft = 0 AND archived_at IS NULL AND ends_at IS NOT NULL;

CREATE TRIGGER notifications_count_insert AFTER INSERT ON notifications BEGIN
  INSERT INTO app_counts(app_id) SELECT NEW.app_id WHERE NOT EXISTS (SELECT 1 FROM app_counts WHERE app_id = NEW.app_id);
  UPDATE app_counts SET total = total + 1,
    live = live + (NEW.draft = 0 AND NEW.archived_at IS NULL),
    draft = draft + (NEW.draft = 1 AND NEW.archived_at IS NULL)
  WHERE app_id = NEW.app_id;
END;
CREATE TRIGGER notifications_count_delete AFTER DELETE ON notifications BEGIN
  UPDATE app_counts SET total = total - 1,
    live = live - (OLD.draft = 0 AND OLD.archived_at IS NULL),
    draft = draft - (OLD.draft = 1 AND OLD.archived_at IS NULL)
  WHERE app_id = OLD.app_id;
END;
CREATE TRIGGER notifications_count_update AFTER UPDATE OF draft, archived_at ON notifications BEGIN
  UPDATE app_counts SET
    live = live - (OLD.draft = 0 AND OLD.archived_at IS NULL) + (NEW.draft = 0 AND NEW.archived_at IS NULL),
    draft = draft - (OLD.draft = 1 AND OLD.archived_at IS NULL) + (NEW.draft = 1 AND NEW.archived_at IS NULL)
  WHERE app_id = NEW.app_id;
END;

-- Interactions per app and UTC day, counted when a user first sees, reads,
-- clicks or dismisses a notification. They outlive the notifications.
CREATE TABLE daily_stats (
  app_id    TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
  day       TEXT NOT NULL,
  seen      INTEGER NOT NULL DEFAULT 0,
  read      INTEGER NOT NULL DEFAULT 0,
  clicked   INTEGER NOT NULL DEFAULT 0,
  dismissed INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (app_id, day)
) WITHOUT ROWID;
INSERT INTO daily_stats(app_id, day, seen, read, clicked, dismissed)
  SELECT app_id, day, SUM(s), SUM(r), SUM(c), SUM(d) FROM (
    SELECT app_id, strftime('%Y-%m-%d', seen_at / 1000, 'unixepoch') AS day, 1 AS s, 0 AS r, 0 AS c, 0 AS d FROM user_states WHERE seen_at IS NOT NULL
    UNION ALL SELECT app_id, strftime('%Y-%m-%d', read_at / 1000, 'unixepoch'), 0, 1, 0, 0 FROM user_states WHERE read_at IS NOT NULL
    UNION ALL SELECT app_id, strftime('%Y-%m-%d', clicked_at / 1000, 'unixepoch'), 0, 0, 1, 0 FROM user_states WHERE clicked_at IS NOT NULL
    UNION ALL SELECT app_id, strftime('%Y-%m-%d', dismissed_at / 1000, 'unixepoch'), 0, 0, 0, 1 FROM user_states WHERE dismissed_at IS NOT NULL
  ) GROUP BY app_id, day;

-- Delivery counts per notification and channel, kept by triggers so a
-- report never counts the log, and kept when old log rows are deleted.
CREATE TABLE delivery_counts (
  notification_id TEXT NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
  kind            TEXT NOT NULL,
  total           INTEGER NOT NULL DEFAULT 0,
  pending         INTEGER NOT NULL DEFAULT 0,
  delivered       INTEGER NOT NULL DEFAULT 0,
  failed          INTEGER NOT NULL DEFAULT 0,
  opened          INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (notification_id, kind)
) WITHOUT ROWID;
INSERT INTO delivery_counts(notification_id, kind, total, pending, delivered, failed, opened)
  SELECT notification_id, kind, COUNT(*), SUM(status = 'pending'), SUM(status = 'delivered'), SUM(status = 'failed'), SUM(opened_at IS NOT NULL)
  FROM push_deliveries GROUP BY notification_id, kind;
CREATE TRIGGER push_deliveries_count_insert AFTER INSERT ON push_deliveries BEGIN
  INSERT INTO delivery_counts(notification_id, kind) SELECT NEW.notification_id, NEW.kind
    WHERE NOT EXISTS (SELECT 1 FROM delivery_counts WHERE notification_id = NEW.notification_id AND kind = NEW.kind);
  UPDATE delivery_counts SET total = total + 1,
    pending = pending + (NEW.status = 'pending'), delivered = delivered + (NEW.status = 'delivered'),
    failed = failed + (NEW.status = 'failed'), opened = opened + (NEW.opened_at IS NOT NULL)
  WHERE notification_id = NEW.notification_id AND kind = NEW.kind;
END;
CREATE TRIGGER push_deliveries_count_update AFTER UPDATE OF status, opened_at ON push_deliveries BEGIN
  UPDATE delivery_counts SET
    pending = pending - (OLD.status = 'pending') + (NEW.status = 'pending'),
    delivered = delivered - (OLD.status = 'delivered') + (NEW.status = 'delivered'),
    failed = failed - (OLD.status = 'failed') + (NEW.status = 'failed'),
    opened = opened - (OLD.opened_at IS NOT NULL) + (NEW.opened_at IS NOT NULL)
  WHERE notification_id = NEW.notification_id AND kind = NEW.kind;
END;

-- When each user last saw something new, for the active-user count.
CREATE TABLE user_activity (
  app_id    TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
  user_id   TEXT NOT NULL,
  last_seen INTEGER NOT NULL,
  PRIMARY KEY (app_id, user_id)
) WITHOUT ROWID;
CREATE INDEX idx_user_activity_app ON user_activity(app_id, last_seen);
CREATE INDEX idx_user_activity_seen ON user_activity(last_seen);
INSERT INTO user_activity(app_id, user_id, last_seen)
  SELECT app_id, user_id, MAX(seen_at) FROM user_states WHERE seen_at IS NOT NULL GROUP BY app_id, user_id;

CREATE TRIGGER user_states_count_insert AFTER INSERT ON user_states BEGIN
  INSERT INTO daily_stats(app_id, day) SELECT NEW.app_id, strftime('%Y-%m-%d', NEW.seen_at / 1000, 'unixepoch') WHERE NEW.seen_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM daily_stats WHERE app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.seen_at / 1000, 'unixepoch'));
  UPDATE daily_stats SET seen = seen + 1 WHERE NEW.seen_at IS NOT NULL AND app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.seen_at / 1000, 'unixepoch');
  INSERT INTO daily_stats(app_id, day) SELECT NEW.app_id, strftime('%Y-%m-%d', NEW.read_at / 1000, 'unixepoch') WHERE NEW.read_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM daily_stats WHERE app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.read_at / 1000, 'unixepoch'));
  UPDATE daily_stats SET read = read + 1 WHERE NEW.read_at IS NOT NULL AND app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.read_at / 1000, 'unixepoch');
  INSERT INTO daily_stats(app_id, day) SELECT NEW.app_id, strftime('%Y-%m-%d', NEW.clicked_at / 1000, 'unixepoch') WHERE NEW.clicked_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM daily_stats WHERE app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.clicked_at / 1000, 'unixepoch'));
  UPDATE daily_stats SET clicked = clicked + 1 WHERE NEW.clicked_at IS NOT NULL AND app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.clicked_at / 1000, 'unixepoch');
  INSERT INTO daily_stats(app_id, day) SELECT NEW.app_id, strftime('%Y-%m-%d', NEW.dismissed_at / 1000, 'unixepoch') WHERE NEW.dismissed_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM daily_stats WHERE app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.dismissed_at / 1000, 'unixepoch'));
  UPDATE daily_stats SET dismissed = dismissed + 1 WHERE NEW.dismissed_at IS NOT NULL AND app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.dismissed_at / 1000, 'unixepoch');
  INSERT INTO user_activity(app_id, user_id, last_seen) SELECT NEW.app_id, NEW.user_id, NEW.seen_at WHERE NEW.seen_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM user_activity WHERE app_id = NEW.app_id AND user_id = NEW.user_id);
  UPDATE user_activity SET last_seen = NEW.seen_at WHERE NEW.seen_at IS NOT NULL AND app_id = NEW.app_id AND user_id = NEW.user_id AND last_seen < NEW.seen_at;
END;
CREATE TRIGGER user_states_count_update AFTER UPDATE OF seen_at, read_at, clicked_at, dismissed_at ON user_states BEGIN
  INSERT INTO daily_stats(app_id, day) SELECT NEW.app_id, strftime('%Y-%m-%d', NEW.seen_at / 1000, 'unixepoch') WHERE OLD.seen_at IS NULL AND NEW.seen_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM daily_stats WHERE app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.seen_at / 1000, 'unixepoch'));
  UPDATE daily_stats SET seen = seen + 1 WHERE OLD.seen_at IS NULL AND NEW.seen_at IS NOT NULL AND app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.seen_at / 1000, 'unixepoch');
  INSERT INTO daily_stats(app_id, day) SELECT NEW.app_id, strftime('%Y-%m-%d', NEW.read_at / 1000, 'unixepoch') WHERE OLD.read_at IS NULL AND NEW.read_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM daily_stats WHERE app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.read_at / 1000, 'unixepoch'));
  UPDATE daily_stats SET read = read + 1 WHERE OLD.read_at IS NULL AND NEW.read_at IS NOT NULL AND app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.read_at / 1000, 'unixepoch');
  INSERT INTO daily_stats(app_id, day) SELECT NEW.app_id, strftime('%Y-%m-%d', NEW.clicked_at / 1000, 'unixepoch') WHERE OLD.clicked_at IS NULL AND NEW.clicked_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM daily_stats WHERE app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.clicked_at / 1000, 'unixepoch'));
  UPDATE daily_stats SET clicked = clicked + 1 WHERE OLD.clicked_at IS NULL AND NEW.clicked_at IS NOT NULL AND app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.clicked_at / 1000, 'unixepoch');
  INSERT INTO daily_stats(app_id, day) SELECT NEW.app_id, strftime('%Y-%m-%d', NEW.dismissed_at / 1000, 'unixepoch') WHERE OLD.dismissed_at IS NULL AND NEW.dismissed_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM daily_stats WHERE app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.dismissed_at / 1000, 'unixepoch'));
  UPDATE daily_stats SET dismissed = dismissed + 1 WHERE OLD.dismissed_at IS NULL AND NEW.dismissed_at IS NOT NULL AND app_id = NEW.app_id AND day = strftime('%Y-%m-%d', NEW.dismissed_at / 1000, 'unixepoch');
  INSERT INTO user_activity(app_id, user_id, last_seen) SELECT NEW.app_id, NEW.user_id, NEW.seen_at WHERE OLD.seen_at IS NULL AND NEW.seen_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM user_activity WHERE app_id = NEW.app_id AND user_id = NEW.user_id);
  UPDATE user_activity SET last_seen = NEW.seen_at WHERE OLD.seen_at IS NULL AND NEW.seen_at IS NOT NULL AND app_id = NEW.app_id AND user_id = NEW.user_id AND last_seen < NEW.seen_at;
END;
`,
	// 3: site statistics settings per app
	`
ALTER TABLE apps ADD COLUMN analytics TEXT NOT NULL DEFAULT '{}';
`,
	// 4: finding a user's last click quickly, to credit conversions
	`
CREATE INDEX idx_user_states_clicks ON user_states(app_id, user_id, clicked_at) WHERE clicked_at IS NOT NULL;
`,
	// 5: segments and automations
	`
CREATE TABLE segments (
  id         TEXT PRIMARY KEY,
  app_id     TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
  name       TEXT NOT NULL,
  rules      TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX idx_segments_app ON segments(app_id, name);

CREATE TABLE automations (
  id            TEXT PRIMARY KEY,
  app_id        TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
  name          TEXT NOT NULL,
  enabled       INTEGER NOT NULL DEFAULT 1,
  trigger       TEXT NOT NULL,
  delay_minutes INTEGER NOT NULL DEFAULT 0,
  unless_event  TEXT NOT NULL DEFAULT '',
  cooldown_days INTEGER NOT NULL DEFAULT 7,
  template      TEXT NOT NULL,
  sent          INTEGER NOT NULL DEFAULT 0,
  last_sent_at  INTEGER,
  created_at    INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL
);
CREATE INDEX idx_automations_app ON automations(app_id, name);

-- One waiting send per automation and user.
CREATE TABLE automation_jobs (
  automation_id TEXT NOT NULL REFERENCES automations(id) ON DELETE CASCADE,
  user_id       TEXT NOT NULL,
  trigger_at    INTEGER NOT NULL,
  due_at        INTEGER NOT NULL,
  PRIMARY KEY (automation_id, user_id)
) WITHOUT ROWID;
CREATE INDEX idx_automation_jobs_due ON automation_jobs(due_at);

-- When each user last got each automation, for the cooldown.
CREATE TABLE automation_sends (
  automation_id TEXT NOT NULL REFERENCES automations(id) ON DELETE CASCADE,
  user_id       TEXT NOT NULL,
  sent_at       INTEGER NOT NULL,
  PRIMARY KEY (automation_id, user_id)
) WITHOUT ROWID;

ALTER TABLE notifications ADD COLUMN segment TEXT NOT NULL DEFAULT '';
ALTER TABLE notifications ADD COLUMN automation TEXT NOT NULL DEFAULT '';
`,
	// 6: A/B tests. extra holds the options of a notification that need no
	// column of their own; variant is the content a user got.
	`
ALTER TABLE notifications ADD COLUMN extra TEXT NOT NULL DEFAULT '{}';
ALTER TABLE user_states ADD COLUMN variant INTEGER NOT NULL DEFAULT 0;
`,
	// 7: quiet hours and a daily cap per app.
	`
ALTER TABLE apps ADD COLUMN delivery TEXT NOT NULL DEFAULT '{}';
CREATE INDEX idx_push_deliveries_user ON push_deliveries(app_id, user_id, delivered_at) WHERE status = 'delivered' AND user_id <> '';
`,
	// 8: automations with follow-ups. A waiting send knows which step it is.
	`
ALTER TABLE automations ADD COLUMN steps TEXT NOT NULL DEFAULT '[]';
ALTER TABLE automation_jobs ADD COLUMN step INTEGER NOT NULL DEFAULT 0;
`,
	// 9: email. Addresses that unsubscribed, kept as hashes so they are not
	// added again by accident.
	`
CREATE TABLE email_optouts (
  app_id     TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
  address    TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  PRIMARY KEY (app_id, address)
) WITHOUT ROWID;
`,
	// 10: people who use the admin panel next to its owner, whose session
	// each sign-in belongs to, and a log of what was changed by whom.
	`
CREATE TABLE members (
  id            TEXT PRIMARY KEY,
  username      TEXT NOT NULL UNIQUE,
  name          TEXT NOT NULL DEFAULT '',
  role          TEXT NOT NULL,
  password      TEXT NOT NULL,
  totp_secret   TEXT NOT NULL DEFAULT '',
  totp_on       INTEGER NOT NULL DEFAULT 0,
  recovery      TEXT NOT NULL DEFAULT '[]',
  disabled      INTEGER NOT NULL DEFAULT 0,
  created_at    INTEGER NOT NULL,
  updated_at    INTEGER NOT NULL,
  last_login_at INTEGER
);
ALTER TABLE sessions ADD COLUMN member_id TEXT NOT NULL DEFAULT '';

CREATE TABLE audit_log (
  id     INTEGER PRIMARY KEY AUTOINCREMENT,
  at     INTEGER NOT NULL,
  actor  TEXT NOT NULL,
  name   TEXT NOT NULL DEFAULT '',
  action TEXT NOT NULL,
  app_id TEXT NOT NULL DEFAULT '',
  target TEXT NOT NULL DEFAULT '',
  detail TEXT NOT NULL DEFAULT '',
  ip     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_audit_log_at ON audit_log(at);
`,
	// 11: saved funnels.
	`
CREATE TABLE funnels (
  id         TEXT PRIMARY KEY,
  app_id     TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
  name       TEXT NOT NULL,
  steps      TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);
CREATE INDEX idx_funnels_app ON funnels(app_id, name);
`,
	// 12: a mail server per app. Apps without one use the server's.
	`
ALTER TABLE apps ADD COLUMN smtp TEXT NOT NULL DEFAULT '';
`,
	// 13: the cancelling event of an automation can match by the start of
	// its name and by its properties: {"match": …, "props": {…}}.
	`
ALTER TABLE automations ADD COLUMN unless_filter TEXT NOT NULL DEFAULT '';
`,
	// 14: what an owner device or chat gets, when not what its app says:
	// all, everyone or tests.
	`
ALTER TABLE push_subscriptions ADD COLUMN receives TEXT NOT NULL DEFAULT '';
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

// Snapshot writes a consistent copy of the database to path, which must
// not exist yet. Reads and writes go on meanwhile.
func (s *Store) Snapshot(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

// InUse reports whether another process has the database at path open,
// as a running server does. A file that is missing, or that is not a
// database, is not in use.
func InUse(path string) bool {
	if _, err := os.Stat(path); err != nil {
		return false
	}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(0)")
	q.Add("_pragma", "locking_mode(EXCLUSIVE)")
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return false
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	// With this locking mode the first read asks for the whole file,
	// which nobody else may have open then.
	var n int
	err = db.QueryRow("SELECT count(*) FROM sqlite_master").Scan(&n)
	return err != nil && strings.Contains(err.Error(), "SQLITE_BUSY")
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
