package server

import (
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"testing"

	"github.com/iprodev/notifycenter/internal/push/smtptest"
)

// useMail starts a mail server and points the server at it.
func (e *env) useMail(t *testing.T) *smtptest.Server {
	t.Helper()
	ms, err := smtptest.Start(false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.srv.push.mail.Close(); ms.Close() })
	r := e.admin("PATCH", "/v1/push/settings", map[string]any{
		"publicUrl": "https://notify.example.com",
		"email":     map[string]any{"host": ms.Host, "port": ms.Port, "from": "notify@example.com"},
	})
	if r.code != http.StatusOK {
		t.Fatalf("mail settings: %d %s", r.code, r.body)
	}
	return ms
}

type readMail struct {
	to, subject, text, html string
	header                  mail.Header
}

func readMessage(t *testing.T, m smtptest.Message) readMail {
	t.Helper()
	msg, err := mail.ReadMessage(strings.NewReader(m.Data))
	if err != nil {
		t.Fatal(err)
	}
	out := readMail{to: m.To, header: msg.Header}
	out.subject, _ = new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	_, params, _ := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	mr := multipart.NewReader(msg.Body, params["boundary"])
	for {
		p, err := mr.NextPart()
		if err != nil {
			break
		}
		var r io.Reader = p
		if p.Header.Get("Content-Transfer-Encoding") == "quoted-printable" {
			r = quotedprintable.NewReader(p)
		}
		b, _ := io.ReadAll(r)
		if strings.HasPrefix(p.Header.Get("Content-Type"), "text/html") {
			out.html = string(b)
		} else {
			out.text = string(b)
		}
	}
	return out
}

func (e *env) setEmail(t *testing.T, a testApp, user string, body map[string]any) map[string]any {
	t.Helper()
	r := e.do("PUT", "/v1/users/"+user+"/email", body, "Authorization", "Bearer "+a.sk)
	if r.code != http.StatusOK {
		t.Fatalf("set email of %s: %d %s", user, r.code, r.body)
	}
	return r.json(t)
}

func TestEmailSettings(t *testing.T) {
	e := newEnv(t)
	st := e.admin("GET", "/v1/push/settings", nil).json(t)["email"].(map[string]any)
	if st["configured"] != false || st["managed"] != false {
		t.Fatalf("fresh settings: %v", st)
	}
	// Without a mail server a test cannot be sent.
	if r := e.admin("POST", "/v1/push/settings/email/test", map[string]any{"to": "me@example.com"}); r.code != http.StatusConflict {
		t.Fatalf("test without a server: %d %s", r.code, r.body)
	}
	ms, err := smtptest.Start(false)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	ms.User, ms.Pass = "mailer", "secret"

	for _, bad := range []map[string]any{
		{"host": "smtp example", "from": "notify@example.com"},
		{"host": ms.Host, "port": ms.Port, "from": "nobody"},
		{"host": ms.Host, "port": ms.Port, "from": "notify@example.com", "security": "ssl"},
		{"host": ms.Host, "port": ms.Port, "from": "notify@example.com", "username": "mailer", "password": "wrong"},
		{"host": ms.Host, "port": 1, "from": "notify@example.com"}, // nothing listens there
	} {
		if r := e.admin("PATCH", "/v1/push/settings", map[string]any{"email": bad}); r.code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d %s", bad, r.code, r.body)
		}
	}
	r := e.admin("PATCH", "/v1/push/settings", map[string]any{"email": map[string]any{
		"host": ms.Host, "port": ms.Port, "from": "Notify@Example.com", "fromName": "Shop", "username": "mailer", "password": "secret",
	}})
	st, _ = r.json(t)["email"].(map[string]any)
	if r.code != http.StatusOK || st["configured"] != true || st["hasPassword"] != true || st["from"] != "Notify@example.com" || st["username"] != "mailer" {
		t.Fatalf("saved settings: %d %s", r.code, r.body)
	}
	if strings.Contains(string(r.body), "secret") {
		t.Fatal("the password is shown")
	}
	// Changing something else keeps the password.
	r = e.admin("PATCH", "/v1/push/settings", map[string]any{"email": map[string]any{
		"host": ms.Host, "port": ms.Port, "from": "notify@example.com", "fromName": "Store", "username": "mailer",
	}})
	if st := r.json(t)["email"].(map[string]any); r.code != http.StatusOK || st["fromName"] != "Store" || st["hasPassword"] != true {
		t.Fatalf("update: %d %s", r.code, r.body)
	}
	if r := e.admin("POST", "/v1/push/settings/email/test", map[string]any{"to": "not an address"}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("bad test address: %d", r.code)
	}
	r = e.admin("POST", "/v1/push/settings/email/test", map[string]any{"to": "me@example.com"})
	if r.code != http.StatusOK || r.json(t)["result"] != "delivered" {
		t.Fatalf("test: %d %s", r.code, r.body)
	}
	got := ms.Messages()
	if len(got) != 1 || got[0].To != "me@example.com" || got[0].User != "mailer" {
		t.Fatalf("test message: %+v", got)
	}
	if from, _ := mail.ParseAddress(readMessage(t, got[0]).header.Get("From")); from == nil || from.Name != "Store" {
		t.Errorf("sender name: %v", from)
	}
	// Only the admin sets the mail server.
	a := e.app("shop")
	if r := e.do("PATCH", "/v1/push/settings", map[string]any{"email": map[string]any{"host": ""}}, "Authorization", "Bearer "+a.sk); r.code != http.StatusForbidden && r.code != http.StatusUnauthorized {
		t.Errorf("app key changed the mail server: %d", r.code)
	}
	// Removing it.
	r = e.admin("PATCH", "/v1/push/settings", map[string]any{"email": map[string]any{"host": ""}})
	if st := r.json(t)["email"].(map[string]any); st["configured"] != false {
		t.Fatalf("removed: %s", r.body)
	}
}

