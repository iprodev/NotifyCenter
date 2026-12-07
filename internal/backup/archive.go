package backup

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// The files of a backup.
const (
	MainDB      = "notifycenter.db"
	AnalyticsDB = "analytics.db"
	manifest    = "manifest.json"

	sqliteHeader = "SQLite format 3\x00"
)

// Manifest says what a backup holds.
type Manifest struct {
	Version   string    `json:"version"` // the NotifyCenter that made it
	CreatedAt time.Time `json:"createdAt"`
	Files     []string  `json:"files"`
}

var nameRe = regexp.MustCompile(`^notifycenter-[0-9]{8}-[0-9]{6}\.tar\.gz$`)

// Name is the file name of a backup made at t.
func Name(t time.Time) string { return "notifycenter-" + t.UTC().Format("20060102-150405") + ".tar.gz" }

// IsName reports whether s is a backup's file name, and nothing else: it
// is safe to join to a folder.
func IsName(s string) bool { return nameRe.MatchString(s) }

// Write packs files (their name in the backup → where they are) and a
// manifest into the archive dst. It returns the archive's size.
func Write(dst string, m Manifest, files map[string]string) (int64, error) {
	tmp := dst + ".part"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	fail := func(err error) (int64, error) {
		f.Close()
		os.Remove(tmp)
		return 0, err
	}
	gz, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	tw := tar.NewWriter(gz)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	m.Files = names
	raw, _ := json.MarshalIndent(m, "", "  ")
	if err := tw.WriteHeader(&tar.Header{Name: manifest, Mode: 0o600, Size: int64(len(raw)), ModTime: m.CreatedAt}); err != nil {
		return fail(err)
	}
	if _, err := tw.Write(raw); err != nil {
		return fail(err)
	}
	for _, n := range names {
		src, err := os.Open(files[n])
		if err != nil {
			return fail(err)
		}
		st, err := src.Stat()
		if err == nil {
			err = tw.WriteHeader(&tar.Header{Name: n, Mode: 0o600, Size: st.Size(), ModTime: m.CreatedAt})
		}
		if err == nil {
			_, err = io.Copy(tw, src)
		}
		src.Close()
		if err != nil {
			return fail(err)
		}
	}
	if err := tw.Close(); err != nil {
		return fail(err)
	}
	if err := gz.Close(); err != nil {
		return fail(err)
	}
	if err := f.Sync(); err != nil {
		return fail(err)
	}
	st, err := f.Stat()
	if err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return 0, err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return 0, err
	}
	return st.Size(), nil
}

// Extract unpacks the databases of the archive src into dir. A database
// that is already there is moved aside first, with aside added to its
// name, together with its -wal and -shm files. Nothing in dir changes
// unless the whole archive reads well.
func Extract(src, dir, aside string) (Manifest, error) {
	var m Manifest
	f, err := os.Open(src)
	if err != nil {
		return m, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return m, fmt.Errorf("this is not a NotifyCenter backup: %w", err)
	}
	tr := tar.NewReader(gz)
	var parts []string // the unpacked files, still under a temporary name
	discard := func() {
		for _, p := range parts {
			os.Remove(p + ".restoring")
		}
	}
	made := false
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			discard()
			return m, fmt.Errorf("the backup is damaged: %w", err)
		}
		// Only the files a backup has, by their plain names.
		switch h.Name {
		case manifest:
			raw, err := io.ReadAll(io.LimitReader(tr, 1<<20))
			if err != nil {
				discard()
				return m, fmt.Errorf("the backup is damaged: %w", err)
			}
			_ = json.Unmarshal(raw, &m)
		case MainDB, AnalyticsDB:
			if !made {
				if err := os.MkdirAll(dir, 0o700); err != nil {
					return m, err
				}
				made = true
			}
			dst := filepath.Join(dir, h.Name)
			out, err := os.OpenFile(dst+".restoring", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
			if err != nil {
				discard()
				return m, err
			}
			parts = append(parts, dst)
			head := make([]byte, len(sqliteHeader))
			n, _ := io.ReadFull(tr, head)
			if string(head[:n]) != sqliteHeader {
				out.Close()
				discard()
				return m, fmt.Errorf("%s in this backup is not a database", h.Name)
			}
			if _, err = out.Write(head); err == nil {
				_, err = io.Copy(out, tr)
			}
			if err == nil {
				err = out.Sync()
			}
			if cerr := out.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				discard()
				return m, fmt.Errorf("the backup is damaged: %w", err)
			}
		}
	}
	// Reading to the end checks the archive against its checksum.
	if _, err := io.Copy(io.Discard, gz); err != nil {
		discard()
		return m, fmt.Errorf("the backup is damaged: %w", err)
	}
	if len(parts) == 0 {
		return m, errors.New("this archive holds no NotifyCenter database")
	}
	for _, dst := range parts {
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if _, err := os.Stat(dst + suffix); err == nil {
				if err := os.Rename(dst+suffix, dst+suffix+aside); err != nil {
					discard()
					return m, err
				}
			}
		}
		if err := os.Rename(dst+".restoring", dst); err != nil {
			discard()
			return m, err
		}
	}
	return m, nil
}

// File is a backup in a folder.
type File struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"createdAt"`
}

// List returns the backups in dir, newest first. A folder that does not
// exist yet has none.
func List(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []File{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []File{}
	for _, e := range entries {
		if e.IsDir() || !IsName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		at, err := time.Parse("20060102-150405", e.Name()[len("notifycenter-"):len("notifycenter-")+15])
		if err != nil {
			at = info.ModTime()
		}
		out = append(out, File{Name: e.Name(), Size: info.Size(), CreatedAt: at.UTC()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

// Prune deletes all but the newest keep backups in dir.
func Prune(dir string, keep int) error {
	files, err := List(dir)
	if err != nil || keep < 1 {
		return err
	}
	for i := keep; i < len(files); i++ {
		if err := os.Remove(filepath.Join(dir, files[i].Name)); err != nil {
			return err
		}
	}
	return nil
}
