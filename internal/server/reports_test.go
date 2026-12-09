package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/push"
	"github.com/iprodev/notifycenter/internal/store"
)

func (e *env) subscribeBrowser(t *testing.T, a testApp, fake *fakePushService, user, path string) fakeBrowser {
	t.Helper()
	b := newFakeBrowser()
	r := e.do("POST", "/v1/push/subscriptions", map[string]any{
		"user": user, "type": "webpush", "subscription": b.subscription(fake.srv.URL + path),
	}, "X-App-Key", a.pk)
	if r.code != http.StatusCreated {
		t.Fatalf("subscribe %s: %d %s", user, r.code, r.body)
	}
	return b
}

func TestDeliveryReportAndOpens(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	other := e.app("blog")
	fake := newFakePushService(t)
	e.usePushHTTP(fake.srv.Client())
	alice := e.subscribeBrowser(t, a, fake, "alice", "/a1")
	e.subscribeBrowser(t, a, fake, "alice", "/gone")
	e.subscribeBrowser(t, a, fake, "bob", "/b1")

	// The service answers 410 for /gone.
	fake.mu.Lock()
	fake.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fake.mu.Lock()
		defer fake.mu.Unlock()
		if r.URL.Path == "/gone" {
			w.WriteHeader(410)
			return
		}
		fake.got[r.URL.Path] = append(fake.got[r.URL.Path], body)
		w.WriteHeader(201)
	})
	fake.mu.Unlock()

	n := e.publish(a, map[string]any{"title": "Sale", "push": true, "url": "https://shop.example/sale",
		"actions": []map[string]any{{"label": "Cart", "url": "https://shop.example/cart"}},
		"target":  map[string]any{"users": []string{"alice"}}})
	id := n["id"].(string)
	e.pushNow()

	report := e.do("GET", "/v1/notifications/"+id+"/deliveries", nil, "Authorization", "Bearer "+a.sk).json(t)
	sum := report["summary"].(map[string]any)
	if sum["total"].(float64) != 2 || sum["delivered"].(float64) != 1 || sum["failed"].(float64) != 1 || sum["opened"].(float64) != 0 {
		t.Fatalf("summary: %v", sum)
	}
	if wp := report["byKind"].(map[string]any)["webpush"].(map[string]any); wp["total"].(float64) != 2 {
		t.Fatalf("by kind: %v", report["byKind"])
	}
	failed := e.do("GET", "/v1/notifications/"+id+"/deliveries?status=failed", nil, "Authorization", "Bearer "+a.sk).json(t)["items"].([]any)
	if len(failed) != 1 || failed[0].(map[string]any)["user"] != "alice" || !strings.Contains(failed[0].(map[string]any)["error"].(string), "410") {
		t.Fatalf("failed: %v", failed)
	}
	if r := e.do("GET", "/v1/notifications/"+id+"/deliveries", nil, "Authorization", "Bearer "+other.sk); r.code != http.StatusNotFound {
		t.Fatalf("another app's key: %d", r.code)
	}

	// The browser reports the open with the delivery token from the payload.
	msg := alice.open(t, fake.take("/a1")[0])
	token, _ := msg["delivery"].(string)
	if token == "" {
		t.Fatalf("payload without delivery token: %v", msg)
	}
	if r := e.do("POST", "/v1/push/opened", map[string]any{"delivery": token + "x"}, "Content-Type", "text/plain"); r.code != http.StatusBadRequest {
		t.Fatalf("forged token: %d", r.code)
	}
	for range 2 {
		if r := e.do("POST", "/v1/push/opened", map[string]any{"delivery": token}, "Content-Type", "text/plain"); r.code != http.StatusNoContent ||
			r.header.Get("Access-Control-Allow-Origin") != "*" {
			t.Fatalf("opened: %d %s", r.code, r.body)
		}
	}
	got := e.admin("GET", "/v1/notifications/"+id, nil).json(t)
	if got["stats"].(map[string]any)["pushOpened"].(float64) != 1 || got["stats"].(map[string]any)["clicked"].(float64) != 1 {
		t.Fatalf("stats after open: %v", got["stats"])
	}
	items := e.inbox(a, "user=alice")["items"].([]any)
	if !items[0].(map[string]any)["state"].(map[string]any)["clicked"].(bool) {
		t.Fatal("the open counts as the user's click")
	}

	// Open links forward to the notification's link or a button's link.
	r := e.do("GET", "/v1/push/open/"+token, nil)
	if r.code != http.StatusFound || r.header.Get("Location") != "https://shop.example/sale" {
		t.Fatalf("open link: %d %v", r.code, r.header)
	}
	if r := e.do("GET", "/v1/push/open/"+token+"?a=0", nil); r.header.Get("Location") != "https://shop.example/cart" {
		t.Fatalf("button link: %v", r.header)
	}
	if r := e.do("GET", "/v1/push/open/1.bad", nil); r.code != http.StatusNotFound {
		t.Fatalf("bad link: %d", r.code)
	}
	if sum := e.admin("GET", "/v1/notifications/"+id+"/deliveries?status=opened", nil).json(t); len(sum["items"].([]any)) != 1 {
		t.Fatalf("opened filter: %v", sum)
	}
}

