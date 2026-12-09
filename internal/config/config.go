// Package config reads settings from flags and NC_* environment variables.
// A flag wins over the environment variable of the same setting.
package config

import (
	"errors"
	"flag"
	"fmt"
	"net/netip"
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
	TrustProxy    string         // the NC_TRUST_PROXY value as given
	Proxies       []netip.Prefix // peers allowed to report the client's address
	ProxyHeader   string         // header that carries it; empty means X-Forwarded-For
	RetentionDays int
	PersonalDays  int // notifications for specific users are deleted this long after they start
	DeliveryDays  int // finished push deliveries are deleted this long after they were queued
	AnalyticsDays int // raw page views and events are deleted this long after they happened
	AuditDays     int // the activity log of the panel is kept this long
	SessionTTL    time.Duration
	PollInterval  time.Duration
	MaxStreams    int
	// Limits per client IP (per /64 for IPv6). A classroom or office
	// behind one address shares them.
	StreamsPerIP         int // live streams
	RegistrationsPerMin  int // device registrations and Telegram links
	ClientRequestsPerMin int // other client API requests
	LogLevel             string
	LogFormat            string
	TLSCert              string
	TLSKey               string

	// Push delivery.
	TelegramBotToken string   // overrides the token set in the admin panel
	WebPushContact   string   // overrides the contact set in the admin panel
	PushHosts        []string // extra Web Push service hosts to allow
	PublicURL        string   // address people reach the server at, for open links

	// BackupDir is where backups are written; the "backups" folder in the
	// data directory when empty.
	BackupDir string

	// Email. A host here overrides the mail server set in the admin panel.
	SMTPHost     string
	SMTPPort     int
	SMTPSecurity string // tls, starttls or none; empty picks by port
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	SMTPFromName string
}

// DBPath is the location of the SQLite database.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "notifycenter.db") }

