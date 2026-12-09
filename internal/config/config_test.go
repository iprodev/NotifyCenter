package config

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseProxies(t *testing.T) {
	got, err := ParseProxies("private, cloudflare, 203.0.113.7, 2001:db8::/48")
	if err != nil {
		t.Fatal(err)
	}
	has := func(ip string) bool {
		a := netip.MustParseAddr(ip)
		for _, p := range got {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	for _, ip := range []string{"127.0.0.1", "::1", "10.1.2.3", "172.20.0.1", "192.168.0.9", "173.245.48.1", "2606:4700::1", "203.0.113.7", "2001:db8:0:1::5"} {
		if !has(ip) {
			t.Errorf("%s should be trusted", ip)
		}
	}
	for _, ip := range []string{"8.8.8.8", "203.0.113.8", "2001:db9::1"} {
		if has(ip) {
			t.Errorf("%s should not be trusted", ip)
		}
	}
	for _, v := range []string{"", "false", "0"} {
		if p, err := ParseProxies(v); err != nil || len(p) != 0 {
			t.Errorf("%q should trust nobody: %v %v", v, p, err)
		}
	}
	if _, err := ParseProxies("yes-please"); err == nil {
		t.Error("an unknown word was accepted")
	}
}

func TestAdminTokenFromFileAndEnv(t *testing.T) {
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte("file-token-0123456789\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NC_ADMIN_TOKEN", "")
	t.Setenv("NC_ADMIN_TOKEN_FILE", file)
	c, err := Parse("serve", nil)
	if err != nil || c.AdminToken != "file-token-0123456789" {
		t.Fatalf("token from file: %q %v", c.AdminToken, err)
	}
	t.Setenv("NC_ADMIN_TOKEN", "env-token-0123456789")
	if c, _ := Parse("serve", nil); c.AdminToken != "env-token-0123456789" {
		t.Fatalf("NC_ADMIN_TOKEN should win: %q", c.AdminToken)
	}
	if _, err := Parse("serve", []string{"--admin-token", "x"}); err == nil {
		t.Fatal("the --admin-token flag puts the token in the process list and should be gone")
	}
}

func TestPublicURLTrimmed(t *testing.T) {
	t.Setenv("NC_PUBLIC_URL", "https://notify.example.com/")
	c, err := Parse("serve", nil)
	if err != nil || c.PublicURL != "https://notify.example.com" {
		t.Fatalf("got %q %v", c.PublicURL, err)
	}
}

func TestProxyHeader(t *testing.T) {
	c, err := Parse("serve", []string{"--proxy-header", "cf-connecting-ip", "--trust-proxy", "cloudflare"})
	if err != nil || c.ProxyHeader != "CF-Connecting-IP" || len(c.Proxies) == 0 {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := Parse("serve", []string{"--proxy-header", "Forwarded"}); err == nil {
		t.Fatal("unknown header accepted")
	}
}

func TestSMTPSettings(t *testing.T) {
	t.Setenv("NC_SMTP_HOST", "smtp.example.com")
	if _, err := Parse("serve", nil); err == nil {
		t.Error("NC_SMTP_HOST without NC_SMTP_FROM was accepted")
	}
	t.Setenv("NC_SMTP_FROM", "notify@example.com")
	t.Setenv("NC_SMTP_PORT", "465")
	t.Setenv("NC_SMTP_PASSWORD", "secret")
	c, err := Parse("serve", nil)
	if err != nil || c.SMTPHost != "smtp.example.com" || c.SMTPPort != 465 || c.SMTPFrom != "notify@example.com" || c.SMTPPassword != "secret" {
		t.Fatalf("got %+v %v", c, err)
	}
	t.Setenv("NC_SMTP_HOST", "")
	if _, err := Parse("serve", nil); err == nil {
		t.Error("NC_SMTP_FROM without NC_SMTP_HOST was accepted")
	}
}

func TestLimitsPerAddress(t *testing.T) {
	t.Setenv("NC_STREAMS_PER_IP", "60")
	t.Setenv("NC_REGISTRATIONS_PER_MINUTE", "120")
	c, err := Parse("notifycenter", []string{"-client-requests-per-minute", "600"})
	if err != nil {
		t.Fatal(err)
	}
	if c.StreamsPerIP != 60 || c.RegistrationsPerMin != 120 || c.ClientRequestsPerMin != 600 {
		t.Fatalf("limits: %d %d %d", c.StreamsPerIP, c.RegistrationsPerMin, c.ClientRequestsPerMin)
	}
	t.Setenv("NC_STREAMS_PER_IP", "0")
	if _, err := Parse("notifycenter", nil); err == nil || !strings.Contains(err.Error(), "NC_STREAMS_PER_IP") {
		t.Fatalf("zero streams per IP: %v", err)
	}
}
