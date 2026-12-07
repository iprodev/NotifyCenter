package server

import (
	"encoding/csv"
	"net/http"
	"strings"
	"testing"
	"time"
)

func ints(v any) []int {
	list, _ := v.([]any)
	out := make([]int, len(list))
	for i, x := range list {
		out[i] = int(x.(float64))
	}
	return out
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestFunnelsAPI(t *testing.T) {
	e := newStatsEnv(t)
	other := e.app("blog")
	e.hit("a", view("/"), view("/pricing"), did("signup"))
	e.hit("b", view("/"), view("/pricing/team"))
	e.hit("c", view("/"))
	e.flush()

	steps := []map[string]any{{"type": "page", "path": "/"}, {"type": "page", "path": "/pricing", "match": "prefix"}, {"type": "event", "event": "signup"}}
	sk := []string{"Authorization", "Bearer " + e.a.sk}
	for _, bad := range []map[string]any{
		{"name": "", "steps": steps},
		{"name": "One step", "steps": steps[:1]},
		{"name": "Bad step", "steps": []map[string]any{{"type": "page", "path": "pricing"}, {"type": "event", "event": "signup"}}},
	} {
		if r := e.do("POST", "/v1/funnels", bad, sk...); r.code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d %s", bad["name"], r.code, r.body)
		}
	}
	// Trying steps before saving them.
	pre := e.do("POST", "/v1/funnels/preview?days=7", map[string]any{"steps": steps}, sk...)
	if got := ints(pre.json(t)["result"].(map[string]any)["visitors"]); pre.code != http.StatusOK || !sameInts(got, []int{3, 2, 1}) {
		t.Fatalf("preview: %d %s", pre.code, pre.body)
	}
	created := e.do("POST", "/v1/funnels", map[string]any{"name": "Signup", "steps": steps}, sk...)
	if created.code != http.StatusCreated {
		t.Fatalf("create: %d %s", created.code, created.body)
	}
	id := created.json(t)["id"].(string)
	got := e.do("GET", "/v1/funnels/"+id, nil, sk...).json(t)
	res := got["result"].(map[string]any)
	if got["name"] != "Signup" || len(got["steps"].([]any)) != 3 || !sameInts(ints(res["visitors"]), []int{3, 2, 1}) || got["keptDays"] == nil {
		t.Fatalf("get: %v", got)
	}
	if res["from"] != e.clock.Now().AddDate(0, 0, -29).Format("2006-01-02") || res["to"] != e.clock.Now().Format("2006-01-02") {
		t.Errorf("default period: %v to %v", res["from"], res["to"])
	}
	// Changing it, and the list.
	upd := e.do("PATCH", "/v1/funnels/"+id, map[string]any{"name": "Signup funnel", "steps": steps[:2]}, sk...)
	if upd.code != http.StatusOK || upd.json(t)["name"] != "Signup funnel" || len(upd.json(t)["steps"].([]any)) != 2 {
		t.Fatalf("update: %d %s", upd.code, upd.body)
	}
	if list := e.do("GET", "/v1/funnels", nil, sk...).json(t)["items"].([]any); len(list) != 1 {
		t.Fatalf("list: %v", list)
	}
	if list := e.admin("GET", "/v1/funnels?app=blog", nil).json(t)["items"].([]any); len(list) != 0 {
		t.Errorf("another app's list: %v", list)
	}
	// Another app's key cannot see it.
	if r := e.do("GET", "/v1/funnels/"+id, nil, "Authorization", "Bearer "+other.sk); r.code != http.StatusNotFound {
		t.Errorf("another app's key: %d", r.code)
	}
	if r := e.do("GET", "/v1/funnels/"+id+"?days=900", nil, sk...); r.code != http.StatusBadRequest {
		t.Errorf("too many days: %d", r.code)
	}
	if r := e.do("DELETE", "/v1/funnels/"+id, nil, sk...); r.code != http.StatusNoContent {
		t.Fatalf("delete: %d", r.code)
	}
	if r := e.do("GET", "/v1/funnels/"+id, nil, sk...); r.code != http.StatusNotFound {
		t.Errorf("after delete: %d", r.code)
	}
}

