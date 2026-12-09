package server

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func practised(props map[string]any) map[string]any {
	return map[string]any{"type": "event", "name": "practice", "props": props}
}

// An app that sends practice {lang, collection, level, cards} sees it by
// lang and by collection, and targets "did practice with lang=fa in 7 days".
func TestEventsByProperty(t *testing.T) {
	e := newStatsEnv(t)
	e.hit("a", practised(map[string]any{"lang": "fa", "collection": "b_colours", "level": 1, "cards": 12}),
		practised(map[string]any{"lang": "fa", "collection": "a_numbers", "level": 2, "cards": 8}))
	e.hit("b", practised(map[string]any{"lang": "ar", "collection": "b_colours", "level": 1, "cards": 20}))
	e.hit("c", practised(map[string]any{"lang": "fa", "collection": "b_colours", "level": 3, "cards": 5}))
	e.hit("d", map[string]any{"type": "event", "name": "practice"})
	e.flush()

	r := e.admin("GET", "/v1/analytics/events/practice?app=shop&by=lang&days=7", nil)
	if r.code != http.StatusOK {
		t.Fatalf("by lang: %d %s", r.code, r.body)
	}
	b := r.json(t)
	rows := b["rows"].([]any)
	first := rows[0].(map[string]any)
	if b["by"] != "lang" || b["event"] != "practice" || len(b["days"].([]any)) != 7 || b["keptDays"] == nil ||
		b["total"].(map[string]any)["hits"] != 5.0 || len(rows) != 3 || first["value"] != "fa" || first["hits"] != 3.0 || first["visitors"] != 2.0 ||
		rows[2].(map[string]any)["value"] != nil {
		t.Fatalf("by lang: %s", r.body)
	}
	if daily := first["daily"].([]any); len(daily) != 7 || daily[6] != 3.0 {
		t.Fatalf("daily: %v", daily)
	}
	r = e.admin("GET", "/v1/analytics/events/practice?app=shop&by=collection&where=lang:fa", nil)
	if rows := r.json(t)["rows"].([]any); r.code != http.StatusOK || len(rows) != 2 || rows[0].(map[string]any)["value"] != "b_colours" || rows[0].(map[string]any)["hits"] != 2.0 {
		t.Fatalf("by collection in Persian: %s", r.body)
	}
	// The app's own key reads it too; viewers are allowed, apps' public keys not.
	if r := e.do("GET", "/v1/analytics/events/practice?by=level", nil, "Authorization", "Bearer "+e.a.sk); r.code != http.StatusOK || len(r.json(t)["rows"].([]any)) != 4 {
		t.Fatalf("with the app's key: %d %s", r.code, r.body)
	}
	if r := e.do("GET", "/v1/analytics/events/practice?app=shop", nil, "X-App-Key", e.a.pk); r.code != http.StatusUnauthorized {
		t.Fatalf("with the public key: %d", r.code)
	}
	for _, bad := range []string{"by=has%22quote", "where=lang", "where=:fa", "match=fuzzy", "days=0", "where=a:1&where=b:1&where=c:1&where=d:1&where=e:1&where=f:1"} {
		if r := e.admin("GET", "/v1/analytics/events/practice?app=shop&"+bad, nil); r.code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, r.code)
		}
	}
	if r := e.admin("GET", "/v1/analytics/events/"+url.PathEscape("no/such")+"?app=shop", nil); r.code != http.StatusNotFound && r.code != http.StatusBadRequest {
		t.Errorf("a bad event name: %d", r.code)
	}

	r = e.admin("GET", "/v1/analytics/events/practice/props?app=shop", nil)
	keys := map[string]map[string]any{}
	for _, k := range r.json(t)["props"].([]any) {
		m := k.(map[string]any)
		keys[m["key"].(string)] = m
	}
	if r.code != http.StatusOK || r.json(t)["sampled"] != 4.0 || len(keys) != 4 || keys["lang"]["events"] != 4.0 || keys["lang"]["top"].([]any)[0] != "fa" {
		t.Fatalf("props: %d %s", r.code, r.body)
	}

	// CSV: per value, and per day without by.
	csv := e.admin("GET", "/v1/export?app=shop&what=event&event=practice&by=lang&days=7", nil)
	if lines := strings.Split(strings.TrimPrefix(string(csv.body), "\xEF\xBB\xBF"), "\r\n"); csv.code != http.StatusOK || lines[0] != "lang,count,visitors,value" || lines[1] != "fa,3,2,0" || lines[3] != "(not set),1,1,0" ||
		!strings.Contains(csv.header.Get("Content-Disposition"), "event-practice-by-lang") {
		t.Fatalf("csv: %d %q %v", csv.code, csv.body, csv.header)
	}
	csv = e.admin("GET", "/v1/export?app=shop&what=event&event=practice&where=lang:fa&days=2", nil)
	if lines := strings.Split(strings.TrimPrefix(string(csv.body), "\xEF\xBB\xBF"), "\r\n"); lines[0] != "day,practice,value" || !strings.HasSuffix(lines[2], ",3,") || lines[3] != "total,3,0" {
		t.Fatalf("csv per day: %q", csv.body)
	}
	if csv := e.admin("GET", "/v1/export?app=shop&what=event", nil); !strings.HasPrefix(strings.TrimPrefix(string(csv.body), "\xEF\xBB\xBF"), "event,count,value") {
		t.Fatalf("the list of events stays: %q", csv.body)
	}

	// A segment of who practised in Persian.
	seg := e.admin("POST", "/v1/segments", map[string]any{"app": "shop", "name": "Persian learners", "rules": map[string]any{
		"conditions": []any{map[string]any{"type": "did", "event": "practice", "props": map[string]any{"lang": "fa"}, "days": 7}}}})
	if seg.code != http.StatusCreated {
		t.Fatalf("segment: %d %s", seg.code, seg.body)
	}
	id := seg.json(t)["id"].(string)
	got := e.admin("GET", "/v1/segments/"+id+"?users=10", nil).json(t)
	if users := got["users"].([]any); len(users) != 2 || users[0] != "a" || users[1] != "c" {
		t.Fatalf("members: %v", got)
	}
	// Replacing the rules does not keep the old condition's properties.
	r = e.admin("PATCH", "/v1/segments/"+id, map[string]any{"rules": map[string]any{
		"conditions": []any{map[string]any{"type": "did", "event": "practice", "days": 7}}}})
	if c := r.json(t)["rules"].(map[string]any)["conditions"].([]any)[0].(map[string]any); r.code != http.StatusOK || c["props"] != nil {
		t.Fatalf("patched: %d %s", r.code, r.body)
	}
	for _, bad := range []map[string]any{
		{"type": "did", "event": "practice", "props": map[string]any{"lang": map[string]any{"x": 1}}, "days": 7},
		{"type": "did", "event": "practice", "props": map[string]any{"bad key!": "x"}, "days": 7},
		{"type": "did", "event": "practice", "props": map[string]any{"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1}, "days": 7},
		{"type": "did", "event": "practice", "match": "regex", "days": 7},
	} {
		if r := e.admin("POST", "/v1/segments/preview", map[string]any{"app": "shop", "rules": map[string]any{"conditions": []any{bad}}}); r.code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d %s", bad, r.code, r.body)
		}
	}
	// A funnel step with properties.
	f := e.admin("POST", "/v1/funnels/preview?days=7", map[string]any{"app": "shop", "steps": []any{
		map[string]any{"type": "event", "event": "practice", "props": map[string]any{"collection": "b_colours"}},
		map[string]any{"type": "event", "event": "practice", "props": map[string]any{"level": "2"}}}})
	if v := f.json(t)["result"].(map[string]any)["visitors"].([]any); f.code != http.StatusOK || v[0] != 3.0 || v[1] != 1.0 {
		t.Fatalf("funnel: %d %s", f.code, f.body)
	}
}

