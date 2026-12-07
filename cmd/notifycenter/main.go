// Command notifycenter runs the NotifyCenter server.
//
//	notifycenter [serve] [flags]   run the server (default)
//	notifycenter passwd [password] set a new admin password
//	notifycenter 2fa-off [user]    turn off the two-step sign-in of the owner or a member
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
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // quiet hours need time zones on hosts without them

	"github.com/iprodev/notifycenter/internal/analytics"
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

func healthcheck(args []string) error {
	fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	addr := fs.String("addr", envOr("NC_ADDR", ":8080"), "server address (NC_ADDR)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(*addr)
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
