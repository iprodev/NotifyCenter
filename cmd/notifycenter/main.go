// Command notifycenter runs the NotifyCenter server.
//
//	notifycenter [serve] [flags]   run the server (default)
//	notifycenter passwd [password] set a new admin password
//	notifycenter 2fa-off [user]    turn off the two-step sign-in of the owner or a member
//	notifycenter backup [folder]   write a backup of the databases now
//	notifycenter restore <file>    put the databases of a backup back
//	notifycenter healthcheck       exit 0 when the local server is healthy
//	notifycenter version           print the version
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // quiet hours need time zones on hosts without them

	"github.com/iprodev/notifycenter/internal/analytics"
	"github.com/iprodev/notifycenter/internal/backup"
	"github.com/iprodev/notifycenter/internal/config"
	"github.com/iprodev/notifycenter/internal/server"
	"github.com/iprodev/notifycenter/internal/store"
	"github.com/iprodev/notifycenter/web"
)

// version is set at build time with -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(args)
	case "passwd", "password":
		err = passwd(args)
	case "2fa-off":
		err = twoFactorOff(args)
	case "backup":
		err = backupCmd(args)
	case "restore":
		err = restoreCmd(args)
	case "healthcheck":
		err = healthcheck(args)
	case "version", "--version":
		fmt.Println("notifycenter", version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `NotifyCenter `+version+` - self-hosted in-app notification management

Usage:
  notifycenter [serve] [flags]     run the server (default)
  notifycenter passwd [password]   set the admin password (random when omitted)
  notifycenter 2fa-off [user]      turn off the two-step sign-in of the owner, or of a member,
                                   for someone who lost their phone and recovery codes
  notifycenter backup [folder]     write a backup of the databases now (the server can keep running)
  notifycenter restore <file>      put the databases of a backup back (stop the server first)
  notifycenter healthcheck         check the local server, for container health checks
  notifycenter version             print the version

Run "notifycenter serve -h" to list the flags. Every flag can also be set
with an NC_* environment variable.
`)
}

func newLogger(cfg config.Config) *slog.Logger {
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		level = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: level}
	if cfg.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}

func serve(args []string) error {
	cfg, err := config.Parse("serve", args)
	if err != nil {
		return err
	}
	log := newLogger(cfg)

	st, err := store.Open(cfg.DBPath())
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer st.Close()
	an, err := analytics.Open(cfg.AnalyticsPath())
	if err != nil {
		return fmt.Errorf("open analytics database: %w", err)
	}
	defer an.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	generated, err := server.EnsureAdminPassword(ctx, st, cfg.AdminPassword)
	if err != nil {
		return fmt.Errorf("set up admin password: %w", err)
	}
	if generated != "" {
		banner := strings.Repeat("=", 60)
		fmt.Fprintf(os.Stderr, "\n%s\n  NotifyCenter admin password (shown once): %s\n  Change it in the admin panel, or run: notifycenter passwd\n%s\n\n",
			banner, generated, banner)
	}

	srv, err := server.New(cfg, st, an, log, web.FS, version)
	if err != nil {
		return err
	}
	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	httpSrv.RegisterOnShutdown(srv.Shutdown)

	go srv.Run(ctx)

	errc := make(chan error, 1)
	go func() {
		scheme := "http"
		if cfg.TLSCert != "" {
			scheme = "https"
		}
		log.Info("NotifyCenter started", "version", version, "addr", cfg.Addr, "data", cfg.DataDir,
			"admin", scheme+"://"+displayAddr(cfg.Addr)+"/admin/")
		if cfg.TLSCert != "" {
			errc <- httpSrv.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
		} else {
			errc <- httpSrv.ListenAndServe()
		}
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			log.Warn("shutdown", "error", err)
		}
		srv.Drain(5 * time.Second)
	}
	return nil
}

func displayAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "localhost" + addr
	}
	return addr
}

