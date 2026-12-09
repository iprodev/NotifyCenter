package server

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var b64 = base64.RawURLEncoding

type fakeBrowser struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newFakeBrowser() fakeBrowser {
	k, _ := ecdh.P256().GenerateKey(rand.Reader)
	a := make([]byte, 16)
	rand.Read(a)
	return fakeBrowser{key: k, auth: a}
}

// subscription is what PushSubscription.toJSON() gives in Chrome and
// Firefox, expirationTime included.
func (b fakeBrowser) subscription(endpoint string) map[string]any {
	return map[string]any{"endpoint": endpoint, "expirationTime": nil, "keys": map[string]string{
		"p256dh": b64.EncodeToString(b.key.PublicKey().Bytes()), "auth": b64.EncodeToString(b.auth),
	}}
}

// open decrypts an aes128gcm Web Push body (RFC 8291).
func (b fakeBrowser) open(t *testing.T, body []byte) map[string]any {
	t.Helper()
	salt, idlen := body[:16], int(body[20])
	asPub, ct := body[21:21+idlen], body[21+idlen:]
	_ = binary.BigEndian.Uint32(body[16:20])
	as, _ := ecdh.P256().NewPublicKey(asPub)
	shared, _ := b.key.ECDH(as)
	prkKey, _ := hkdf.Extract(sha256.New, shared, b.auth)
	ikm, _ := hkdf.Expand(sha256.New, prkKey, "WebPush: info\x00"+string(b.key.PublicKey().Bytes())+string(asPub), 32)
	prk, _ := hkdf.Extract(sha256.New, ikm, salt)
	cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(plain[:len(plain)-1], &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// fakePushService records Web Push requests per path.
type fakePushService struct {
	mu     sync.Mutex
	status int
	got    map[string][][]byte
	srv    *httptest.Server
}

func newFakePushService(t *testing.T) *fakePushService {
	f := &fakePushService{status: 201, got: map[string][][]byte{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") {
			w.WriteHeader(400)
			return
		}
		f.got[r.URL.Path] = append(f.got[r.URL.Path], body)
		w.WriteHeader(f.status)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakePushService) take(path string) [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.got[path]
	delete(f.got, path)
	return out
}

func (f *fakePushService) setStatus(code int) {
	f.mu.Lock()
	f.status = code
	f.mu.Unlock()
}

func (e *env) usePushHTTP(c *http.Client) {
	e.srv.push.http = c
	e.srv.push.fcm.Client = c
	e.srv.push.hosts = append(e.srv.push.hosts, "127.0.0.1")
}

func (e *env) pushNow() {
	e.srv.pushOnce(context.Background())
	e.srv.telegramOnce(context.Background())
}

func TestWebPushDelivery(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	fake := newFakePushService(t)
	e.usePushHTTP(fake.srv.Client())

	cfg := e.do("GET", "/v1/push/config", nil, "X-App-Key", a.pk).json(t)
	if cfg["webPush"].(map[string]any)["publicKey"] == "" {
		t.Fatalf("config: %v", cfg)
	}

	alice, bob := newFakeBrowser(), newFakeBrowser()
	for user, b := range map[string]fakeBrowser{"alice": alice, "bob": bob} {
		r := e.do("POST", "/v1/push/subscriptions", map[string]any{
			"user": user, "type": "webpush", "subscription": b.subscription(fake.srv.URL + "/push/" + user), "locale": "fa",
		}, "X-App-Key", a.pk)
		if r.code != http.StatusCreated {
			t.Fatalf("subscribe %s: %d %s", user, r.code, r.body)
		}
	}
	// Endpoints outside the push services are refused.
	r := e.do("POST", "/v1/push/subscriptions", map[string]any{
		"user": "eve", "type": "webpush", "subscription": alice.subscription("https://evil.example.com/x"),
	}, "X-App-Key", a.pk)
	if r.code != http.StatusBadRequest {
		t.Fatalf("evil endpoint: %d", r.code)
	}

	n := e.publish(a, map[string]any{
		"title": "Order shipped", "body": "On its way", "push": true, "url": "https://shop.example/orders/1",
		"translations": map[string]any{"fa": map[string]any{"title": "سفارش ارسال شد"}},
		"target":       map[string]any{"users": []string{"alice"}},
	})
	e.publish(a, map[string]any{"title": "No push for this"})
	e.pushNow()

	got := fake.take("/push/alice")
	if len(got) != 1 || len(fake.take("/push/bob")) != 0 {
		t.Fatalf("deliveries: alice %d", len(got))
	}
	msg := alice.open(t, got[0])
	track := msg["track"].(map[string]any)
	if msg["id"] != n["id"] || msg["title"] != "سفارش ارسال شد" || msg["url"] != "https://shop.example/orders/1" ||
		msg["dir"] != "rtl" || track["key"] != a.pk || track["user"] != "alice" {
		t.Fatalf("payload: %v", msg)
	}
	// Each notification is pushed once.
	e.pushNow()
	if len(fake.take("/push/alice")) != 0 {
		t.Fatal("pushed twice")
	}
	stats := e.admin("GET", "/v1/notifications/"+n["id"].(string), nil).json(t)["stats"].(map[string]any)
	if stats["pushSent"].(float64) != 1 {
		t.Fatalf("stats: %v", stats)
	}

	// Temporary failures are retried later; gone subscriptions are removed.
	fake.setStatus(503)
	e.publish(a, map[string]any{"title": "Retry me", "push": true, "target": map[string]any{"users": []string{"bob"}}})
	e.pushNow()
	push := e.admin("GET", "/v1/apps/shop/push", nil).json(t)
	if push["counts"].(map[string]any)["pending"].(float64) != 1 {
		t.Fatalf("pending after 503: %v", push["counts"])
	}
	fake.setStatus(201)
	e.clock.Add(2 * time.Minute)
	fake.take("/push/bob")
	e.pushNow()
	if len(fake.take("/push/bob")) != 1 {
		t.Fatal("retry was not delivered")
	}
	fake.setStatus(410)
	e.publish(a, map[string]any{"title": "Gone", "push": true})
	e.pushNow()
	counts := e.admin("GET", "/v1/apps/shop/push", nil).json(t)["counts"].(map[string]any)
	if counts["webpush"].(float64) != 0 {
		t.Fatalf("gone subscriptions should be removed: %v", counts)
	}

	// Unsubscribe by endpoint.
	fake.setStatus(201)
	e.do("POST", "/v1/push/subscriptions", map[string]any{"user": "carol", "type": "webpush", "subscription": bob.subscription(fake.srv.URL + "/push/carol")}, "X-App-Key", a.pk)
	r = e.do("POST", "/v1/push/unsubscribe", map[string]any{"type": "webpush", "endpoint": fake.srv.URL + "/push/carol"}, "X-App-Key", a.pk)
	if r.json(t)["removed"] != true {
		t.Fatalf("unsubscribe: %s", r.body)
	}
}

func TestPushRespectsSignedUsers(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	fake := newFakePushService(t)
	e.usePushHTTP(fake.srv.Client())
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"requireSignedUsers": true})
	b := newFakeBrowser()
	r := e.do("POST", "/v1/push/subscriptions", map[string]any{"user": "42", "type": "webpush", "subscription": b.subscription(fake.srv.URL + "/p")}, "X-App-Key", a.pk)
	if r.code != http.StatusUnauthorized {
		t.Fatalf("unsigned subscribe: %d", r.code)
	}
	r = e.do("POST", "/v1/push/telegram/link", map[string]any{"user": "42"}, "X-App-Key", a.pk)
	if r.code != http.StatusUnauthorized {
		t.Fatalf("unsigned telegram link: %d", r.code)
	}
}

func testServiceAccountJSON(t *testing.T, tokenURI string) string {
	t.Helper()
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	raw, _ := json.Marshal(map[string]string{
		"type": "service_account", "project_id": "shop-app", "private_key_id": "k1",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email": "push@shop-app.iam.gserviceaccount.com", "token_uri": tokenURI,
	})
	return string(raw)
}

func TestFCMDelivery(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	var mu sync.Mutex
	var messages []map[string]any
	reply := `{"name":"projects/shop-app/messages/1"}`
	status := 200
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"access_token":"tok","expires_in":3600}`))
	})
	mux.HandleFunc("POST /v1/projects/shop-app/messages:send", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		defer mu.Unlock()
		messages = append(messages, body["message"].(map[string]any))
		w.WriteHeader(status)
		w.Write([]byte(reply))
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()
	e.usePushHTTP(ts.Client())
	e.srv.push.fcm.Endpoint = ts.URL

	if r := e.admin("PUT", "/v1/apps/shop/push/fcm", map[string]any{"credentials": "not json"}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("bad credentials: %d", r.code)
	}
	creds := testServiceAccountJSON(t, ts.URL+"/token")
	var credsObj map[string]any
	json.Unmarshal([]byte(creds), &credsObj)
	r := e.admin("PUT", "/v1/apps/shop/push/fcm", map[string]any{"credentials": credsObj})
	if r.code != 200 || r.json(t)["fcm"].(map[string]any)["projectId"] != "shop-app" {
		t.Fatalf("set credentials: %d %s", r.code, r.body)
	}
	if strings.Contains(string(e.admin("GET", "/v1/apps/shop", nil).body), "PRIVATE KEY") {
		t.Fatal("the private key must never be returned")
	}
	r = e.do("POST", "/v1/push/subscriptions", map[string]any{"user": "u1", "type": "fcm", "token": "device-token-0001", "platform": "android", "locale": "fa", "version": "2.0.0"}, "X-App-Key", a.pk)
	if r.code != http.StatusCreated || r.json(t)["fcmConfigured"] != true {
		t.Fatalf("subscribe: %d %s", r.code, r.body)
	}

	n := e.publish(a, map[string]any{"title": "Update ready", "level": "warning", "push": true, "data": map[string]any{"screen": "update"},
		"translations": map[string]any{"fa": map[string]any{"title": "به‌روزرسانی آماده است"}},
		"target":       map[string]any{"platforms": []string{"android"}, "minVersion": "1.5"}})
	e.publish(a, map[string]any{"title": "iOS only", "push": true, "target": map[string]any{"platforms": []string{"ios"}}})
	e.pushNow()
	mu.Lock()
	if len(messages) != 1 {
		t.Fatalf("messages: %d", len(messages))
	}
	m := messages[0]
	mu.Unlock()
	data := m["data"].(map[string]any)
	if m["token"] != "device-token-0001" || m["notification"].(map[string]any)["title"] != "به‌روزرسانی آماده است" ||
		data["nc_id"] != n["id"] || data["nc_data"] != `{"screen":"update"}` || m["android"].(map[string]any)["priority"] != "HIGH" {
		t.Fatalf("message: %v", m)
	}

	mu.Lock()
	status, reply = 404, `{"error":{"code":404,"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`
	mu.Unlock()
	e.publish(a, map[string]any{"title": "Again", "push": true})
	e.pushNow()
	if c := e.admin("GET", "/v1/apps/shop/push", nil).json(t)["counts"].(map[string]any); c["fcm"].(float64) != 0 {
		t.Fatalf("unregistered token should be removed: %v", c)
	}
	if r := e.admin("DELETE", "/v1/apps/shop/push/fcm", nil); r.json(t)["fcm"].(map[string]any)["configured"] != false {
		t.Fatalf("remove credentials: %s", r.body)
	}
}

// fakeTelegram is a minimal Bot API.
type fakeTelegram struct {
	mu      sync.Mutex
	updates []map[string]any
	sent    []map[string]any
	nextID  int64
	offsets []float64
	srv     *httptest.Server
}

func newFakeTelegram(t *testing.T) *fakeTelegram {
	f := &fakeTelegram{nextID: 1}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/bot123:ABC/") {
			w.WriteHeader(401)
			w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
			return
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		switch strings.TrimPrefix(r.URL.Path, "/bot123:ABC/") {
		case "getMe":
			w.Write([]byte(`{"ok":true,"result":{"id":123,"is_bot":true,"username":"shop_alerts_bot"}}`))
		case "getUpdates":
			time.Sleep(20 * time.Millisecond)
			f.mu.Lock()
			off, _ := body["offset"].(float64)
			f.offsets = append(f.offsets, off)
			ups := f.updates
			f.updates = nil
			f.mu.Unlock()
			res, _ := json.Marshal(map[string]any{"ok": true, "result": ups})
			w.Write(res)
		case "sendMessage":
			f.mu.Lock()
			f.sent = append(f.sent, body)
			f.mu.Unlock()
			w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
		default:
			w.Write([]byte(`{"ok":true,"result":true}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeTelegram) say(chat int64, text, lang string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, map[string]any{
		"update_id": f.nextID,
		"message": map[string]any{"message_id": f.nextID, "text": text,
			"chat": map[string]any{"id": chat, "type": "private", "first_name": "Hemn"},
			"from": map[string]any{"id": chat, "language_code": lang}},
	})
	f.nextID++
}

func (f *fakeTelegram) messages() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.sent
	f.sent = nil
	return out
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestTelegramDelivery(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	tg := newFakeTelegram(t)
	e.usePushHTTP(tg.srv.Client())
	e.srv.push.longPoll = tg.srv.Client()
	e.srv.push.telegramAPI = tg.srv.URL
	e.srv.push.tgLimit.PrivateGap, e.srv.push.tgLimit.GroupGap = 0, 0
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go e.srv.Run(ctx)
	defer e.srv.Shutdown()

	if r := e.admin("PATCH", "/v1/push/settings", map[string]any{"telegramBotToken": "wrong"}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("wrong token: %d %s", r.code, r.body)
	}
	r := e.admin("PATCH", "/v1/push/settings", map[string]any{"telegramBotToken": "123:ABC"})
	if r.code != 200 || r.json(t)["telegram"].(map[string]any)["bot"] != "shop_alerts_bot" {
		t.Fatalf("set token: %d %s", r.code, r.body)
	}

	// A user connects their chat through a one-time link.
	link := e.do("POST", "/v1/push/telegram/link", map[string]any{"user": "u7", "locale": "fa"}, "X-App-Key", a.pk).json(t)
	url := link["url"].(string)
	if !strings.HasPrefix(url, "https://t.me/shop_alerts_bot?start=") {
		t.Fatalf("link: %v", link)
	}
	code := strings.TrimPrefix(url, "https://t.me/shop_alerts_bot?start=")
	tg.say(555, "/start "+code, "fa")
	var replies []map[string]any
	waitFor(t, "the link reply", func() bool { replies = append(replies, tg.messages()...); return len(replies) > 0 })
	if !strings.Contains(replies[0]["text"].(string), "SHOP") {
		t.Fatalf("reply: %v", replies[0])
	}
	// The offset is saved so a restart does not handle the update again.
	waitFor(t, "the saved offset", func() bool {
		v, _ := e.st.GetMeta(context.Background(), "telegram_offset:shop_alerts_bot")
		return v == "2"
	})
	// The same code cannot be used twice.
	tg.say(556, "/start "+code, "en")
	replies = nil
	waitFor(t, "the expired reply", func() bool { replies = append(replies, tg.messages()...); return len(replies) > 0 })
	if !strings.Contains(replies[0]["text"].(string), "expired") {
		t.Fatalf("reused code: %v", replies[0])
	}

	// The owner links a group that receives everything.
	if r := e.admin("POST", "/v1/apps/shop/push/telegram", map[string]any{"chatId": "-100777", "label": "Team", "receives": "all"}); r.code != http.StatusCreated {
		t.Fatalf("owner link: %d %s", r.code, r.body)
	}
	tg.messages()

	e.publish(a, map[string]any{"title": "<Sale>", "body": "50% off", "push": true, "url": "https://shop.example/sale",
		"translations": map[string]any{"fa": map[string]any{"title": "حراج"}}, "target": map[string]any{"users": []string{"u7"}}})
	e.publish(a, map[string]any{"title": "Only for someone else", "push": true, "target": map[string]any{"users": []string{"u8"}}})
	var sent []map[string]any
	waitFor(t, "push messages", func() bool { sent = append(sent, tg.messages()...); return len(sent) >= 3 })
	byChat := map[float64][]string{}
	for _, m := range sent {
		byChat[m["chat_id"].(float64)] = append(byChat[m["chat_id"].(float64)], m["text"].(string))
	}
	if len(byChat[555]) != 1 || !strings.Contains(byChat[555][0], "حراج") || len(byChat[-100777]) != 2 {
		t.Fatalf("deliveries: %v", byChat)
	}
	for _, m := range sent {
		if m["chat_id"].(float64) == 555 {
			kb := m["reply_markup"].(map[string]any)["inline_keyboard"].([]any)
			if kb[0].([]any)[0].(map[string]any)["url"] != "https://shop.example/sale" {
				t.Fatalf("button: %v", kb)
			}
		}
	}

	// /stop removes the user's link but not the owner's group.
	tg.say(555, "/stop", "en")
	waitFor(t, "stop reply", func() bool { return len(tg.messages()) > 0 })
	counts := e.admin("GET", "/v1/apps/shop/push", nil).json(t)["counts"].(map[string]any)
	if counts["telegram"].(float64) != 1 || counts["owner"].(float64) != 1 {
		t.Fatalf("after /stop: %v", counts)
	}

	// The test button reaches owner subscriptions right away.
	res := e.admin("POST", "/v1/apps/shop/push/test", nil).json(t)["results"].([]any)
	if len(res) != 1 || res[0].(map[string]any)["result"] != "delivered" {
		t.Fatalf("test: %v", res)
	}
}

func TestDocs(t *testing.T) {
	e := newEnv(t)
	r := e.do("GET", "/docs", nil)
	body := string(r.body)
	if r.code != 200 || !strings.Contains(body, `<h2 id="push-for-clients">`) || !strings.Contains(body, `<a href="#signed-users">`) ||
		!strings.Contains(body, "<table>") || !strings.Contains(r.header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("docs: %d %.300s", r.code, body)
	}
	if strings.Contains(body, "<script") {
		t.Fatal("the docs page must not contain scripts")
	}
	r = e.do("GET", "/llms.txt", nil)
	if r.code != 200 || !strings.Contains(string(r.body), "http://example.com/v1/notifications") || strings.Contains(string(r.body), "{base}") {
		t.Fatalf("llms.txt: %s", r.body)
	}
	if full := string(e.do("GET", "/llms-full.txt", nil).body); !strings.Contains(full, "## Push administration") {
		t.Fatal("llms-full.txt lacks the reference")
	}

	// Every API route is in the OpenAPI description.
	var spec struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(e.do("GET", "/openapi.json", nil).body, &spec); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	routes := regexp.MustCompile(`mux\.Handle(?:Func)?\("(GET|POST|PATCH|PUT|DELETE) (/[^"]*)"`).FindAllStringSubmatch(string(src), -1)
	if len(routes) < 30 {
		t.Fatalf("found only %d routes", len(routes))
	}
	for _, m := range routes {
		method, path := strings.ToLower(m[1]), m[2]
		if strings.HasPrefix(path, "/sdk/") || strings.HasPrefix(path, "/admin") || path == "/{$}" || path == "/favicon.ico" {
			continue
		}
		if _, ok := spec.Paths[path][method]; !ok {
			t.Errorf("openapi.json lacks %s %s", m[1], path)
		}
	}
}

func TestRenderMarkdown(t *testing.T) {
	out := renderMarkdown("# T\n\nText with `a|b` and **bold** and [x](javascript:alert(1)) and [y](#z).\n\n| A | B |\n|---|---|\n| `x|y` | <b> |\n\n- one\n- two\n\n1. first\n2. second\n\n```json\n{\"a\": \"<\"}\n```\n")
	for _, want := range []string{`<h1 id="t">T</h1>`, `<code>a|b</code>`, `<strong>bold</strong>`, `[x](javascript:alert(1))`, `<a href="#z">y</a>`,
		`<td><code>x|y</code></td><td>&lt;b&gt;</td>`, `<ul><li>one</li><li>two</li></ul>`, `<ol><li>first</li><li>second</li></ol>`,
		`<pre><code class="language-json">{&#34;a&#34;: &#34;&lt;&#34;}</code></pre>`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in\n%s", want, out)
		}
	}
	if slug("`GET /v1/inbox`") != "get-v1inbox" || slug("Push for clients") != "push-for-clients" {
		t.Fatal("slug")
	}
}

func TestTelegramResumesFromSavedOffset(t *testing.T) {
	e := newEnv(t)
	tg := newFakeTelegram(t)
	e.usePushHTTP(tg.srv.Client())
	e.srv.push.longPoll = tg.srv.Client()
	e.srv.push.telegramAPI = tg.srv.URL
	if err := e.st.SetMeta(context.Background(), "telegram_offset:shop_alerts_bot", "41"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go e.srv.Run(ctx)
	defer e.srv.Shutdown()
	if r := e.admin("PATCH", "/v1/push/settings", map[string]any{"telegramBotToken": "123:ABC"}); r.code != 200 {
		t.Fatalf("set token: %d %s", r.code, r.body)
	}
	waitFor(t, "the first getUpdates", func() bool {
		tg.mu.Lock()
		defer tg.mu.Unlock()
		return len(tg.offsets) > 0
	})
	tg.mu.Lock()
	first := tg.offsets[0]
	tg.mu.Unlock()
	if first != 41 {
		t.Fatalf("polling started at offset %v, want the saved 41", first)
	}
}

// Browsers differ in what toJSON() of a subscription holds: Chrome and
// Firefox add expirationTime (null, or a time), Safari leaves it out.
func TestSubscriptionShapesOfBrowsers(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	fake := newFakePushService(t)
	e.usePushHTTP(fake.srv.Client())
	for name, expiration := range map[string]any{"chrome": nil, "expiring": 1790000000000.5, "safari": "absent"} {
		sub := newFakeBrowser().subscription(fake.srv.URL + "/" + name)
		switch expiration {
		case "absent":
			delete(sub, "expirationTime")
		default:
			sub["expirationTime"] = expiration
		}
		r := e.do("POST", "/v1/push/subscriptions", map[string]any{"user": name, "type": "webpush", "subscription": sub}, "X-App-Key", a.pk)
		if r.code != http.StatusCreated {
			t.Errorf("%s as a user: %d %s", name, r.code, r.body)
		}
		if r := e.admin("POST", "/v1/apps/shop/push/owner", map[string]any{"subscription": sub, "label": name}); r.code != http.StatusCreated {
			t.Errorf("%s as the owner: %d %s", name, r.code, r.body)
		}
	}
	// The push still reaches them.
	e.publish(a, map[string]any{"title": "Hi", "push": true})
	e.pushNow()
	for _, name := range []string{"chrome", "expiring", "safari"} {
		if n := len(fake.take("/" + name)); n != 1 {
			t.Errorf("%s got %d pushes", name, n)
		}
	}
	// Anything else unknown is still refused, so typos do not pass silently.
	sub := newFakeBrowser().subscription(fake.srv.URL + "/x")
	sub["endpoints"] = "typo"
	if r := e.do("POST", "/v1/push/subscriptions", map[string]any{"user": "x", "type": "webpush", "subscription": sub}, "X-App-Key", a.pk); r.code != http.StatusBadRequest {
		t.Errorf("an unknown field: %d", r.code)
	}
}

// What the browser SDK sends from Chrome Beta, Dev or Canary, Brave or
// Vivaldi: an endpoint on jmt17.google.com and the expirationTime that
// toJSON() adds, as text/plain. Both were refused once (an unknown host,
// and bad_json "unknown field expirationTime").
func TestChromiumSubscriptionAsTheSDKSendsIt(t *testing.T) {
	e := newEnv(t)
	a := e.app("svenska")
	for i, expiration := range []any{nil, 1790000000000} {
		sub := newFakeBrowser().subscription(fmt.Sprintf("https://jmt17.google.com/fcm/send/learner%d:APA91b", i))
		sub["expirationTime"] = expiration
		body, _ := json.Marshal(map[string]any{"user": fmt.Sprint("learner", i), "type": "webpush", "subscription": sub,
			"platform": "web", "locale": "sv", "version": "", "tags": []string{}})
		r := e.do("POST", "/v1/push/subscriptions", string(body), "X-App-Key", a.pk, "Content-Type", "text/plain")
		if r.code != http.StatusCreated || r.json(t)["type"] != "webpush" {
			t.Fatalf("user, expirationTime %v: %d %s", expiration, r.code, r.body)
		}
		owner := map[string]any{"subscription": newFakeBrowser().subscription(fmt.Sprintf("https://jmt17.google.com/fcm/send/owner%d", i))}
		owner["subscription"].(map[string]any)["expirationTime"] = expiration
		if r := e.admin("POST", "/v1/apps/svenska/push/owner", owner); r.code != http.StatusCreated {
			t.Fatalf("owner, expirationTime %v: %d %s", expiration, r.code, r.body)
		}
	}
	if c := e.admin("GET", "/v1/apps/svenska/push", nil).json(t)["counts"].(map[string]any); c["webpush"] != float64(4) {
		t.Fatalf("counts: %v", c)
	}
	// A look-alike host is still refused.
	sub := newFakeBrowser().subscription("https://jmt17.google.com.example.net/fcm/send/x")
	if r := e.do("POST", "/v1/push/subscriptions", map[string]any{"user": "x", "type": "webpush", "subscription": sub}, "X-App-Key", a.pk); r.code != http.StatusBadRequest {
		t.Fatalf("look-alike host: %d %s", r.code, r.body)
	}
}