// AnalyticsPath is the location of the site statistics database.
func (c Config) AnalyticsPath() string { return filepath.Join(c.DataDir, "analytics.db") }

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
	fs.StringVar(&c.TrustProxy, "trust-proxy", env("NC_TRUST_PROXY", ""), "proxies allowed to report the client IP: true (this machine and private networks), cloudflare, or IPs and CIDRs, comma separated (NC_TRUST_PROXY)")
	fs.StringVar(&c.ProxyHeader, "proxy-header", env("NC_PROXY_HEADER", ""), "header with the client IP: X-Forwarded-For (default), X-Real-IP or CF-Connecting-IP (NC_PROXY_HEADER)")
	fs.IntVar(&c.RetentionDays, "retention-days", envInt("NC_RETENTION_DAYS", 90), "delete notifications this many days after they end or are archived; 0 keeps them (NC_RETENTION_DAYS)")
	fs.IntVar(&c.PersonalDays, "personal-days", envInt("NC_PERSONAL_DAYS", 180), "delete notifications for specific users this many days after they start, even without an end; 0 keeps them (NC_PERSONAL_DAYS)")
	fs.IntVar(&c.DeliveryDays, "delivery-days", envInt("NC_DELIVERY_DAYS", 30), "keep the per-device delivery log this many days; totals stay in the stats; 0 keeps it (NC_DELIVERY_DAYS)")
	fs.IntVar(&c.AnalyticsDays, "analytics-days", envInt("NC_ANALYTICS_DAYS", 90), "keep raw page views and events this many days; daily totals stay; 0 keeps them (NC_ANALYTICS_DAYS)")
	fs.IntVar(&c.AuditDays, "audit-days", envInt("NC_AUDIT_DAYS", 365), "keep the panel's activity log this many days; 0 keeps it (NC_AUDIT_DAYS)")
	fs.DurationVar(&c.SessionTTL, "session-ttl", envDuration("NC_SESSION_TTL", 7*24*time.Hour), "admin session lifetime (NC_SESSION_TTL)")
	fs.DurationVar(&c.PollInterval, "poll-interval", envDuration("NC_POLL_INTERVAL", 60*time.Second), "how often clients without a live stream should poll (NC_POLL_INTERVAL)")
	fs.IntVar(&c.MaxStreams, "max-streams", envInt("NC_MAX_STREAMS", 5000), "maximum open live streams (NC_MAX_STREAMS)")
	fs.IntVar(&c.StreamsPerIP, "streams-per-ip", envInt("NC_STREAMS_PER_IP", 20), "live streams per client IP; clients beyond it poll (NC_STREAMS_PER_IP)")
	fs.IntVar(&c.RegistrationsPerMin, "registrations-per-minute", envInt("NC_REGISTRATIONS_PER_MINUTE", 20), "device registrations and Telegram links per client IP and minute (NC_REGISTRATIONS_PER_MINUTE)")
	fs.IntVar(&c.ClientRequestsPerMin, "client-requests-per-minute", envInt("NC_CLIENT_REQUESTS_PER_MINUTE", 240), "other client API requests per client IP and minute (NC_CLIENT_REQUESTS_PER_MINUTE)")
	fs.StringVar(&c.LogLevel, "log-level", env("NC_LOG_LEVEL", "info"), "debug, info, warn or error (NC_LOG_LEVEL)")
	fs.StringVar(&c.LogFormat, "log-format", env("NC_LOG_FORMAT", "text"), "text or json (NC_LOG_FORMAT)")
	fs.StringVar(&c.TLSCert, "tls-cert", env("NC_TLS_CERT", ""), "TLS certificate file, to serve HTTPS directly (NC_TLS_CERT)")
	fs.StringVar(&c.TLSKey, "tls-key", env("NC_TLS_KEY", ""), "TLS key file (NC_TLS_KEY)")
	fs.StringVar(&c.TelegramBotToken, "telegram-bot-token", env("NC_TELEGRAM_BOT_TOKEN", ""), "Telegram bot token; overrides the admin panel setting (NC_TELEGRAM_BOT_TOKEN)")
	fs.StringVar(&c.WebPushContact, "webpush-contact", env("NC_WEBPUSH_CONTACT", ""), "mailto: or https: contact sent to Web Push services (NC_WEBPUSH_CONTACT)")
	fs.StringVar(&c.PublicURL, "public-url", env("NC_PUBLIC_URL", ""), "public address of this server, e.g. https://notify.example.com, for links in Telegram and webhooks (NC_PUBLIC_URL)")
	fs.StringVar(&c.BackupDir, "backup-dir", env("NC_BACKUP_DIR", ""), "folder for backups; the backups folder in the data directory when empty (NC_BACKUP_DIR)")
	fs.StringVar(&c.SMTPHost, "smtp-host", env("NC_SMTP_HOST", ""), "mail server for notifications by email; overrides the admin panel setting (NC_SMTP_HOST)")
	fs.IntVar(&c.SMTPPort, "smtp-port", envInt("NC_SMTP_PORT", 0), "mail server port; 587, or 465 with tls (NC_SMTP_PORT)")
	fs.StringVar(&c.SMTPSecurity, "smtp-security", env("NC_SMTP_SECURITY", ""), "tls, starttls or none; empty uses TLS on port 465 and STARTTLS elsewhere when offered (NC_SMTP_SECURITY)")
	fs.StringVar(&c.SMTPUsername, "smtp-username", env("NC_SMTP_USERNAME", ""), "mail server user name (NC_SMTP_USERNAME)")
	fs.StringVar(&c.SMTPFrom, "smtp-from", env("NC_SMTP_FROM", ""), "address emails are sent from (NC_SMTP_FROM)")
	fs.StringVar(&c.SMTPFromName, "smtp-from-name", env("NC_SMTP_FROM_NAME", ""), "sender name; the app's name when empty (NC_SMTP_FROM_NAME)")
	pushHosts := fs.String("push-hosts", env("NC_PUSH_ALLOWED_HOSTS", ""), "extra Web Push service hosts to allow, comma separated (NC_PUSH_ALLOWED_HOSTS)")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if fs.NArg() > 0 {
		return c, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	c.AdminToken = env("NC_ADMIN_TOKEN", "")
	if file := env("NC_ADMIN_TOKEN_FILE", ""); file != "" && c.AdminToken == "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return c, fmt.Errorf("NC_ADMIN_TOKEN_FILE: %w", err)
		}
		c.AdminToken = strings.TrimSpace(string(b))
	}
	c.SMTPPassword = env("NC_SMTP_PASSWORD", "")
	if file := env("NC_SMTP_PASSWORD_FILE", ""); file != "" && c.SMTPPassword == "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return c, fmt.Errorf("NC_SMTP_PASSWORD_FILE: %w", err)
		}
		c.SMTPPassword = strings.TrimSpace(string(b))
	}
	for _, h := range strings.Split(*pushHosts, ",") {
		if h = strings.TrimSpace(h); h != "" {
			c.PushHosts = append(c.PushHosts, strings.ToLower(h))
		}
	}
	err := c.validate()
	return c, err
}

