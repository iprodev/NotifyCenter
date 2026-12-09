package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/iprodev/notifycenter/internal/analytics"
	"github.com/iprodev/notifycenter/internal/config"
	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/store"
)

const adminToken = "test-admin-token-123456"

type env struct {
	t     *testing.T
	srv   *Server
	st    *store.Store
	h     http.Handler
	clock *clock
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, nil)
}

// newEnvWith is newEnv with changes to the configuration.
func newEnvWith(t *testing.T, change func(*config.Config)) *env {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	clk := &clock{now: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}
	st.Now = clk.Now
	cfg := config.Config{
		AdminToken: adminToken, SessionTTL: time.Hour, PollInterval: time.Minute,
		MaxStreams: 100, RetentionDays: 30, PersonalDays: 180, DeliveryDays: 30,
	}
	if change != nil {
		change(&cfg)
	}
	web := fstest.MapFS{
		"admin/index.html":    {Data: []byte("<!doctype html><title>admin</title>")},
		"sdk/notifycenter.js": {Data: []byte("console.log('sdk')")},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	an, err := analytics.Open(filepath.Join(t.TempDir(), "analytics.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { an.Close() })
	an.Now = clk.Now
	srv, err := New(cfg, st, an, log, web, "test")
	if err != nil {
		t.Fatal(err)
	}
	srv.collector.Now = clk.Now
	// Generous limits so tests are not throttled.
	srv.clientLimit = newLimiter(100000, 100000)
	srv.manageLimit = newLimiter(100000, 100000)
	return &env{t: t, srv: srv, st: st, h: srv.Handler(), clock: clk}
}

type resp struct {
	code   int
	header http.Header
	body   []byte
}

func (r resp) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.body, &m); err != nil {
		t.Fatalf("bad JSON %q: %v", r.body, err)
	}
	return m
}

func (e *env) do(method, path string, body any, headers ...string) resp {
	e.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		data, _ := json.Marshal(b)
		rd = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, rd)
	req.RemoteAddr = "192.0.2.1:1234"
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return resp{code: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}
}

func (e *env) admin(method, path string, body any) resp {
	e.t.Helper()
	return e.do(method, path, body, "Authorization", "Bearer "+adminToken)
}

type testApp struct{ id, pk, sk string }

func (e *env) app(id string, origins ...string) testApp {
	e.t.Helper()
	if origins == nil {
		origins = []string{}
	}
	r := e.admin("POST", "/v1/apps", map[string]any{"id": id, "name": strings.ToUpper(id), "allowedOrigins": origins, "requireSignedUsers": false})
	if r.code != http.StatusCreated {
		e.t.Fatalf("create app: %d %s", r.code, r.body)
	}
	m := r.json(e.t)
	return testApp{id: id, pk: m["publicKey"].(string), sk: m["secretKey"].(string)}
}

func (e *env) publish(a testApp, body map[string]any) map[string]any {
	e.t.Helper()
	r := e.do("POST", "/v1/notifications", body, "Authorization", "Bearer "+a.sk)
	if r.code != http.StatusCreated {
		e.t.Fatalf("publish: %d %s", r.code, r.body)
	}
	return r.json(e.t)
}

func (e *env) inbox(a testApp, query string) map[string]any {
	e.t.Helper()
	r := e.do("GET", "/v1/inbox?"+query, nil, "X-App-Key", a.pk)
	if r.code != http.StatusOK {
		e.t.Fatalf("inbox: %d %s", r.code, r.body)
	}
	return r.json(e.t)
}

func titles(m map[string]any) []string {
	var out []string
	for _, it := range m["items"].([]any) {
		out = append(out, it.(map[string]any)["title"].(string))
	}
	return out
}

