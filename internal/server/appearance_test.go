package server

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestAppearance(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")

	// Validation follows the display type.
	for _, c := range []struct {
		body  map[string]any
		field string
	}{
		{map[string]any{"display": "toast", "title": "x", "appearance": map[string]any{"position": "top"}}, "appearance.position"},
		{map[string]any{"display": "banner", "title": "x", "appearance": map[string]any{"position": "top-end"}}, "appearance.position"},
		{map[string]any{"display": "modal", "title": "x", "appearance": map[string]any{"size": "huge"}}, "appearance.size"},
		{map[string]any{"display": "toast", "title": "x", "appearance": map[string]any{"duration": -1}}, "appearance.duration"},
		{map[string]any{"display": "toast", "title": "x", "appearance": map[string]any{"delay": 99999}}, "appearance.delay"},
	} {
		r := e.do("POST", "/v1/notifications", c.body, "Authorization", "Bearer "+a.sk)
		if r.code != http.StatusUnprocessableEntity || !json.Valid(r.body) || !containsField(r, c.field) {
			t.Errorf("%v: %d %s", c.body, r.code, r.body)
		}
	}

	// Inbox-only notifications have no appearance.
	n := e.publish(a, map[string]any{"display": "inbox", "title": "List only", "appearance": map[string]any{"size": "large"}})
	if ap := n["appearance"].(map[string]any); len(ap) != 0 {
		t.Fatalf("inbox appearance kept: %v", ap)
	}

	// App defaults per display type, merged under each notification's own.
	r := e.admin("PATCH", "/v1/apps/shop", map[string]any{"appearance": map[string]any{
		"toast": map[string]any{"position": "bottom-start", "duration": 10, "size": "small"},
		"modal": map[string]any{"position": "bottom"},
	}})
	if r.code != 200 {
		t.Fatalf("set defaults: %d %s", r.code, r.body)
	}
	if bad := e.admin("PATCH", "/v1/apps/shop", map[string]any{"appearance": map[string]any{"inbox": map[string]any{"size": "small"}}}); bad.code != http.StatusUnprocessableEntity {
		t.Fatalf("defaults for inbox accepted: %d", bad.code)
	}
	plain := e.publish(a, map[string]any{"display": "toast", "title": "Default look"})
	own := e.publish(a, map[string]any{"display": "toast", "title": "Own look", "appearance": map[string]any{"position": "top-center", "duration": 0, "delay": 3}})
	banner := e.publish(a, map[string]any{"display": "banner", "title": "No settings"})

	inbox := e.do("GET", "/v1/inbox?user=u1", nil, "X-App-Key", a.pk).json(t)
	got := map[string]map[string]any{}
	for _, it := range inbox["items"].([]any) {
		m := it.(map[string]any)
		ap, _ := m["appearance"].(map[string]any)
		got[m["id"].(string)] = ap
	}
	if ap := got[plain["id"].(string)]; ap["position"] != "bottom-start" || ap["duration"] != float64(10) || ap["size"] != "small" {
		t.Fatalf("defaults not applied: %v", ap)
	}
	if ap := got[own["id"].(string)]; ap["position"] != "top-center" || ap["duration"] != float64(0) || ap["delay"] != float64(3) || ap["size"] != "small" {
		t.Fatalf("own settings should win field by field: %v", ap)
	}
	if ap, ok := got[banner["id"].(string)]; !ok || ap != nil {
		t.Fatalf("a banner without settings should carry none: %v", ap)
	}

	// Patching one field keeps the others.
	upd := e.do("PATCH", "/v1/notifications/"+own["id"].(string), map[string]any{"appearance": map[string]any{"size": "large"}}, "Authorization", "Bearer "+a.sk)
	if ap := upd.json(t)["appearance"].(map[string]any); upd.code != 200 || ap["position"] != "top-center" || ap["size"] != "large" {
		t.Fatalf("patch: %d %v", upd.code, ap)
	}

	// The preview uses the app defaults too.
	pv := e.admin("POST", "/v1/preview", map[string]any{"app": "shop", "display": "modal", "title": "Hi"}).json(t)
	if ap := pv["appearance"].(map[string]any); ap["position"] != "bottom" {
		t.Fatalf("preview: %v", pv)
	}
	// Defaults can be cleared.
	cleared := e.admin("PATCH", "/v1/apps/shop", map[string]any{"appearance": map[string]any{}}).json(t)
	if len(cleared["appearance"].(map[string]any)) != 0 {
		t.Fatalf("clear defaults: %v", cleared["appearance"])
	}
	// Leaving it out of a patch keeps it.
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"appearance": map[string]any{"banner": map[string]any{"position": "bottom"}}})
	kept := e.admin("PATCH", "/v1/apps/shop", map[string]any{"name": "Shop"}).json(t)
	if kept["appearance"].(map[string]any)["banner"] == nil {
		t.Fatalf("a patch without appearance dropped it: %v", kept)
	}
}

func containsField(r resp, field string) bool {
	var body struct {
		Error struct {
			Fields []struct {
				Field string `json:"field"`
			} `json:"fields"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.body, &body)
	for _, f := range body.Error.Fields {
		if f.Field == field {
			return true
		}
	}
	return false
}