func passwd(args []string) error {
	fs := flag.NewFlagSet("passwd", flag.ContinueOnError)
	dataDir := fs.String("data", envOr("NC_DATA_DIR", "./data"), "directory for the database (NC_DATA_DIR)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	password := fs.Arg(0)
	generated := password == ""
	if generated {
		password = server.GeneratePassword()
	}
	cfg := config.Config{DataDir: *dataDir}
	st, err := store.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()
	if err := server.SetAdminPassword(context.Background(), st, password); err != nil {
		return err
	}
	if generated {
		fmt.Println("New admin password:", password)
	} else {
		fmt.Println("Admin password updated.")
	}
	fmt.Println("All admin sessions were signed out. If NC_ADMIN_PASSWORD is set, it replaces this password at the next start.")
	return nil
}

// twoFactorOff turns the two-step sign-in off, for the owner or for the
// member whose user name is given.
func twoFactorOff(args []string) error {
	fs := flag.NewFlagSet("2fa-off", flag.ContinueOnError)
	dataDir := fs.String("data", envOr("NC_DATA_DIR", "./data"), "directory for the database (NC_DATA_DIR)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := config.Config{DataDir: *dataDir}
	st, err := store.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()
	user := fs.Arg(0)
	if err := server.ResetTwoFactor(context.Background(), st, user); errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("no member has the user name %q", user)
	} else if err != nil {
		return err
	}
	if user == "" {
		user = "the owner"
	}
	fmt.Println("The two-step sign-in is off for " + user + ". They sign in with the password alone and can set it up again in the panel.")
	return nil
}

// backupCmd writes a backup now, into the given folder or the backup
// folder of the data directory. The server can keep running.
func backupCmd(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	dataDir := fs.String("data", envOr("NC_DATA_DIR", "./data"), "directory of the database (NC_DATA_DIR)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg := config.Config{DataDir: *dataDir}
	dir := fs.Arg(0)
	if dir == "" {
		dir = envOr("NC_BACKUP_DIR", filepath.Join(*dataDir, "backups"))
	}
	if _, err := os.Stat(cfg.DBPath()); err != nil {
		return fmt.Errorf("no database in %s: %w", *dataDir, err)
	}
	st, err := store.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()
	an, err := analytics.Open(cfg.AnalyticsPath())
	if err != nil {
		return err
	}
	defer an.Close()
	name, size, err := server.MakeBackup(context.Background(), st, an, dir, version, time.Now())
	if err != nil {
		return err
	}
	fmt.Printf("Backup written: %s (%s)\n", filepath.Join(dir, name), humanSize(size))
	return nil
}

// restoreCmd puts the databases of a backup into the data directory. The
// databases that are there are kept next to them under another name.
func restoreCmd(args []string) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	dataDir := fs.String("data", envOr("NC_DATA_DIR", "./data"), "directory of the database (NC_DATA_DIR)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("name the backup file: notifycenter restore notifycenter-20261207-030000.tar.gz")
	}
	// A running server would go on writing to the files it has open, and
	// the restored data would be lost or mixed with them.
	cfg := config.Config{DataDir: *dataDir}
	if store.InUse(cfg.DBPath()) || store.InUse(cfg.AnalyticsPath()) {
		return errors.New("the server is running on this data; stop it first, then restore")
	}
	_, statErr := os.Stat(cfg.DBPath())
	had := statErr == nil
	aside := ".before-restore-" + time.Now().UTC().Format("20060102-150405")
	m, err := backup.Extract(fs.Arg(0), *dataDir, aside)
	if err != nil {
		return err
	}
	made := "an unknown time"
	if !m.CreatedAt.IsZero() {
		made = m.CreatedAt.Local().Format("2006-01-02 15:04")
	}
	fmt.Printf("Restored the backup from %s (made by NotifyCenter %s) into %s.\n", made, m.Version, *dataDir)
	if had {
		fmt.Println("The databases that were there are kept with \"" + aside + "\" added to their names.")
	}
	fmt.Println("Start the server now.")
	return nil
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}

func healthcheck(args []string) error {
	fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	addr := fs.String("addr", envOr("NC_ADDR", ":8080"), "server address (NC_ADDR)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return healthy(*addr)
}

// healthy asks the server at addr whether it is well.
func healthy(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	scheme := "http"
	if envOr("NC_TLS_CERT", "") != "" {
		scheme = "https"
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(scheme + "://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy: HTTP %d", resp.StatusCode)
	}
	return nil
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
