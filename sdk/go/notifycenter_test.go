package notifycenter

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUserHash(t *testing.T) {
	// echo -n 42 | openssl dgst -sha256 -hmac us_secret
	if got := UserHash("us_secret", "42"); got != "fe6ecc38a2d6e580dbf219733697a5c7e0d1a057cb1a58173b925f30ad144a81" {
		t.Fatalf("hash: %s", got)
	}
	if UserHash("a", "1") == UserHash("b", "1") || UserHash("a", "1") != UserHash("a", "1") {
		t.Fatal("hash must depend on the secret and be stable")
	}
}

func TestPublishSendsJSONAndHeaders(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/notifications" {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk_test" || r.Header.Get("Idempotency-Key") != "order-1" {
			t.Errorf("headers: %v", r.Header)
		}
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(201)
		io.WriteString(w, `{"id":"01ABC","app":"shop","title":"Hi","status":"active","target":{"users":["42"]},"stats":{"seen":1}}`)
	}))
	defer srv.Close()
	nc := New(srv.URL+"/", "sk_test")
	n, err := nc.Publish(context.Background(), Notification{
		Title: "Hi", URL: "https://shop.example/o/1", Push: true, Dismissible: Bool(false),
		Target: Target{Users: []string{"42"}}, ID: "ignored", Data: json.RawMessage(`{"k":1}`),
	}, IdempotencyKey("order-1"))
	if err != nil {
		t.Fatal(err)
	}
	if n.ID != "01ABC" || n.Status != "active" || n.Stats.Seen != 1 {
		t.Fatalf("answer: %+v", n)
	}
	if got["url"] != "https://shop.example/o/1" || got["push"] != true || got["dismissible"] != false || got["id"] != nil ||
		got["data"].(map[string]any)["k"] != float64(1) {
		t.Fatalf("body: %v", got)
	}
	if _, ok := got["inbox"]; ok {
		t.Fatal("unset pointers must be left out")
	}
}

func TestErrorsAndRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		switch {
		case r.URL.Path == "/v1/notifications/missing":
			w.WriteHeader(404)
			io.WriteString(w, `{"error":{"code":"not_found","message":"No such notification."}}`)
		case r.Method == http.MethodGet && n == 2:
			w.WriteHeader(503)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/notifications":
			w.WriteHeader(422)
			io.WriteString(w, `{"error":{"code":"invalid_input","message":"Some fields are invalid.","fields":[{"field":"title","message":"is required"}]}}`)
		default:
			io.WriteString(w, `{"items":[{"id":"a","title":"A","target":{}}],"nextCursor":""}`)
		}
	}))
	defer srv.Close()
	nc := New(srv.URL, "sk_test", WithRetries(2))
	ctx := context.Background()

	_, err := nc.Get(ctx, "missing")
	if !IsNotFound(err) || !strings.Contains(err.Error(), "No such notification") {
		t.Fatalf("not found: %v", err)
	}
	page, err := nc.List(ctx, ListOptions{Status: "active", Limit: 10})
	if err != nil || len(page.Items) != 1 || calls.Load() != 3 {
		t.Fatalf("list with one retry: %v %v calls=%d", page, err, calls.Load())
	}
	before := calls.Load()
	_, err = nc.Publish(ctx, Notification{})
	var e *Error
	if !errors.As(err, &e) || e.Status != 422 || e.Fields[0].Field != "title" || calls.Load() != before+1 {
		t.Fatalf("validation: %v", err)
	}
}

func TestSendToUserBody(t *testing.T) {
	var got map[string]any
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.RequestURI()
		got = nil
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(201)
		io.WriteString(w, `{"id":"1","title":"x","push":true,"target":{"users":["a b"]}}`)
	}))
	defer srv.Close()
	nc := New(srv.URL, "admin-token")
	if _, err := nc.SendToUser(context.Background(), "a b", Notification{App: "shop", Title: "x"}); err != nil {
		t.Fatal(err)
	}
	if path != "/v1/users/a%20b/notifications?app=shop" || got["push"] != true || got["app"] != nil {
		t.Fatalf("%s %v", path, got)
	}
	nc.SendToUserNoPush(context.Background(), "u", Notification{Title: "x"})
	if path != "/v1/users/u/notifications" || got["push"] != false {
		t.Fatalf("%s %v", path, got)
	}
}