func equal(a, b []string) bool {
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

func TestAuth(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	b := e.app("blog")

	if r := e.do("GET", "/v1/notifications", nil); r.code != http.StatusUnauthorized {
		t.Fatalf("no credentials: got %d", r.code)
	}
	if r := e.do("GET", "/v1/apps", nil, "Authorization", "Bearer "+a.sk); r.code != http.StatusForbidden {
		t.Fatalf("secret key on admin route: got %d", r.code)
	}
	if r := e.do("GET", "/v1/notifications", nil, "Authorization", "Bearer sk_wrong"); r.code != http.StatusUnauthorized {
		t.Fatalf("wrong secret: got %d", r.code)
	}
	n := e.publish(a, map[string]any{"title": "for shop"})
	if r := e.do("GET", "/v1/notifications/"+n["id"].(string), nil, "Authorization", "Bearer "+b.sk); r.code != http.StatusNotFound {
		t.Fatalf("other app's key must not see the notification: got %d", r.code)
	}
	if r := e.do("POST", "/v1/notifications", map[string]any{"app": "shop", "title": "x"}, "Authorization", "Bearer "+b.sk); r.code != http.StatusForbidden {
		t.Fatalf("publishing to another app: got %d", r.code)
	}
	r := e.do("GET", "/v1/notifications?app=shop", nil, "Authorization", "Bearer "+b.sk)
	if r.code != http.StatusForbidden {
		t.Fatalf("listing another app: got %d", r.code)
	}
	if r := e.do("GET", "/v1/inbox?user=1", nil); r.code != http.StatusUnauthorized {
		t.Fatalf("inbox without key: got %d", r.code)
	}
	if r := e.do("GET", "/v1/inbox?user=1", nil, "X-App-Key", "pk_nope"); r.code != http.StatusUnauthorized {
		t.Fatalf("inbox with bad key: got %d", r.code)
	}
}

func TestValidation(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	r := e.do("POST", "/v1/notifications", map[string]any{
		"title": "", "display": "popup", "level": "fatal", "imageUrl": "javascript:alert(1)",
		"actions": []map[string]any{{"label": "x", "url": "javascript:alert(1)"}},
		"target":  map[string]any{"minVersion": "abc"}, "priority": 1000,
	}, "Authorization", "Bearer "+a.sk)
	if r.code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d %s", r.code, r.body)
	}
	fields := map[string]bool{}
	for _, f := range r.json(t)["error"].(map[string]any)["fields"].([]any) {
		fields[f.(map[string]any)["field"].(string)] = true
	}
	for _, want := range []string{"title", "display", "level", "imageUrl", "actions[0].url", "target.minVersion", "priority"} {
		if !fields[want] {
			t.Errorf("missing error for %s; got %v", want, fields)
		}
	}
	r = e.do("POST", "/v1/notifications", `{"title":"x","typo":1}`, "Authorization", "Bearer "+a.sk)
	if r.code != http.StatusBadRequest || !strings.Contains(string(r.body), "typo") {
		t.Fatalf("unknown field: %d %s", r.code, r.body)
	}
	r = e.admin("POST", "/v1/notifications", map[string]any{"app": "missing", "title": "x"})
	if r.code != http.StatusUnprocessableEntity {
		t.Fatalf("missing app: %d %s", r.code, r.body)
	}
}

func TestDefaultsAndIdempotency(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	n := e.publish(a, map[string]any{"title": "hi"})
	if n["display"] != "inbox" || n["level"] != "info" || n["inbox"] != true || n["dismissible"] != true || n["status"] != "active" {
		t.Fatalf("defaults: %v", n)
	}
	banner := e.publish(a, map[string]any{"title": "b", "display": "banner"})
	if banner["inbox"] != false {
		t.Fatal("banners stay out of the inbox by default")
	}
	ttl := e.publish(a, map[string]any{"title": "t", "ttl": 60})
	if ttl["endsAt"] != "2026-03-01T12:01:00Z" {
		t.Fatalf("ttl: endsAt = %v", ttl["endsAt"])
	}

	first := e.do("POST", "/v1/notifications", map[string]any{"title": "once"}, "Authorization", "Bearer "+a.sk, "Idempotency-Key", "order-1")
	second := e.do("POST", "/v1/notifications", map[string]any{"title": "twice"}, "Authorization", "Bearer "+a.sk, "Idempotency-Key", "order-1")
	if first.code != 201 || second.code != 200 || second.header.Get("Idempotent-Replayed") != "true" {
		t.Fatalf("idempotency: %d %d", first.code, second.code)
	}
	if first.json(t)["id"] != second.json(t)["id"] {
		t.Fatal("replay returned a different notification")
	}
}

func TestTargeting(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	e.publish(a, map[string]any{"title": "everyone"})
	e.publish(a, map[string]any{"title": "users", "target": map[string]any{"users": []string{"u1", "u2"}}})
	e.publish(a, map[string]any{"title": "android", "target": map[string]any{"platforms": []string{"Android"}}})
	e.publish(a, map[string]any{"title": "persian", "target": map[string]any{"locales": []string{"fa"}}})
	e.publish(a, map[string]any{"title": "beta", "target": map[string]any{"tags": []string{"beta"}}})
	// Tags match any of them by default, or all of them.
	e.publish(a, map[string]any{"title": "ios or browser", "target": map[string]any{"tags": []string{"ios", "browser"}}})
	both := e.publish(a, map[string]any{"title": "ios and pro", "target": map[string]any{"tags": []string{"ios", "pro"}, "tagsMatch": "All"}})
	if both["target"].(map[string]any)["tagsMatch"] != "all" {
		t.Fatalf("tagsMatch: %v", both["target"])
	}
	e.publish(a, map[string]any{"title": "new", "target": map[string]any{"minVersion": "2.0"}})
	e.publish(a, map[string]any{"title": "old", "target": map[string]any{"maxVersion": "1.9.9"}})

	cases := []struct {
		query string
		want  []string
	}{
		{"user=u9", []string{"everyone"}},
		{"user=u1", []string{"users", "everyone"}},
		{"user=u9&platform=android", []string{"android", "everyone"}},
		{"user=u9&locale=fa-IR", []string{"persian", "everyone"}},
		{"user=u9&tags=pro,beta", []string{"beta", "everyone"}},
		{"user=u9&tags=ios", []string{"ios or browser", "everyone"}},
		{"user=u9&tags=IOS,pro", []string{"ios or browser", "ios and pro", "everyone"}},
		{"user=u9&version=2.1.0", []string{"new", "everyone"}},
		{"user=u9&version=1.4", []string{"old", "everyone"}},
	}
	for _, c := range cases {
		got := titles(e.inbox(a, c.query))
		// Items come newest first; compare as sets.
		if !sameSet(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.query, got, c.want)
		}
	}
	// It is kept through an update, and checked.
	r := e.do("PATCH", "/v1/notifications/"+both["id"].(string), map[string]any{"title": "ios and pro!"}, "Authorization", "Bearer "+a.sk)
	if r.code != http.StatusOK || r.json(t)["target"].(map[string]any)["tagsMatch"] != "all" {
		t.Fatalf("after an update: %d %s", r.code, r.body)
	}
	r = e.do("POST", "/v1/notifications", map[string]any{"title": "x", "target": map[string]any{"tags": []string{"a", "b"}, "tagsMatch": "most"}}, "Authorization", "Bearer "+a.sk)
	if r.code != http.StatusUnprocessableEntity || !strings.Contains(string(r.body), "target.tagsMatch") {
		t.Fatalf("a wrong tagsMatch: %d %s", r.code, r.body)
	}
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]int{}
	for _, s := range a {
		m[s]++
	}
	for _, s := range b {
		m[s]--
	}
	for _, v := range m {
		if v != 0 {
			return false
		}
	}
	return true
}

