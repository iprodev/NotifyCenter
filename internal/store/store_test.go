package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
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