func TestEmailDelivery(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	ms := e.useMail(t)

	for _, bad := range []string{"", "nobody", "a@b", "a@b.com, c@d.com", "A <a@b.com>"} {
		if r := e.do("PUT", "/v1/users/alice/email", map[string]any{"email": bad}, "Authorization", "Bearer "+a.sk); r.code != http.StatusUnprocessableEntity {
			t.Errorf("%q: %d %s", bad, r.code, r.body)
		}
	}
	// Sites and apps cannot set addresses, only servers.
	if r := e.do("PUT", "/v1/users/alice/email", map[string]any{"email": "alice@example.com"}, "X-App-Key", a.pk); r.code == http.StatusOK {
		t.Fatal("a public key set an address")
	}
	got := e.setEmail(t, a, "alice", map[string]any{"email": "Alice@Example.com", "locale": "fa"})
	if got["subscribed"] != true || got["email"] != "a…e@example.com" {
		t.Fatalf("set: %v", got)
	}
	if r := e.do("GET", "/v1/users/alice/email", nil, "Authorization", "Bearer "+a.sk).json(t); r["subscribed"] != true || r["email"] != "a…e@example.com" {
		t.Fatalf("get: %v", r)
	}
	if r := e.do("GET", "/v1/users/nobody/email", nil, "Authorization", "Bearer "+a.sk).json(t); r["subscribed"] != false || r["email"] != "" {
		t.Fatalf("get of a user without address: %v", r)
	}
	// A new address replaces the old one.
	e.setEmail(t, a, "alice", map[string]any{"email": "alice@example.org", "locale": "fa"})
	devices := e.do("GET", "/v1/users/alice/devices", nil, "Authorization", "Bearer "+a.sk).json(t)["items"].([]any)
	if len(devices) != 1 || devices[0].(map[string]any)["kind"] != "email" || devices[0].(map[string]any)["label"] != "a…e@example.org" {
		t.Fatalf("devices: %v", devices)
	}
	if strings.Contains(string(e.admin("GET", "/v1/apps/shop/push", nil).body), "alice@example.org") {
		t.Error("the full address is listed")
	}
	if c := e.admin("GET", "/v1/apps/shop/push", nil).json(t)["counts"].(map[string]any); c["email"] != float64(1) {
		t.Errorf("counts: %v", c)
	}

	id := e.publish(a, map[string]any{
		"title": "Hello {{name|friend}}", "body": "Your **order** is ready.", "format": "markdown", "level": "success",
		"url": "https://shop.example/orders/1", "imageUrl": "https://cdn.example.com/a.png",
		"actions":      []map[string]any{{"id": "track", "label": "Track", "url": "https://shop.example/track/1"}},
		"translations": map[string]any{"fa": map[string]any{"title": "سلام {{name|دوست}}", "body": "**سفارش** شما آماده است."}},
		"push":         true, "target": map[string]any{"users": []string{"alice"}},
	})["id"].(string)
	e.pushNow()
	mails := ms.Messages()
	if len(mails) != 1 {
		t.Fatalf("got %d emails", len(mails))
	}
	m := readMessage(t, mails[0])
	if m.to != "alice@example.org" || m.subject != "سلام دوست" {
		t.Fatalf("to %q, subject %q", m.to, m.subject)
	}
	if from, _ := mail.ParseAddress(m.header.Get("From")); from == nil || from.Name != "SHOP" || from.Address != "notify@example.com" {
		t.Errorf("from: %q", m.header.Get("From"))
	}
	for _, want := range []string{`dir="rtl"`, "<strong>سفارش</strong>", `src="https://cdn.example.com/a.png"`, "باز کردن", "Track", "لغو اشتراک", "#16a34a"} {
		if !strings.Contains(m.html, want) {
			t.Errorf("HTML lacks %q", want)
		}
	}
	if strings.Contains(m.html, "https://shop.example/orders/1") {
		t.Error("the link does not go through the server, so opens are not counted")
	}
	if !strings.Contains(m.text, "سفارش شما آماده است.") || strings.Contains(m.text, "**") {
		t.Errorf("text: %q", m.text)
	}
	unsub := regexp.MustCompile(`<(https://notify\.example\.com(/v1/email/unsubscribe/[^>]+))>`).FindStringSubmatch(m.header.Get("List-Unsubscribe"))
	if unsub == nil || m.header.Get("List-Unsubscribe-Post") != "List-Unsubscribe=One-Click" || !strings.Contains(m.html, unsub[1]) || !strings.Contains(m.text, unsub[1]) {
		t.Fatalf("unsubscribe link: %q", m.header.Get("List-Unsubscribe"))
	}

	// The delivery report counts it, and following the link counts an open.
	rep := e.admin("GET", "/v1/notifications/"+id+"/deliveries", nil).json(t)
	item := rep["items"].([]any)[0].(map[string]any)
	if item["kind"] != "email" || item["status"] != "delivered" {
		t.Fatalf("delivery: %v", item)
	}
	open := regexp.MustCompile(`href="https://notify\.example\.com(/v1/push/open/[^"?]+)"`).FindStringSubmatch(m.html)
	if open == nil {
		t.Fatal("no open link in the email")
	}
	if r := e.do("GET", open[1], nil); r.code != http.StatusFound || r.header.Get("Location") != "https://shop.example/orders/1" {
		t.Fatalf("open: %d %q", r.code, r.header.Get("Location"))
	}
	if n := e.admin("GET", "/v1/notifications/"+id, nil).json(t)["stats"].(map[string]any); n["pushOpened"] != float64(1) || n["clicked"] != float64(1) {
		t.Errorf("stats after the open: %v", n)
	}

	// Unsubscribing: the page asks first, the POST removes the address.
	if r := e.do("GET", "/v1/email/unsubscribe/sub_x.AAAAAAAAAAAAAAAA", nil); r.code != http.StatusNotFound {
		t.Errorf("forged link: %d", r.code)
	}
	page := e.do("GET", unsub[2], nil)
	if page.code != http.StatusOK || !strings.Contains(string(page.body), "<form") || !strings.Contains(string(page.body), "SHOP") || !strings.Contains(string(page.body), `dir="rtl"`) {
		t.Fatalf("unsubscribe page: %d %s", page.code, page.body)
	}
	if r := e.do("GET", "/v1/users/alice/email", nil, "Authorization", "Bearer "+a.sk).json(t); r["subscribed"] != true {
		t.Fatal("opening the page already unsubscribed")
	}
	if r := e.do("POST", unsub[2], "List-Unsubscribe=One-Click", "Content-Type", "application/x-www-form-urlencoded"); r.code != http.StatusOK || strings.Contains(string(r.body), "<form") {
		t.Fatalf("unsubscribe: %d %s", r.code, r.body)
	}
	if r := e.do("GET", "/v1/users/alice/email", nil, "Authorization", "Bearer "+a.sk).json(t); r["subscribed"] != false {
		t.Fatal("still subscribed")
	}
	if r := e.do("POST", unsub[2], nil); r.code != http.StatusOK {
		t.Errorf("a second unsubscribe: %d", r.code)
	}
	// The server syncing the address again does not bring it back …
	if got := e.setEmail(t, a, "alice", map[string]any{"email": "alice@example.org"}); got["subscribed"] != false || got["reason"] != "unsubscribed" {
		t.Fatalf("after unsubscribing: %v", got)
	}
	ms.Reset()
	e.publish(a, map[string]any{"title": "Again", "push": true, "target": map[string]any{"users": []string{"alice"}}})
	e.pushNow()
	if n := len(ms.Messages()); n != 0 {
		t.Fatalf("an unsubscribed address got %d emails", n)
	}
	// … unless the user asked for it.
	if got := e.setEmail(t, a, "alice", map[string]any{"email": "alice@example.org", "resubscribe": true}); got["subscribed"] != true {
		t.Fatalf("resubscribe: %v", got)
	}
	if r := e.do("DELETE", "/v1/users/alice/email", nil, "Authorization", "Bearer "+a.sk).json(t); r["removed"] != float64(1) {
		t.Fatalf("delete: %v", r)
	}
}

