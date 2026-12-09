package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/model"
)

func TestOpenRefusesOldDevelopmentDatabases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	// What a 1.2 build left behind: schema version 3 without the schema id.
	if _, err := db.Exec("CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT); PRAGMA user_version = 3"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := Open(path); !errors.Is(err, ErrOldSchema) {
		t.Fatalf("old database: %v", err)
	}
}

func TestOpenCreatesAndReopens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nc.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	var version, id int
	s.db.QueryRow("PRAGMA user_version").Scan(&version)
	s.db.QueryRow("PRAGMA application_id").Scan(&id)
	if version != len(migrations) || id != schemaID {
		t.Fatalf("version %d, id %x", version, id)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	s.Close()
}

func TestDatabaseIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix permissions")
	}
	dir := filepath.Join(t.TempDir(), "data")
	path := filepath.Join(dir, "notifycenter.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetMeta(t.Context(), "k", "v"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{dir, path, path + "-wal", path + "-shm"} {
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s is %v; others should have no access", filepath.Base(p), st.Mode().Perm())
		}
	}
	s.Close()
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Fatalf("an existing world-readable database was left %v", st.Mode().Perm())
	}
}

func TestOpenUpgradesReleasedSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v13.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(migrations[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = 1; PRAGMA application_id = %d", schemaID)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO apps(id, name, public_key, secret_hash, secret_hint, signing_secret, created_at, updated_at)
		VALUES('shop', 'Shop', 'pk_x', 'h', 'hint', 'us_x', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	const cols = `display, level, body, format, translations, image_url, actions, data, priority, dismissible, inbox, user_count,
		platforms, locales, tags, min_version, max_version`
	const vals = `'inbox', 'info', '', 'text', '{}', '', '[]', '{}', 0, 1, 1, 0, '[]', '[]', '[]', '', ''`
	if _, err := db.Exec(`INSERT INTO notifications(id, app_id, title, starts_at, created_at, updated_at, draft, `+cols+`) VALUES
		('n1', 'shop', 'Live', ?1, ?1, ?1, 0, `+vals+`), ('n2', 'shop', 'Draft', ?1, ?1, ?1, 1, `+vals+`), ('n3', 'shop', 'Later', ?2, ?1, ?1, 0, `+vals+`);
		INSERT INTO user_states(notification_id, user_id, app_id, seen_at, read_at) VALUES ('n1', 'u1', 'shop', ?1, ?1), ('n1', 'u2', 'shop', ?1, NULL)`,
		now-1000, now+3600_000); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatalf("a 1.3 database should be upgraded: %v", err)
	}
	defer s.Close()
	app, err := s.GetApp(t.Context(), "shop")
	if err != nil || app.Appearance == nil {
		t.Fatalf("upgraded app: %+v %v", app, err)
	}
	// Apps from before the setting keep sending the owner everything.
	if app.Delivery.OwnerDevices != model.OwnerAll {
		t.Fatalf("owner devices of an upgraded app: %q", app.Delivery.OwnerDevices)
	}
	if c := app.Counts; c.Total != 3 || c.Active != 1 || c.Draft != 1 || c.Scheduled != 1 {
		t.Fatalf("counts after the upgrade: %+v", c)
	}
	o, err := s.Overview(t.Context(), "shop", 7)
	if err != nil || o.Period.Seen != 2 || o.Period.Read != 1 || o.Users != 2 {
		t.Fatalf("activity after the upgrade: %+v %v", o, err)
	}
}

func TestInUse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	if InUse(path) {
		t.Error("a missing file is in use")
	}
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if !InUse(path) {
		t.Error("an open database is not in use")
	}
	// Looking does not disturb the one that has it open.
	if err := st.SetMeta(context.Background(), "k", "v"); err != nil {
		t.Errorf("write after the check: %v", err)
	}
	st.Close()
	if InUse(path) {
		t.Error("a closed database is in use")
	}
	text := filepath.Join(t.TempDir(), "notes.db")
	os.WriteFile(text, []byte("not a database at all, just some text"), 0o600)
	if InUse(text) {
		t.Error("a text file is in use")
	}
}
