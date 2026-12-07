package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/iprodev/notifycenter/internal/backup"
	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/store"
)

// Backup settings and the result of the last backup, in the meta table.
const (
	metaBackup       = "backup"
	metaBackupStatus = "backup_status"
)

// backupSettings is when backups are made and where copies go.
type backupSettings struct {
	Enabled    bool      `json:"enabled"`
	EveryHours int       `json:"everyHours"` // 1 to 720
	Keep       int       `json:"keep"`       // how many backups stay, 1 to 365
	S3         backup.S3 `json:"s3"`
}

// backupStatus is how the last backup went.
type backupStatus struct {
	At    *time.Time `json:"at"`
	OK    bool       `json:"ok"`
	Error string     `json:"error"`
	File  string     `json:"file"`
	Size  int64      `json:"size"`
	// Remote is "ok" when the copy reached the storage, the problem when
	// it did not, and empty when no storage is set.
	Remote string `json:"remote"`
}

type backupState struct {
	mu      sync.Mutex // one backup at a time
	s3      backup.Client
	lastTry time.Time
}

func (s *Server) backupDir() string {
	if s.cfg.BackupDir != "" {
		return s.cfg.BackupDir
	}
	return filepath.Join(s.cfg.DataDir, "backups")
}

func (s *Server) backupSettings(ctx context.Context) backupSettings {
	set := backupSettings{EveryHours: 24, Keep: 7}
	if raw, _ := s.store.GetMeta(ctx, metaBackup); raw != "" {
		_ = json.Unmarshal([]byte(raw), &set)
	}
	if set.EveryHours < 1 {
		set.EveryHours = 24
	}
	if set.Keep < 1 {
		set.Keep = 7
	}
	return set
}

func (s *Server) backupStatus(ctx context.Context) backupStatus {
	var st backupStatus
	if raw, _ := s.store.GetMeta(ctx, metaBackupStatus); raw != "" {
		_ = json.Unmarshal([]byte(raw), &st)
	}
	return st
}

// MakeBackup writes a backup of both databases into dir and returns its
// name and size. The server can go on working meanwhile.
func MakeBackup(ctx context.Context, st *store.Store, an interface {
	Snapshot(context.Context, string) error
}, dir, version string, now time.Time) (string, int64, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", 0, err
	}
	tmp, err := os.MkdirTemp(dir, ".snapshot-")
	if err != nil {
		return "", 0, err
	}
	defer os.RemoveAll(tmp)
	files := map[string]string{backup.MainDB: filepath.Join(tmp, backup.MainDB), backup.AnalyticsDB: filepath.Join(tmp, backup.AnalyticsDB)}
	if err := st.Snapshot(ctx, files[backup.MainDB]); err != nil {
		return "", 0, fmt.Errorf("copy the database: %w", err)
	}
	if err := an.Snapshot(ctx, files[backup.AnalyticsDB]); err != nil {
		return "", 0, fmt.Errorf("copy the statistics: %w", err)
	}
	name := backup.Name(now)
	size, err := backup.Write(filepath.Join(dir, name), backup.Manifest{Version: version, CreatedAt: now.UTC()}, files)
	return name, size, err
}

// backupNow makes a backup, sends a copy to the storage when one is set,
// removes the backups beyond the number to keep, and records how it went.
func (s *Server) backupNow(ctx context.Context) backupStatus {
	s.backups.mu.Lock()
	defer s.backups.mu.Unlock()
	set := s.backupSettings(ctx)
	now := s.store.Now().UTC()
	st := backupStatus{At: &now}
	name, size, err := MakeBackup(ctx, s.store, s.analytics, s.backupDir(), s.version, now)
	if err != nil {
		st.Error = err.Error()
		s.log.Warn("backup failed", "error", err)
	} else {
		st.OK, st.File, st.Size = true, name, size
		if err := backup.Prune(s.backupDir(), set.Keep); err != nil {
			s.log.Warn("remove old backups", "error", err)
		}
		if set.S3.Enabled() {
			st.Remote = "ok"
			if err := s.backupUpload(ctx, set, name); err != nil {
				st.Remote = err.Error()
				s.log.Warn("backup copy to storage failed", "error", err)
			}
		}
		s.log.Info("backup made", "file", name, "bytes", size, "storage", st.Remote)
	}
	raw, _ := json.Marshal(st)
	if err := s.store.SetMeta(context.WithoutCancel(ctx), metaBackupStatus, string(raw)); err != nil {
		s.log.Warn("record backup", "error", err)
	}
	return st
}