func TestEmailModes(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	ms := e.useMail(t)
	fake := newFakePushService(t)
	e.usePushHTTP(fake.srv.Client())
	e.subscribeBrowser(t, a, fake, "alice", "/alice") // has a browser and an address
	e.setEmail(t, a, "alice", map[string]any{"email": "alice@example.com"})
	e.setEmail(t, a, "bob", map[string]any{"email": "bob@example.com"}) // only an address

	send := func(body map[string]any) []string {
		t.Helper()
		ms.Reset()
		fake.take("/alice")
		body["push"] = true
		if body["title"] == nil {
			body["title"] = "News"
		}
		e.publish(a, body)
		e.pushNow()
		var to []string
		for _, m := range ms.Messages() {
			to = append(to, m.To)
		}
		return to
	}
	// By default email fills the gap: only who has nothing else gets it.
	if app := e.admin("GET", "/v1/apps/shop", nil).json(t)["delivery"].(map[string]any); app["email"] != "fallback" {
		t.Fatalf("default mode: %v", app)
	}
	if to := send(map[string]any{}); !sameSet(to, []string{"bob@example.com"}) {
		t.Fatalf("fallback: %v", to)
	}
	if len(fake.take("/alice")) != 1 {
		t.Fatal("alice's browser did not get the push")
	}
	// A notification that is not pushed sends no email.
	ms.Reset()
	e.publish(a, map[string]any{"title": "Quiet"})
	e.pushNow()
	if n := len(ms.Messages()); n != 0 {
		t.Fatalf("an inbox-only notification sent %d emails", n)
	}
	// Targeting still applies.
	if to := send(map[string]any{"target": map[string]any{"users": []string{"alice"}}}); len(to) != 0 {
		t.Fatalf("alice has a browser: %v", to)
	}
	if r := e.admin("PATCH", "/v1/apps/shop", map[string]any{"delivery": map[string]any{"email": "sometimes"}}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("bad mode: %d", r.code)
	}
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"delivery": map[string]any{"email": "always"}})
	if to := send(map[string]any{}); !sameSet(to, []string{"alice@example.com", "bob@example.com"}) {
		t.Fatalf("always: %v", to)
	}
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"delivery": map[string]any{"email": "off"}})
	if to := send(map[string]any{}); len(to) != 0 {
		t.Fatalf("off: %v", to)
	}

	// Your own address gets what you choose, whatever the mode: here
	// everything.
	if r := e.admin("POST", "/v1/apps/shop/push/email", map[string]any{"email": "nobody"}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("bad owner address: %d", r.code)
	}
	if r := e.admin("POST", "/v1/apps/shop/push/email", map[string]any{"email": "boss@example.com", "receives": "some"}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("bad receives: %d", r.code)
	}
	ms.Reset()
	r := e.admin("POST", "/v1/apps/shop/push/email", map[string]any{"email": "Boss@Example.com", "label": "Me", "receives": "all"})
	if r.code != http.StatusCreated || r.json(t)["owner"] != true || r.json(t)["label"] != "Me" || r.json(t)["receives"] != "all" {
		t.Fatalf("owner address: %d %s", r.code, r.body)
	}
	if got := ms.Messages(); len(got) != 1 || got[0].To != "boss@example.com" {
		t.Fatalf("no first message to the owner: %+v", got)
	}
	if to := send(map[string]any{"target": map[string]any{"users": []string{"alice"}}}); !sameSet(to, []string{"boss@example.com"}) {
		t.Fatalf("owner: %v", to)
	}
	// A refused recipient fails that delivery only.
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"delivery": map[string]any{"email": "always"}})
	ms.Reject["bob@example.com"] = "550 5.1.1 no such user"
	if to := send(map[string]any{}); !sameSet(to, []string{"alice@example.com", "boss@example.com"}) {
		t.Fatalf("with a refused recipient: %v", to)
	}
	subs := e.admin("GET", "/v1/apps/shop/push", nil).json(t)["subscriptions"].([]any)
	failed := false
	for _, s := range subs {
		m := s.(map[string]any)
		if m["user"] == "bob" && m["kind"] == "email" {
			failed = m["failures"] == float64(1) && strings.Contains(m["lastError"].(string), "no such user")
		}
	}
	if !failed {
		t.Errorf("bob's failure is not recorded: %v", subs)
	}
	// The test button reaches the owner's address.
	ms.Reset()
	res := e.admin("POST", "/v1/apps/shop/push/test", nil).json(t)["results"].([]any)
	if len(res) != 1 || res[0].(map[string]any)["result"] != "delivered" || len(ms.Messages()) != 1 {
		t.Fatalf("test push: %v", res)
	}
}

