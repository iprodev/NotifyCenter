package push

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// decrypt is an independent receiver-side implementation of RFC 8291.
func decrypt(t *testing.T, body []byte, ua *ecdh.PrivateKey, auth []byte) []byte {
	t.Helper()
	salt := body[:16]
	rs := binary.BigEndian.Uint32(body[16:20])
	idlen := int(body[20])
	asPub := body[21 : 21+idlen]
	ct := body[21+idlen:]
	if rs != 4096 || idlen != 65 {
		t.Fatalf("header: rs=%d idlen=%d", rs, idlen)
	}
	as, err := ecdh.P256().NewPublicKey(asPub)
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := ua.ECDH(as)
	prkKey, _ := hkdf.Extract(sha256.New, shared, auth)
	ikm, _ := hkdf.Expand(sha256.New, prkKey, "WebPush: info\x00"+string(ua.PublicKey().Bytes())+string(asPub), 32)
	prk, _ := hkdf.Extract(sha256.New, ikm, salt)
	cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if plain[len(plain)-1] != 0x02 {
		t.Fatalf("missing last-record delimiter")
	}
	return plain[:len(plain)-1]
}

func newBrowser(t *testing.T) (*ecdh.PrivateKey, []byte, Subscription) {
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	rand.Read(auth)
	var sub Subscription
	sub.Keys.P256dh = b64.EncodeToString(ua.PublicKey().Bytes())
	sub.Keys.Auth = b64.EncodeToString(auth)
	return ua, auth, sub
}

func TestEncryptRoundTrip(t *testing.T) {
	ua, auth, sub := newBrowser(t)
	payload := []byte(`{"title":"سلام"}`)
	body, err := Encrypt(payload, sub.Keys.P256dh, sub.Keys.Auth)
	if err != nil {
		t.Fatal(err)
	}
	if got := decrypt(t, body, ua, auth); string(got) != string(payload) {
		t.Fatalf("got %q", got)
	}
	// Standard base64 with padding is accepted too.
	std := strings.NewReplacer("-", "+", "_", "/").Replace(sub.Keys.P256dh) + "="
	if _, err := Encrypt(payload, std, sub.Keys.Auth); err != nil {
		t.Fatalf("padded base64: %v", err)
	}
}

func TestVAPID(t *testing.T) {
	v, err := GenerateVAPID()
	if err != nil {
		t.Fatal(err)
	}
	again, err := ParseVAPID(v.PrivateKey())
	if err != nil || again.PublicKey() != v.PublicKey() {
		t.Fatalf("reload: %v", err)
	}
	now := time.Unix(1_800_000_000, 0)
	header, err := v.Authorization("https://fcm.googleapis.com/fcm/send/abc", "mailto:me@example.com", now)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(strings.TrimPrefix(header, "vapid t="), ", k=", 2)
	if len(parts) != 2 || parts[1] != v.PublicKey() {
		t.Fatalf("header: %s", header)
	}
	jwt := strings.Split(parts[0], ".")
	claimsRaw, _ := b64.DecodeString(jwt[1])
	var claims map[string]any
	json.Unmarshal(claimsRaw, &claims)
	if claims["aud"] != "https://fcm.googleapis.com" || claims["sub"] != "mailto:me@example.com" || claims["exp"].(float64) != float64(now.Add(12*time.Hour).Unix()) {
		t.Fatalf("claims: %v", claims)
	}
	sig, _ := b64.DecodeString(jwt[2])
	pubRaw, _ := b64.DecodeString(v.PublicKey())
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), pubRaw)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(jwt[0] + "." + jwt[1]))
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(pub, sum[:], r, s) {
		t.Fatal("ES256 signature does not verify")
	}
}

func TestSubscriptionValidate(t *testing.T) {
	_, _, sub := newBrowser(t)
	hosts := DefaultPushHosts
	for endpoint, ok := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/x":            true,
		"https://jmt17.google.com/fcm/send/x":              true,
		"https://jmt18.google.com/fcm/send/x":              false,
		"https://www.google.com/fcm/send/x":                false,
		"https://jmt17.google.com.evil.com/x":              false,
		"https://updates.push.services.mozilla.com/wpush/": true,
		"https://web.push.apple.com/QGx":                   true,
		"https://evil.example.com/push":                    false,
		"https://fcm.googleapis.com.evil.com/x":            false,
		"http://fcm.googleapis.com/x":                      false,
		"not a url":                                        false,
	} {
		sub.Endpoint = endpoint
		if err := sub.Validate(hosts); (err == nil) != ok {
			t.Errorf("%s: %v", endpoint, err)
		}
	}
	sub.Endpoint = "https://fcm.googleapis.com/x"
	bad := sub
	bad.Keys.Auth = "short"
	if bad.Validate(hosts) == nil {
		t.Error("bad auth accepted")
	}
	bad = sub
	bad.Keys.P256dh = b64.EncodeToString(make([]byte, 65))
	if bad.Validate(hosts) == nil {
		t.Error("invalid point accepted")
	}
}

