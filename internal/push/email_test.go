package push

import (
	"context"
	"crypto/tls"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"

	"github.com/iprodev/notifycenter/internal/push/smtptest"
)

func startSMTP(t *testing.T, withTLS bool) (*smtptest.Server, *Mailer, SMTPConfig) {
	t.Helper()
	srv, err := smtptest.Start(withTLS)
	if err != nil {
		t.Fatal(err)
	}
	m := &Mailer{}
	if withTLS {
		m.TLS = &tls.Config{RootCAs: srv.Roots()}
	}
	t.Cleanup(func() { m.Close(); srv.Close() })
	cfg := SMTPConfig{Host: srv.Host, Port: srv.Port, From: "notify@example.com"}
	if err := cfg.Normalize(); err != nil {
		t.Fatal(err)
	}
	return srv, m, cfg
}

// parts reads a message into its headers and its text and HTML bodies.
func parts(t *testing.T, raw string) (mail.Header, string, string) {
	t.Helper()
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("unreadable message: %v\n%s", err, raw)
	}
	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	mr := multipart.NewReader(msg.Body, params["boundary"])
	var text, html string
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		// multipart decodes quoted-printable itself and removes the header.
		var r io.Reader = p
		if p.Header.Get("Content-Transfer-Encoding") == "quoted-printable" {
			r = quotedprintable.NewReader(p)
		}
		b, _ := io.ReadAll(r)
		if strings.HasPrefix(p.Header.Get("Content-Type"), "text/html") {
			html = string(b)
		} else {
			text = string(b)
		}
	}
	return msg.Header, text, html
}

func TestMailerSends(t *testing.T) {
	srv, m, cfg := startSMTP(t, false)
	o := m.Send(context.Background(), cfg, Email{
		To: "Reza@Example.com", FromName: "فروشگاه", Subject: "سلام رضا",
		Text: "متن ساده\nخط دوم", HTML: "<p>متن <b>ساده</b></p>", Unsubscribe: "https://notify.example.com/v1/email/unsubscribe/abc",
	})
	if o.Result != Delivered {
		t.Fatalf("got %v", o)
	}
	got := srv.Messages()
	if len(got) != 1 || got[0].From != "notify@example.com" || got[0].To != "Reza@example.com" {
		t.Fatalf("got %+v", got)
	}
	h, text, html := parts(t, got[0].Data)
	dec := new(mime.WordDecoder)
	if s, _ := dec.DecodeHeader(h.Get("Subject")); s != "سلام رضا" {
		t.Errorf("subject %q", s)
	}
	from, err := mail.ParseAddress(h.Get("From"))
	if err != nil || from.Name != "فروشگاه" || from.Address != "notify@example.com" {
		t.Errorf("from %q %v", h.Get("From"), err)
	}
	if h.Get("List-Unsubscribe") != "<https://notify.example.com/v1/email/unsubscribe/abc>" || h.Get("List-Unsubscribe-Post") != "List-Unsubscribe=One-Click" {
		t.Errorf("unsubscribe headers: %q %q", h.Get("List-Unsubscribe"), h.Get("List-Unsubscribe-Post"))
	}
	if !strings.Contains(text, "متن ساده") || !strings.Contains(text, "خط دوم") || !strings.Contains(html, "<b>ساده</b>") {
		t.Errorf("bodies: %q %q", text, html)
	}
	if h.Get("Message-ID") == "" || h.Get("Date") == "" {
		t.Error("missing Message-ID or Date")
	}
}

func TestMailerKeepsConnections(t *testing.T) {
	srv, m, cfg := startSMTP(t, false)
	for range 5 {
		if o := m.Send(context.Background(), cfg, Email{To: "a@example.com", Subject: "x", Text: "x"}); o.Result != Delivered {
			t.Fatalf("got %v", o)
		}
	}
	if n := srv.Connections(); n != 1 {
		t.Errorf("used %d connections for 5 messages in a row, want 1", n)
	}
	if n := len(srv.Messages()); n != 5 {
		t.Errorf("got %d messages", n)
	}
}

func TestMailerReconnects(t *testing.T) {
	srv, m, cfg := startSMTP(t, false)
	srv.DropAfter = 1 // the server closes after every message
	for i := range 3 {
		if o := m.Send(context.Background(), cfg, Email{To: "a@example.com", Subject: "x", Text: "x"}); o.Result != Delivered {
			t.Fatalf("message %d: %v", i, o)
		}
	}
	if n := len(srv.Messages()); n != 3 {
		t.Errorf("got %d messages", n)
	}
}