func TestEmailNeedsSetup(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	// Addresses can be loaded before a mail server exists.
	e.setEmail(t, a, "alice", map[string]any{"email": "alice@example.com"})
	id := e.publish(a, map[string]any{"title": "Hi", "push": true})["id"].(string)
	e.pushNow()
	item := e.admin("GET", "/v1/notifications/"+id+"/deliveries", nil).json(t)["items"].([]any)[0].(map[string]any)
	if item["status"] != "failed" || !strings.Contains(item["error"].(string), "no mail server") {
		t.Fatalf("delivery without a mail server: %v", item)
	}
	// The address is not blamed for it.
	sub := e.admin("GET", "/v1/apps/shop/push", nil).json(t)["subscriptions"].([]any)[0].(map[string]any)
	if sub["failures"] != float64(0) {
		t.Errorf("failures: %v", sub["failures"])
	}
	if r := e.admin("POST", "/v1/apps/shop/push/email", map[string]any{"email": "me@example.com"}); r.code != http.StatusConflict {
		t.Fatalf("owner address without a mail server: %d", r.code)
	}

	// Without a public address there is no unsubscribe link, so nothing is sent to users.
	ms, err := smtptest.Start(false)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	if r := e.admin("PATCH", "/v1/push/settings", map[string]any{"email": map[string]any{"host": ms.Host, "port": ms.Port, "from": "notify@example.com"}}); r.code != http.StatusOK {
		t.Fatal(string(r.body))
	}
	id = e.publish(a, map[string]any{"title": "Hi again", "push": true})["id"].(string)
	e.pushNow()
	item = e.admin("GET", "/v1/notifications/"+id+"/deliveries", nil).json(t)["items"].([]any)[0].(map[string]any)
	if item["status"] != "failed" || !strings.Contains(item["error"].(string), "public address") || len(ms.Messages()) != 0 {
		t.Fatalf("delivery without a public address: %v", item)
	}
}

