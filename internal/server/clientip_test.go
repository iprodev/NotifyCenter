package server

import (
	"crypto/tls"
	"net/http/httptest"
	"testing"

	"github.com/iprodev/notifycenter/internal/config"
)

func TestClientIP(t *testing.T) {
	private, _ := config.ParseProxies("true")
	cf, _ := config.ParseProxies("cloudflare,127.0.0.1")
	cases := []struct {
		name   string
		px     proxies
		remote string
		hdr    map[string]string
		want   string
	}{
		{"no proxy trusted ignores headers", proxies{}, "203.0.113.9:5000",
			map[string]string{"X-Forwarded-For": "1.1.1.1", "X-Real-IP": "2.2.2.2", "CF-Connecting-IP": "3.3.3.3"}, "203.0.113.9"},
		{"untrusted peer cannot claim an address", proxies{nets: private}, "203.0.113.9:5000",
			map[string]string{"X-Forwarded-For": "1.1.1.1", "X-Real-IP": "2.2.2.2"}, "203.0.113.9"},
		{"local proxy: rightmost untrusted hop wins", proxies{nets: private}, "127.0.0.1:5000",
			map[string]string{"X-Forwarded-For": "6.6.6.6, 198.51.100.4"}, "198.51.100.4"},
		{"proxy chain skips private hops", proxies{nets: private}, "[::1]:5000",
			map[string]string{"X-Forwarded-For": "6.6.6.6, 198.51.100.4, 10.0.0.2"}, "198.51.100.4"},
		{"X-Real-IP only when there is no X-Forwarded-For", proxies{nets: private}, "10.0.0.5:80",
			map[string]string{"X-Real-IP": "198.51.100.7"}, "198.51.100.7"},
		{"CF-Connecting-IP is ignored by default", proxies{nets: private}, "127.0.0.1:5000",
			map[string]string{"CF-Connecting-IP": "6.6.6.6"}, "127.0.0.1"},
		{"chosen header", proxies{nets: cf, header: "CF-Connecting-IP"}, "173.245.48.10:443",
			map[string]string{"CF-Connecting-IP": "198.51.100.8", "X-Forwarded-For": "6.6.6.6"}, "198.51.100.8"},
		{"chosen header from an untrusted peer", proxies{nets: cf, header: "CF-Connecting-IP"}, "198.51.100.1:443",
			map[string]string{"CF-Connecting-IP": "6.6.6.6"}, "198.51.100.1"},
		{"garbage stops the walk", proxies{nets: private}, "127.0.0.1:1",
			map[string]string{"X-Forwarded-For": "6.6.6.6, nonsense"}, "127.0.0.1"},
		{"mapped IPv4 peer", proxies{nets: private}, "[::ffff:127.0.0.1]:1",
			map[string]string{"X-Forwarded-For": "198.51.100.9"}, "198.51.100.9"},
		{"client inside the private network", proxies{nets: private}, "127.0.0.1:1",
			map[string]string{"X-Forwarded-For": "192.168.1.20"}, "192.168.1.20"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		for k, v := range c.hdr {
			r.Header.Set(k, v)
		}
		if got := c.px.clientIP(r); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestIsHTTPSNeedsTrustedProxy(t *testing.T) {
	private, _ := config.ParseProxies("true")
	px := proxies{nets: private}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "203.0.113.9:1"
	r.Header.Set("X-Forwarded-Proto", "https")
	if px.isHTTPS(r) {
		t.Fatal("a direct client set X-Forwarded-Proto and was believed")
	}
	r.RemoteAddr = "127.0.0.1:1"
	if !px.isHTTPS(r) {
		t.Fatal("the local proxy's X-Forwarded-Proto was ignored")
	}
	r.Header.Del("X-Forwarded-Proto")
	r.TLS = &tls.ConnectionState{}
	if !(proxies{}).isHTTPS(r) {
		t.Fatal("TLS connection not seen as HTTPS")
	}
}

func TestLimitKey(t *testing.T) {
	if limitKey("2001:db8:1:2:aaaa::1") != limitKey("2001:db8:1:2:bbbb::9") {
		t.Fatal("addresses in one /64 should share a limit")
	}
	if limitKey("2001:db8:1:3::1") == limitKey("2001:db8:1:2::1") {
		t.Fatal("different /64s should not share a limit")
	}
	if limitKey("198.51.100.4") != "198.51.100.4" {
		t.Fatal("IPv4 addresses are their own key")
	}
}

func TestPublicAddress(t *testing.T) {
	for base, want := range map[string]bool{
		"https://notify.example.com":  true,
		"https://x.trycloudflare.com": true,
		"https://203.0.113.5":         true,
		"http://notify.example.com":   false,
		"https://localhost:8080":      false,
		"https://127.0.0.1":           false,
		"https://192.168.1.4":         false,
		"https://[::1]":               false,
		"https://intranet":            false,
		"https://box.local":           false,
		"https://app.localhost":       false,
		"https://metadata.internal":   false,
	} {
		if got := publicAddress(base); got != want {
			t.Errorf("publicAddress(%s) = %v, want %v", base, got, want)
		}
	}
}