// Automations start on an event with properties, and a cancelling event
// can have properties and match by the start of its name.
func TestAutomationsByEventProperty(t *testing.T) {
	e := newStatsEnv(t)
	ctx := context.Background()
	run := func() {
		e.flush()
		e.srv.automationsOnce(ctx)
	}
	r := e.admin("POST", "/v1/automations", map[string]any{"app": "shop", "name": "Persian streak",
		"trigger":      map[string]any{"type": "event", "event": "practice", "props": map[string]any{"lang": "fa", "level": 3}},
		"delayMinutes": 30, "unless": "practice", "unlessProps": map[string]any{"lang": "fa"}, "cooldownDays": 0,
		"notification": map[string]any{"title": "Keep going in Persian"}})
	if r.code != http.StatusCreated {
		t.Fatalf("create: %d %s", r.code, r.body)
	}
	auto := r.json(t)
	if tr := auto["trigger"].(map[string]any); tr["props"].(map[string]any)["level"] != 3.0 || auto["unlessProps"].(map[string]any)["lang"] != "fa" || auto["unlessMatch"] != nil {
		t.Fatalf("saved: %s", r.body)
	}
	prefixed := e.admin("POST", "/v1/automations", map[string]any{"app": "shop", "name": "Any lesson",
		"trigger": map[string]any{"type": "event", "event": "lesson", "match": "prefix"}, "cooldownDays": 0,
		"unless": "buy", "unlessMatch": "prefix",
		"notification": map[string]any{"title": "Nice lesson"}, "delayMinutes": 5})
	if prefixed.code != http.StatusCreated || prefixed.json(t)["unlessMatch"] != "prefix" {
		t.Fatalf("prefix: %d %s", prefixed.code, prefixed.body)
	}

	// Only the events with the values start it: x practises Persian at level 3,
	// y Arabic at level 3, z Persian at level 2.
	e.hit("x", practised(map[string]any{"lang": "fa", "level": 3}))
	e.hit("y", practised(map[string]any{"lang": "ar", "level": 3}))
	e.hit("z", practised(map[string]any{"lang": "fa", "level": "2"}))
	// w starts it too but practises Persian again within the half hour; v
	// practises Arabic meanwhile, which does not cancel.
	e.hit("w", practised(map[string]any{"lang": "fa", "level": "3"}))
	e.hit("v", practised(map[string]any{"lang": "fa", "level": 3.0}))
	run()
	e.clock.Add(10 * time.Minute)
	e.hit("w", practised(map[string]any{"lang": "fa", "level": 1}))
	e.hit("v", practised(map[string]any{"lang": "ar", "level": 1}))
	// Lessons: one starts with "lesson", the other not; u buys something.
	e.hit("u", map[string]any{"type": "event", "name": "lesson: verbs"})
	e.hit("t", map[string]any{"type": "event", "name": "lesson: nouns"})
	e.hit("s", map[string]any{"type": "event", "name": "lessons"})
	e.hit("q", map[string]any{"type": "event", "name": "the lesson"})
	run()
	e.clock.Add(2 * time.Minute)
	e.hit("u", map[string]any{"type": "event", "name": "buy: pro"})
	run()
	e.clock.Add(30 * time.Minute)
	run()
	for user, want := range map[string]bool{"x": true, "y": false, "z": false, "w": false, "v": true} {
		if got := inboxTitles(e, user)["Keep going in Persian"]; got != want {
			t.Errorf("%s: got %v, want %v", user, got, want)
		}
	}
	for user, want := range map[string]bool{"u": false, "t": true, "s": true, "q": false} {
		if got := inboxTitles(e, user)["Nice lesson"]; got != want {
			t.Errorf("lesson %s: got %v, want %v", user, got, want)
		}
	}

	// Changing only the trigger's properties replaces them; a new cancelling
	// event drops the old one's properties.
	id := auto["id"].(string)
	r = e.admin("PATCH", "/v1/automations/"+id, map[string]any{"trigger": map[string]any{"props": map[string]any{"lang": "ar"}}})
	tr := r.json(t)["trigger"].(map[string]any)
	if r.code != http.StatusOK || tr["event"] != "practice" || len(tr["props"].(map[string]any)) != 1 || tr["props"].(map[string]any)["lang"] != "ar" {
		t.Fatalf("patch props: %d %s", r.code, r.body)
	}
	r = e.admin("PATCH", "/v1/automations/"+id, map[string]any{"unless": "purchase"})
	if r.code != http.StatusOK || r.json(t)["unless"] != "purchase" || r.json(t)["unlessProps"] != nil {
		t.Fatalf("patch unless: %d %s", r.code, r.body)
	}
	r = e.admin("PATCH", "/v1/automations/"+id, map[string]any{"unless": ""})
	if r.code != http.StatusOK || r.json(t)["unless"] != "" || r.json(t)["unlessProps"] != nil {
		t.Fatalf("no unless: %d %s", r.code, r.body)
	}
	if r := e.admin("PATCH", "/v1/automations/"+id, map[string]any{"unless": "x", "unlessProps": map[string]any{"k": []any{1}}}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("a list as a value: %d", r.code)
	}
	if r := e.admin("PATCH", "/v1/automations/"+id, map[string]any{"trigger": map[string]any{"type": "inactive", "days": 3}}); r.code != http.StatusOK ||
		r.json(t)["trigger"].(map[string]any)["props"] != nil || r.json(t)["trigger"].(map[string]any)["event"] != nil {
		t.Fatalf("a new kind of trigger: %d %s", r.code, r.body)
	}
}