func TestWebPushSend(t *testing.T) {
	ua, auth, sub := newBrowser(t)
	var status atomic.Int32
	status.Store(201)
	var got []byte
	var headers http.Header
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		headers = r.Header.Clone()
		if status.Load() == 429 {
			w.Header().Set("Retry-After", "7")
		}
		w.WriteHeader(int(status.Load()))
	}))
	defer ts.Close()
	sub.Endpoint = ts.URL + "/push/abc"
	v, _ := GenerateVAPID()
	p := &WebPusher{Client: ts.Client(), VAPID: v, Subject: "https://example.com"}

	o := p.Send(context.Background(), sub, []byte(`{"id":"1"}`), time.Hour, true)
	if o.Result != Delivered {
		t.Fatalf("send: %v", o)
	}
	if headers.Get("Content-Encoding") != "aes128gcm" || headers.Get("TTL") != "3600" || headers.Get("Urgency") != "high" ||
		!strings.HasPrefix(headers.Get("Authorization"), "vapid t=") {
		t.Fatalf("headers: %v", headers)
	}
	if string(decrypt(t, got, ua, auth)) != `{"id":"1"}` {
		t.Fatal("payload")
	}
	for code, want := range map[int32]Result{410: Gone, 404: Gone, 429: Retry, 503: Retry, 400: Rejected, 403: Rejected} {
		status.Store(code)
		o := p.Send(context.Background(), sub, []byte("x"), time.Minute, false)
		if o.Result != want {
			t.Errorf("%d: %v", code, o)
		}
		if code == 429 && o.RetryAfter != 7*time.Second {
			t.Errorf("retry after: %v", o.RetryAfter)
		}
	}
	if o := p.Send(context.Background(), sub, make([]byte, MaxPayload+1), time.Minute, false); o.Result != Rejected {
		t.Errorf("oversized: %v", o)
	}
}

func testServiceAccount(t *testing.T, tokenURI string) (*ServiceAccount, *rsa.PublicKey) {
	t.Helper()
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	raw, _ := json.Marshal(map[string]string{
		"type": "service_account", "project_id": "demo-project", "private_key_id": "kid1",
		"private_key": pemKey, "client_email": "fcm@demo-project.iam.gserviceaccount.com", "token_uri": tokenURI,
	})
	sa, err := ParseServiceAccount(raw)
	if err != nil {
		t.Fatal(err)
	}
	return sa, &key.PublicKey
}