// backupUpload copies a backup to the storage and removes the copies
// beyond the number to keep there.
func (s *Server) backupUpload(ctx context.Context, set backupSettings, name string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if err := s.backups.s3.PutFile(ctx, set.S3, name, filepath.Join(s.backupDir(), name)); err != nil {
		return err
	}
	// Tidying up is best effort: a key that may only write still backs up.
	objects, err := s.backups.s3.List(ctx, set.S3, "notifycenter-")
	if err != nil {
		s.log.Debug("list backups in storage", "error", err)
		return nil
	}
	var names []string
	for _, o := range objects {
		if backup.IsName(o.Key) {
			names = append(names, o.Key)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for i := set.Keep; i < len(names); i++ {
		if err := s.backups.s3.Delete(ctx, set.S3, names[i]); err != nil {
			s.log.Debug("remove an old backup from storage", "error", err)
			break
		}
	}
	return nil
}

// runBackups makes the scheduled backups until ctx ends.
func (s *Server) runBackups(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if s.backupDue(ctx) {
			s.backupNow(ctx)
		}
	}
}

// backupDue reports whether it is time for a scheduled backup. After a
// failure the next try waits half an hour.
func (s *Server) backupDue(ctx context.Context) bool {
	set := s.backupSettings(ctx)
	if !set.Enabled {
		return false
	}
	now := s.store.Now()
	st := s.backupStatus(ctx)
	if st.At != nil && st.OK && now.Sub(*st.At) < time.Duration(set.EveryHours)*time.Hour {
		return false
	}
	s.backups.mu.Lock()
	defer s.backups.mu.Unlock()
	if !s.backups.lastTry.IsZero() && now.Sub(s.backups.lastTry) < 30*time.Minute {
		return false
	}
	s.backups.lastTry = now
	return true
}

func (s *Server) backupView(ctx context.Context) (map[string]any, error) {
	set := s.backupSettings(ctx)
	files, err := backup.List(s.backupDir())
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"settings": map[string]any{
			"enabled": set.Enabled, "everyHours": set.EveryHours, "keep": set.Keep,
			"s3": map[string]any{
				"endpoint": set.S3.Endpoint, "region": set.S3.Region, "bucket": set.S3.Bucket, "prefix": set.S3.Prefix,
				"accessKey": set.S3.AccessKey, "hasSecret": set.S3.SecretKey != "",
			},
		},
		"status": s.backupStatus(ctx), "items": files, "dir": s.backupDir(),
	}, nil
}

func (s *Server) writeBackupView(w http.ResponseWriter, r *http.Request, status int) {
	view, err := s.backupView(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, status, view)
}

func (s *Server) handleGetBackup(w http.ResponseWriter, r *http.Request) {
	s.writeBackupView(w, r, http.StatusOK)
}

// handleUpdateBackup changes the schedule and the storage. The storage is
// tried with a small file before it is saved.
func (s *Server) handleUpdateBackup(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Enabled    *bool `json:"enabled"`
		EveryHours *int  `json:"everyHours"`
		Keep       *int  `json:"keep"`
		S3         *struct {
			Endpoint  string  `json:"endpoint"`
			Region    string  `json:"region"`
			Bucket    string  `json:"bucket"`
			Prefix    string  `json:"prefix"`
			AccessKey string  `json:"accessKey"`
			SecretKey *string `json:"secretKey"`
		} `json:"s3"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	ctx := r.Context()
	set := s.backupSettings(ctx)
	invalid := func(field, msg string) {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: field, Message: msg}}})
	}
	if req.Enabled != nil {
		set.Enabled = *req.Enabled
	}
	if req.EveryHours != nil {
		if *req.EveryHours < 1 || *req.EveryHours > 720 {
			invalid("everyHours", "must be 1 to 720")
			return
		}
		set.EveryHours = *req.EveryHours
	}
	if req.Keep != nil {
		if *req.Keep < 1 || *req.Keep > 365 {
			invalid("keep", "must be 1 to 365")
			return
		}
		set.Keep = *req.Keep
	}
	if in := req.S3; in != nil {
		if strings.TrimSpace(in.Bucket) == "" {
			set.S3 = backup.S3{}
		} else {
			c := backup.S3{Endpoint: in.Endpoint, Region: in.Region, Bucket: in.Bucket, Prefix: in.Prefix, AccessKey: in.AccessKey, SecretKey: set.S3.SecretKey}
			if in.SecretKey != nil {
				c.SecretKey = *in.SecretKey
			}
			if err := c.Normalize(); err != nil {
				field, msg, _ := strings.Cut(err.Error(), ": ")
				invalid("s3."+field, msg)
				return
			}
			cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			err := s.backups.s3.Put(cctx, c, ".notifycenter-check", []byte("NotifyCenter can write here.\n"))
			if err == nil {
				_ = s.backups.s3.Delete(cctx, c, ".notifycenter-check")
			}
			cancel()
			if err != nil {
				invalid("s3", "The storage did not take a test file ("+err.Error()+")")
				return
			}
			set.S3 = c
		}
	}
	raw, _ := json.Marshal(set)
	if err := s.store.SetMeta(ctx, metaBackup, string(raw)); err != nil {
		s.internal(w, err)
		return
	}
	s.writeBackupView(w, r, http.StatusOK)
}

// handleRunBackup makes a backup now.
func (s *Server) handleRunBackup(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Hour)
	defer cancel()
	st := s.backupNow(ctx)
	if !st.OK {
		writeError(w, http.StatusInternalServerError, "backup_failed", "The backup failed: "+st.Error)
		return
	}
	s.noteTarget(r, st.File, "")
	s.writeBackupView(w, r, http.StatusOK)
}

func (s *Server) backupFile(w http.ResponseWriter, r *http.Request) (string, bool) {
	name := r.PathValue("name")
	if !backup.IsName(name) {
		writeError(w, http.StatusNotFound, "not_found", "There is no such backup.")
		return "", false
	}
	path := filepath.Join(s.backupDir(), name)
	if _, err := os.Stat(path); err != nil {
		writeError(w, http.StatusNotFound, "not_found", "There is no such backup.")
		return "", false
	}
	return path, true
}

// handleDownloadBackup sends a backup file. It holds everything: keys,
// users and settings.
func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	path, ok := s.backupFile(w, r)
	if !ok {
		return
	}
	p := principalFrom(r.Context())
	s.logActivity(r.Context(), p, "backup.download", "", filepath.Base(path), "", s.px.clientIP(r))
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(path)+`"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, path)
}

func (s *Server) handleDeleteBackup(w http.ResponseWriter, r *http.Request) {
	path, ok := s.backupFile(w, r)
	if !ok {
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.internal(w, err)
		return
	}
	s.noteTarget(r, filepath.Base(path), "")
	w.WriteHeader(http.StatusNoContent)
}