func TestLocalization(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	e.publish(a, map[string]any{
		"title": "Update available", "body": "Version **2** is out", "format": "markdown",
		"actions": []map[string]any{{"label": "Update", "url": "https://e.com"}, {"label": "Later"}},
		"translations": map[string]any{
			"fa":  map[string]any{"title": "به‌روزرسانی", "body": "نسخه **۲** آمد", "actions": []string{"به‌روزرسانی"}},
			"ckb": map[string]any{"title": "نوێکردنەوە"},
		},
	})
	item := e.inbox(a, "user=1&locale=fa-IR")["items"].([]any)[0].(map[string]any)
	if item["title"] != "به‌روزرسانی" || item["dir"] != "rtl" || item["locale"] != "fa" {
		t.Fatalf("fa: %v", item)
	}
	if item["html"] != "<p>نسخه <strong>۲</strong> آمد</p>" {
		t.Fatalf("fa html: %v", item["html"])
	}
	actions := item["actions"].([]any)
	if actions[0].(map[string]any)["label"] != "به‌روزرسانی" || actions[1].(map[string]any)["label"] != "Later" {
		t.Fatalf("fa actions: %v", actions)
	}
	item = e.inbox(a, "user=1&locale=ckb")["items"].([]any)[0].(map[string]any)
	if item["title"] != "نوێکردنەوە" || item["text"] != "Version 2 is out" || item["dir"] != "rtl" {
		t.Fatalf("ckb falls back to the default body: %v", item)
	}
	item = e.inbox(a, "user=1&locale=sv")["items"].([]any)[0].(map[string]any)
	if item["title"] != "Update available" || item["dir"] != "ltr" || item["locale"] != "" {
		t.Fatalf("sv: %v", item)
	}
}

func TestEventsAndState(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	n1 := e.publish(a, map[string]any{"title": "one"})
	n2 := e.publish(a, map[string]any{"title": "two"})
	e.publish(a, map[string]any{"title": "modal", "display": "modal"})
	in := e.inbox(a, "user=u1")
	if in["unread"].(float64) != 2 {
		t.Fatalf("unread = %v, modal is not an inbox item", in["unread"])
	}

	r := e.do("POST", "/v1/inbox/events", map[string]any{"user": "u1", "events": []map[string]string{
		{"id": n1["id"].(string), "type": "read"},
		{"id": n2["id"].(string), "type": "dismiss"},
		{"id": "nope", "type": "read"},
	}}, "X-App-Key", a.pk)
	if r.code != 200 || r.json(t)["applied"].(float64) != 2 {
		t.Fatalf("events: %d %s", r.code, r.body)
	}
	in = e.inbox(a, "user=u1")
	if in["unread"].(float64) != 0 || !sameSet(titles(in), []string{"one", "modal"}) {
		t.Fatalf("after events: unread %v, %v", in["unread"], titles(in))
	}
	if !sameSet(titles(e.inbox(a, "user=u1&dismissed=1")), []string{"one", "two", "modal"}) {
		t.Fatal("dismissed=1 should include dismissed notifications")
	}
	// Other users are unaffected.
	if e.inbox(a, "user=u2")["unread"].(float64) != 2 {
		t.Fatal("state leaked to another user")
	}
	// Unread and read-all.
	e.do("POST", "/v1/inbox/events", map[string]any{"user": "u1", "id": n1["id"], "type": "unread"}, "X-App-Key", a.pk)
	if e.inbox(a, "user=u1")["unread"].(float64) != 1 {
		t.Fatal("unread event did not clear the read mark")
	}
	r = e.do("POST", "/v1/inbox/read-all", map[string]any{"user": "u2"}, "X-App-Key", a.pk)
	if r.code != 200 || r.json(t)["updated"].(float64) != 2 {
		t.Fatalf("read-all: %d %s", r.code, r.body)
	}
	got := e.admin("GET", "/v1/notifications/"+n1["id"].(string), nil).json(t)
	stats := got["stats"].(map[string]any)
	if stats["seen"].(float64) != 2 || stats["read"].(float64) != 1 {
		t.Fatalf("stats: %v", stats)
	}
	// Events for a notification aimed at other users are ignored.
	private := e.publish(a, map[string]any{"title": "p", "target": map[string]any{"users": []string{"u1"}}})
	r = e.do("POST", "/v1/inbox/events", map[string]any{"user": "u2", "id": private["id"], "type": "read"}, "X-App-Key", a.pk)
	if r.json(t)["applied"].(float64) != 0 {
		t.Fatal("event for an untargeted user was applied")
	}
}