func TestParseServiceAccountErrors(t *testing.T) {
	for _, bad := range []string{
		`nope`,
		`{"type":"authorized_user"}`,
		`{"type":"service_account","project_id":"p","client_email":"e"}`,
		`{"type":"service_account","project_id":"p","client_email":"e","private_key":"not pem"}`,
		`{"type":"service_account","project_id":"p","client_email":"e","private_key":"x","token_uri":"http://evil.example.com"}`,
	} {
		if _, err := ParseServiceAccount([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestFCM(t *testing.T) {
	var tokenCalls, sendCalls atomic.Int32
	var pub *rsa.PublicKey
	var reply atomic.Value
	reply.Store(`200|{"name":"projects/demo-project/messages/1"}`)
	var lastMessage map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		tokenCalls.Add(1)
		r.ParseForm()
		jwt := strings.Split(r.Form.Get("assertion"), ".")
		sum := sha256.Sum256([]byte(jwt[0] + "." + jwt[1]))
		sig, _ := b64.DecodeString(jwt[2])
		if rsa.VerifyPKCS1v15(pub, 5 /* crypto.SHA256 */, sum[:], sig) != nil || r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":"invalid_grant","error_description":"bad signature"}`))
			return
		}
		claims, _ := b64.DecodeString(jwt[1])
		if !strings.Contains(string(claims), "firebase.messaging") {
			w.WriteHeader(400)
			return
		}
		w.Write([]byte(`{"access_token":"ya29.test","expires_in":3600}`))
	})
	mux.HandleFunc("POST /v1/projects/demo-project/messages:send", func(w http.ResponseWriter, r *http.Request) {
		sendCalls.Add(1)
		if r.Header.Get("Authorization") != "Bearer ya29.test" {
			w.WriteHeader(401)
			return
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		lastMessage, _ = body["message"].(map[string]any)
		parts := strings.SplitN(reply.Load().(string), "|", 2)
		var code int
		json.Unmarshal([]byte(parts[0]), &code)
		w.WriteHeader(code)
		w.Write([]byte(parts[1]))
	})
	ts := httptest.NewServer(mux)
	defer ts.Close()
	sa, key := testServiceAccount(t, "http://127.0.0.1"+strings.TrimPrefix(ts.URL, "http://127.0.0.1")+"/token")
	pub = key
	f := &FCM{Client: ts.Client(), Endpoint: ts.URL}

	msg := FCMMessage{Token: "device-1", Title: "سلام", Body: "body", Data: map[string]string{"nc_id": "n1"}, Urgent: true, TTL: time.Hour}
	if o := f.Send(context.Background(), sa, msg); o.Result != Delivered {
		t.Fatalf("send: %v", o)
	}
	if o := f.Send(context.Background(), sa, msg); o.Result != Delivered {
		t.Fatalf("second send: %v", o)
	}
	if tokenCalls.Load() != 1 {
		t.Fatalf("token requests: %d (should be cached)", tokenCalls.Load())
	}
	android := lastMessage["android"].(map[string]any)
	if lastMessage["token"] != "device-1" || android["priority"] != "HIGH" || android["ttl"] != "3600s" ||
		lastMessage["notification"].(map[string]any)["title"] != "سلام" || lastMessage["data"].(map[string]any)["nc_id"] != "n1" {
		t.Fatalf("message: %v", lastMessage)
	}
	cases := map[string]Result{
		`404|{"error":{"code":404,"status":"NOT_FOUND","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`: Gone,
		`403|{"error":{"code":403,"status":"PERMISSION_DENIED","details":[{"errorCode":"SENDER_ID_MISMATCH"}]}}`:                                                 Gone,
		`429|{"error":{"code":429,"status":"RESOURCE_EXHAUSTED","details":[{"errorCode":"QUOTA_EXCEEDED"}]}}`:                                                    Retry,
		`503|{"error":{"code":503,"status":"UNAVAILABLE"}}`:                                                                                                      Retry,
		`401|{"error":{"code":401,"status":"UNAUTHENTICATED","details":[{"errorCode":"THIRD_PARTY_AUTH_ERROR"}]}}`:                                               ConfigError,
		`400|{"error":{"code":400,"status":"INVALID_ARGUMENT","details":[{"errorCode":"INVALID_ARGUMENT"}]}}`:                                                    Rejected,
	}
	for r, want := range cases {
		reply.Store(r)
		if o := f.Send(context.Background(), sa, msg); o.Result != want {
			t.Errorf("%s: got %v", r[:3], o)
		}
	}
	// A rejected token request is a configuration error.
	bad, _ := testServiceAccount(t, ts.URL+"/token")
	if o := f.Send(context.Background(), bad, msg); o.Result != ConfigError || !strings.Contains(o.Err.Error(), "bad signature") {
		t.Fatalf("bad key: %v", o)
	}
	_ = url.Values{}
}

func TestTelegram(t *testing.T) {
	var reply atomic.Value
	var sent map[string]any
	reply.Store(`200|{"ok":true,"result":{"message_id":1}}`)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/botTOKEN/") {
			w.WriteHeader(404)
			w.Write([]byte(`{"ok":false,"error_code":404,"description":"Not Found"}`))
			return
		}
		switch strings.TrimPrefix(r.URL.Path, "/botTOKEN/") {
		case "getMe":
			w.Write([]byte(`{"ok":true,"result":{"id":1,"is_bot":true,"username":"nc_test_bot"}}`))
		case "sendMessage":
			json.NewDecoder(r.Body).Decode(&sent)
			parts := strings.SplitN(reply.Load().(string), "|", 2)
			var code int
			json.Unmarshal([]byte(parts[0]), &code)
			w.WriteHeader(code)
			w.Write([]byte(parts[1]))
		}
	}))
	defer ts.Close()
	tg := &Telegram{Token: "TOKEN", API: ts.URL, Client: ts.Client()}
	if name, err := tg.GetMe(context.Background()); err != nil || name != "nc_test_bot" {
		t.Fatalf("getMe: %q %v", name, err)
	}
	text := TelegramText("warning", "<Maintenance>", "Back at 23:00 & later", "Shop")
	o := tg.SendMessage(context.Background(), "-100123", text, []TelegramButton{{Text: "Open", URL: "https://e.com"}})
	if o.Result != Delivered || sent["chat_id"].(float64) != -100123 || sent["parse_mode"] != "HTML" ||
		!strings.Contains(sent["text"].(string), "<b>&lt;Maintenance&gt;</b>") || !strings.Contains(sent["text"].(string), "&amp; later") {
		t.Fatalf("send: %v %v", o, sent)
	}
	cases := map[string]Result{
		`403|{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`:                   Gone,
		`400|{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`:                              Gone,
		`429|{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":3}}`:         Retry,
		`400|{"ok":false,"error_code":400,"description":"group upgraded","parameters":{"migrate_to_chat_id":-1009}}`: Retry,
		`400|{"ok":false,"error_code":400,"description":"Bad Request: can't parse entities"}`:                        Rejected,
		`502|{"ok":false,"error_code":502,"description":"Bad Gateway"}`:                                              Retry,
	}
	for r, want := range cases {
		reply.Store(r)
		o := tg.SendMessage(context.Background(), "@channel", "x", nil)
		if o.Result != want {
			t.Errorf("%s: %v", r, o)
		}
		if strings.Contains(r, "migrate") && o.MigrateTo != "-1009" {
			t.Errorf("migrate: %q", o.MigrateTo)
		}
		if strings.Contains(r, "retry_after") && o.RetryAfter != 3*time.Second {
			t.Errorf("retry after: %v", o.RetryAfter)
		}
	}
	wrong := &Telegram{Token: "WRONG", API: ts.URL, Client: ts.Client()}
	if o := wrong.SendMessage(context.Background(), "1", "x", nil); o.Result != ConfigError {
		t.Errorf("bad token: %v", o)
	}
	if _, err := wrong.GetMe(context.Background()); err == nil || strings.Contains(err.Error(), "WRONG") {
		t.Errorf("errors must not leak the token: %v", err)
	}
}