func TestEmailFromEnvironment(t *testing.T) {
	e := newEnv(t)
	ms, err := smtptest.Start(false)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	// As if started with NC_SMTP_HOST and friends.
	e.srv.cfg.SMTPHost, e.srv.cfg.SMTPPort, e.srv.cfg.SMTPFrom, e.srv.cfg.SMTPFromName = ms.Host, ms.Port, "notify@example.com", "Shop"
	if e.srv.push.smtpEnv, err = e.srv.smtpFromEnv(); err != nil {
		t.Fatal(err)
	}
	st := e.admin("GET", "/v1/push/settings", nil).json(t)["email"].(map[string]any)
	if st["configured"] != true || st["managed"] != true || st["host"] != ms.Host || st["fromName"] != "Shop" {
		t.Fatalf("settings: %v", st)
	}
	if r := e.admin("PATCH", "/v1/push/settings", map[string]any{"email": map[string]any{"host": ""}}); r.code != http.StatusConflict {
		t.Fatalf("changing a managed mail server: %d %s", r.code, r.body)
	}
	if r := e.admin("POST", "/v1/push/settings/email/test", map[string]any{"to": "me@example.com"}); r.json(t)["result"] != "delivered" || len(ms.Messages()) != 1 {
		t.Fatalf("test: %s", r.body)
	}
	// A broken setting stops the start instead of failing later.
	e.srv.cfg.SMTPFrom = "nobody"
	if _, err := e.srv.smtpFromEnv(); err == nil {
		t.Error("a bad NC_SMTP_FROM was accepted")
	}
}