func TestScheduleAndStatus(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	start := e.clock.Now().Add(time.Hour)
	e.publish(a, map[string]any{"title": "later", "startsAt": start.Format(time.RFC3339)})
	e.publish(a, map[string]any{"title": "short", "ttl": 1800})
	e.publish(a, map[string]any{"title": "draft", "draft": true})
	if !equal(titles(e.inbox(a, "user=1")), []string{"short"}) {
		t.Fatalf("now: %v", titles(e.inbox(a, "user=1")))
	}
	count := func(status string) int {
		return len(e.admin("GET", "/v1/notifications?status="+status, nil).json(t)["items"].([]any))
	}
	if count("scheduled") != 1 || count("active") != 1 || count("draft") != 1 || count("expired") != 0 {
		t.Fatal("status filters before")
	}
	trans, _ := e.st.Transitions(context.Background(), e.clock.Now(), e.clock.Now().Add(2*time.Hour))
	if len(trans) != 2 {
		t.Fatalf("transitions: %v", trans)
	}
	e.clock.Add(90 * time.Minute)
	if !equal(titles(e.inbox(a, "user=1")), []string{"later"}) {
		t.Fatalf("later: %v", titles(e.inbox(a, "user=1")))
	}
	if count("expired") != 1 || count("active") != 1 || count("scheduled") != 0 {
		t.Fatal("status filters after")
	}
	// Retention removes notifications that ended long ago.
	e.clock.Add(31 * 24 * time.Hour)
	if n, _ := e.st.Purge(context.Background(), e.clock.Now().AddDate(0, 0, -30)); n != 1 {
		t.Fatalf("purge removed %d", n)
	}
}

func TestPatchArchiveDelete(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	n := e.publish(a, map[string]any{
		"title": "v1", "body": "b", "ttl": 600, "translations": map[string]any{"fa": map[string]any{"title": "فا"}},
		"target": map[string]any{"users": []string{"u1"}, "platforms": []string{"web"}},
	})
	id := n["id"].(string)
	r := e.do("PATCH", "/v1/notifications/"+id, map[string]any{"title": "v2", "endsAt": nil, "target": map[string]any{"platforms": []string{}}},
		"Authorization", "Bearer "+a.sk)
	if r.code != 200 {
		t.Fatalf("patch: %d %s", r.code, r.body)
	}
	got := r.json(t)
	target := got["target"].(map[string]any)
	if got["title"] != "v2" || got["body"] != "b" || got["endsAt"] != nil ||
		len(target["platforms"].([]any)) != 0 || len(target["users"].([]any)) != 1 ||
		got["translations"].(map[string]any)["fa"] == nil {
		t.Fatalf("patch result: %v", got)
	}
	r = e.do("PATCH", "/v1/notifications/"+id, map[string]any{"translations": map[string]any{}}, "Authorization", "Bearer "+a.sk)
	if len(r.json(t)["translations"].(map[string]any)) != 0 {
		t.Fatal("translations should be replaced as a whole")
	}
	r = e.do("PATCH", "/v1/notifications/"+id, map[string]any{"app": "other"}, "Authorization", "Bearer "+adminToken)
	if r.code != http.StatusUnprocessableEntity {
		t.Fatalf("changing app: %d", r.code)
	}

	if r := e.admin("POST", "/v1/notifications/"+id+"/archive", nil); r.json(t)["status"] != "archived" {
		t.Fatalf("archive: %s", r.body)
	}
	if len(e.inbox(a, "user=u1")["items"].([]any)) != 0 {
		t.Fatal("archived notifications must not reach clients")
	}
	if r := e.admin("POST", "/v1/notifications/"+id+"/unarchive", nil); r.json(t)["status"] != "active" {
		t.Fatalf("unarchive: %s", r.body)
	}
	if r := e.admin("DELETE", "/v1/notifications/"+id, nil); r.code != http.StatusNoContent {
		t.Fatalf("delete: %d", r.code)
	}
	if r := e.admin("GET", "/v1/notifications/"+id, nil); r.code != http.StatusNotFound {
		t.Fatalf("after delete: %d", r.code)
	}
}