func TestTruncate(t *testing.T) {
	if Truncate("سلام دنیا", 4) != "سلا…" || Truncate("abc", 5) != "abc" {
		t.Fatal(Truncate("سلام دنیا", 4))
	}
}

func TestWebhooks(t *testing.T) {
	var got []*http.Request
	var bodies [][]byte
	status := 204
	answer := ""
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, bodies = append(got, r), append(bodies, b)
		w.WriteHeader(status)
		io.WriteString(w, answer)
	}))
	defer ts.Close()
	start := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	h := &Webhooks{Client: ts.Client(), Now: func() time.Time { return start }}
	m := WebhookMessage{Event: "notification", ID: "n1", App: "shop", AppName: "Shop", Level: "warning", Title: "Sale <now>",
		Text: "50% off & more", URL: "https://shop.example/sale", ImageURL: "https://shop.example/a.png",
		Buttons: []WebhookButton{{Label: "Buy", URL: "https://shop.example/buy"}, {Label: "App", URL: "myapp://x"}}, StartsAt: &start}

	if o := h.Send(context.Background(), ts.URL+"/api/webhooks/1/tok", WebhookConfig{Format: FormatDiscord}, m); o.Result != Delivered {
		t.Fatalf("discord: %v", o)
	}
	var d map[string]any
	json.Unmarshal(bodies[0], &d)
	embed := d["embeds"].([]any)[0].(map[string]any)
	if embed["title"] != "Sale <now>" || embed["url"] != "https://shop.example/sale" || embed["color"].(float64) != 0xe5a000 ||
		!strings.Contains(embed["description"].(string), "[Buy](https://shop.example/buy)") || strings.Contains(embed["description"].(string), "myapp") {
		t.Fatalf("discord body: %s", bodies[0])
	}

	status = 200
	answer = "ok"
	if o := h.Send(context.Background(), ts.URL+"/services/T/B/x", WebhookConfig{Format: FormatSlack}, m); o.Result != Delivered {
		t.Fatalf("slack: %v", o)
	}
	var sl struct {
		Blocks []struct {
			Text     struct{ Text string }
			Elements []struct{ URL string }
		}
	}
	json.Unmarshal(bodies[1], &sl)
	if sl.Blocks[0].Text.Text != "*⚠️ Sale &lt;now&gt;*\n50% off &amp; more" || sl.Blocks[2].Elements[1].URL != "https://shop.example/buy" {
		t.Fatalf("slack body: %s", bodies[1])
	}

	if o := h.Send(context.Background(), ts.URL+"/hook", WebhookConfig{Format: FormatJSON, Secret: "whsec_x"}, m); o.Result != Delivered {
		t.Fatalf("json: %v", o)
	}
	r := got[2]
	if r.Header.Get("X-NotifyCenter-Event") != "notification" || r.Header.Get("X-NotifyCenter-Signature") != Sign("whsec_x", start.Unix(), bodies[2]) {
		t.Fatalf("json headers: %v", r.Header)
	}

	for _, c := range []struct {
		status int
		answer string
		format string
		want   Result
	}{
		{404, "no_service", FormatSlack, Gone},
		{401, `{"message":"Invalid Webhook Token"}`, FormatDiscord, Gone},
		{429, `{"retry_after": 1.5}`, FormatDiscord, Retry},
		{400, "invalid_payload", FormatSlack, Rejected},
		{503, "", FormatJSON, Retry},
		{410, "", FormatJSON, Gone},
	} {
		status, answer = c.status, c.answer
		o := h.Send(context.Background(), ts.URL+"/secret-path", WebhookConfig{Format: c.format}, m)
		if o.Result != c.want || strings.Contains(o.String(), "secret-path") {
			t.Errorf("%d %s: %v", c.status, c.format, o)
		}
		if c.status == 429 && o.RetryAfter != 1500*time.Millisecond {
			t.Errorf("retry after: %v", o.RetryAfter)
		}
	}
	// Network errors do not leak the secret path.
	o := (&Webhooks{Client: ts.Client()}).Send(context.Background(), "http://127.0.0.1:1/very-secret-token", WebhookConfig{}, m)
	if o.Result != Retry || strings.Contains(o.String(), "very-secret-token") {
		t.Fatalf("network error: %v", o)
	}
	if GuessFormat("https://discord.com/api/webhooks/1/x") != FormatDiscord || GuessFormat("https://hooks.slack.com/services/a") != FormatSlack ||
		GuessFormat("https://example.com/hook") != FormatJSON {
		t.Fatal("guess format")
	}
	if ValidateWebhookURL("ftp://x") == nil || ValidateWebhookURL("https://user:pw@x.com/") == nil || ValidateWebhookURL("https://x.com/h") != nil {
		t.Fatal("validate")
	}
}

