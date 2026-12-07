package server

import (
	"context"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/config"
)

const testUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

func TestCollect(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	collect := func(body map[string]any, headers ...string) resp {
		t.Helper()
		h := append([]string{"X-App-Key", a.pk, "User-Agent", testUA, "Content-Type", "text/plain"}, headers...)
		return e.do("POST", "/v1/collect", body, h...)
	}
	page := func(url string) map[string]any { return map[string]any{"type": "pageview", "url": url} }

	// Off until the app turns statistics on; the inbox tells the SDK.
	if r := collect(map[string]any{"events": []any{page("https://shop.example/")}}); r.code != http.StatusAccepted || r.json(t)["accepted"] != float64(0) {
		t.Fatalf("collect while off: %d %s", r.code, r.body)
	}
	if e.do("GET", "/v1/inbox?user=u1", nil, "X-App-Key", a.pk).json(t)["analytics"] != nil {
		t.Fatal("the inbox should not ask for statistics while they are off")
	}
	app := e.admin("PATCH", "/v1/apps/shop", map[string]any{"analytics": map[string]any{"enabled": true}}).json(t)
	if an := app["analytics"].(map[string]any); an["enabled"] != true || an["attributionHours"] != float64(24) {
		t.Fatalf("settings: %v", an)
	}
	if e.do("GET", "/v1/inbox?user=u1", nil, "X-App-Key", a.pk).json(t)["analytics"] != true {
		t.Fatal("the inbox should ask for statistics")
	}

	// Bad input is refused; bots are ignored.
	for _, body := range []map[string]any{
		{"events": []any{}},
		{"events": []any{map[string]any{"type": "click"}}},
		{"events": []any{map[string]any{"type": "pageview"}}},
		{"events": []any{map[string]any{"type": "event", "name": "<script>"}}},
		{"events": []any{map[string]any{"type": "event", "name": "x", "props": []int{1}}}},
	} {
		if r := collect(body); r.code != http.StatusBadRequest {
			t.Errorf("%v: %d", body, r.code)
		}
	}
	if r := e.do("POST", "/v1/collect", map[string]any{"events": []any{page("https://shop.example/")}}, "X-App-Key", a.pk, "User-Agent", "Googlebot/2.1"); r.json(t)["accepted"] != float64(0) {
		t.Fatalf("bot counted: %s", r.body)
	}

	// An anonymous visitor, a signed-in user, an app screen and an event.
	collect(map[string]any{"user": "anon-x1", "events": []any{page("https://shop.example/?utm_source=newsletter"), page("https://shop.example/pricing")}})
	collect(map[string]any{"user": "42", "events": []any{
		map[string]any{"type": "pageview", "path": "/home"},
		map[string]any{"type": "event", "name": "purchase", "value": 29, "props": map[string]any{"plan": "pro"}},
	}}, "User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1")
	if err := e.srv.collector.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}

	rep := e.admin("GET", "/v1/analytics?app=shop&days=7", nil).json(t)
	tot := rep["totals"].(map[string]any)
	if tot["visitors"] != float64(2) || tot["pageviews"] != float64(3) || tot["sessions"] != float64(2) || tot["events"] != float64(1) {
		t.Fatalf("totals: %v", tot)
	}
	if u := rep["users"].(map[string]any); u["total"] != float64(1) || u["active"] != float64(1) {
		t.Fatalf("known users (anonymous IDs are not kept without consent): %v", u)
	}
	lists := rep["lists"].(map[string]any)
	if src := lists["source"].([]any); len(src) != 2 {
		t.Fatalf("sources: %v", src)
	}
	if ev := lists["event"].([]any)[0].(map[string]any); ev["value"] != "purchase" || ev["amount"] != float64(29) {
		t.Fatalf("events: %v", ev)
	}
	if rep["current"] != float64(2) || len(rep["days"].([]any)) != 7 {
		t.Fatalf("current and days: %v %d", rep["current"], len(rep["days"].([]any)))
	}

	// An app key sees only its own app; an unknown app is 404.
	if r := e.do("GET", "/v1/analytics?app=other&days=1", nil, "Authorization", "Bearer "+a.sk); r.code != 200 || r.json(t)["app"] != "shop" {
		t.Fatalf("secret key: %d %s", r.code, r.body)
	}
	if r := e.admin("GET", "/v1/analytics?app=nope", nil); r.code != http.StatusNotFound {
		t.Fatalf("unknown app: %d", r.code)
	}
	if r := e.admin("GET", "/v1/analytics?app=shop&days=999", nil); r.code != http.StatusBadRequest {
		t.Fatalf("too many days: %d", r.code)
	}

	// Deleting a user's statistics.
	if r := e.admin("DELETE", "/v1/users/42/analytics?app=shop", nil); r.code != 200 || r.json(t)["removed"] != float64(2) {
		t.Fatalf("delete: %d %s", r.code, r.body)
	}
	if u := e.admin("GET", "/v1/analytics?app=shop&days=7", nil).json(t)["users"].(map[string]any); u["total"] != float64(0) {
		t.Fatalf("after delete: %v", u)
	}
}

