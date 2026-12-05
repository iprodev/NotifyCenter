package push

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPClientRefusesMetadataAddresses(t *testing.T) {
	c := NewHTTPClient(2 * time.Second)
	for _, u := range []string{"http://169.254.169.254/latest/meta-data/", "http://0.0.0.0:1/"} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
		_, err := c.Do(req)
		cancel()
		if err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Errorf("%s: want a refusal, got %v", u, err)
		}
	}
	for addr, refused := range map[string]bool{"[fe80::1]:80": true, "[ff02::1]:80": true, "[::]:80": true, "[::ffff:169.254.169.254]:80": true,
		"[2001:db8::1]:443": false, "[::1]:80": false, "10.0.0.2:80": false} {
		if err := refuseSpecial("tcp", addr, nil); (err != nil) != refused {
			t.Errorf("%s: refused=%v, want %v", addr, err != nil, refused)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	res, err := c.Get(srv.URL)
	if err != nil {
		t.Fatalf("a local receiver should stay reachable: %v", err)
	}
	res.Body.Close()
}