func TestListPaging(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	for i := range 7 {
		e.clock.Add(time.Second)
		e.publish(a, map[string]any{"title": "n" + string(rune('a'+i))})
	}
	var all []string
	cursor := ""
	for {
		r := e.admin("GET", "/v1/notifications?limit=3&cursor="+url.QueryEscape(cursor), nil).json(t)
		for _, it := range r["items"].([]any) {
			all = append(all, it.(map[string]any)["title"].(string))
		}
		cursor, _ = r["nextCursor"].(string)
		if cursor == "" {
			break
		}
	}
	if strings.Join(all, ",") != "ng,nf,ne,nd,nc,nb,na" {
		t.Fatalf("paging: %v", all)
	}
	r := e.admin("GET", "/v1/notifications?q=nc", nil).json(t)
	if len(r["items"].([]any)) != 1 {
		t.Fatal("search")
	}
}

func TestApps(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	if r := e.admin("POST", "/v1/apps", map[string]any{"id": "shop"}); r.code != http.StatusConflict {
		t.Fatalf("duplicate: %d", r.code)
	}
	if r := e.admin("POST", "/v1/apps", map[string]any{"id": "Bad ID"}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("bad id: %d", r.code)
	}
	r := e.admin("POST", "/v1/apps/shop/rotate-secret", nil).json(t)
	newSK := r["secretKey"].(string)
	if e.do("GET", "/v1/notifications", nil, "Authorization", "Bearer "+a.sk).code != http.StatusUnauthorized {
		t.Fatal("old secret still works")
	}
	if e.do("GET", "/v1/notifications", nil, "Authorization", "Bearer "+newSK).code != http.StatusOK {
		t.Fatal("new secret does not work")
	}
	r = e.admin("POST", "/v1/apps/shop/rotate-public-key", nil).json(t)
	if r["publicKey"] == a.pk || e.do("GET", "/v1/inbox?user=1", nil, "X-App-Key", a.pk).code != http.StatusUnauthorized {
		t.Fatal("public key rotation")
	}
	r = e.admin("PATCH", "/v1/apps/shop", map[string]any{"name": "Shop!", "allowedOrigins": []string{"https://Shop.example/"}}).json(t)
	if r["name"] != "Shop!" || r["allowedOrigins"].([]any)[0] != "https://shop.example" {
		t.Fatalf("update: %v", r)
	}
	e.publish(testApp{id: "shop", sk: newSK}, map[string]any{"title": "x"})
	apps := e.admin("GET", "/v1/apps", nil).json(t)["items"].([]any)
	if apps[0].(map[string]any)["counts"].(map[string]any)["active"].(float64) != 1 {
		t.Fatalf("counts: %v", apps)
	}
	if e.admin("DELETE", "/v1/apps/shop", nil).code != http.StatusNoContent {
		t.Fatal("delete")
	}
	if len(e.admin("GET", "/v1/notifications", nil).json(t)["items"].([]any)) != 0 {
		t.Fatal("deleting an app must delete its notifications")
	}
}

func TestCORS(t *testing.T) {
	e := newEnv(t)
	open := e.app("open")
	closed := e.app("closed", "https://good.example")

	r := e.do("GET", "/v1/inbox?user=1", nil, "X-App-Key", open.pk, "Origin", "https://any.example")
	if r.code != 200 || r.header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("open app: %d %q", r.code, r.header.Get("Access-Control-Allow-Origin"))
	}
	r = e.do("GET", "/v1/inbox?user=1", nil, "X-App-Key", closed.pk, "Origin", "https://evil.example")
	if r.code != http.StatusForbidden {
		t.Fatalf("closed app, bad origin: %d", r.code)
	}
	r = e.do("GET", "/v1/inbox?user=1", nil, "X-App-Key", closed.pk, "Origin", "https://good.example")
	if r.code != 200 || r.header.Get("Access-Control-Allow-Origin") != "https://good.example" {
		t.Fatalf("closed app, good origin: %d %q", r.code, r.header.Get("Access-Control-Allow-Origin"))
	}
	r = e.do("GET", "/v1/inbox?user=1", nil, "X-App-Key", closed.pk)
	if r.code != 200 {
		t.Fatalf("native clients send no Origin: %d", r.code)
	}
	r = e.do("OPTIONS", "/v1/inbox/events", nil, "Origin", "https://x.example", "Access-Control-Request-Method", "POST")
	if r.code != http.StatusNoContent || !strings.Contains(r.header.Get("Access-Control-Allow-Headers"), "X-App-Key") {
		t.Fatalf("preflight: %d %v", r.code, r.header)
	}
}

func TestETag(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	e.publish(a, map[string]any{"title": "x"})
	first := e.do("GET", "/v1/inbox?user=1", nil, "X-App-Key", a.pk)
	etag := first.header.Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	if r := e.do("GET", "/v1/inbox?user=1", nil, "X-App-Key", a.pk, "If-None-Match", etag); r.code != http.StatusNotModified {
		t.Fatalf("revalidation: %d", r.code)
	}
	e.publish(a, map[string]any{"title": "y"})
	if r := e.do("GET", "/v1/inbox?user=1", nil, "X-App-Key", a.pk, "If-None-Match", etag); r.code != http.StatusOK {
		t.Fatalf("after change: %d", r.code)
	}
}