func TestBroadcastBody(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(201)
		io.WriteString(w, `{"notifications":[{"id":"1","app":"shop","title":"x","target":{}},{"id":"2","app":"blog","title":"x","target":{}}]}`)
	}))
	defer srv.Close()
	nc := New(srv.URL, "admin-token")
	out, err := nc.Broadcast(context.Background(), nil, Notification{App: "shop", Title: "x"})
	if err != nil || len(out) != 2 {
		t.Fatal(out, err)
	}
	if got["allApps"] != true || got["app"] != nil || got["apps"] != nil || got["title"] != "x" {
		t.Fatalf("body: %v", got)
	}
	got = nil
	nc.Broadcast(context.Background(), []string{"shop"}, Notification{Title: "x"})
	if got["allApps"] != nil || len(got["apps"].([]any)) != 1 {
		t.Fatalf("body: %v", got)
	}
}

// TestServer runs against a real server when NC_E2E_SERVER, NC_E2E_SECRET
// and NC_E2E_ADMIN are set.
func TestServer(t *testing.T) {
	server, secret, admin := os.Getenv("NC_E2E_SERVER"), os.Getenv("NC_E2E_SECRET"), os.Getenv("NC_E2E_ADMIN")
	if server == "" || secret == "" {
		t.Skip("set NC_E2E_SERVER and NC_E2E_SECRET to run against a server")
	}
	ctx := context.Background()
	nc := New(server, secret)
	key := "go-" + time.Now().Format("150405.000000")
	n, err := nc.Publish(ctx, Notification{
		Title: "سفارش ارسال شد", Body: "Order **42**", Format: "markdown", Display: DisplayToast,
		URL: "https://example.com/orders/42", Push: true,
		Translations: map[string]Translation{"en": {Title: "Order shipped"}},
		Actions:      []Action{{ID: "track", Label: "Track", URL: "https://example.com/track"}},
		Target:       Target{Users: []string{"42"}, Platforms: []string{"web"}},
		EndsAt:       Time(time.Now().Add(time.Hour)),
	}, IdempotencyKey(key))
	if err != nil {
		t.Fatal(err)
	}
	again, err := nc.Publish(ctx, Notification{Title: "other"}, IdempotencyKey(key))
	if err != nil || again.ID != n.ID {
		t.Fatalf("idempotency: %v %v", again, err)
	}
	if n.URL != "https://example.com/orders/42" || !n.Push || n.Status != "active" || n.Target.Users[0] != "42" {
		t.Fatalf("stored: %+v", n)
	}
	got, err := nc.Get(ctx, n.ID)
	if err != nil || got.Stats == nil || got.Translations["en"].Title != "Order shipped" {
		t.Fatalf("get: %+v %v", got, err)
	}
	upd, err := nc.Update(ctx, n.ID, map[string]any{"title": "Updated"})
	if err != nil || upd.Title != "Updated" {
		t.Fatalf("update: %v %v", upd, err)
	}
	if a, err := nc.Archive(ctx, n.ID); err != nil || a.Status != "archived" {
		t.Fatalf("archive: %v %v", a, err)
	}
	if a, err := nc.Unarchive(ctx, n.ID); err != nil || a.Status == "archived" {
		t.Fatalf("unarchive: %v %v", a, err)
	}
	found := false
	if err := nc.All(ctx, ListOptions{Limit: 2}, func(x Notification) bool { found = found || x.ID == n.ID; return !found }); err != nil || !found {
		t.Fatalf("all: %v %v", found, err)
	}
	if err := nc.Delete(ctx, n.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := nc.Get(ctx, n.ID); !IsNotFound(err) {
		t.Fatalf("deleted: %v", err)
	}
	var e *Error
	if _, err := nc.Publish(ctx, Notification{Title: ""}); !errors.As(err, &e) || e.Status != 422 {
		t.Fatalf("validation: %v", err)
	}
	if _, err := nc.Broadcast(ctx, nil, Notification{Title: "x"}); !errors.As(err, &e) || e.Status != 403 {
		t.Fatalf("broadcast with an app key: %v", err)
	}
	if admin != "" {
		out, err := New(server, admin).Broadcast(ctx, nil, Notification{Title: "Maintenance", Display: DisplayBanner})
		if err != nil || len(out) == 0 {
			t.Fatalf("broadcast: %v %v", out, err)
		}
		viaAdmin, err := New(server, admin).SendToUser(ctx, "u9", Notification{App: out[0].App, Title: "From the admin"})
		if err != nil || viaAdmin.App != out[0].App {
			t.Fatalf("send to user as admin: %v %v", viaAdmin, err)
		}
	}

	// One user and the delivery report.
	one, err := nc.SendToUser(ctx, "go-user", Notification{Title: "Only you", URL: "https://example.com/me"})
	if err != nil || !one.Push || len(one.Target.Users) != 1 || one.Target.Users[0] != "go-user" {
		t.Fatalf("send to user: %+v %v", one, err)
	}
	quiet, err := nc.SendToUserNoPush(ctx, "go-user", Notification{Title: "Inbox only"})
	if err != nil || quiet.Push {
		t.Fatalf("no push: %+v %v", quiet, err)
	}
	if d, err := nc.Devices(ctx, "go-user", ""); err != nil || len(d) != 0 {
		t.Fatalf("devices: %v %v", d, err)
	}
	if n, err := nc.DeleteDevices(ctx, "go-user", ""); err != nil || n != 0 {
		t.Fatalf("delete devices: %v %v", n, err)
	}
	rep, err := nc.Deliveries(ctx, one.ID, DeliveryOptions{Status: "failed", Limit: 5})
	if err != nil || rep.Summary.Total != 0 || rep.Items == nil {
		t.Fatalf("deliveries: %+v %v", rep, err)
	}
}

func TestTrackBody(t *testing.T) {
	var got map[string]any
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.RequestURI()
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(202)
		io.WriteString(w, `{"accepted":1,"notification":"n1"}`)
	}))
	defer srv.Close()
	nc := New(srv.URL, "sk_x")
	out, err := nc.Track(context.Background(), "", "42", Event{Name: "purchase", Value: Float(29), Props: map[string]any{"plan": "pro"}})
	if err != nil || out.Accepted != 1 || out.Notification != "n1" {
		t.Fatalf("%+v %v", out, err)
	}
	ev := got["events"].([]any)[0].(map[string]any)
	if path != "/v1/track" || got["user"] != "42" || got["app"] != nil || ev["name"] != "purchase" || ev["value"] != float64(29) {
		t.Fatalf("%s %v", path, got)
	}
}