func TestRetentionAPI(t *testing.T) {
	e := newStatsEnv(t)
	e.hit("a", view("/"))
	e.hit("b", view("/"))
	e.flush()
	e.clock.Add(7 * 24 * time.Hour)
	e.hit("a", view("/"))
	e.hit("c", view("/"))
	e.flush()
	r := e.admin("GET", "/v1/analytics/retention?app=shop&weeks=2", nil)
	weeks, _ := r.json(t)["weeks"].([]any)
	if r.code != http.StatusOK || len(weeks) != 2 {
		t.Fatalf("retention: %d %s", r.code, r.body)
	}
	first, second := weeks[0].(map[string]any), weeks[1].(map[string]any)
	if first["users"] != float64(2) || !sameInts(ints(first["returned"]), []int{2, 1}) || second["users"] != float64(1) || !sameInts(ints(second["returned"]), []int{1}) {
		t.Errorf("cohorts: %v", weeks)
	}
	if r := e.admin("GET", "/v1/analytics/retention?app=shop&weeks=99", nil); r.code != http.StatusBadRequest {
		t.Errorf("too many weeks: %d", r.code)
	}
	if r := e.admin("GET", "/v1/analytics/retention", nil); r.code != http.StatusBadRequest {
		t.Errorf("no app: %d", r.code)
	}
}

func TestExportCSV(t *testing.T) {
	e := newStatsEnv(t)
	e.hit("a", view("/"), view("/pricing"), did("signup"))
	e.hit("b", view("/"))
	e.flush()
	e.publish(e.a, map[string]any{"title": "=HYPERLINK(\"http://evil\")", "push": true})
	e.publish(e.a, map[string]any{"title": "تخفیف, «ویژه»"})

	read := func(what string) (http.Header, [][]string) {
		t.Helper()
		r := e.admin("GET", "/v1/export?app=shop&days=7&what="+what, nil)
		if r.code != http.StatusOK {
			t.Fatalf("%s: %d %s", what, r.code, r.body)
		}
		body := string(r.body)
		if !strings.HasPrefix(body, "\xEF\xBB\xBF") {
			t.Errorf("%s: no byte order mark", what)
		}
		rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, "\xEF\xBB\xBF"))).ReadAll()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		return r.header, rows
	}
	h, days := read("days")
	today := e.clock.Now().Format("2006-01-02")
	if !strings.HasPrefix(h.Get("Content-Type"), "text/csv") || !strings.Contains(h.Get("Content-Disposition"), `filename="shop-days-`) {
		t.Errorf("headers: %v", h)
	}
	if len(days) != 8 || strings.Join(days[0], ",") != "day,visitors,pageviews,visits,events" || days[7][0] != today || days[7][2] != "3" || days[7][4] != "1" {
		t.Errorf("days: %v", days)
	}
	if _, pages := read("page"); len(pages) != 3 || strings.Join(pages[0], ",") != "page,pageviews" || strings.Join(pages[1], ",") != "/,2" {
		t.Errorf("pages: %v", pages)
	}
	if _, events := read("event"); len(events) != 2 || events[1][0] != "signup" || events[1][1] != "1" {
		t.Errorf("events: %v", events)
	}
	_, ns := read("notifications")
	if len(ns) != 3 || ns[0][1] != "title" {
		t.Fatalf("notifications: %v", ns)
	}
	// Commas and quotes survive; a title that looks like a formula is defused.
	// The two were published in the same instant, so either can come first.
	pushed := map[string]string{ns[1][1]: ns[1][7], ns[2][1]: ns[2][7]}
	if pushed["تخفیف, «ویژه»"] != "false" || pushed["'=HYPERLINK(\"http://evil\")"] != "true" {
		t.Errorf("titles: %q", pushed)
	}
	if r := e.admin("GET", "/v1/export?app=shop&what=passwords", nil); r.code != http.StatusBadRequest {
		t.Errorf("unknown export: %d", r.code)
	}
	if r := e.do("GET", "/v1/export?what=days", nil, "X-App-Key", e.a.pk); r.code != http.StatusUnauthorized {
		t.Errorf("a public key exported: %d", r.code)
	}
}
