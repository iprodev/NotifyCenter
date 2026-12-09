package server

import (
	"net/http"
	"sort"
	"strings"
	"testing"
)

func TestUserPropertiesAndPlaceholders(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	sk := []string{"Authorization", "Bearer " + a.sk}
	fake := newFakePushService(t)
	e.usePushHTTP(fake.srv.Client())
	sara := e.subscribeBrowser(t, a, fake, "42", "/sara")

	// From the server.
	r := e.do("PUT", "/v1/users/42/properties", map[string]any{"name": "Sara", "plan": "pro", "age": 31, "vip": true}, sk...)
	// Numbers and booleans come back as numbers and booleans.
	if p := r.json(t)["props"].(map[string]any); r.code != http.StatusOK || p["name"] != "Sara" || p["age"] != 31.0 || p["vip"] != true {
		t.Fatalf("set: %d %s", r.code, r.body)
	}
	for _, bad := range []map[string]any{{"Bad Key": "x"}, {"name": map[string]any{"first": "x"}}, {"name": strings.Repeat("x", 201)}} {
		if r := e.do("PUT", "/v1/users/42/properties", bad, sk...); r.code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d", bad, r.code)
		}
	}
	// From the site; null removes.
	r = e.do("POST", "/v1/identify", map[string]any{"user": "42", "props": map[string]any{"city": "Malmö", "vip": nil}}, "X-App-Key", a.pk)
	if p := r.json(t)["props"].(map[string]any); r.code != http.StatusOK || p["city"] != "Malmö" || p["vip"] != nil || p["plan"] != "pro" {
		t.Fatalf("identify: %d %s", r.code, r.body)
	}
	if r := e.do("POST", "/v1/identify", map[string]any{"user": "42", "props": map[string]any{}}, "X-App-Key", a.pk); r.code != http.StatusBadRequest {
		t.Fatalf("empty identify: %d", r.code)
	}
	e.do("PUT", "/v1/users/7/properties", map[string]any{"plan": "free", "age": 19}, sk...)
	e.do("PUT", "/v1/users/8/properties", map[string]any{"name": "A&B"}, sk...)
	got := e.do("GET", "/v1/users/42/properties", nil, sk...).json(t)["props"].(map[string]any)
	if len(got) != 4 {
		t.Fatalf("read: %v", got)
	}

	// Placeholders in the title, text, link and buttons, with fallbacks.
	n := e.publish(a, map[string]any{"title": "Hi {{name|there}}!", "body": "Your {{ plan }} plan{{missing}}", "url": "/u?n={{name}}", "push": true,
		"actions":      []any{map[string]any{"label": "Upgrade {{name}}", "url": "/up/{{plan|none}}"}},
		"translations": map[string]any{"fa": map[string]any{"title": "سلام {{name|دوست عزیز}}"}},
		"variants":     []any{map[string]any{"title": "Hello {{name|there}}!"}}})
	first := func(q string) map[string]any { return e.inbox(a, q)["items"].([]any)[0].(map[string]any) }
	it := first("user=42")
	if tt := it["title"].(string); (tt != "Hi Sara!" && tt != "Hello Sara!") || it["text"] != "Your pro plan" || it["url"] != "/u?n=Sara" {
		t.Fatalf("for Sara: %v", it)
	}
	if act := it["actions"].([]any)[0].(map[string]any); act["label"] != "Upgrade Sara" || act["url"] != "/up/pro" {
		t.Fatalf("button: %v", act)
	}
	if it := first("user=nobody"); !strings.HasSuffix(it["title"].(string), " there!") || it["text"] != "Your  plan" || it["url"] != "/u?n=" {
		t.Fatalf("for an unknown user: %v", it)
	}
	if it := first("user=8"); it["url"] != "/u?n=A%26B" {
		t.Fatalf("values in links are escaped: %v", it["url"])
	}
	if it := first("user=nobody&locale=fa"); it["title"] != "سلام دوست عزیز" {
		t.Fatalf("translated fallback: %v", it["title"])
	}
	if it := first("user=42&locale=fa"); it["title"] != "سلام Sara" {
		t.Fatalf("translated: %v", it["title"])
	}
	// The push says the same.
	e.pushNow()
	pushed := fake.take("/sara")
	if len(pushed) != 1 {
		t.Fatalf("pushes: %d", len(pushed))
	}
	if msg := sara.open(t, pushed[0]); !strings.HasSuffix(msg["title"].(string), " Sara!") || msg["body"] != "Your pro plan" {
		t.Fatalf("push: %v", msg)
	}
	// The preview fills them for a user, or shows the fallbacks.
	prev := func(q string) string {
		return e.do("POST", "/v1/preview"+q, map[string]any{"app": "shop", "title": "Hi {{name|there}}"}, sk...).json(t)["title"].(string)
	}
	if prev("") != "Hi there" || prev("?user=42") != "Hi Sara" {
		t.Fatalf("preview: %q %q", prev(""), prev("?user=42"))
	}
	_ = n

	// Segments by property.
	users := func(cond map[string]any) string {
		cond["type"] = "prop"
		r := e.admin("POST", "/v1/segments/preview", map[string]any{"app": "shop", "rules": map[string]any{"conditions": []any{cond}}})
		if r.code != http.StatusOK {
			t.Fatalf("%v: %d %s", cond, r.code, r.body)
		}
		var out []string
		for _, u := range r.json(t)["sample"].([]any) {
			out = append(out, u.(string))
		}
		sort.Strings(out)
		return strings.Join(out, ",")
	}
	for _, c := range []struct {
		cond map[string]any
		want string
	}{
		{map[string]any{"key": "plan", "value": "pro"}, "42"},
		{map[string]any{"key": "plan", "op": "isNot", "value": "pro"}, "7,8"},
		{map[string]any{"key": "city", "op": "contains", "value": "malm"}, "42"},
		{map[string]any{"key": "age", "op": "gt", "value": "20"}, "42"},
		{map[string]any{"key": "age", "op": "lt", "value": "20"}, "7"},
		{map[string]any{"key": "name", "op": "exists"}, "42,8"},
		{map[string]any{"key": "name", "op": "notExists"}, "7"},
	} {
		if got := users(c.cond); got != c.want {
			t.Errorf("%v: %q, want %q", c.cond, got, c.want)
		}
	}
	for _, bad := range []map[string]any{{"key": "plan"}, {"key": "Plan Name", "value": "x"}, {"key": "age", "op": "gt", "value": "old"}, {"key": "age", "op": "near", "value": "1"}} {
		bad["type"] = "prop"
		if r := e.admin("POST", "/v1/segments/preview", map[string]any{"app": "shop", "rules": map[string]any{"conditions": []any{bad}}}); r.code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d", bad, r.code)
		}
	}

	// Forgetting a user forgets their properties.
	e.do("DELETE", "/v1/users/42/analytics", nil, sk...)
	if p := e.do("GET", "/v1/users/42/properties", nil, sk...).json(t)["props"].(map[string]any); len(p) != 0 {
		t.Fatalf("after deleting: %v", p)
	}
}

func TestIdentifyNeedsTheUserHash(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"requireSignedUsers": true})
	if r := e.do("POST", "/v1/identify", map[string]any{"user": "42", "props": map[string]any{"plan": "pro"}}, "X-App-Key", a.pk); r.code != http.StatusUnauthorized {
		t.Fatalf("without a hash: %d", r.code)
	}
	if p := e.admin("GET", "/v1/users/42/properties?app=shop", nil).json(t)["props"].(map[string]any); len(p) != 0 {
		t.Fatalf("nothing should be stored: %v", p)
	}
}
