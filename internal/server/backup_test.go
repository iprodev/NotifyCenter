package server

import (
	"context"
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/backup"
	"github.com/iprodev/notifycenter/internal/backup/s3test"
	"github.com/iprodev/notifycenter/internal/store"
)

// useBackupDir gives the server a folder for its backups.
func (e *env) useBackupDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "backups")
	e.srv.cfg.BackupDir = dir
	return dir
}

func backupItems(t *testing.T, r resp) []string {
	t.Helper()
	var names []string
	for _, it := range r.json(t)["items"].([]any) {
		names = append(names, it.(map[string]any)["name"].(string))
	}
	return names
}

func TestBackupRunDownloadAndRestore(t *testing.T) {
	e := newEnv(t)
	dir := e.useBackupDir(t)
	a := e.app("shop")
	e.publish(a, map[string]any{"title": "Before the backup"})

	r := e.admin("GET", "/v1/backup", nil)
	set := r.json(t)["settings"].(map[string]any)
	if r.code != http.StatusOK || set["enabled"] != false || set["everyHours"] != 24.0 || set["keep"] != 7.0 || len(backupItems(t, r)) != 0 || r.json(t)["dir"] != dir {
		t.Fatalf("at first: %d %s", r.code, r.body)
	}
	if st := r.json(t)["status"].(map[string]any); st["at"] != nil || st["ok"] != false {
		t.Errorf("status at first: %v", st)
	}

	r = e.admin("POST", "/v1/backup/run", nil)
	if r.code != http.StatusOK {
		t.Fatalf("run: %d %s", r.code, r.body)
	}
	names := backupItems(t, r)
	st := r.json(t)["status"].(map[string]any)
	if len(names) != 1 || names[0] != "notifycenter-20260301-120000.tar.gz" || st["ok"] != true || st["file"] != names[0] || st["size"].(float64) <= 0 || st["remote"] != "" {
		t.Fatalf("after run: %s", r.body)
	}
	if info, err := os.Stat(filepath.Join(dir, names[0])); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the file: %v %v", info, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("working files were left behind: %v", entries)
	}

	// Things that happen afterwards are not in the backup.
	e.publish(a, map[string]any{"title": "After the backup"})

	dl := e.admin("GET", "/v1/backup/files/"+names[0], nil)
	if dl.code != http.StatusOK || dl.header.Get("Content-Type") != "application/gzip" || !strings.Contains(dl.header.Get("Content-Disposition"), names[0]) || dl.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("download: %d %v", dl.code, dl.header)
	}
	file := filepath.Join(t.TempDir(), names[0])
	os.WriteFile(file, dl.body, 0o600)
	data := t.TempDir()
	m, err := backup.Extract(file, data, ".old")
	if err != nil || m.Version != "test" || len(m.Files) != 2 {
		t.Fatalf("extract: %+v %v", m, err)
	}
	restored, err := store.Open(filepath.Join(data, backup.MainDB))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if app, err := restored.GetApp(ctx, "shop"); err != nil || app.ID != "shop" {
		t.Errorf("the app in the backup: %+v %v", app, err)
	}
	var titles []string
	restored.Close()
	db, err := sql.Open("sqlite", filepath.Join(data, backup.MainDB))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT title FROM notifications ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		rows.Scan(&s)
		titles = append(titles, s)
	}
	rows.Close()
	if len(titles) != 1 || titles[0] != "Before the backup" {
		t.Errorf("notifications in the backup: %v", titles)
	}
	if _, err := os.Stat(filepath.Join(data, backup.AnalyticsDB)); err != nil {
		t.Errorf("the statistics are missing: %v", err)
	}

	// Names that are not backups never reach the disk.
	os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("x"), 0o600)
	for _, name := range []string{"secret.txt", "..%2Fnotifycenter.db", "notifycenter-20260301-120001.tar.gz"} {
		if r := e.admin("GET", "/v1/backup/files/"+name, nil); r.code != http.StatusNotFound {
			t.Errorf("GET %s: %d", name, r.code)
		}
		if r := e.admin("DELETE", "/v1/backup/files/"+name, nil); r.code != http.StatusNotFound {
			t.Errorf("DELETE %s: %d", name, r.code)
		}
	}
	if r := e.admin("DELETE", "/v1/backup/files/"+names[0], nil); r.code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.code, r.body)
	}
	if r := e.admin("GET", "/v1/backup", nil); len(backupItems(t, r)) != 0 {
		t.Errorf("after delete: %s", r.body)
	}
	if _, err := os.Stat(filepath.Join(dir, "secret.txt")); err != nil {
		t.Error("another file was removed")
	}

	// Each step is in the activity log, with the file it was about.
	var seen []string
	for _, it := range e.admin("GET", "/v1/audit?limit=50", nil).json(t)["items"].([]any) {
		en := it.(map[string]any)
		if strings.HasPrefix(en["action"].(string), "backup.") {
			seen = append(seen, en["action"].(string)+" "+en["target"].(string))
		}
	}
	want := []string{"backup.delete " + names[0], "backup.download " + names[0], "backup.run " + names[0]}
	if !equal(seen, want) {
		t.Errorf("activity: %v", seen)
	}
}