func TestOpenLinksNeedAPublicURL(t *testing.T) {
	e := newEnv(t)
	if l := e.srv.openLink(t.Context(), 5, -1, false); l != "" {
		t.Fatalf("no public URL yet: %q", l)
	}
	r := e.admin("PATCH", "/v1/push/settings", map[string]any{"publicUrl": "http://1.2.3.4:8080/"})
	if r.code != 200 || r.json(t)["publicUrl"].(map[string]any)["value"] != "http://1.2.3.4:8080" {
		t.Fatalf("set: %d %s", r.code, r.body)
	}
	if l := e.srv.openLink(t.Context(), 5, 1, false); !strings.HasPrefix(l, "http://1.2.3.4:8080/v1/push/open/5.") || !strings.HasSuffix(l, "?a=1") {
		t.Fatalf("link: %q", l)
	}
	// Telegram buttons only use HTTPS addresses.
	if l := e.srv.openLink(t.Context(), 5, -1, true); l != "" {
		t.Fatalf("http link for Telegram: %q", l)
	}
	if r := e.admin("PATCH", "/v1/push/settings", map[string]any{"publicUrl": "https://x.example/path"}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("a path is refused: %d", r.code)
	}
	if id, ok := e.srv.parseDeliveryToken(e.srv.deliveryToken(123456)); !ok || id != 123456 {
		t.Fatal("token round trip")
	}
}

type hookCall struct {
	path   string
	header http.Header
	body   map[string]any
	raw    []byte
}

