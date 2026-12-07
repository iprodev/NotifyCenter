package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/backup/s3test"
)

func TestArchiveRoundTrip(t *testing.T) {
	src := t.TempDir()
	main, stats := filepath.Join(src, "a"), filepath.Join(src, "b")
	os.WriteFile(main, []byte(sqliteHeader+strings.Repeat("main database ", 1000)), 0o600)
	os.WriteFile(stats, []byte(sqliteHeader+"statistics"), 0o600)
	dir := t.TempDir()
	at := time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)
	name := Name(at)
	if name != "notifycenter-20261207-030000.tar.gz" || !IsName(name) {
		t.Fatalf("name %q", name)
	}
	size, err := Write(filepath.Join(dir, name), Manifest{Version: "v1.2.3", CreatedAt: at}, map[string]string{MainDB: main, AnalyticsDB: stats})
	if err != nil || size <= 0 || size > 2000 {
		t.Fatalf("write: %d %v", size, err)
	}
	files, err := List(dir)
	if err != nil || len(files) != 1 || files[0].Name != name || files[0].Size != size || !files[0].CreatedAt.Equal(at) {
		t.Fatalf("list: %+v %v", files, err)
	}
	// Restoring over a database that is there keeps the old one aside.
	data := t.TempDir()
	os.WriteFile(filepath.Join(data, MainDB), []byte("old"), 0o600)
	os.WriteFile(filepath.Join(data, MainDB+"-wal"), []byte("old wal"), 0o600)
	m, err := Extract(filepath.Join(dir, name), data, ".before")
	if err != nil || m.Version != "v1.2.3" || !m.CreatedAt.Equal(at) || !slices.Equal(m.Files, []string{AnalyticsDB, MainDB}) {
		t.Fatalf("extract: %+v %v", m, err)
	}
	got, _ := os.ReadFile(filepath.Join(data, MainDB))
	st, _ := os.ReadFile(filepath.Join(data, AnalyticsDB))
	old, _ := os.ReadFile(filepath.Join(data, MainDB+".before"))
	wal, _ := os.ReadFile(filepath.Join(data, MainDB+"-wal.before"))
	if !strings.HasPrefix(string(got), sqliteHeader+"main database ") || string(st) != sqliteHeader+"statistics" || string(old) != "old" || string(wal) != "old wal" {
		t.Errorf("restored %q %q, kept %q %q", got[:30], st, old, wal)
	}
	if _, err := os.Stat(filepath.Join(data, MainDB+"-wal")); err == nil {
		t.Error("the old write-ahead log stayed next to the restored database")
	}
}

func TestExtractIsCareful(t *testing.T) {
	dir := t.TempDir()
	// An archive with a file that tries to leave the folder, and nothing of ours.
	evil := filepath.Join(dir, "evil.tar.gz")
	f, _ := os.Create(evil)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "../../escape.db", Mode: 0o600, Size: 4})
	tw.Write([]byte("evil"))
	tw.WriteHeader(&tar.Header{Name: "sub/notifycenter.db", Mode: 0o600, Size: 4})
	tw.Write([]byte("evil"))
	tw.Close()
	gz.Close()
	f.Close()
	data := filepath.Join(dir, "data")
	if _, err := Extract(evil, data, ".before"); err == nil {
		t.Error("an archive without our databases was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "escape.db")); err == nil {
		t.Error("a file was written outside the folder")
	}
	if entries, _ := os.ReadDir(data); len(entries) != 0 {
		t.Errorf("files were written: %v", entries)
	}
	os.WriteFile(filepath.Join(dir, "text.tar.gz"), []byte("not an archive"), 0o600)
	if _, err := Extract(filepath.Join(dir, "text.tar.gz"), data, ".before"); err == nil {
		t.Error("a text file was accepted")
	}
	for _, bad := range []string{"", "notifycenter.tar.gz", "../notifycenter-20261207-030000.tar.gz", "notifycenter-20261207-030000.tar.gz.part", "notifycenter-2026120-030000.tar.gz"} {
		if IsName(bad) {
			t.Errorf("accepted %q as a backup name", bad)
		}
	}
}