func TestAdminSession(t *testing.T) {
	e := newEnv(t)
	if err := SetAdminPassword(context.Background(), e.st, "correct horse"); err != nil {
		t.Fatal(err)
	}
	csrf := []string{"X-Requested-With", "NotifyCenter"}
	r := e.do("POST", "/v1/auth/login", map[string]string{"password": "correct horse"})
	if r.code != http.StatusForbidden {
		t.Fatalf("login without CSRF header: %d", r.code)
	}
	r = e.do("POST", "/v1/auth/login", map[string]string{"password": "correct horse"}, csrf...)
	if r.code != 200 {
		t.Fatalf("login: %d %s", r.code, r.body)
	}
	cookie := r.header.Get("Set-Cookie")
	if !strings.Contains(cookie, "HttpOnly") || !strings.Contains(cookie, "SameSite=Strict") {
		t.Fatalf("cookie flags: %s", cookie)
	}
	session := strings.Split(cookie, ";")[0]
	if r := e.do("GET", "/v1/apps", nil, "Cookie", session); r.code != 200 {
		t.Fatalf("session GET: %d", r.code)
	}
	if r := e.do("POST", "/v1/apps", map[string]string{"id": "x"}, "Cookie", session); r.code != http.StatusForbidden {
		t.Fatalf("session POST without CSRF header: %d", r.code)
	}
	if r := e.do("POST", "/v1/apps", map[string]string{"id": "x"}, "Cookie", session, csrf[0], csrf[1]); r.code != http.StatusCreated {
		t.Fatalf("session POST: %d %s", r.code, r.body)
	}
	if r := e.do("GET", "/v1/auth/session", nil, "Cookie", session); r.json(t)["authenticated"] != true {
		t.Fatal("session endpoint")
	}
	r = e.do("POST", "/v1/auth/password", map[string]string{"current": "correct horse", "new": "battery staple"},
		"Cookie", session, csrf[0], csrf[1])
	if r.code != 200 {
		t.Fatalf("password change: %d %s", r.code, r.body)
	}
	if r := e.do("GET", "/v1/apps", nil, "Cookie", session); r.code != http.StatusUnauthorized {
		t.Fatalf("old session must end after a password change: %d", r.code)
	}
	newSession := strings.Split(r.header.Get("Set-Cookie"), ";")[0]
	e.do("POST", "/v1/auth/logout", nil, "Cookie", newSession, csrf[0], csrf[1])
	if r := e.do("GET", "/v1/apps", nil, "Cookie", newSession); r.code != http.StatusUnauthorized {
		t.Fatalf("after logout: %d", r.code)
	}

	// Lockout after repeated failures.
	for range 5 {
		e.do("POST", "/v1/auth/login", map[string]string{"password": "nope"}, csrf...)
	}
	if r := e.do("POST", "/v1/auth/login", map[string]string{"password": "battery staple"}, csrf...); r.code != http.StatusTooManyRequests {
		t.Fatalf("lockout: %d", r.code)
	}
}

func TestPreview(t *testing.T) {
	e := newEnv(t)
	r := e.admin("POST", "/v1/preview?locale=fa", map[string]any{
		"title": "Hi", "body": "**x**", "format": "markdown", "display": "modal",
		"translations": map[string]any{"fa": map[string]any{"title": "سلام"}},
	})
	if r.code != 200 {
		t.Fatalf("preview: %d %s", r.code, r.body)
	}
	m := r.json(t)
	if m["title"] != "سلام" || m["html"] != "<p><strong>x</strong></p>" || m["dir"] != "rtl" {
		t.Fatalf("preview: %v", m)
	}
}

func TestStream(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	ts := httptest.NewServer(e.h)
	defer ts.Close()
	defer e.srv.Shutdown()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/v1/stream?user=u1&key="+a.pk, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content type %q", ct)
	}
	sc := bufio.NewScanner(res.Body)
	next := func() string {
		for sc.Scan() {
			if line := sc.Text(); strings.HasPrefix(line, "event: ") {
				return strings.TrimPrefix(line, "event: ")
			}
		}
		return ""
	}
	if ev := next(); ev != "ready" {
		t.Fatalf("first event %q", ev)
	}
	n := e.publish(a, map[string]any{"title": "live"})
	if ev := next(); ev != "changed" {
		t.Fatalf("after publish: %q", ev)
	}
	e.do("POST", "/v1/inbox/events", map[string]any{"user": "u2", "id": n["id"], "type": "read"}, "X-App-Key", a.pk)
	e.do("POST", "/v1/inbox/events", map[string]any{"user": "u1", "id": n["id"], "type": "read"}, "X-App-Key", a.pk)
	if ev := next(); ev != "state" {
		t.Fatalf("state for own user only: %q", ev)
	}
	if e.srv.hub.count() != 1 {
		t.Fatalf("hub count %d", e.srv.hub.count())
	}
}