func TestMailerStartTLSAndAuth(t *testing.T) {
	srv, m, cfg := startSMTP(t, true)
	srv.User, srv.Pass = "mailer", "secret"
	cfg.Security, cfg.Username, cfg.Password = SMTPStartTLS, "mailer", "secret"
	if err := m.Check(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if o := m.Send(context.Background(), cfg, Email{To: "a@example.com", Subject: "x", Text: "x"}); o.Result != Delivered {
		t.Fatalf("got %v", o)
	}
	got := srv.Messages()
	if len(got) != 1 || !got[0].TLS || got[0].User != "mailer" {
		t.Fatalf("got %+v", got)
	}

	// LOGIN, for servers without PLAIN.
	srv.LoginOnly = true
	m.Close()
	if o := m.Send(context.Background(), cfg, Email{To: "a@example.com", Subject: "x", Text: "x"}); o.Result != Delivered {
		t.Fatalf("LOGIN: %v", o)
	}

	// A wrong password is a setup problem, not the recipient's.
	m.Close()
	cfg.Password = "wrong"
	if o := m.Send(context.Background(), cfg, Email{To: "a@example.com", Subject: "x", Text: "x"}); o.Result != ConfigError {
		t.Fatalf("wrong password: %v", o)
	}
	if err := m.Check(context.Background(), cfg); err == nil {
		t.Error("Check accepted a wrong password")
	}
}

func TestMailerRefusesPlainPassword(t *testing.T) {
	srv, m, cfg := startSMTP(t, false)
	srv.User, srv.Pass = "mailer", "secret"
	cfg.Username, cfg.Password = "mailer", "secret"
	cfg.Host = "127.0.0.1" // loopback: allowed without encryption
	if o := m.Send(context.Background(), cfg, Email{To: "a@example.com", Subject: "x", Text: "x"}); o.Result != Delivered {
		t.Fatalf("loopback: %v", o)
	}
	// STARTTLS asked for, not offered.
	m.Close()
	cfg.Security = SMTPStartTLS
	if o := m.Send(context.Background(), cfg, Email{To: "a@example.com", Subject: "x", Text: "x"}); o.Result != ConfigError {
		t.Fatalf("missing STARTTLS: %v", o)
	}
}

func TestMailerUntrustedCertificate(t *testing.T) {
	srv, _, cfg := startSMTP(t, true)
	_ = srv
	m := &Mailer{} // does not trust the test certificate
	o := m.Send(context.Background(), cfg, Email{To: "a@example.com", Subject: "x", Text: "x"})
	if o.Result != ConfigError {
		t.Fatalf("got %v", o)
	}
}

func TestMailerOutcomes(t *testing.T) {
	srv, m, cfg := startSMTP(t, false)
	srv.Reject["gone@example.com"] = "550 5.1.1 no such user"
	srv.Reject["later@example.com"] = "451 4.7.1 try again later"
	srv.Reject["relay@example.com"] = "554 5.7.1 relay access denied"
	for to, want := range map[string]Result{
		"gone@example.com":  Rejected,
		"later@example.com": Retry,
		"relay@example.com": ConfigError,
		"not an address":    Rejected,
	} {
		if o := m.Send(context.Background(), cfg, Email{To: to, Subject: "x", Text: "x"}); o.Result != want {
			t.Errorf("%s: got %v, want %v", to, o, want)
		}
	}
	// After a refused recipient the next message still goes out.
	if o := m.Send(context.Background(), cfg, Email{To: "ok@example.com", Subject: "x", Text: "x"}); o.Result != Delivered {
		t.Fatalf("got %v", o)
	}
	// The server refuses the content: not the recipient's fault.
	srv.DataAnswer = "554 5.7.1 looks like spam"
	if o := m.Send(context.Background(), cfg, Email{To: "ok@example.com", Subject: "x", Text: "x"}); o.Result != ConfigError {
		t.Fatalf("refused content: %v", o)
	}
	// Nothing listens: try again later.
	srv.Close()
	m.Close()
	if o := m.Send(context.Background(), cfg, Email{To: "ok@example.com", Subject: "x", Text: "x"}); o.Result != Retry {
		t.Fatalf("server down: %v", o)
	}
}

func TestEmailHeaderInjection(t *testing.T) {
	srv, m, cfg := startSMTP(t, false)
	o := m.Send(context.Background(), cfg, Email{
		To: "a@example.com", FromName: "Shop\r\nBcc: evil@example.com", Subject: "Hi\r\nBcc: evil@example.com", Text: "x",
		Unsubscribe: "https://x.example/u\r\nBcc: evil@example.com",
	})
	if o.Result != Delivered {
		t.Fatalf("got %v", o)
	}
	h, _, _ := parts(t, srv.Messages()[0].Data)
	if h.Get("Bcc") != "" || h.Get("List-Unsubscribe") != "" {
		t.Errorf("injected headers: %v", h)
	}
}

func TestSMTPConfigNormalize(t *testing.T) {
	c := SMTPConfig{Host: " SMTP.Example.com ", From: "Notify@Example.COM", Security: "TLS"}
	if err := c.Normalize(); err != nil || c.Host != "smtp.example.com" || c.Port != 465 || c.From != "Notify@example.com" {
		t.Fatalf("got %+v %v", c, err)
	}
	c = SMTPConfig{Host: "smtp.example.com", From: "a@example.com"}
	if err := c.Normalize(); err != nil || c.Port != 587 {
		t.Fatalf("got %+v %v", c, err)
	}
	for _, bad := range []SMTPConfig{
		{Host: "", From: "a@example.com"},
		{Host: "smtp.example.com/x", From: "a@example.com"},
		{Host: "smtp.example.com", From: "nobody"},
		{Host: "smtp.example.com", From: "A <a@example.com>"},
		{Host: "smtp.example.com", From: "a@example.com", Security: "ssl3"},
		{Host: "smtp.example.com", From: "a@example.com", Port: 70000},
	} {
		if err := bad.Normalize(); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestCleanAndMaskEmail(t *testing.T) {
	for in, want := range map[string]string{
		"Reza@Example.com": "Reza@example.com", " a.b+c@mail.example.org ": "a.b+c@mail.example.org",
	} {
		if got, err := CleanEmail(in); err != nil || got != want {
			t.Errorf("%q: got %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "a", "a@b", "a@b.", "a b@c.com", "<a@b.com>", "a@b.com, c@d.com", "a@b.com\r\nBcc: x@y.z", "A <a@b.com>"} {
		if got, err := CleanEmail(bad); err == nil {
			t.Errorf("accepted %q as %q", bad, got)
		}
	}
	for in, want := range map[string]string{"reza@example.com": "r…a@example.com", "ab@example.com": "a…@example.com", "a@example.com": "…@example.com"} {
		if got := MaskEmail(in); got != want {
			t.Errorf("mask %q: got %q", in, got)
		}
	}
}

func TestEmailContentRender(t *testing.T) {
	html, text := EmailContent{
		AppName: "Shop", Title: "سلام <b>", BodyHTML: "<p>متن <a href=\"https://x.example\">link</a></p>", BodyText: "متن link",
		ImageURL: "https://cdn.example.com/a.png", Level: "warning", Dir: "rtl", Lang: "fa",
		Buttons: []EmailButton{{"باز کردن", "https://notify.example.com/v1/push/open/1.a"}, {"بد", "javascript:alert(1)"}, {"دوم", "https://shop.example/x?a=1&b=2"}},
		Footer:  "این ایمیل را می‌گیری چون…", UnsubscribeLabel: "لغو", UnsubscribeURL: "https://notify.example.com/v1/email/unsubscribe/t",
	}.Render()
	for _, want := range []string{
		`dir="rtl"`, `lang="fa"`, "سلام &lt;b&gt;", `<a href="https://x.example">link</a>`, `src="https://cdn.example.com/a.png"`,
		"#d97706", `href="https://notify.example.com/v1/push/open/1.a"`, "دوم", `href="https://notify.example.com/v1/email/unsubscribe/t"`, "text-align:right",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML lacks %q", want)
		}
	}
	if strings.Contains(html, "javascript:") || strings.Contains(html, "بد") {
		t.Error("a button with an unsafe link was kept")
	}
	for _, want := range []string{"سلام <b>", "متن link", "باز کردن: https://notify.example.com/v1/push/open/1.a", "لغو: https://notify.example.com/v1/email/unsubscribe/t"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
	// An image that is not https is left out.
	html, _ = EmailContent{AppName: "Shop", Title: "x", ImageURL: "http://cdn.example.com/a.png"}.Render()
	if strings.Contains(html, "<img") {
		t.Error("an http image was kept")
	}
}