// fromOf returns the sender of a message a test mail server got.
func fromOf(t *testing.T, m smtptest.Message) *mail.Address {
	t.Helper()
	from, err := mail.ParseAddress(readMessage(t, m).header.Get("From"))
	if err != nil {
		t.Fatalf("sender: %v", err)
	}
	return from
}

// Each app sends through its own mail server, from its own address; an
// app without one uses the server's.
func TestMailServerPerApp(t *testing.T) {
	e := newEnv(t)
	shop, blog := e.app("shop"), e.app("blog")
	def := e.useMail(t) // the server's: notify@example.com
	own, err := smtptest.Start(false)
	if err != nil {
		t.Fatal(err)
	}
	defer own.Close()
	own.User, own.Pass = "shop-mailer", "shop-secret"
	e.setEmail(t, shop, "42", map[string]any{"email": "sara@example.com"})
	e.setEmail(t, blog, "42", map[string]any{"email": "sara@example.com"})

	status := func(app string) map[string]any {
		return e.admin("GET", "/v1/apps/"+app+"/push", nil).json(t)["email"].(map[string]any)
	}
	if st := status("shop"); st["configured"] != true || st["source"] != "server" || st["from"] != "notify@example.com" {
		t.Fatalf("before: %v", st)
	}
	if a := e.admin("GET", "/v1/apps/shop", nil).json(t)["smtp"].(map[string]any); a["configured"] != false {
		t.Fatalf("an app without a mail server: %v", a)
	}

	// What is wrong is refused, and nothing is saved.
	for _, bad := range []map[string]any{
		{"host": "", "from": "hello@shop.example"},
		{"host": "smtp example", "from": "hello@shop.example"},
		{"host": own.Host, "port": own.Port, "from": "nobody"},
		{"host": own.Host, "port": own.Port, "from": "hello@shop.example", "username": "shop-mailer", "password": "wrong"},
		{"host": own.Host, "port": 1, "from": "hello@shop.example"},
	} {
		if r := e.admin("PUT", "/v1/apps/shop/push/smtp", bad); r.code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d %s", bad, r.code, r.body)
		}
	}
	if r := e.admin("PUT", "/v1/apps/nope/push/smtp", map[string]any{"host": own.Host, "port": own.Port, "from": "a@b.example"}); r.code != http.StatusNotFound {
		t.Errorf("an app that does not exist: %d", r.code)
	}
	if st := status("shop"); st["source"] != "server" {
		t.Fatalf("after refused settings: %v", st)
	}

	r := e.admin("PUT", "/v1/apps/shop/push/smtp", map[string]any{
		"host": own.Host, "port": own.Port, "username": "shop-mailer", "password": "shop-secret", "from": "Hello@Shop.example", "fromName": "The Shop",
	})
	sm, _ := r.json(t)["smtp"].(map[string]any)
	if r.code != http.StatusOK || sm["configured"] != true || sm["host"] != own.Host || sm["from"] != "Hello@shop.example" || sm["fromName"] != "The Shop" ||
		sm["username"] != "shop-mailer" || sm["hasPassword"] != true {
		t.Fatalf("saved: %d %s", r.code, r.body)
	}
	for _, body := range [][]byte{r.body, e.admin("GET", "/v1/apps/shop", nil).body, e.admin("GET", "/v1/apps", nil).body, e.admin("GET", "/v1/apps/shop/push", nil).body} {
		if strings.Contains(string(body), "shop-secret") {
			t.Fatal("the password is shown")
		}
	}
	if st := status("shop"); st["source"] != "app" || st["from"] != "Hello@shop.example" || st["fromName"] != "The Shop" {
		t.Fatalf("status of the app with its own: %v", st)
	}
	if st := status("blog"); st["source"] != "server" || st["from"] != "notify@example.com" {
		t.Fatalf("status of the other app: %v", st)
	}
	// The server's own settings did not change.
	if st := e.admin("GET", "/v1/push/settings", nil).json(t)["email"].(map[string]any); st["from"] != "notify@example.com" || st["host"] != def.Host {
		t.Fatalf("the server's mail server: %v", st)
	}

	// The same user in both apps gets each app's email through its server.
	e.publish(shop, map[string]any{"title": "From the shop", "push": true, "target": map[string]any{"users": []string{"42"}}})
	e.publish(blog, map[string]any{"title": "From the blog", "push": true, "target": map[string]any{"users": []string{"42"}}})
	e.pushNow()
	mine, shared := own.Messages(), def.Messages()
	if len(mine) != 1 || len(shared) != 1 {
		t.Fatalf("%d through the app's server, %d through the server's", len(mine), len(shared))
	}
	if m := readMessage(t, mine[0]); m.subject != "From the shop" || mine[0].User != "shop-mailer" || mine[0].From != "Hello@shop.example" {
		t.Errorf("the shop's email: %q by %q from %q", m.subject, mine[0].User, mine[0].From)
	}
	if from := fromOf(t, mine[0]); from.Name != "The Shop" || from.Address != "Hello@shop.example" {
		t.Errorf("the shop's sender: %v", from)
	}
	if !strings.Contains(readMessage(t, mine[0]).header.Get("List-Unsubscribe"), "https://notify.example.com/v1/email/unsubscribe/") {
		t.Error("the shop's email has no unsubscribe link")
	}
	if m := readMessage(t, shared[0]); m.subject != "From the blog" {
		t.Errorf("the blog's email: %q", m.subject)
	}
	if from := fromOf(t, shared[0]); from.Name != "BLOG" || from.Address != "notify@example.com" {
		t.Errorf("the blog's sender: %v", from)
	}

	// A test goes the way the app's emails go.
	if r := e.admin("POST", "/v1/apps/shop/push/smtp/test", map[string]any{"to": "nobody"}); r.code != http.StatusUnprocessableEntity {
		t.Errorf("bad test address: %d", r.code)
	}
	if r := e.admin("POST", "/v1/apps/shop/push/smtp/test", map[string]any{"to": "me@example.com"}); r.code != http.StatusOK || r.json(t)["result"] != "delivered" {
		t.Fatalf("test: %d %s", r.code, r.body)
	}
	if r := e.admin("POST", "/v1/apps/blog/push/smtp/test", map[string]any{"to": "me@example.com"}); r.code != http.StatusOK || r.json(t)["result"] != "delivered" {
		t.Fatalf("test of the app without its own: %d %s", r.code, r.body)
	}
	if len(own.Messages()) != 2 || len(def.Messages()) != 2 || own.Messages()[1].To != "me@example.com" {
		t.Fatalf("tests: %d and %d", len(own.Messages()), len(def.Messages()))
	}
	// Your own address for an app goes through the app's server too.
	if r := e.admin("POST", "/v1/apps/shop/push/email", map[string]any{"email": "boss@example.com", "receives": "all"}); r.code != http.StatusCreated {
		t.Fatalf("owner address: %d %s", r.code, r.body)
	}
	if got := own.Messages(); len(got) != 3 || got[2].To != "boss@example.com" {
		t.Fatalf("the first message to the owner: %d", len(got))
	}

	// Changing something without the password keeps it.
	r = e.admin("PUT", "/v1/apps/shop/push/smtp", map[string]any{"host": own.Host, "port": own.Port, "username": "shop-mailer", "from": "orders@shop.example"})
	if sm := r.json(t)["smtp"].(map[string]any); r.code != http.StatusOK || sm["from"] != "orders@shop.example" || sm["hasPassword"] != true || sm["fromName"] != nil {
		t.Fatalf("update: %d %s", r.code, r.body)
	}
	e.publish(shop, map[string]any{"title": "Again", "push": true, "target": map[string]any{"users": []string{"42"}}})
	e.pushNow()
	if got := own.Messages(); len(got) != 5 || fromOf(t, got[4]).Address != "orders@shop.example" || fromOf(t, got[4]).Name != "SHOP" {
		t.Fatalf("after the update: %d messages", len(got))
	}

	// Only the owner and admins set mail servers, and it is in the activity log.
	owner := e.ownerSession(t)
	_, editor := e.member(t, owner, "edi", "editor")
	for _, c := range [][2]string{{"PUT", "/v1/apps/shop/push/smtp"}, {"DELETE", "/v1/apps/shop/push/smtp"}, {"POST", "/v1/apps/shop/push/smtp/test"}} {
		if r := e.as(editor, c[0], c[1], map[string]any{"to": "me@example.com"}); r.code != http.StatusForbidden {
			t.Errorf("an editor: %s %s gave %d", c[0], c[1], r.code)
		}
	}
	if r := e.do("PUT", "/v1/apps/shop/push/smtp", map[string]any{"host": own.Host, "from": "a@b.example"}, "Authorization", "Bearer "+shop.sk); r.code == http.StatusOK {
		t.Error("the app's secret key set its mail server")
	}
	var logged []string
	for _, it := range e.admin("GET", "/v1/audit?limit=50", nil).json(t)["items"].([]any) {
		en := it.(map[string]any)
		if strings.HasPrefix(en["action"].(string), "push.smtp.") {
			logged = append(logged, en["action"].(string)+" "+en["app"].(string)+" "+en["target"].(string))
		}
	}
	if !equal(logged, []string{"push.smtp.set shop orders@shop.example", "push.smtp.set shop Hello@shop.example"}) {
		t.Errorf("activity: %v", logged)
	}

	// Without its own, the app is back on the server's.
	r = e.admin("DELETE", "/v1/apps/shop/push/smtp", nil)
	if r.code != http.StatusOK || r.json(t)["smtp"].(map[string]any)["configured"] != false || status("shop")["source"] != "server" {
		t.Fatalf("removed: %d %s", r.code, r.body)
	}
	e.publish(shop, map[string]any{"title": "On the server's again", "push": true, "target": map[string]any{"users": []string{"42"}}})
	e.pushNow()
	// Two more: the user's address and the owner's.
	if got := def.Messages(); len(own.Messages()) != 5 || len(got) != 4 || readMessage(t, got[2]).subject != "On the server's again" || readMessage(t, got[3]).subject != "On the server's again" {
		t.Fatalf("after removing: %d and %d", len(own.Messages()), len(got))
	}
	if r := e.admin("DELETE", "/v1/apps/nope/push/smtp", nil); r.code != http.StatusNotFound {
		t.Errorf("removing from an app that does not exist: %d", r.code)
	}
}