func TestStaticAndHealth(t *testing.T) {
	e := newEnv(t)
	r := e.do("GET", "/healthz", nil)
	if r.code != 200 || r.json(t)["ok"] != true {
		t.Fatalf("health: %d %s", r.code, r.body)
	}
	r = e.do("GET", "/admin/", nil)
	if r.code != 200 || !strings.Contains(r.header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("admin: %d %v", r.code, r.header)
	}
	r = e.do("GET", "/sdk/notifycenter.js", nil)
	if r.code != 200 || r.header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("sdk: %d", r.code)
	}
	if r := e.do("GET", "/v1/unknown", nil); r.code != 404 {
		t.Fatalf("unknown: %d", r.code)
	}
}

func TestSignedUsers(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	app := e.admin("PATCH", "/v1/apps/shop", map[string]any{"requireSignedUsers": true}).json(t)
	secret := app["signingSecret"].(string)
	if app["requireSignedUsers"] != true || !strings.HasPrefix(secret, "us_") {
		t.Fatalf("app: %v", app)
	}
	e.publish(a, map[string]any{"title": "everyone"})
	e.publish(a, map[string]any{"title": "private", "target": map[string]any{"users": []string{"42"}}})

	if r := e.do("GET", "/v1/inbox?user=42", nil, "X-App-Key", a.pk); r.code != http.StatusUnauthorized {
		t.Fatalf("no hash: %d", r.code)
	}
	if r := e.do("GET", "/v1/inbox?user=42&userHash=deadbeef", nil, "X-App-Key", a.pk); r.code != http.StatusUnauthorized {
		t.Fatalf("bad hash: %d", r.code)
	}
	hash := ids.UserSignature(secret, "42")
	r := e.do("GET", "/v1/inbox?user=42&userHash="+hash, nil, "X-App-Key", a.pk)
	if r.code != 200 || !sameSet(titles(r.json(t)), []string{"everyone", "private"}) {
		t.Fatalf("good hash: %d %s", r.code, r.body)
	}
	r = e.do("GET", "/v1/inbox?user=42", nil, "X-App-Key", a.pk, "X-User-Hash", strings.ToUpper(hash))
	if r.code != 200 {
		t.Fatalf("hash in header: %d", r.code)
	}
	// Anonymous visitors need no hash and only see notifications for everyone.
	r = e.do("GET", "/v1/inbox?user=anon-abc", nil, "X-App-Key", a.pk)
	if r.code != 200 || !equal(titles(r.json(t)), []string{"everyone"}) {
		t.Fatalf("anonymous: %d %s", r.code, r.body)
	}
	// Writes and streams are protected too.
	if r := e.do("POST", "/v1/inbox/events", map[string]any{"user": "42", "id": "x", "type": "read"}, "X-App-Key", a.pk); r.code != http.StatusUnauthorized {
		t.Fatalf("events without hash: %d", r.code)
	}
	if r := e.do("POST", "/v1/inbox/events", map[string]any{"user": "42", "userHash": hash, "id": "x", "type": "read"}, "X-App-Key", a.pk); r.code != 200 {
		t.Fatalf("events with hash: %d %s", r.code, r.body)
	}
	if r := e.do("POST", "/v1/inbox/read-all", map[string]any{"user": "42"}, "X-App-Key", a.pk); r.code != http.StatusUnauthorized {
		t.Fatalf("read-all without hash: %d", r.code)
	}
	if r := e.do("GET", "/v1/stream?user=42", nil, "X-App-Key", a.pk); r.code != http.StatusUnauthorized {
		t.Fatalf("stream without hash: %d", r.code)
	}
	// Rotating the secret invalidates old signatures.
	rotated := e.admin("POST", "/v1/apps/shop/rotate-signing-secret", nil).json(t)
	if rotated["signingSecret"] == secret {
		t.Fatal("secret did not change")
	}
	if r := e.do("GET", "/v1/inbox?user=42&userHash="+hash, nil, "X-App-Key", a.pk); r.code != http.StatusUnauthorized {
		t.Fatalf("old hash after rotation: %d", r.code)
	}
}