// A backup that is cut short or holds something else leaves the data alone.
func TestExtractChangesNothingWhenDamaged(t *testing.T) {
	src := t.TempDir()
	main, stats := filepath.Join(src, "a"), filepath.Join(src, "b")
	body := make([]byte, 200_000)
	for i := range body {
		body[i] = byte(i * 7919 >> 3)
	}
	os.WriteFile(main, append([]byte(sqliteHeader), body...), 0o600)
	os.WriteFile(stats, append([]byte(sqliteHeader), body...), 0o600)
	dir := t.TempDir()
	good := filepath.Join(dir, "good.tar.gz")
	if _, err := Write(good, Manifest{}, map[string]string{MainDB: main, AnalyticsDB: stats}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(good)
	cut := filepath.Join(dir, "cut.tar.gz")
	os.WriteFile(cut, raw[:len(raw)*3/4], 0o600)
	notDB := filepath.Join(dir, "notdb.tar.gz")
	os.WriteFile(filepath.Join(src, "c"), []byte("just some text, long enough to read a header from"), 0o600)
	if _, err := Write(notDB, Manifest{}, map[string]string{AnalyticsDB: stats, MainDB: filepath.Join(src, "c")}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{cut, notDB} {
		data := t.TempDir()
		os.WriteFile(filepath.Join(data, MainDB), []byte("current"), 0o600)
		os.WriteFile(filepath.Join(data, AnalyticsDB), []byte("current stats"), 0o600)
		if _, err := Extract(bad, data, ".before"); err == nil {
			t.Errorf("%s was accepted", filepath.Base(bad))
		}
		entries, _ := os.ReadDir(data)
		a, _ := os.ReadFile(filepath.Join(data, MainDB))
		b, _ := os.ReadFile(filepath.Join(data, AnalyticsDB))
		if len(entries) != 2 || string(a) != "current" || string(b) != "current stats" {
			t.Errorf("%s changed the data: %v %q %q", filepath.Base(bad), entries, a, b)
		}
	}
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	for i := range 5 {
		os.WriteFile(filepath.Join(dir, Name(at.AddDate(0, 0, i))), []byte("x"), 0o600)
	}
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("mine"), 0o600)
	if err := Prune(dir, 2); err != nil {
		t.Fatal(err)
	}
	files, _ := List(dir)
	if len(files) != 2 || files[0].Name != Name(at.AddDate(0, 0, 4)) || files[1].Name != Name(at.AddDate(0, 0, 3)) {
		t.Errorf("kept %+v", files)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Error("another file was removed")
	}
	if files, err := List(filepath.Join(dir, "missing")); err != nil || len(files) != 0 {
		t.Errorf("a missing folder: %v %v", files, err)
	}
}

func TestS3Client(t *testing.T) {
	srv := s3test.Start("backups", "AKIAEXAMPLE")
	defer srv.Close()
	cfg := S3{Endpoint: srv.URL, Bucket: "backups", Prefix: "site", AccessKey: "AKIAEXAMPLE", SecretKey: "secret"}
	if err := cfg.Normalize(); err != nil {
		t.Fatal(err)
	}
	c := &Client{}
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "f")
	os.WriteFile(file, []byte("backup contents"), 0o600)
	if err := c.PutFile(ctx, cfg, "notifycenter-20261207-030000.tar.gz", file); err != nil {
		t.Fatal(err)
	}
	if err := c.Put(ctx, cfg, "notifycenter-20261206-030000.tar.gz", []byte("older")); err != nil {
		t.Fatal(err)
	}
	if err := c.Put(ctx, cfg, "other file.txt", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if string(srv.Get("site/notifycenter-20261207-030000.tar.gz")) != "backup contents" {
		t.Fatalf("stored: %v", srv.Keys())
	}
	list, err := c.List(ctx, cfg, "notifycenter-")
	if err != nil || len(list) != 2 || list[0].Key != "notifycenter-20261206-030000.tar.gz" || list[0].Size != 5 {
		t.Fatalf("list: %+v %v", list, err)
	}
	if err := c.Delete(ctx, cfg, "notifycenter-20261206-030000.tar.gz"); err != nil {
		t.Fatal(err)
	}
	if keys := srv.Keys(); !slices.Equal(keys, []string{"site/notifycenter-20261207-030000.tar.gz", "site/other file.txt"}) {
		t.Errorf("after delete: %v", keys)
	}
	// What the storage says comes back as the error.
	wrong := cfg
	wrong.AccessKey = "SOMEONEELSE"
	if err := c.Put(ctx, wrong, "x", []byte("x")); err == nil || !strings.Contains(err.Error(), "InvalidAccessKeyId") {
		t.Errorf("wrong key: %v", err)
	}
	wrong = cfg
	wrong.Bucket = "missing"
	if err := c.Put(ctx, wrong, "x", []byte("x")); err == nil || !strings.Contains(err.Error(), "NoSuchBucket") {
		t.Errorf("wrong bucket: %v", err)
	}
}