func TestWebhookDelivery(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	var mu sync.Mutex
	var calls []hookCall
	status := map[string]int{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		json.Unmarshal(raw, &body)
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, hookCall{r.URL.Path, r.Header, body, raw})
		if c := status[r.URL.Path]; c != 0 {
			w.WriteHeader(c)
			return
		}
		w.WriteHeader(204)
	}))
	defer ts.Close()
	e.usePushHTTP(ts.Client())
	e.srv.push.hooks.Client = ts.Client()
	take := func() []hookCall {
		mu.Lock()
		defer mu.Unlock()
		out := calls
		calls = nil
		return out
	}

	if r := e.admin("POST", "/v1/apps/shop/push/webhooks", map[string]any{"url": "ftp://x"}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("bad url: %d", r.code)
	}
	r := e.admin("POST", "/v1/apps/shop/push/webhooks", map[string]any{"url": ts.URL + "/api/webhooks/1/secret", "format": "discord", "label": "Team"})
	if r.code != http.StatusCreated {
		t.Fatalf("discord: %d %s", r.code, r.body)
	}
	r = e.admin("POST", "/v1/apps/shop/push/webhooks", map[string]any{"url": ts.URL + "/hook", "allNotifications": true, "targeted": true, "locale": "fa"})
	if r.code != http.StatusCreated {
		t.Fatalf("json: %d %s", r.code, r.body)
	}
	secret := r.json(t)["secret"].(string)
	// Webhooks choose with targeted and allNotifications, not as the owner's devices do.
	hook := r.json(t)["subscription"].(map[string]any)["id"].(string)
	if p := e.admin("PATCH", "/v1/apps/shop/push/subscriptions/"+hook, map[string]any{"receives": "tests"}); p.code != http.StatusConflict {
		t.Fatalf("receives of a webhook: %d %s", p.code, p.body)
	}
	pings := take()
	if len(pings) != 2 || pings[0].body["embeds"] == nil || pings[1].body["event"] != "ping" {
		t.Fatalf("pings: %v", pings)
	}
	if strings.Contains(string(e.admin("GET", "/v1/apps/shop/push", nil).body), "secret") {
		t.Fatal("webhook URLs and secrets must not be listed")
	}

	// Without push only the webhook that takes everything gets it, in its language.
	e.publish(a, map[string]any{"title": "Quiet", "translations": map[string]any{"fa": map[string]any{"title": "آرام"}}})
	e.pushNow()
	got := take()
	if len(got) != 1 || got[0].path != "/hook" || got[0].body["title"] != "آرام" {
		t.Fatalf("all notifications: %v", got)
	}
	ts1, _ := strconv.ParseInt(got[0].header.Get("X-NotifyCenter-Timestamp"), 10, 64)
	if got[0].header.Get("X-NotifyCenter-Signature") != push.Sign(secret, ts1, got[0].raw) {
		t.Fatal("signature")
	}

	// A notification for one user goes only to webhooks that asked for those.
	e.publish(a, map[string]any{"title": "Private", "push": true, "target": map[string]any{"users": []string{"42"}}})
	e.pushNow()
	if got := take(); len(got) != 1 || got[0].path != "/hook" {
		t.Fatalf("targeted: %v", got)
	}

	// A pushed notification for everyone goes to both.
	n := e.publish(a, map[string]any{"title": "Sale", "push": true, "level": "success", "url": "https://shop.example"})
	e.pushNow()
	got = take()
	if len(got) != 2 {
		t.Fatalf("push: %v", got)
	}
	report := e.admin("GET", "/v1/notifications/"+n["id"].(string)+"/deliveries", nil).json(t)
	if report["byKind"].(map[string]any)["webhook"].(map[string]any)["delivered"].(float64) != 2 {
		t.Fatalf("report: %v", report)
	}

	// A deleted Discord webhook is removed.
	mu.Lock()
	status["/api/webhooks/1/secret"] = 404
	mu.Unlock()
	e.publish(a, map[string]any{"title": "Again", "push": true})
	e.pushNow()
	take()
	if c := e.admin("GET", "/v1/apps/shop/push", nil).json(t)["counts"].(map[string]any); c["webhook"].(float64) != 1 {
		t.Fatalf("counts: %v", c)
	}
}