// An app's own mail server is enough: the server needs none.
func TestMailServerOfAnAppAlone(t *testing.T) {
	e := newEnv(t)
	shop, blog := e.app("shop"), e.app("blog")
	e.admin("PATCH", "/v1/push/settings", map[string]any{"publicUrl": "https://notify.example.com"})
	own, err := smtptest.Start(false)
	if err != nil {
		t.Fatal(err)
	}
	defer own.Close()
	t.Cleanup(e.srv.push.mail.Close)
	if r := e.admin("POST", "/v1/apps/shop/push/smtp/test", map[string]any{"to": "me@example.com"}); r.code != http.StatusConflict || r.json(t)["error"].(map[string]any)["code"] != "email_not_configured" {
		t.Fatalf("test without any mail server: %d %s", r.code, r.body)
	}
	if r := e.admin("PUT", "/v1/apps/shop/push/smtp", map[string]any{"host": own.Host, "port": own.Port, "from": "hello@shop.example"}); r.code != http.StatusOK {
		t.Fatalf("set: %d %s", r.code, r.body)
	}
	if st := e.admin("GET", "/v1/push/settings", nil).json(t)["email"].(map[string]any); st["configured"] != false {
		t.Fatalf("the server got a mail server too: %v", st)
	}
	e.setEmail(t, shop, "42", map[string]any{"email": "sara@example.com"})
	e.setEmail(t, blog, "42", map[string]any{"email": "sara@example.com"})
	e.publish(shop, map[string]any{"title": "Shop", "push": true})
	other := e.publish(blog, map[string]any{"title": "Blog", "push": true})["id"].(string)
	e.pushNow()
	if got := own.Messages(); len(got) != 1 || readMessage(t, got[0]).subject != "Shop" {
		t.Fatalf("%d emails", len(got))
	}
	item := e.admin("GET", "/v1/notifications/"+other+"/deliveries", nil).json(t)["items"].([]any)[0].(map[string]any)
	if item["status"] != "failed" || !strings.Contains(item["error"].(string), "no mail server") {
		t.Fatalf("the app without a mail server: %v", item)
	}
	if st := e.admin("GET", "/v1/apps/blog/push", nil).json(t)["email"].(map[string]any); st["configured"] != false || st["source"] != "" {
		t.Fatalf("its status: %v", st)
	}
}
