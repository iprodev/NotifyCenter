package notifycenter

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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