func TestNotifyOneUser(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	e.app("blog")
	fake := newFakePushService(t)
	e.usePushHTTP(fake.srv.Client())
	e.subscribeBrowser(t, a, fake, "alice", "/phone")
	e.subscribeBrowser(t, a, fake, "alice", "/laptop")
	e.subscribeBrowser(t, a, fake, "bob", "/bob")

	devices := e.do("GET", "/v1/users/alice/devices", nil, "Authorization", "Bearer "+a.sk).json(t)["items"].([]any)
	if len(devices) != 2 {
		t.Fatalf("devices: %v", devices)
	}
	if r := e.admin("GET", "/v1/users/alice/devices", nil); r.code != http.StatusBadRequest {
		t.Fatalf("admin without app: %d", r.code)
	}
	if r := e.admin("GET", "/v1/users/alice/devices?app=shop", nil); len(r.json(t)["items"].([]any)) != 2 {
		t.Fatalf("admin with app: %s", r.body)
	}

	r := e.do("POST", "/v1/users/alice/notifications", map[string]any{"title": "Your order shipped", "target": map[string]any{"users": []string{"bob"}}},
		"Authorization", "Bearer "+a.sk)
	if r.code != http.StatusCreated {
		t.Fatalf("notify: %d %s", r.code, r.body)
	}
	n := r.json(t)
	if n["push"] != true || len(n["target"].(map[string]any)["users"].([]any)) != 1 || n["target"].(map[string]any)["users"].([]any)[0] != "alice" {
		t.Fatalf("stored: %v", n)
	}
	e.pushNow()
	if len(fake.take("/phone")) != 1 || len(fake.take("/laptop")) != 1 || len(fake.take("/bob")) != 0 {
		t.Fatal("every device of alice, and nobody else")
	}
	if len(e.inbox(a, "user=bob")["items"].([]any)) != 0 || len(e.inbox(a, "user=alice")["items"].([]any)) != 1 {
		t.Fatal("inboxes")
	}
	r = e.do("POST", "/v1/users/alice/notifications", map[string]any{"title": "Inbox only", "push": false}, "Authorization", "Bearer "+a.sk)
	if r.code != http.StatusCreated || r.json(t)["push"] != false {
		t.Fatalf("push false: %s", r.body)
	}
	if r := e.do("POST", "/v1/users/a,b/notifications", map[string]any{"title": "x"}, "Authorization", "Bearer "+a.sk); r.code != http.StatusBadRequest {
		t.Fatalf("bad user: %d", r.code)
	}

	r = e.do("DELETE", "/v1/users/alice/devices", nil, "Authorization", "Bearer "+a.sk)
	if r.json(t)["removed"].(float64) != 2 {
		t.Fatalf("delete: %s", r.body)
	}
	if c := e.admin("GET", "/v1/apps/shop/push", nil).json(t)["counts"].(map[string]any); c["webpush"].(float64) != 1 {
		t.Fatalf("counts: %v", c)
	}
}