func TestCollectIdentity(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"requireSignedUsers": true, "analytics": map[string]any{"enabled": true}})
	send := func(body map[string]any, headers ...string) {
		h := append([]string{"X-App-Key", a.pk, "User-Agent", testUA}, headers...)
		if r := e.do("POST", "/v1/collect", body, h...); r.code != http.StatusAccepted {
			t.Fatalf("collect: %d %s", r.code, r.body)
		}
	}
	ev := []any{map[string]any{"type": "pageview", "url": "https://shop.example/"}}
	send(map[string]any{"user": "42", "userHash": "forged", "events": ev})     // counted, but not as user 42
	send(map[string]any{"user": "anon-dev1", "anonymous": true, "events": ev}) // the site has consent
	e.srv.collector.Flush(context.Background())
	rep := e.admin("GET", "/v1/analytics?app=shop&days=1", nil).json(t)
	if u := rep["users"].(map[string]any); u["total"] != float64(1) {
		t.Fatalf("only the consenting device should be a known user: %v", u)
	}
	if v := rep["totals"].(map[string]any)["visitors"]; v != float64(2) {
		t.Fatalf("visitors: %v", v)
	}

	// The country comes from Cloudflare, and only through a trusted proxy.
	e.srv.px = proxies{nets: mustProxies(t, "192.0.2.1")} // the address tests come from
	send(map[string]any{"events": ev}, "CF-IPCountry", "SE")
	e.srv.px = proxies{}
	send(map[string]any{"events": ev}, "CF-IPCountry", "IR")
	e.srv.collector.Flush(context.Background())
	countries := map[string]float64{}
	for _, row := range e.admin("GET", "/v1/analytics?app=shop&days=1", nil).json(t)["lists"].(map[string]any)["country"].([]any) {
		m := row.(map[string]any)
		countries[m["value"].(string)] = m["hits"].(float64)
	}
	if countries["SE"] != 1 || countries["IR"] != 0 {
		t.Fatalf("countries: %v", countries)
	}
}

