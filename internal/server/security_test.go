package server

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/store"
)

func TestNewAppsRequireSignedUsers(t *testing.T) {
	e := newEnv(t)
	app := e.admin("POST", "/v1/apps", map[string]any{"id": "safe"}).json(t)
	if app["requireSignedUsers"] != true {
		t.Fatalf("new apps should require signed users: %v", app)
	}
	pk := app["publicKey"].(string)
	if r := e.do("GET", "/v1/inbox?user=42", nil, "X-App-Key", pk); r.code != http.StatusUnauthorized {
		t.Fatalf("unsigned inbox read: %d %s", r.code, r.body)
	}
	if r := e.do("GET", "/v1/inbox?user=anon-x1", nil, "X-App-Key", pk); r.code != http.StatusOK {
		t.Fatalf("anonymous visitors need no signature: %d %s", r.code, r.body)
	}
	open := e.admin("POST", "/v1/apps", map[string]any{"id": "open", "requireSignedUsers": false}).json(t)
	if open["requireSignedUsers"] != false {
		t.Fatalf("turning it off at creation: %v", open)
	}
}

func TestDevicesPerUserAreCapped(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	for i := 0; i < store.MaxUserDevices+3; i++ {
		e.clock.Add(time.Second)
		r := e.do("POST", "/v1/push/subscriptions", map[string]any{"user": "u1", "type": "fcm", "token": fmt.Sprintf("device-token-%04d", i)},
			"X-App-Key", a.pk, "X-Forwarded-For", fmt.Sprint(i)) // spoofed header: ignored, the limiter still sees one address
		if i < 10 && r.code != http.StatusCreated {
			t.Fatalf("device %d: %d %s", i, r.code, r.body)
		}
		if r.code == http.StatusTooManyRequests {
			e.srv.deviceLimit = newLimiter(100000, 100000) // the burst is spent, as expected; carry on
			i--
			continue
		}
	}
	subs, err := e.st.UserSubscriptions(t.Context(), "shop", "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != store.MaxUserDevices {
		t.Fatalf("devices kept: %d", len(subs))
	}
	for _, s := range subs {
		if s.Address == "device-token-0000" || s.Address == "device-token-0002" {
			t.Fatalf("the oldest devices should be gone: %s", s.Address)
		}
	}
}

func TestDeviceRegistrationIsRateLimited(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	limited := false
	for i := 0; i < 15; i++ {
		r := e.do("POST", "/v1/push/subscriptions", map[string]any{"user": fmt.Sprint("u", i), "type": "fcm", "token": fmt.Sprintf("device-token-%04d", i)}, "X-App-Key", a.pk)
		if r.code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("15 registrations in a row from one address went through")
	}
}

func TestFCMTokenFormat(t *testing.T) {
	for tok, ok := range map[string]bool{
		"fMEP0vJqS0:APA91bHqX-yz_1234567890abcdef": true,
		"short":                       false,
		"has space in the token here": false,
		"<script>alert(1)</script>xx": false,
		"token/with/slashes/12345678": false,
	} {
		if validFCMToken(tok) != ok {
			t.Errorf("validFCMToken(%q) != %v", tok, ok)
		}
	}
}

func TestLoginLockoutIgnoresSpoofedHeaders(t *testing.T) {
	e := newEnv(t)
	if err := SetAdminPassword(t.Context(), e.st, "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	locked := false
	for i := 0; i < 8; i++ {
		r := e.do("POST", "/v1/auth/login", map[string]string{"password": "wrong password"},
			"X-Requested-With", "NotifyCenter", "X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i), "X-Real-IP", fmt.Sprintf("203.0.113.%d", i))
		if r.code == http.StatusTooManyRequests {
			locked = true
			break
		}
	}
	if !locked {
		t.Fatal("changing X-Forwarded-For on each try avoided the lockout")
	}
}

func TestRetentionKeepsRunningPersonalNotifications(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	now := e.clock.Now()
	running := e.publish(a, map[string]any{"title": "Yearly plan", "endsAt": now.AddDate(1, 0, 0), "target": map[string]any{"users": []string{"u1"}}})
	open := e.publish(a, map[string]any{"title": "No end", "target": map[string]any{"users": []string{"u1"}}})
	e.clock.Add(200 * 24 * time.Hour)
	e.srv.purge(t.Context())
	if _, err := e.st.GetNotification(t.Context(), running["id"].(string)); err != nil {
		t.Fatalf("a personal notification that has not ended was deleted: %v", err)
	}
	if _, err := e.st.GetNotification(t.Context(), open["id"].(string)); err == nil {
		t.Fatal("a personal notification without an end outlived NC_PERSONAL_DAYS")
	}
}