func TestScopedKeys(t *testing.T) {
	e := newEnv(t)
	e.app("shop")
	r := e.admin("POST", "/v1/apps/shop/keys", map[string]any{"name": "Order service", "scopes": []string{"publish"}, "expiresInDays": 30})
	if r.code != http.StatusCreated {
		t.Fatalf("create key: %d %s", r.code, r.body)
	}
	created := r.json(t)
	pub := created["token"].(string)
	keyID := created["key"].(map[string]any)["id"].(string)
	mgrKey := e.admin("POST", "/v1/apps/shop/keys", map[string]any{"name": "Dashboard", "scopes": []string{"manage"}}).json(t)
	mgr := mgrKey["token"].(string)
	mgrID := mgrKey["key"].(map[string]any)["id"].(string)

	if r := e.do("POST", "/v1/notifications", map[string]any{"title": "x"}, "Authorization", "Bearer "+pub); r.code != http.StatusCreated {
		t.Fatalf("publish key publishes: %d %s", r.code, r.body)
	}
	if r := e.do("GET", "/v1/notifications", nil, "Authorization", "Bearer "+pub); r.code != http.StatusForbidden {
		t.Fatalf("publish key lists: %d", r.code)
	}
	if r := e.do("GET", "/v1/notifications", nil, "Authorization", "Bearer "+mgr); r.code != http.StatusOK {
		t.Fatalf("manage key lists: %d", r.code)
	}
	if r := e.do("POST", "/v1/notifications", map[string]any{"title": "x"}, "Authorization", "Bearer "+mgr); r.code != http.StatusForbidden {
		t.Fatalf("manage key publishes: %d", r.code)
	}
	if r := e.do("POST", "/v1/notifications", map[string]any{"app": "other", "title": "x"}, "Authorization", "Bearer "+pub); r.code != http.StatusForbidden {
		t.Fatalf("key for another app: %d", r.code)
	}
	if r := e.do("GET", "/v1/apps", nil, "Authorization", "Bearer "+mgr); r.code != http.StatusForbidden {
		t.Fatalf("keys are not admin: %d", r.code)
	}
	if r := e.admin("POST", "/v1/apps/shop/keys", map[string]any{"name": "x", "scopes": []string{"root"}}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("bad scope: %d", r.code)
	}
	time.Sleep(10 * time.Millisecond)
	list := e.admin("GET", "/v1/apps/shop/keys", nil).json(t)["items"].([]any)
	if len(list) != 2 {
		t.Fatalf("keys: %v", list)
	}
	for _, k := range list {
		if _, leaked := k.(map[string]any)["token"]; leaked {
			t.Fatal("tokens must never be listed")
		}
	}
	// Expiry and revocation.
	e.clock.Add(31 * 24 * time.Hour)
	if r := e.do("POST", "/v1/notifications", map[string]any{"title": "x"}, "Authorization", "Bearer "+pub); r.code != http.StatusUnauthorized {
		t.Fatalf("expired key: %d", r.code)
	}
	if r := e.admin("DELETE", "/v1/apps/shop/keys/"+keyID, nil); r.code != 200 || r.json(t)["revokedAt"] == nil {
		t.Fatalf("revoke: %d %s", r.code, r.body)
	}
	e.admin("DELETE", "/v1/apps/shop/keys/"+mgrID, nil)
	if r := e.do("GET", "/v1/notifications", nil, "Authorization", "Bearer "+mgr); r.code != http.StatusUnauthorized {
		t.Fatalf("revoked key: %d", r.code)
	}
}

func TestBroadcastAndURL(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	b := e.app("blog")
	e.app("wiki")
	r := e.admin("POST", "/v1/notifications/broadcast", map[string]any{
		"apps": []string{"shop", "blog", "shop"}, "title": "Maintenance", "display": "banner",
		"url": "https://status.example.com", "translations": map[string]any{"fa": map[string]any{"title": "تعمیرات"}},
	})
	if r.code != http.StatusCreated {
		t.Fatalf("broadcast: %d %s", r.code, r.body)
	}
	if n := len(r.json(t)["notifications"].([]any)); n != 2 {
		t.Fatalf("created %d", n)
	}
	for _, app := range []testApp{a, b} {
		items := e.inbox(app, "user=1&locale=fa")["items"].([]any)
		it := items[0].(map[string]any)
		if it["title"] != "تعمیرات" || it["url"] != "https://status.example.com" {
			t.Fatalf("%s: %v", app.id, it)
		}
	}
	r = e.admin("POST", "/v1/notifications/broadcast", map[string]any{"allApps": true, "title": "All"})
	if n := len(r.json(t)["notifications"].([]any)); n != 3 {
		t.Fatalf("allApps created %d", n)
	}
	for _, bad := range []map[string]any{
		{"title": "x"},
		{"apps": []string{"nope"}, "title": "x"},
		{"apps": []string{"shop"}, "allApps": true, "title": "x"},
		{"apps": []string{"shop"}, "title": ""},
		{"apps": []string{"shop"}, "title": "x", "url": "javascript:alert(1)"},
	} {
		if r := e.admin("POST", "/v1/notifications/broadcast", bad); r.code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d %s", bad, r.code, r.body)
		}
	}
	if r := e.do("POST", "/v1/notifications/broadcast", map[string]any{"allApps": true, "title": "x"}, "Authorization", "Bearer "+a.sk); r.code != http.StatusForbidden {
		t.Fatalf("app keys cannot broadcast: %d", r.code)
	}
	first := e.do("POST", "/v1/notifications/broadcast", map[string]any{"apps": []string{"shop"}, "title": "once"}, "Authorization", "Bearer "+adminToken, "Idempotency-Key", "k1").json(t)
	second := e.do("POST", "/v1/notifications/broadcast", map[string]any{"apps": []string{"shop"}, "title": "twice"}, "Authorization", "Bearer "+adminToken, "Idempotency-Key", "k1").json(t)
	id1 := first["notifications"].([]any)[0].(map[string]any)["id"]
	id2 := second["notifications"].([]any)[0].(map[string]any)["id"]
	if id1 != id2 {
		t.Fatal("broadcast idempotency")
	}
}
