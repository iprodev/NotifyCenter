// Package config reads settings from flags and NC_* environment variables.
// A flag wins over the environment variable of the same setting.
package config

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config holds every runtime setting.
type Config struct {
	Addr          string
	DataDir       string
	AdminPassword string
	AdminToken    string
	TrustProxy    bool
	RetentionDays int
	PersonalDays  int // notifications for specific users are deleted this long after they start
	DeliveryDays  int // finished push deliveries are deleted this long after they were queued
	SessionTTL    time.Duration
	PollInterval  time.Duration
	MaxStreams    int
	LogLevel      string
	LogFormat     string
	TLSCert       string
	TLSKey        string

	// Push delivery.
	TelegramBotToken string   // overrides the token set in the admin panel
	WebPushContact   string   // overrides the contact set in the admin panel
	PushHosts        []string // extra Web Push service hosts to allow
	PublicURL        string   // address people reach the server at, for open links
}

// DBPath is the location of the SQLite database.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "notifycenter.db") }

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func envInt(key string, def int) int {
	if v := env(key, ""); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envBool(key string, def bool) bool {
	if v := env(key, ""); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v := env(key, ""); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
		if n, err := strconv.Atoi(v); err == nil {
			return time.Duration(n) * time.Second
		}
	}
	return def
}

// Parse builds the configuration from args (without the program name) and
// the environment.
func Parse(name string, args []string) (Config, error) {
	var c Config
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.StringVar(&c.Addr, "addr", env("NC_ADDR", ":8080"), "listen address (NC_ADDR)")
	fs.StringVar(&c.DataDir, "data", env("NC_DATA_DIR", "./data"), "directory for the database (NC_DATA_DIR)")
	fs.StringVar(&c.AdminPassword, "admin-password", env("NC_ADMIN_PASSWORD", ""), "admin panel password; set at every start when given (NC_ADMIN_PASSWORD)")
	fs.StringVar(&c.AdminToken, "admin-token", env("NC_ADMIN_TOKEN", ""), "optional bearer token with full API access (NC_ADMIN_TOKEN)")
	fs.BoolVar(&c.TrustProxy, "trust-proxy", envBool("NC_TRUST_PROXY", false), "read client IPs from proxy headers such as X-Forwarded-For (NC_TRUST_PROXY)")
	fs.IntVar(&c.RetentionDays, "retention-days", envInt("NC_RETENTION_DAYS", 90), "delete notifications this many days after they end or are archived; 0 keeps them (NC_RETENTION_DAYS)")
	fs.IntVar(&c.PersonalDays, "personal-days", envInt("NC_PERSONAL_DAYS", 180), "delete notifications for specific users this many days after they start, even without an end; 0 keeps them (NC_PERSONAL_DAYS)")
	fs.IntVar(&c.DeliveryDays, "delivery-days", envInt("NC_DELIVERY_DAYS", 30), "keep the per-device delivery log this many days; totals stay in the stats; 0 keeps it (NC_DELIVERY_DAYS)")
	fs.DurationVar(&c.SessionTTL, "session-ttl", envDuration("NC_SESSION_TTL", 7*24*time.Hour), "admin session lifetime (NC_SESSION_TTL)")
	fs.DurationVar(&c.PollInterval, "poll-interval", envDuration("NC_POLL_INTERVAL", 60*time.Second), "how often clients without a live stream should poll (NC_POLL_INTERVAL)")
	fs.IntVar(&c.MaxStreams, "max-streams", envInt("NC_MAX_STREAMS", 5000), "maximum open live streams (NC_MAX_STREAMS)")
	fs.StringVar(&c.LogLevel, "log-level", env("NC_LOG_LEVEL", "info"), "debug, info, warn or error (NC_LOG_LEVEL)")
	fs.StringVar(&c.LogFormat, "log-format", env("NC_LOG_FORMAT", "text"), "text or json (NC_LOG_FORMAT)")
	fs.StringVar(&c.TLSCert, "tls-cert", env("NC_TLS_CERT", ""), "TLS certificate file, to serve HTTPS directly (NC_TLS_CERT)")
	fs.StringVar(&c.TLSKey, "tls-key", env("NC_TLS_KEY", ""), "TLS key file (NC_TLS_KEY)")
	fs.StringVar(&c.TelegramBotToken, "telegram-bot-token", env("NC_TELEGRAM_BOT_TOKEN", ""), "Telegram bot token; overrides the admin panel setting (NC_TELEGRAM_BOT_TOKEN)")
	fs.StringVar(&c.WebPushContact, "webpush-contact", env("NC_WEBPUSH_CONTACT", ""), "mailto: or https: contact sent to Web Push services (NC_WEBPUSH_CONTACT)")
	fs.StringVar(&c.PublicURL, "public-url", env("NC_PUBLIC_URL", ""), "public address of this server, e.g. https://notify.example.com, for links in Telegram and webhooks (NC_PUBLIC_URL)")
	pushHosts := fs.String("push-hosts", env("NC_PUSH_ALLOWED_HOSTS", ""), "extra Web Push service hosts to allow, comma separated (NC_PUSH_ALLOWED_HOSTS)")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if fs.NArg() > 0 {
		return c, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	for _, h := range strings.Split(*pushHosts, ",") {
		if h = strings.TrimSpace(h); h != "" {
			c.PushHosts = append(c.PushHosts, strings.ToLower(h))
		}
	}
	return c, c.validate()
}

func (c Config) validate() error {
	var errs []error
	if c.AdminPassword != "" && len(c.AdminPassword) < 8 {
		errs = append(errs, errors.New("NC_ADMIN_PASSWORD must be at least 8 characters"))
	}
	if c.AdminToken != "" && len(c.AdminToken) < 16 {
		errs = append(errs, errors.New("NC_ADMIN_TOKEN must be at least 16 characters"))
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		errs = append(errs, errors.New("set both NC_TLS_CERT and NC_TLS_KEY, or neither"))
	}
	if c.RetentionDays < 0 || c.PersonalDays < 0 || c.DeliveryDays < 0 {
		errs = append(errs, errors.New("NC_RETENTION_DAYS, NC_PERSONAL_DAYS and NC_DELIVERY_DAYS cannot be negative"))
	}
	if c.SessionTTL < time.Minute {
		errs = append(errs, errors.New("NC_SESSION_TTL must be at least one minute"))
	}
	if c.PollInterval < 5*time.Second {
		errs = append(errs, errors.New("NC_POLL_INTERVAL must be at least 5s"))
	}
	if c.WebPushContact != "" && !strings.HasPrefix(c.WebPushContact, "mailto:") && !strings.HasPrefix(c.WebPushContact, "https://") {
		errs = append(errs, errors.New("NC_WEBPUSH_CONTACT must start with mailto: or https://"))
	}
	c.PublicURL = strings.TrimRight(strings.TrimSpace(c.PublicURL), "/")
	if c.PublicURL != "" && !strings.HasPrefix(c.PublicURL, "https://") && !strings.HasPrefix(c.PublicURL, "http://") {
		errs = append(errs, errors.New("NC_PUBLIC_URL must start with https:// or http://"))
	}
	if c.MaxStreams < 1 {
		errs = append(errs, errors.New("NC_MAX_STREAMS must be at least 1"))
	}
	return errors.Join(errs...)
}
