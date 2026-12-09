package server

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/iprodev/notifycenter/internal/config"
)

// A classroom on one Wi-Fi shares an address; the limits per address can
// be raised.
func TestLimitsPerAddress(t *testing.T) {
	// The defaults: 20 streams, and 20 registrations a minute with 10 at once.
	e := newEnv(t)
	for i := range 21 {
		if _, err := e.srv.hub.subscribe("shop", "u", "192.0.2.1"); (err != nil) != (i == 20) {
			t.Fatalf("default stream %d: %v", i+1, err)
		}
	}
	a := e.app("shop")
	fake := newFakePushService(t)
	e.usePushHTTP(fake.srv.Client())
	register := func(e *env, i int) int {
		return e.do("POST", "/v1/push/subscriptions", map[string]any{"user": fmt.Sprint("learner", i), "type": "webpush",
			"subscription": newFakeBrowser().subscription(fmt.Sprintf("%s/%d", fake.srv.URL, i))}, "X-App-Key", a.pk).code
	}
	for i := range 11 {
		if code := register(e, i); (code == http.StatusTooManyRequests) != (i == 10) {
			t.Fatalf("default registration %d: %d", i+1, code)
		}
	}

	// Raised: 40 streams, and 60 registrations a minute with 30 at once.
	e = newEnvWith(t, func(c *config.Config) { c.StreamsPerIP, c.RegistrationsPerMin = 40, 60 })
	for i := range 41 {
		if _, err := e.srv.hub.subscribe("shop", "u", "192.0.2.1"); (err != nil) != (i == 40) {
			t.Fatalf("stream %d: %v", i+1, err)
		}
	}
	if _, err := e.srv.hub.subscribe("shop", "u", "192.0.2.2"); err != nil {
		t.Fatalf("another address: %v", err)
	}
	a = e.app("shop")
	e.usePushHTTP(fake.srv.Client())
	for i := range 31 {
		code := register(e, i)
		if (code == http.StatusTooManyRequests) != (i == 30) {
			t.Fatalf("registration %d: %d", i+1, code)
		}
	}
}
