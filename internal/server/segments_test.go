package server

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
)

type statsEnv struct {
	*env
	a testApp
}

func newStatsEnv(t *testing.T) statsEnv {
	e := newEnv(t)
	a := e.app("shop")
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"analytics": map[string]any{"enabled": true}})
	return statsEnv{e, a}
}

func (e statsEnv) hit(user string, events ...map[string]any) {
	e.t.Helper()
	list := make([]any, len(events))
	for i, ev := range events {
		list[i] = ev
	}
	r := e.do("POST", "/v1/collect", map[string]any{"user": user, "events": list}, "X-App-Key", e.a.pk, "User-Agent", testUA)
	if r.code != http.StatusAccepted {
		e.t.Fatalf("collect: %d %s", r.code, r.body)
	}
}

func (e statsEnv) flush() {
	if err := e.srv.collector.Flush(context.Background()); err != nil {
		e.t.Fatal(err)
	}
}

func view(path string) map[string]any {
	return map[string]any{"type": "pageview", "url": "https://shop.example" + path}
}
func did(name string) map[string]any { return map[string]any{"type": "event", "name": name} }

func inboxTitles(e statsEnv, user string) map[string]bool {
	out := map[string]bool{}
	for _, it := range e.do("GET", "/v1/inbox?user="+user, nil, "X-App-Key", e.a.pk).json(e.t)["items"].([]any) {
		out[it.(map[string]any)["title"].(string)] = true
	}
	return out
}

func TestSegmentsAndSending(t *testing.T) {
	e := newStatsEnv(t)
	e.hit("a", view("/"), did("purchase"))
	e.hit("b", view("/pricing"))
	e.hit("c", view("/pricing/team"))
	e.flush()

	rules := map[string]any{"match": "all", "conditions": []any{
		map[string]any{"type": "visited", "path": "/pricing", "match": "prefix", "days": 7},
		map[string]any{"type": "didNot", "event": "purchase", "days": 7},
	}}
	if r := e.admin("POST", "/v1/segments/preview", map[string]any{"app": "shop", "rules": rules}).json(t); r["users"] != float64(2) {
		t.Fatalf("preview: %v", r)
	}
	bad := e.admin("POST", "/v1/segments", map[string]any{"app": "shop", "name": "x", "rules": map[string]any{"conditions": []any{map[string]any{"type": "visited", "days": 7}}}})
	if bad.code != http.StatusUnprocessableEntity {
		t.Fatalf("a path is needed: %d", bad.code)
	}
	seg := e.admin("POST", "/v1/segments", map[string]any{"app": "shop", "name": "Saw pricing, did not buy", "rules": rules}).json(t)
	id := seg["id"].(string)
	if seg["users"] != float64(2) {
		t.Fatalf("segment: %v", seg)
	}
	got := e.admin("GET", "/v1/segments/"+id+"?users=10", nil).json(t)
	if u := got["users"].([]any); len(u) != 2 || u[0] != "b" {
		t.Fatalf("users: %v", got)
	}
	if list := e.do("GET", "/v1/segments?count=1", nil, "Authorization", "Bearer "+e.a.sk).json(t)["items"].([]any); len(list) != 1 || list[0].(map[string]any)["users"] != float64(2) {
		t.Fatalf("list: %v", list)
	}

	// Send to the segment.
	n := e.publish(e.a, map[string]any{"title": "Questions about pricing?", "target": map[string]any{"segment": id}})
	if tg := n["target"].(map[string]any); tg["segment"] != id || tg["segmentUsers"] != float64(2) || len(tg["users"].([]any)) != 0 {
		t.Fatalf("target: %v", tg)
	}
	if !inboxTitles(e, "b")["Questions about pricing?"] || inboxTitles(e, "a")["Questions about pricing?"] {
		t.Fatal("only the segment's users should get it")
	}
	// Editing keeps its users.
	upd := e.do("PATCH", "/v1/notifications/"+n["id"].(string), map[string]any{"title": "Pricing questions?"}, "Authorization", "Bearer "+e.a.sk)
	if upd.code != 200 || !inboxTitles(e, "c")["Pricing questions?"] || inboxTitles(e, "a")["Pricing questions?"] {
		t.Fatalf("edit: %d %s", upd.code, upd.body)
	}
	// Users and a segment do not mix; an empty segment sends nothing.
	if r := e.do("POST", "/v1/notifications", map[string]any{"title": "x", "target": map[string]any{"segment": id, "users": []string{"a"}}}, "Authorization", "Bearer "+e.a.sk); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("both: %d", r.code)
	}
	empty := e.admin("POST", "/v1/segments", map[string]any{"app": "shop", "name": "Nobody", "rules": map[string]any{"conditions": []any{map[string]any{"type": "did", "event": "refund", "days": 7}}}}).json(t)
	if r := e.do("POST", "/v1/notifications", map[string]any{"title": "x", "target": map[string]any{"segment": empty["id"]}}, "Authorization", "Bearer "+e.a.sk); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("empty segment: %d %s", r.code, r.body)
	}
	if r := e.admin("POST", "/v1/notifications/broadcast", map[string]any{"title": "x", "allApps": true, "target": map[string]any{"segment": id}}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("broadcast with a segment: %d", r.code)
	}
	// Another app cannot see or use it.
	other := e.app("blog")
	if r := e.do("GET", "/v1/segments/"+id, nil, "Authorization", "Bearer "+other.sk); r.code != http.StatusNotFound {
		t.Fatalf("other app: %d", r.code)
	}
	if r := e.do("POST", "/v1/notifications", map[string]any{"title": "x", "target": map[string]any{"segment": id}}, "Authorization", "Bearer "+other.sk); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("other app sending: %d", r.code)
	}
	if r := e.admin("DELETE", "/v1/segments/"+id, nil); r.code != http.StatusNoContent {
		t.Fatalf("delete: %d", r.code)
	}
}