func TestNewCallsSendWhatTheServerWants(t *testing.T) {
	type call struct {
		method, uri string
		body        map[string]any
	}
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := call{method: r.Method, uri: r.URL.RequestURI()}
		json.NewDecoder(r.Body).Decode(&c.body)
		calls = append(calls, c)
		if strings.HasPrefix(r.URL.Path, "/v1/export") {
			io.WriteString(w, "day,visitors\n2026-12-01,5\n")
			return
		}
		io.WriteString(w, `{"props":{"plan":"pro"},"email":"s…a@example.com","subscribed":true,"removed":2,"items":[],"weeks":[{"start":"2026-12-01","users":3,"returned":[3,1]}],"leader":1,"segment":{"id":"s1","users":4},"users":["42"]}`)
	}))
	defer srv.Close()
	nc := New(srv.URL, "admin-token")
	ctx := context.Background()

	if p, err := nc.SetProperties(ctx, "u 1", "shop", map[string]any{"plan": "pro", "trial": nil}); err != nil || p["plan"] != "pro" {
		t.Fatalf("set properties: %v %v", p, err)
	}
	if e, err := nc.SetEmail(ctx, "42", "", "sara@example.com", EmailOptions{Locale: "fa"}); err != nil || !e.Subscribed {
		t.Fatalf("set email: %+v %v", e, err)
	}
	if n, err := nc.DeleteAnalytics(ctx, "42", "shop"); err != nil || n != 2 {
		t.Fatalf("delete analytics: %v %v", n, err)
	}
	if rep, err := nc.Variants(ctx, "n1"); err != nil || rep.Leader == nil || *rep.Leader != 1 {
		t.Fatalf("variants: %+v %v", rep, err)
	}
	if _, err := nc.PickVariant(ctx, "n1", 2); err != nil {
		t.Fatal(err)
	}
	if s, users, err := nc.Segment(ctx, "s1", 5); err != nil || s.ID != "s1" || *s.Users != 4 || len(users) != 1 {
		t.Fatalf("segment: %+v %v %v", s, users, err)
	}
	if w, err := nc.Retention(ctx, "shop", 4); err != nil || len(w) != 1 || w[0].Returned[1] != 1 {
		t.Fatalf("retention: %+v %v", w, err)
	}
	if csv, err := nc.ExportCSV(ctx, "shop", "days", 7); err != nil || !strings.HasPrefix(string(csv), "day,visitors") {
		t.Fatalf("export: %q %v", csv, err)
	}
	if _, err := nc.Publish(ctx, Notification{Title: "A", Urgent: true, Variants: []Variant{{Title: "B"}}}); err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := nc.Do(ctx, http.MethodGet, "/v1/apps", nil, &raw); err != nil || raw["removed"] != float64(2) {
		t.Fatalf("do: %v %v", raw, err)
	}

	want := []string{
		"PUT /v1/users/u%201/properties?app=shop", "PUT /v1/users/42/email", "DELETE /v1/users/42/analytics?app=shop",
		"GET /v1/notifications/n1/variants", "POST /v1/notifications/n1/variants/2/pick", "GET /v1/segments/s1?users=5",
		"GET /v1/analytics/retention?app=shop&weeks=4", "GET /v1/export?app=shop&days=7&what=days", "POST /v1/notifications", "GET /v1/apps",
	}
	if len(calls) != len(want) {
		t.Fatalf("%d calls", len(calls))
	}
	for i, w := range want {
		if got := calls[i].method + " " + calls[i].uri; got != w {
			t.Errorf("call %d: %s, want %s", i, got, w)
		}
	}
	if b := calls[0].body; b["plan"] != "pro" || b["trial"] != nil || len(b) != 2 {
		t.Errorf("properties body: %v", b)
	}
	if b := calls[1].body; b["email"] != "sara@example.com" || b["locale"] != "fa" || len(b) != 2 {
		t.Errorf("email body: %v", b)
	}
	if b := calls[8].body; b["urgent"] != true || b["variants"].([]any)[0].(map[string]any)["title"] != "B" {
		t.Errorf("publish body: %v", b)
	}
}