func TestBackupSettingsAndAccess(t *testing.T) {
	e := newEnv(t)
	e.useBackupDir(t)
	for _, bad := range []map[string]any{
		{"everyHours": 0}, {"everyHours": 721}, {"keep": 0}, {"keep": 366},
		{"s3": map[string]any{"bucket": "b"}},
		{"s3": map[string]any{"bucket": "has space", "accessKey": "a", "secretKey": "s"}},
		{"s3": map[string]any{"bucket": "b", "accessKey": "a", "secretKey": "s", "endpoint": "ftp://x"}},
	} {
		if r := e.admin("PATCH", "/v1/backup", bad); r.code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d %s", bad, r.code, r.body)
		}
	}
	if r := e.admin("PATCH", "/v1/backup", map[string]any{"nope": 1}); r.code != http.StatusBadRequest {
		t.Errorf("unknown field: %d", r.code)
	}
	r := e.admin("PATCH", "/v1/backup", map[string]any{"enabled": true, "everyHours": 6, "keep": 2})
	if set := r.json(t)["settings"].(map[string]any); r.code != http.StatusOK || set["enabled"] != true || set["everyHours"] != 6.0 || set["keep"] != 2.0 {
		t.Fatalf("saved: %d %s", r.code, r.body)
	}
	// One field at a time leaves the others.
	r = e.admin("PATCH", "/v1/backup", map[string]any{"keep": 3})
	if set := r.json(t)["settings"].(map[string]any); set["enabled"] != true || set["everyHours"] != 6.0 || set["keep"] != 3.0 {
		t.Fatalf("partial: %s", r.body)
	}

	// Only the newest stay.
	for range 5 {
		if r := e.admin("POST", "/v1/backup/run", nil); r.code != http.StatusOK {
			t.Fatalf("run: %d %s", r.code, r.body)
		}
		e.clock.Add(time.Hour)
	}
	names := backupItems(t, e.admin("GET", "/v1/backup", nil))
	if !equal(names, []string{"notifycenter-20260301-160000.tar.gz", "notifycenter-20260301-150000.tar.gz", "notifycenter-20260301-140000.tar.gz"}) {
		t.Errorf("kept: %v", names)
	}

	// Backups hold every key and password: owner and admins only.
	owner := e.ownerSession(t)
	_, adminS := e.member(t, owner, "ada", "admin")
	_, editor := e.member(t, owner, "edi", "editor")
	_, viewer := e.member(t, owner, "vic", "viewer")
	for name, session := range map[string]string{"editor": editor, "viewer": viewer} {
		for _, c := range [][2]string{{"GET", "/v1/backup"}, {"PATCH", "/v1/backup"}, {"POST", "/v1/backup/run"}, {"GET", "/v1/backup/files/" + names[0]}, {"DELETE", "/v1/backup/files/" + names[0]}} {
			if r := e.as(session, c[0], c[1], map[string]any{}); r.code != http.StatusForbidden {
				t.Errorf("%s %s %s: %d", name, c[0], c[1], r.code)
			}
		}
	}
	for name, session := range map[string]string{"owner": owner, "admin": adminS} {
		if r := e.as(session, "GET", "/v1/backup", nil); r.code != http.StatusOK {
			t.Errorf("%s: %d", name, r.code)
		}
		if r := e.as(session, "GET", "/v1/backup/files/"+names[0], nil); r.code != http.StatusOK {
			t.Errorf("%s download: %d", name, r.code)
		}
	}
	if r := e.do("GET", "/v1/backup", nil); r.code != http.StatusUnauthorized {
		t.Errorf("without a session: %d", r.code)
	}
	a := e.app("shop")
	if r := e.do("GET", "/v1/backup", nil, "Authorization", "Bearer "+a.sk); r.code != http.StatusUnauthorized && r.code != http.StatusForbidden {
		t.Errorf("with an app's key: %d", r.code)
	}
}