func TestAutomations(t *testing.T) {
	e := newStatsEnv(t)
	ctx := context.Background()
	run := func() {
		e.flush()
		e.srv.automationsOnce(ctx)
	}
	welcome := e.admin("POST", "/v1/automations", map[string]any{"app": "shop", "name": "Welcome",
		"trigger": map[string]any{"type": "event", "event": "signup"}, "cooldownDays": 30,
		"notification": map[string]any{"title": "Welcome aboard", "display": "toast"}})
	if welcome.code != http.StatusCreated {
		t.Fatalf("create: %d %s", welcome.code, welcome.body)
	}
	nudge := e.admin("POST", "/v1/automations", map[string]any{"app": "shop", "name": "Pricing nudge",
		"trigger": map[string]any{"type": "pageview", "path": "/pricing"}, "delayMinutes": 60, "unless": "purchase",
		"notification": map[string]any{"title": "Need help choosing a plan?", "ttl": 86400}}).json(t)
	if n := nudge["notification"].(map[string]any); n["ttl"] != float64(86400) {
		t.Fatalf("the template keeps its ttl: %v", n)
	}
	e.admin("POST", "/v1/automations", map[string]any{"app": "shop", "name": "Miss you",
		"trigger":      map[string]any{"type": "inactive", "days": 7},
		"notification": map[string]any{"title": "We miss you"}})
	if r := e.admin("POST", "/v1/automations", map[string]any{"app": "shop", "name": "x", "trigger": map[string]any{"type": "event"}, "notification": map[string]any{"title": "x"}}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("an event name is needed: %d", r.code)
	}
	if r := e.admin("POST", "/v1/automations", map[string]any{"app": "shop", "name": "x", "trigger": map[string]any{"type": "event", "event": "x"}, "notification": map[string]any{}}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("the notification needs a title: %d %s", r.code, r.body)
	}

	// Lapsed users first: seen eight days ago.
	e.hit("old", view("/"))
	e.flush()
	e.clock.Add(8 * 24 * time.Hour)

	// A signup: welcomed at once, but only once in 30 days.
	e.hit("x", did("signup"))
	run()
	if !inboxTitles(e, "x")["Welcome aboard"] {
		t.Fatal("x should be welcomed")
	}
	e.hit("x", did("signup"))
	run()
	if items := e.do("GET", "/v1/inbox?user=x", nil, "X-App-Key", e.a.pk).json(t)["items"].([]any); len(items) != 1 {
		t.Fatalf("the cooldown should stop a second welcome: %d", len(items))
	}
	if inboxTitles(e, "y")["Welcome aboard"] {
		t.Fatal("y did not sign up")
	}

	// Two users look at pricing; one buys within the hour.
	e.hit("y", view("/pricing"))
	e.hit("z", view("/pricing"))
	run()
	e.clock.Add(10 * time.Minute)
	e.hit("y", did("purchase"))
	run()
	if inboxTitles(e, "z")["Need help choosing a plan?"] {
		t.Fatal("the nudge waits an hour")
	}
	e.clock.Add(55 * time.Minute)
	run()
	if !inboxTitles(e, "z")["Need help choosing a plan?"] || inboxTitles(e, "y")["Need help choosing a plan?"] {
		t.Fatal("z gets the nudge; y bought, so not y")
	}

	// The lapsed user is found (the check runs every ten minutes), once.
	e.srv.auto.lastInactive = time.Time{}
	run()
	if !inboxTitles(e, "old")["We miss you"] {
		t.Fatal("the lapsed user should get a message")
	}
	e.srv.auto.lastInactive = time.Time{}
	run()
	if items := e.do("GET", "/v1/inbox?user=old", nil, "X-App-Key", e.a.pk).json(t)["items"].([]any); len(items) != 1 {
		t.Fatalf("only once per absence: %d", len(items))
	}

	// Counts, provenance, and turning one off.
	a := e.admin("GET", "/v1/automations/"+nudge["id"].(string), nil).json(t)
	if a["sent"] != float64(1) || a["pending"] != float64(0) {
		t.Fatalf("nudge: %v", a)
	}
	list := e.admin("GET", "/v1/notifications?app=shop", nil).json(t)["items"].([]any)
	found := false
	for _, it := range list {
		if m := it.(map[string]any); m["title"] == "Need help choosing a plan?" && m["automation"] == nudge["id"] {
			found = true
			starts, _ := time.Parse(time.RFC3339, m["startsAt"].(string))
			ends, _ := time.Parse(time.RFC3339, fmt.Sprint(m["endsAt"]))
			if ends.Sub(starts) != 24*time.Hour {
				t.Fatalf("each send ends a ttl after it is made: %v → %v", m["startsAt"], m["endsAt"])
			}
		}
	}
	if !found {
		t.Fatal("the notification should name its automation")
	}
	off := e.admin("PATCH", "/v1/automations/"+nudge["id"].(string), map[string]any{"enabled": false}).json(t)
	if off["enabled"] != false || off["name"] != "Pricing nudge" {
		t.Fatalf("patch: %v", off)
	}
	e.hit("w", view("/pricing"))
	e.clock.Add(2 * time.Hour)
	run()
	if inboxTitles(e, "w")["Need help choosing a plan?"] {
		t.Fatal("a turned-off automation sends nothing")
	}
	if list := e.do("GET", "/v1/automations", nil, "Authorization", "Bearer "+e.a.sk).json(t)["items"].([]any); len(list) != 3 {
		t.Fatalf("list: %d", len(list))
	}
}