func TestTelegramLimiter(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	l := NewTelegramLimiter(func() time.Time { return now })
	l.Rate, l.Burst = 2, 2
	if n, _ := l.Budget(); n != 2 {
		t.Fatalf("budget: %d", n)
	}
	if !l.Reserve("1").IsZero() {
		t.Fatal("first message waits")
	}
	if at := l.Reserve("1"); !at.Equal(now.Add(time.Second)) {
		t.Fatalf("same private chat: %v", at)
	}
	if !l.Reserve("-1002").IsZero() {
		t.Fatal("other chat waits")
	}
	if at := l.Reserve("3"); !at.Equal(now.Add(500 * time.Millisecond)) {
		t.Fatalf("no tokens left: %v", at)
	}
	if n, wait := l.Budget(); n != 0 || wait != 500*time.Millisecond {
		t.Fatalf("budget: %d %v", n, wait)
	}
	now = now.Add(500 * time.Millisecond)
	if !l.Reserve("3").IsZero() {
		t.Fatal("token refilled")
	}
	now = now.Add(2 * time.Second)
	if at := l.Reserve("-1002"); !at.Equal(now.Add(500 * time.Millisecond)) {
		t.Fatalf("group gap: %v", at)
	}
	l.Pause(5 * time.Second)
	if at := l.Reserve("9"); !at.Equal(now.Add(5 * time.Second)) {
		t.Fatalf("paused: %v", at)
	}
	if n, wait := l.Budget(); n != 0 || wait != 5*time.Second {
		t.Fatalf("budget while paused: %d %v", n, wait)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if l.Wait(ctx, "9") == nil {
		t.Fatal("wait ignores the context")
	}
	if !IsGroupChat("-100123") || !IsGroupChat("@news") || IsGroupChat("12345") {
		t.Fatal("group chats")
	}
}