func (c *Config) validate() error {
	var errs []error
	proxies, err := ParseProxies(c.TrustProxy)
	if err != nil {
		errs = append(errs, err)
	}
	c.Proxies = proxies
	switch strings.ToLower(c.ProxyHeader) {
	case "", "x-forwarded-for":
		c.ProxyHeader = ""
	case "x-real-ip":
		c.ProxyHeader = "X-Real-IP"
	case "cf-connecting-ip":
		c.ProxyHeader = "CF-Connecting-IP"
	default:
		errs = append(errs, errors.New("NC_PROXY_HEADER must be X-Forwarded-For, X-Real-IP or CF-Connecting-IP"))
	}
	if c.AdminPassword != "" && len(c.AdminPassword) < 8 {
		errs = append(errs, errors.New("NC_ADMIN_PASSWORD must be at least 8 characters"))
	}
	if c.AdminToken != "" && len(c.AdminToken) < 16 {
		errs = append(errs, errors.New("NC_ADMIN_TOKEN must be at least 16 characters"))
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		errs = append(errs, errors.New("set both NC_TLS_CERT and NC_TLS_KEY, or neither"))
	}
	if c.RetentionDays < 0 || c.PersonalDays < 0 || c.DeliveryDays < 0 || c.AnalyticsDays < 0 || c.AuditDays < 0 {
		errs = append(errs, errors.New("NC_RETENTION_DAYS, NC_PERSONAL_DAYS, NC_DELIVERY_DAYS, NC_ANALYTICS_DAYS and NC_AUDIT_DAYS cannot be negative"))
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
	if c.SMTPHost != "" && c.SMTPFrom == "" {
		errs = append(errs, errors.New("NC_SMTP_FROM is required with NC_SMTP_HOST"))
	}
	if c.SMTPHost == "" && (c.SMTPFrom != "" || c.SMTPUsername != "" || c.SMTPPassword != "") {
		errs = append(errs, errors.New("NC_SMTP_HOST is required with the other NC_SMTP_ settings"))
	}
	if c.MaxStreams < 1 {
		errs = append(errs, errors.New("NC_MAX_STREAMS must be at least 1"))
	}
	if c.StreamsPerIP < 1 {
		errs = append(errs, errors.New("NC_STREAMS_PER_IP must be at least 1"))
	}
	if c.RegistrationsPerMin < 1 {
		errs = append(errs, errors.New("NC_REGISTRATIONS_PER_MINUTE must be at least 1"))
	}
	if c.ClientRequestsPerMin < 1 {
		errs = append(errs, errors.New("NC_CLIENT_REQUESTS_PER_MINUTE must be at least 1"))
	}
	return errors.Join(errs...)
}

// privateNets are this machine and the private ranges a reverse proxy on the
// same host, in Docker or on a LAN connects from.
var privateNets = []string{
	"127.0.0.0/8", "::1/128", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7",
}

// cloudflareNets are Cloudflare's edge addresses, from cloudflare.com/ips.
var cloudflareNets = []string{
	"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
	"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
	"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
	"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
	"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
	"2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
}

// ParseProxies reads NC_TRUST_PROXY: empty or false trusts nobody; true (or
// private) trusts this machine and private networks; cloudflare trusts
// Cloudflare's edge; anything else is a list of IPs and CIDRs. Words and
// addresses can be mixed: "private,cloudflare,203.0.113.7".
func ParseProxies(v string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	add := func(list []string) {
		for _, n := range list {
			out = append(out, netip.MustParsePrefix(n))
		}
	}
	for _, part := range strings.Split(v, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		switch part {
		case "", "false", "0", "no", "off":
		case "true", "1", "yes", "on", "private":
			add(privateNets)
		case "cloudflare":
			add(cloudflareNets)
		default:
			if p, err := netip.ParsePrefix(part); err == nil {
				out = append(out, p.Masked())
			} else if a, err := netip.ParseAddr(part); err == nil {
				out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
			} else {
				return nil, fmt.Errorf("NC_TRUST_PROXY: %q is not true, cloudflare, an IP or a CIDR", part)
			}
		}
	}
	return out, nil
}