// TestServerAudience runs the calls about users and statistics against a
// real server; it needs NC_E2E_ADMIN too, to turn statistics on for the app.
func TestServerAudience(t *testing.T) {
	server, secret, admin := os.Getenv("NC_E2E_SERVER"), os.Getenv("NC_E2E_SECRET"), os.Getenv("NC_E2E_ADMIN")
	if server == "" || secret == "" || admin == "" {
		t.Skip("set NC_E2E_SERVER, NC_E2E_SECRET and NC_E2E_ADMIN to run against a server")
	}
	ctx := context.Background()
	nc := New(server, secret)
	user := "go-" + time.Now().Format("150405.000000")

	// A/B test.
	n, err := nc.Publish(ctx, Notification{Title: "A title", Variants: []Variant{{Title: "B title"}}})
	if err != nil || len(n.Variants) != 1 {
		t.Fatalf("publish with variants: %+v %v", n, err)
	}
	if err := New(server, admin).Do(ctx, http.MethodPatch, "/v1/apps/"+n.App, map[string]any{"analytics": map[string]any{"enabled": true}}, nil); err != nil {
		t.Fatalf("turn statistics on: %v", err)
	}
	rep, err := nc.Variants(ctx, n.ID)
	if err != nil || len(rep.Items) != 2 || rep.Items[1].Name != "B" || rep.Leader != nil {
		t.Fatalf("variants: %+v %v", rep, err)
	}
	if p, err := nc.PickVariant(ctx, n.ID, 1); err != nil || p.Title != "B title" || len(p.Variants) != 0 {
		t.Fatalf("pick: %+v %v", p, err)
	}
	defer nc.Delete(ctx, n.ID)

	// Properties and the address.
	if p, err := nc.SetProperties(ctx, user, "", map[string]any{"name": "Sara", "seats": 3, "old": "x", "pro": true}); err != nil || p["seats"] != 3.0 || p["pro"] != true {
		t.Fatalf("set properties: %v %v", p, err)
	}
	if p, err := nc.SetProperties(ctx, user, "", map[string]any{"old": nil, "pro": nil}); err != nil || len(p) != 2 {
		t.Fatalf("remove a property: %v %v", p, err)
	}
	if p, err := nc.Properties(ctx, user, ""); err != nil || p["name"] != "Sara" {
		t.Fatalf("properties: %v %v", p, err)
	}
	e, err := nc.SetEmail(ctx, user, "", "Sara@Example.com", EmailOptions{Locale: "fa"})
	if err != nil || !e.Subscribed || e.Email == "sara@example.com" || !strings.HasSuffix(e.Email, "@example.com") {
		t.Fatalf("set email: %+v %v", e, err)
	}
	if got, err := nc.Email(ctx, user, ""); err != nil || got.Email != e.Email {
		t.Fatalf("email: %+v %v", got, err)
	}
	if n, err := nc.DeleteEmail(ctx, user, ""); err != nil || n != 1 {
		t.Fatalf("delete email: %v %v", n, err)
	}

	// Segments.
	if _, err := nc.Track(ctx, "", user, Event{Name: "purchase", Value: Float(29)}); err != nil {
		t.Fatal(err)
	}
	seg, err := nc.CreateSegment(ctx, Segment{Name: "Go buyers " + user, Rules: Rules{Match: "all", Conditions: []Condition{{Type: "did", Event: "purchase", Days: 30}}}})
	if err != nil || seg.ID == "" {
		t.Fatalf("create segment: %+v %v", seg, err)
	}
	if s, err := nc.UpdateSegment(ctx, seg.ID, map[string]any{"name": "Go customers " + user}); err != nil || s.Name != "Go customers "+user {
		t.Fatalf("update segment: %+v %v", s, err)
	}
	if s, users, err := nc.Segment(ctx, seg.ID, 10); err != nil || s.Users == nil || users == nil {
		t.Fatalf("segment: %+v %v %v", s, users, err)
	}
	if list, err := nc.Segments(ctx, ""); err != nil || len(list) == 0 || list[0].Users == nil {
		t.Fatalf("segments: %+v %v", list, err)
	}
	if err := nc.DeleteSegment(ctx, seg.ID); err != nil {
		t.Fatal(err)
	}

	// Automations.
	auto, err := nc.CreateAutomation(ctx, Automation{
		Name: "Go welcome " + user, Trigger: Trigger{Type: "event", Event: "signup", Props: map[string]any{"plan": "pro"}}, DelayMinutes: 5,
		Unless: "purchase", UnlessMatch: "prefix", UnlessProps: map[string]any{"plan": "pro"}, CooldownDays: Int(0),
		Notification: Message{Title: "Welcome {{name|}}", Display: DisplayToast, TTL: 3600},
		Steps:        []Step{{DelayMinutes: 1440, Notification: Message{Title: "A tip"}}},
	})
	if err != nil || auto.ID == "" || len(auto.Steps) != 1 || auto.Enabled == nil || !*auto.Enabled || *auto.CooldownDays != 0 ||
		auto.Trigger.Props["plan"] != "pro" || auto.UnlessMatch != "prefix" || auto.UnlessProps["plan"] != "pro" {
		t.Fatalf("create automation: %+v %v", auto, err)
	}
	if a, err := nc.UpdateAutomation(ctx, auto.ID, map[string]any{"enabled": false}); err != nil || *a.Enabled {
		t.Fatalf("update automation: %+v %v", a, err)
	}
	if a, err := nc.Automation(ctx, auto.ID); err != nil || a.Notification.Title != "Welcome {{name|}}" || a.Trigger.Event != "signup" {
		t.Fatalf("automation: %+v %v", a, err)
	}
	if list, err := nc.Automations(ctx, ""); err != nil || len(list) == 0 {
		t.Fatalf("automations: %v %v", list, err)
	}
	if err := nc.DeleteAutomation(ctx, auto.ID); err != nil {
		t.Fatal(err)
	}

	// Events by property.
	if _, err := nc.Track(ctx, "", user, Event{Name: "practice", Props: map[string]any{"lang": "fa", "level": 2}},
		Event{Name: "practice", Props: map[string]any{"lang": "ar", "level": 1}}, Event{Name: "practice: b_colours"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond) // the server writes statistics every second
	b, err := nc.EventBreakdown(ctx, "", "practice", BreakdownOptions{By: "lang", Where: map[string]string{"level": "2"}, Days: 7})
	if err != nil || b.By != "lang" || b.Total.Hits < 1 || len(b.Rows) == 0 || b.Rows[0].Value == nil || *b.Rows[0].Value != "fa" || len(b.Days) != 7 {
		t.Fatalf("breakdown: %+v %v", b, err)
	}
	if b, err := nc.EventBreakdown(ctx, "", "practice", BreakdownOptions{Prefix: true}); err != nil || b.Total.Hits < 3 || len(b.Rows) != 0 {
		t.Fatalf("breakdown by prefix: %+v %v", b, err)
	}
	if props, err := nc.EventProps(ctx, "", "practice", 7); err != nil || len(props) < 2 {
		t.Fatalf("event props: %+v %v", props, err)
	}
	seg2, err := nc.CreateSegment(ctx, Segment{Name: "Go Persian " + user, Rules: Rules{Match: "all", Conditions: []Condition{
		{Type: "did", Event: "practice", Props: map[string]any{"lang": "fa"}, Days: 7}}}})
	if err != nil || seg2.Rules.Conditions[0].Props["lang"] != "fa" {
		t.Fatalf("segment with props: %+v %v", seg2, err)
	}
	if s, users, err := nc.Segment(ctx, seg2.ID, 100); err != nil || *s.Users < 1 || !slices.Contains(users, user) {
		t.Fatalf("members: %+v %v %v", s, users, err)
	}
	nc.DeleteSegment(ctx, seg2.ID)

	// Funnels, retention and export.
	steps := []FunnelStep{{Type: "page", Path: "/pricing", Match: "prefix"}, {Type: "event", Event: "purchase"}}
	f, err := nc.CreateFunnel(ctx, Funnel{Name: "Go buying " + user, Steps: steps})
	if err != nil || f.ID == "" {
		t.Fatalf("create funnel: %+v %v", f, err)
	}
	if r, err := nc.FunnelReport(ctx, f.ID, 7); err != nil || len(r.Result.Visitors) != 2 || r.Name != f.Name {
		t.Fatalf("funnel report: %+v %v", r, err)
	}
	if u, err := nc.UpdateFunnel(ctx, f.ID, Funnel{Name: "Go checkout " + user, Steps: steps}); err != nil || u.Name != "Go checkout "+user {
		t.Fatalf("update funnel: %+v %v", u, err)
	}
	if list, err := nc.Funnels(ctx, ""); err != nil || len(list) == 0 {
		t.Fatalf("funnels: %v %v", list, err)
	}
	if err := nc.DeleteFunnel(ctx, f.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := nc.Retention(ctx, "", 4); err != nil {
		t.Fatalf("retention: %v", err)
	}
	if csv, err := nc.ExportCSV(ctx, "", "days", 7); err != nil || !strings.Contains(strings.ToLower(string(csv)), "day,") {
		t.Fatalf("export: %q %v", csv, err)
	}
	if n, err := nc.DeleteAnalytics(ctx, user, ""); err != nil || n < 1 {
		t.Fatalf("delete analytics: %v %v", n, err)
	}
	if p, err := nc.Properties(ctx, user, ""); err != nil || len(p) != 0 {
		t.Fatalf("properties after deleting: %v %v", p, err)
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/elsewhere" {
			t.Errorf("the redirect was followed, with the key %q", r.Header.Get("Authorization"))
		}
		http.Redirect(w, r, "/elsewhere", http.StatusMovedPermanently)
	}))
	defer srv.Close()
	_, err := New(srv.URL, "sk_x").Get(context.Background(), "n1")
	var e *Error
	if !errors.As(err, &e) || e.Status != 301 || e.Code != "redirect" || !strings.Contains(e.Message, "/elsewhere") {
		t.Fatalf("error: %v", err)
	}
	if hits.Load() != 1 {
		t.Errorf("%d requests", hits.Load())
	}
}