func TestTelegramRateLimit(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	var mu sync.Mutex
	sent := map[string]int{}
	flood := map[string]bool{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		chat := strconv.FormatFloat(body["chat_id"].(float64), 'f', 0, 64)
		mu.Lock()
		defer mu.Unlock()
		if flood[chat] {
			flood[chat] = false
			w.WriteHeader(429)
			io.WriteString(w, `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 7","parameters":{"retry_after":7}}`)
			return
		}
		sent[chat]++
		io.WriteString(w, `{"ok":true,"result":{"message_id":1}}`)
	}))
	defer ts.Close()
	e.usePushHTTP(ts.Client())
	e.srv.push.telegramAPI = ts.URL
	e.srv.store.SetMeta(t.Context(), metaTelegramToken, "123:ABC")
	lim := e.srv.push.tgLimit
	lim.Now = e.srv.store.Now // follow the test clock
	total := func() int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, c := range sent {
			n += c
		}
		return n
	}
	for i := range 60 {
		chat := strconv.Itoa(1000 + i)
		if _, err := e.srv.store.UpsertSubscription(t.Context(), store.Subscription{App: "shop", Kind: store.KindTelegram, Address: chat, User: "u" + chat}); err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	flood["1010"] = true
	mu.Unlock()

	n := e.publish(a, map[string]any{"title": "Sale", "push": true})
	e.pushNow()
	// At most one burst of 25 goes out, and sending stops as soon as
	// Telegram answers 429.
	first := total()
	if first < 1 || first > 24 {
		t.Fatalf("first burst: %d", first)
	}
	report := func() map[string]any {
		return e.admin("GET", "/v1/notifications/"+n["id"].(string)+"/deliveries", nil).json(t)["summary"].(map[string]any)
	}
	if s := report(); int(s["pending"].(float64)) != 60-first || s["failed"].(float64) != 0 {
		t.Fatalf("after the burst: %v", s)
	}
	// Telegram asked to wait 7 seconds: nothing goes out before that.
	e.clock.Add(3 * time.Second)
	if sent, wait := e.srv.telegramOnce(t.Context()); sent != 0 || wait != 4*time.Second {
		t.Fatalf("paused: %d %v", sent, wait)
	}
	for range 10 {
		e.clock.Add(5 * time.Second)
		e.srv.telegramOnce(t.Context())
	}
	if got := total(); got != 60 {
		t.Fatalf("all sent: %d", got)
	}
	s := report()
	if s["delivered"].(float64) != 60 || s["pending"].(float64) != 0 {
		t.Fatalf("report: %v", s)
	}
	// The flood-limited message did not use up an attempt.
	items := e.admin("GET", "/v1/notifications/"+n["id"].(string)+"/deliveries?user=u1010", nil).json(t)["items"].([]any)
	if items[0].(map[string]any)["attempts"].(float64) != 1 {
		t.Fatalf("attempts: %v", items[0])
	}

	// Two messages to one chat in a row: the second waits a second.
	e.publish(a, map[string]any{"title": "One", "push": true, "target": map[string]any{"users": []string{"u1000"}}})
	e.publish(a, map[string]any{"title": "Two", "push": true, "target": map[string]any{"users": []string{"u1000"}}})
	e.pushNow()
	mu.Lock()
	got := sent["1000"]
	mu.Unlock()
	if got != 2 {
		t.Fatalf("first of two: %d", got)
	}
	e.clock.Add(time.Second)
	e.srv.telegramOnce(t.Context())
	mu.Lock()
	got = sent["1000"]
	mu.Unlock()
	if got != 3 {
		t.Fatalf("second of two: %d", got)
	}
}

func TestRetention(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	fake := newFakePushService(t)
	e.usePushHTTP(fake.srv.Client())
	e.subscribeBrowser(t, a, fake, "alice", "/a")
	personal := e.publish(a, map[string]any{"title": "Your order", "push": true, "target": map[string]any{"users": []string{"alice"}}})
	forever := e.publish(a, map[string]any{"title": "Welcome", "display": "banner"})
	e.pushNow()

	// After 40 days the per-device log is gone, the totals stay.
	e.clock.Add(40 * 24 * time.Hour)
	e.srv.purge(t.Context())
	rep := e.admin("GET", "/v1/notifications/"+personal["id"].(string)+"/deliveries", nil).json(t)
	sum := rep["summary"].(map[string]any)
	if rep["pruned"] != true || sum["delivered"].(float64) != 1 || len(rep["items"].([]any)) != 0 || rep["detailsDays"].(float64) != 30 {
		t.Fatalf("after the delivery log expired: %v", rep)
	}
	if wp, _ := rep["byKind"].(map[string]any)["webpush"].(map[string]any); wp == nil || wp["delivered"].(float64) != 1 {
		t.Fatalf("the counts per channel should outlive the log: %v", rep["byKind"])
	}

	// After half a year personal notifications go, even without an end;
	// notifications for everyone without an end stay.
	e.clock.Add(150 * 24 * time.Hour)
	e.srv.purge(t.Context())
	if r := e.admin("GET", "/v1/notifications/"+personal["id"].(string), nil); r.code != http.StatusNotFound {
		t.Fatalf("personal notification: %d", r.code)
	}
	if r := e.admin("GET", "/v1/notifications/"+forever["id"].(string), nil); r.code != http.StatusOK {
		t.Fatalf("notification for everyone: %d", r.code)
	}
}