func TestBackupToStorage(t *testing.T) {
	e := newEnv(t)
	dir := e.useBackupDir(t)
	srv := s3test.Start("backups", "AKIAEXAMPLE")
	defer srv.Close()
	s3 := map[string]any{"endpoint": srv.URL + "/", "bucket": "backups", "prefix": "/nc/", "accessKey": "AKIAEXAMPLE", "secretKey": "the-secret"}

	// A storage that does not take the test file is not saved.
	wrong := map[string]any{"endpoint": srv.URL, "bucket": "backups", "accessKey": "SOMEONEELSE", "secretKey": "x"}
	r := e.admin("PATCH", "/v1/backup", map[string]any{"s3": wrong})
	if r.code != http.StatusUnprocessableEntity || !strings.Contains(string(r.body), "InvalidAccessKeyId") || !strings.Contains(string(r.body), `"s3"`) {
		t.Fatalf("wrong key: %d %s", r.code, r.body)
	}
	if got := e.admin("GET", "/v1/backup", nil).json(t)["settings"].(map[string]any)["s3"].(map[string]any); got["bucket"] != "" || got["hasSecret"] != false {
		t.Errorf("saved anyway: %v", got)
	}

	r = e.admin("PATCH", "/v1/backup", map[string]any{"keep": 2, "s3": s3})
	if r.code != http.StatusOK {
		t.Fatalf("save: %d %s", r.code, r.body)
	}
	got := r.json(t)["settings"].(map[string]any)["s3"].(map[string]any)
	if got["endpoint"] != srv.URL || got["bucket"] != "backups" || got["prefix"] != "nc" || got["region"] != "us-east-1" || got["accessKey"] != "AKIAEXAMPLE" || got["hasSecret"] != true {
		t.Errorf("saved: %v", got)
	}
	if strings.Contains(string(r.body), "the-secret") {
		t.Error("the secret key came back")
	}
	if keys := srv.Keys(); len(keys) != 0 {
		t.Errorf("the test file stayed: %v", keys)
	}
	// Other files in the bucket are left alone.
	other := backup.S3{Endpoint: srv.URL, Bucket: "backups", Prefix: "nc", AccessKey: "AKIAEXAMPLE", SecretKey: "the-secret"}
	other.Normalize()
	if err := (&backup.Client{}).Put(context.Background(), other, "notifycenter-notes.txt", []byte("mine")); err != nil {
		t.Fatal(err)
	}

	for range 3 {
		r := e.admin("POST", "/v1/backup/run", nil)
		if st := r.json(t)["status"].(map[string]any); r.code != http.StatusOK || st["remote"] != "ok" {
			t.Fatalf("run: %d %s", r.code, r.body)
		}
		e.clock.Add(time.Hour)
	}
	want := []string{"nc/notifycenter-20260301-130000.tar.gz", "nc/notifycenter-20260301-140000.tar.gz", "nc/notifycenter-notes.txt"}
	if keys := srv.Keys(); !equal(keys, want) {
		t.Errorf("in storage: %v", keys)
	}
	local, _ := os.ReadFile(filepath.Join(dir, "notifycenter-20260301-140000.tar.gz"))
	if remote := srv.Get("nc/notifycenter-20260301-140000.tar.gz"); len(remote) == 0 || string(remote) != string(local) {
		t.Errorf("the copy differs: %d and %d bytes", len(remote), len(local))
	}

	// Changing a field without the secret keeps the secret.
	keep := map[string]any{"endpoint": srv.URL, "bucket": "backups", "prefix": "other", "accessKey": "AKIAEXAMPLE"}
	if r := e.admin("PATCH", "/v1/backup", map[string]any{"s3": keep}); r.code != http.StatusOK || r.json(t)["settings"].(map[string]any)["s3"].(map[string]any)["prefix"] != "other" {
		t.Fatalf("without the secret: %d %s", r.code, r.body)
	}

	// A storage that stops taking files does not fail the backup itself.
	srv.SetReadOnly(true)
	r = e.admin("POST", "/v1/backup/run", nil)
	st := r.json(t)["status"].(map[string]any)
	if r.code != http.StatusOK || st["ok"] != true || !strings.Contains(st["remote"].(string), "AccessDenied") {
		t.Fatalf("read-only storage: %d %s", r.code, r.body)
	}
	if len(backupItems(t, r)) != 2 {
		t.Errorf("local backups: %s", r.body)
	}
	srv.SetReadOnly(false)

	// An empty bucket name turns the storage off.
	r = e.admin("PATCH", "/v1/backup", map[string]any{"s3": map[string]any{"bucket": ""}})
	if got := r.json(t)["settings"].(map[string]any)["s3"].(map[string]any); r.code != http.StatusOK || got["bucket"] != "" || got["hasSecret"] != false {
		t.Fatalf("turned off: %d %s", r.code, r.body)
	}
	before := len(srv.Keys())
	e.clock.Add(time.Hour)
	if st := e.admin("POST", "/v1/backup/run", nil).json(t)["status"].(map[string]any); st["remote"] != "" || len(srv.Keys()) != before {
		t.Errorf("after turning off: %v %v", st, srv.Keys())
	}
}

