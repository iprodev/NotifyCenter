package server

import (
	"net/http"
	"testing"
)

// The owner's devices get notifications for everyone by default, not one
// for each user an automation reminds; the app and each device can say
// otherwise.
func TestOwnerDevicesGet(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	fake := newFakePushService(t)
	e.usePushHTTP(fake.srv.Client())

	r := e.admin("GET", "/v1/apps/shop", nil)
	if got := r.json(t)["delivery"].(map[string]any)["ownerDevices"]; got != "everyone" {
		t.Fatalf("a new app's owner devices get %v", got)
	}
	subs := map[string]string{}
	for name, receives := range map[string]string{"phone": "", "laptop": "all", "tablet": "tests"} {
		body := map[string]any{"subscription": newFakeBrowser().subscription(fake.srv.URL + "/" + name), "label": name}
		if receives != "" {
			body["receives"] = receives
		}
		r := e.admin("POST", "/v1/apps/shop/push/owner", body)
		if r.code != http.StatusCreated || r.json(t)["receives"] != nil && r.json(t)["receives"] != receives {
			t.Fatalf("%s: %d %s", name, r.code, r.body)
		}
		subs[name] = r.json(t)["id"].(string)
	}
	user := e.do("POST", "/v1/push/subscriptions", map[string]any{"user": "u1", "type": "webpush",
		"subscription": newFakeBrowser().subscription(fake.srv.URL + "/u1")}, "X-App-Key", a.pk)
	if user.code != http.StatusCreated {
		t.Fatalf("user: %d %s", user.code, user.body)
	}

	got := func(step string, want map[string]int) {
		t.Helper()
		e.pushNow()
		for _, name := range []string{"phone", "laptop", "tablet", "u1"} {
			if n := len(fake.take("/" + name)); n != want[name] {
				t.Errorf("%s: %s got %d pushes, want %d", step, name, n, want[name])
			}
		}
	}
	e.publish(a, map[string]any{"title": "News", "push": true})
	got("for everyone", map[string]int{"phone": 1, "laptop": 1, "u1": 1})
	e.publish(a, map[string]any{"title": "Practise", "push": true, "target": map[string]any{"users": []string{"u1"}}})
	got("for one user", map[string]int{"laptop": 1, "u1": 1})

	// Tests reach every owner device, whatever it gets.
	if r := e.admin("POST", "/v1/apps/shop/push/test", nil); r.code != http.StatusOK {
		t.Fatalf("test: %d %s", r.code, r.body)
	}
	got("a test", map[string]int{"phone": 1, "laptop": 1, "tablet": 1})

	// The app's setting; leaving it out of a later update keeps it.
	if r := e.admin("PATCH", "/v1/apps/shop", map[string]any{"delivery": map[string]any{"ownerDevices": "all"}}); r.code != http.StatusOK {
		t.Fatalf("set all: %d %s", r.code, r.body)
	}
	if r := e.admin("PATCH", "/v1/apps/shop", map[string]any{"delivery": map[string]any{"maxPerDay": 5}}); r.json(t)["delivery"].(map[string]any)["ownerDevices"] != "all" {
		t.Fatalf("ownerDevices after an update without it: %s", r.body)
	}
	e.publish(a, map[string]any{"title": "Again", "push": true, "target": map[string]any{"users": []string{"u1"}}})
	got("for one user, app on all", map[string]int{"phone": 1, "laptop": 1, "u1": 1})

	// One device back to what the app says.
	r = e.admin("PATCH", "/v1/apps/shop/push/subscriptions/"+subs["tablet"], map[string]any{"receives": ""})
	if r.code != http.StatusOK || r.json(t)["receives"] != nil {
		t.Fatalf("follow the app: %d %s", r.code, r.body)
	}
	// Registering the same browser again keeps its choice.
	if r := e.admin("POST", "/v1/apps/shop/push/owner", map[string]any{"subscription": newFakeBrowser().subscription(fake.srv.URL + "/laptop")}); r.json(t)["receives"] != "all" {
		t.Fatalf("laptop registered again: %s", r.body)
	}
	if r := e.admin("PATCH", "/v1/apps/shop", map[string]any{"delivery": map[string]any{"ownerDevices": "tests"}}); r.code != http.StatusOK {
		t.Fatalf("set tests: %d %s", r.code, r.body)
	}
	e.publish(a, map[string]any{"title": "Quiet", "push": true})
	got("app on tests", map[string]int{"laptop": 1, "u1": 1})

	for _, c := range []struct {
		path string
		body map[string]any
		code int
	}{
		{"/v1/apps/shop", map[string]any{"delivery": map[string]any{"ownerDevices": "some"}}, http.StatusUnprocessableEntity},
		{"/v1/apps/shop/push/subscriptions/" + subs["phone"], map[string]any{"receives": "nothing"}, http.StatusUnprocessableEntity},
		{"/v1/apps/shop/push/subscriptions/" + user.json(t)["id"].(string), map[string]any{"receives": "all"}, http.StatusConflict},
		{"/v1/apps/shop/push/subscriptions/sub_nope", map[string]any{"receives": "all"}, http.StatusNotFound},
	} {
		if r := e.admin("PATCH", c.path, c.body); r.code != c.code {
			t.Errorf("PATCH %s %v: %d %s, want %d", c.path, c.body, r.code, r.body, c.code)
		}
	}
}