func mustProxies(t *testing.T, v string) []netip.Prefix {
	t.Helper()
	p, err := config.ParseProxies(v)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestConversions(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"analytics": map[string]any{"enabled": true, "attributionHours": 2}})
	sale := e.publish(a, map[string]any{"title": "Winter sale", "display": "toast"})
	other := e.publish(a, map[string]any{"title": "Other news"})
	click := func(user, id string) {
		if r := e.do("POST", "/v1/inbox/events", map[string]any{"user": user, "events": []any{map[string]any{"id": id, "type": "click"}}}, "X-App-Key", a.pk); r.code != 200 {
			t.Fatalf("click: %d %s", r.code, r.body)
		}
	}
	buy := func(user string, value float64) {
		r := e.do("POST", "/v1/collect", map[string]any{"user": user, "events": []any{map[string]any{"type": "event", "name": "purchase", "value": value}}},
			"X-App-Key", a.pk, "User-Agent", testUA)
		if r.code != http.StatusAccepted {
			t.Fatalf("collect: %d %s", r.code, r.body)
		}
	}
	// An anonymous visitor and a signed-in user click the sale, then buy.
	click("anon-v1", sale["id"].(string))
	click("42", other["id"].(string))
	e.clock.Add(time.Minute)
	click("42", sale["id"].(string)) // the last click wins
	e.clock.Add(30 * time.Minute)
	buy("anon-v1", 20)
	buy("42", 30)
	// The server confirms another order of user 42.
	r := e.do("POST", "/v1/track", map[string]any{"user": "42", "name": "renewal", "value": 5}, "Authorization", "Bearer "+a.sk)
	if r.code != http.StatusAccepted || r.json(t)["notification"] != sale["id"] {
		t.Fatalf("track: %d %s", r.code, r.body)
	}
	// Someone who never clicked, and a purchase after the window closed.
	buy("anon-v2", 99)
	e.clock.Add(3 * time.Hour)
	buy("42", 40)
	e.srv.collector.Flush(context.Background())

	conv := e.admin("GET", "/v1/notifications/"+sale["id"].(string)+"/conversions", nil).json(t)
	if conv["conversions"] != float64(3) || conv["amount"] != float64(55) || conv["clicked"] != float64(2) || conv["attributionHours"] != float64(2) {
		t.Fatalf("conversions: %v", conv)
	}
	if ev := conv["events"].([]any); len(ev) != 2 || ev[0].(map[string]any)["name"] != "purchase" || ev[0].(map[string]any)["count"] != float64(2) {
		t.Fatalf("by event: %v", ev)
	}
	if c := e.admin("GET", "/v1/notifications/"+other["id"].(string)+"/conversions", nil).json(t); c["conversions"] != float64(0) {
		t.Fatalf("the earlier click should get nothing: %v", c)
	}
	// The report lists notifications by conversions, with their titles.
	rep := e.admin("GET", "/v1/analytics?app=shop&days=1", nil).json(t)
	list := rep["lists"].(map[string]any)["conversion"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["hits"] != float64(3) || rep["titles"].(map[string]any)[sale["id"].(string)] != "Winter sale" {
		t.Fatalf("report: %v %v", list, rep["titles"])
	}

	// Validation of server events.
	for _, body := range []map[string]any{{"name": "x"}, {"user": "42"}, {"user": "42", "events": []any{map[string]any{"type": "pageview", "url": "https://a/"}}}} {
		if r := e.do("POST", "/v1/track", body, "Authorization", "Bearer "+a.sk); r.code != http.StatusBadRequest {
			t.Errorf("%v: %d", body, r.code)
		}
	}
	if r := e.admin("POST", "/v1/track", map[string]any{"user": "42", "name": "x"}); r.code != http.StatusBadRequest {
		t.Errorf("admin without app: %d", r.code)
	}
}

// Events that are still waiting to be written when a user's statistics
// are removed go too, and do not come back with the next write.
func TestDeleteUserAnalyticsTakesWaitingEvents(t *testing.T) {
	e := newStatsEnv(t)
	e.hit("42", view("/pricing"), map[string]any{"type": "event", "name": "purchase"})
	e.hit("43", view("/"))
	// Nothing was written yet.
	r := e.admin("DELETE", "/v1/users/42/analytics?app=shop", nil)
	if r.code != http.StatusOK || r.json(t)["removed"] != float64(2) {
		t.Fatalf("delete: %d %s", r.code, r.body)
	}
	e.flush()
	seg := e.admin("POST", "/v1/segments/preview", map[string]any{"app": "shop", "rules": map[string]any{"match": "all", "conditions": []any{map[string]any{"type": "active", "days": 7}}}})
	if seg.code != http.StatusOK || seg.json(t)["users"] != float64(1) || seg.json(t)["sample"].([]any)[0] != "43" {
		t.Fatalf("who is left: %d %s", seg.code, seg.body)
	}
}