func TestBackupSchedule(t *testing.T) {
	e := newEnv(t)
	dir := e.useBackupDir(t)
	ctx := context.Background()
	if e.srv.backupDue(ctx) {
		t.Fatal("due while turned off")
	}
	e.admin("PATCH", "/v1/backup", map[string]any{"enabled": true, "everyHours": 24})
	if !e.srv.backupDue(ctx) {
		t.Fatal("the first backup is not due")
	}
	if st := e.srv.backupNow(ctx); !st.OK {
		t.Fatalf("backup: %+v", st)
	}
	e.clock.Add(23 * time.Hour)
	if e.srv.backupDue(ctx) {
		t.Error("due an hour early")
	}
	e.clock.Add(2 * time.Hour)
	if !e.srv.backupDue(ctx) {
		t.Error("not due after a day")
	}

	// A backup that fails is tried again in half an hour, not every minute.
	blocked := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocked, []byte("x"), 0o600)
	e.srv.cfg.BackupDir = filepath.Join(blocked, "backups")
	if st := e.srv.backupNow(ctx); st.OK || st.Error == "" {
		t.Fatalf("a backup into a file worked: %+v", st)
	}
	if r := e.admin("POST", "/v1/backup/run", nil); r.code != http.StatusInternalServerError || r.json(t)["error"].(map[string]any)["code"] != "backup_failed" {
		t.Errorf("run that fails: %d %s", r.code, r.body)
	}
	if e.srv.backupDue(ctx) {
		t.Error("tried again at once")
	}
	e.clock.Add(29 * time.Minute)
	if e.srv.backupDue(ctx) {
		t.Error("tried again before half an hour")
	}
	e.clock.Add(2 * time.Minute)
	if !e.srv.backupDue(ctx) {
		t.Error("not tried again after half an hour")
	}
	e.srv.cfg.BackupDir = dir
	if st := e.srv.backupNow(ctx); !st.OK {
		t.Fatalf("backup: %+v", st)
	}
	if e.srv.backupDue(ctx) {
		t.Error("due right after a good backup")
	}
	e.admin("PATCH", "/v1/backup", map[string]any{"enabled": false})
	e.clock.Add(100 * time.Hour)
	if e.srv.backupDue(ctx) {
		t.Error("due while turned off")
	}
}
