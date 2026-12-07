package push

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SMTP security modes.
const (
	SMTPAuto     = ""         // TLS on port 465, otherwise STARTTLS when the server offers it
	SMTPTLS      = "tls"      // TLS from the first byte
	SMTPStartTLS = "starttls" // STARTTLS, required
	SMTPNone     = "none"     // no encryption
)

// SMTPConfig is the mail server notifications are sent through.
type SMTPConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Security string `json:"security"`
	Username string `json:"username"`
	Password string `json:"password"`
	// From is the sender address; FromName the sender name, the app's name
	// when empty.
	From     string `json:"from"`
	FromName string `json:"fromName"`
}

// Normalize trims and checks the settings and fills in the default port.
func (c *SMTPConfig) Normalize() error {
	c.Host = strings.ToLower(strings.TrimSpace(c.Host))
	c.Security = strings.ToLower(strings.TrimSpace(c.Security))
	c.Username = strings.TrimSpace(c.Username)
	c.From = strings.TrimSpace(c.From)
	c.FromName = oneLine(c.FromName, 80)
	if c.Host == "" || len(c.Host) > 253 || strings.ContainsAny(c.Host, " /@\t\r\n") {
		return errors.New("host: use the name of the mail server, like smtp.example.com")
	}
	switch c.Security {
	case SMTPAuto, SMTPTLS, SMTPStartTLS, SMTPNone:
	default:
		return errors.New("security: use tls, starttls or none, or leave it empty")
	}
	if c.Port == 0 {
		c.Port = 587
		if c.Security == SMTPTLS {
			c.Port = 465
		}
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("port: must be between 1 and 65535")
	}
	addr, err := CleanEmail(c.From)
	if err != nil {
		return errors.New("from: use the address emails are sent from, like notify@example.com")
	}
	c.From = addr
	if len(c.Username) > 320 || len(c.Password) > 1000 || strings.ContainsAny(c.Username, "\r\n") {
		return errors.New("username: too long")
	}
	return nil
}

func (c SMTPConfig) key() string {
	sum := sha256.Sum256([]byte(strings.Join([]string{c.Host, strconv.Itoa(c.Port), c.Security, c.Username, c.Password}, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// CleanEmail returns a bare, lowercased email address, or an error when s
// is not one.
func CleanEmail(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 254 || strings.ContainsAny(s, " \t\r\n<>,;\"()") {
		return "", errors.New("not an email address")
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s {
		return "", errors.New("not an email address")
	}
	local, domain, ok := strings.Cut(s, "@")
	if !ok || local == "" || !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", errors.New("not an email address")
	}
	return local + "@" + strings.ToLower(domain), nil
}

// MaskEmail hides most of an address, for lists: a…e@example.com.
func MaskEmail(s string) string {
	local, domain, ok := strings.Cut(s, "@")
	if !ok {
		return "…"
	}
	r := []rune(local)
	switch {
	case len(r) <= 1:
		return "…@" + domain
	case len(r) <= 3:
		return string(r[0]) + "…@" + domain
	}
	return string(r[0]) + "…" + string(r[len(r)-1]) + "@" + domain
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

// Email is one message to one address.
type Email struct {
	To       string
	FromName string
	Subject  string
	Text     string
	HTML     string
	// Unsubscribe is the address that removes the recipient with one POST
	// (RFC 8058); empty for messages nobody can unsubscribe from.
	Unsubscribe string
}

// Mailer sends email through an SMTP server. It keeps a few connections
// open between messages.
type Mailer struct {
	Timeout time.Duration
	Now     func() time.Time
	// Dial and TLS are for tests.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	TLS  *tls.Config

	mu   sync.Mutex
	idle []*smtpConn
}

type smtpConn struct {
	c    *smtp.Client
	conn net.Conn
	key  string
	used time.Time
	sent int
}

const (
	smtpIdleConns   = 4
	smtpIdleFor     = 20 * time.Second
	smtpPerConn     = 50 // messages before a connection is replaced
	smtpDialTimeout = 15 * time.Second
)

func (m *Mailer) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m *Mailer) timeout() time.Duration {
	if m.Timeout > 0 {
		return m.Timeout
	}
	return 40 * time.Second
}

// smtpFailure is an error with the outcome it leads to.
type smtpFailure struct {
	result Result
	stage  string
	err    error
}

func (f *smtpFailure) Error() string { return f.stage + ": " + f.err.Error() }
func (f *smtpFailure) Unwrap() error { return f.err }

func smtpCode(err error) int {
	var te *textproto.Error
	if errors.As(err, &te) {
		return te.Code
	}
	return 0
}

// fail classifies an SMTP error. permanent is the outcome for a 5xx answer
// at this stage.
func fail(stage string, err error, permanent Result) *smtpFailure {
	code := smtpCode(err)
	res := Retry
	switch {
	case code >= 500:
		res = permanent
		// The server refuses us, not the recipient.
		if code == 530 || code == 535 || strings.Contains(strings.ToLower(err.Error()), "relay") {
			res = ConfigError
		}
	case code == 0 && permanent == ConfigError && !isNetError(err):
		res = ConfigError
	}
	return &smtpFailure{result: res, stage: stage, err: err}
}

func isNetError(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

// connect opens a connection that is ready to send: greeted, encrypted
// and signed in as the settings ask.
func (m *Mailer) connect(ctx context.Context, cfg SMTPConfig) (*smtpConn, error) {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dial := m.Dial
	if dial == nil {
		d := &net.Dialer{Timeout: smtpDialTimeout}
		dial = d.DialContext
	}
	dctx, cancel := context.WithTimeout(ctx, smtpDialTimeout)
	defer cancel()
	conn, err := dial(dctx, "tcp", addr)
	if err != nil {
		return nil, &smtpFailure{result: Retry, stage: "connect to " + addr, err: err}
	}
	_ = conn.SetDeadline(time.Now().Add(m.timeout()))
	tlsConf := &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}
	if m.TLS != nil {
		tlsConf = m.TLS.Clone()
		if tlsConf.ServerName == "" {
			tlsConf.ServerName = cfg.Host
		}
	}
	implicit := cfg.Security == SMTPTLS || (cfg.Security == SMTPAuto && cfg.Port == 465)
	encrypted := false
	if implicit {
		tc := tls.Client(conn, tlsConf)
		if err := tc.HandshakeContext(dctx); err != nil {
			conn.Close()
			return nil, tlsFailure(err)
		}
		conn, encrypted = tc, true
	}
	c, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		conn.Close()
		return nil, fail("greeting", err, ConfigError)
	}
	sc := &smtpConn{c: c, conn: conn, key: cfg.key()}
	if err := c.Hello(helloName()); err != nil {
		sc.close()
		return nil, fail("hello", err, ConfigError)
	}
	if !implicit && cfg.Security != SMTPNone {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(tlsConf); err != nil {
				sc.close()
				if smtpCode(err) != 0 {
					return nil, fail("STARTTLS", err, ConfigError)
				}
				return nil, tlsFailure(err)
			}
			encrypted = true
		} else if cfg.Security == SMTPStartTLS {
			sc.close()
			return nil, &smtpFailure{result: ConfigError, stage: "STARTTLS", err: errors.New("the server does not offer encryption; choose another security setting or port")}
		}
	}
	if cfg.Username != "" {
		ok, mechs := c.Extension("AUTH")
		if !ok {
			sc.close()
			return nil, &smtpFailure{result: ConfigError, stage: "sign in", err: errors.New("the server does not accept a user name and password here")}
		}
		if !encrypted && !isLocalHost(cfg.Host) {
			sc.close()
			return nil, &smtpFailure{result: ConfigError, stage: "sign in", err: errors.New("refusing to send the password over an unencrypted connection")}
		}
		var auth smtp.Auth = &plainAuth{cfg.Username, cfg.Password}
		if up := " " + strings.ToUpper(mechs) + " "; !strings.Contains(up, " PLAIN ") && strings.Contains(up, " LOGIN ") {
			auth = &loginAuth{cfg.Username, cfg.Password}
		}
		if err := c.Auth(auth); err != nil {
			sc.close()
			return nil, fail("sign in", err, ConfigError)
		}
	}
	return sc, nil
}

func tlsFailure(err error) *smtpFailure {
	var ve *tls.CertificateVerificationError
	if errors.As(err, &ve) {
		return &smtpFailure{result: ConfigError, stage: "encryption", err: fmt.Errorf("the server's certificate is not valid for this host: %w", ve.Err)}
	}
	res := Retry
	if !isNetError(err) {
		res = ConfigError // for example: the port does not speak TLS
	}
	return &smtpFailure{result: res, stage: "encryption", err: err}
}

func helloName() string { return "localhost" }

func randomID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func isLocalHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (sc *smtpConn) close() {
	_ = sc.conn.SetDeadline(time.Now().Add(2 * time.Second))
	_ = sc.c.Quit()
	_ = sc.conn.Close()
}

// plainAuth is PLAIN without net/smtp's own TLS check; connect decides
// when a password may be sent.
type plainAuth struct{ user, pass string }

func (a *plainAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.user + "\x00" + a.pass), nil
}

func (a *plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("unexpected question from the server")
	}
	return nil, nil
}

// loginAuth is the LOGIN mechanism some servers still ask for.
type loginAuth struct{ user, pass string }

func (a *loginAuth) Start(*smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (a *loginAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.Contains(strings.ToLower(string(fromServer)), "pass") {
		return []byte(a.pass), nil
	}
	return []byte(a.user), nil
}

func (m *Mailer) take(key string) *smtpConn {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	var found *smtpConn
	keep := m.idle[:0]
	var stale []*smtpConn
	for _, c := range m.idle {
		switch {
		case c.key != key || now.Sub(c.used) > smtpIdleFor:
			stale = append(stale, c)
		case found == nil:
			found = c
		default:
			keep = append(keep, c)
		}
	}
	m.idle = keep
	for _, c := range stale {
		go c.close()
	}
	return found
}

func (m *Mailer) put(c *smtpConn) {
	c.used = time.Now()
	m.mu.Lock()
	if c.sent < smtpPerConn && len(m.idle) < smtpIdleConns {
		m.idle = append(m.idle, c)
		c = nil
	}
	m.mu.Unlock()
	if c != nil {
		c.close()
	}
}

// Close drops the open connections.
func (m *Mailer) Close() {
	m.mu.Lock()
	idle := m.idle
	m.idle = nil
	m.mu.Unlock()
	for _, c := range idle {
		c.close()
	}
}

// Check connects and signs in, without sending anything.
func (m *Mailer) Check(ctx context.Context, cfg SMTPConfig) error {
	c, err := m.connect(ctx, cfg)
	if err != nil {
		return err
	}
	c.close()
	return nil
}

// Send delivers one message.
func (m *Mailer) Send(ctx context.Context, cfg SMTPConfig, e Email) Outcome {
	to, err := CleanEmail(e.To)
	if err != nil {
		return Outcome{Result: Rejected, Err: errors.New("the address is not valid")}
	}
	e.To = to
	raw, err := e.build(cfg, m.now())
	if err != nil {
		return Outcome{Result: Rejected, Err: err}
	}
	var f *smtpFailure
	for attempt := range 2 {
		reused := true
		c := m.take(cfg.key())
		if c == nil {
			reused = false
			if c, err = m.connect(ctx, cfg); err != nil {
				errors.As(err, &f)
				break
			}
		}
		f = m.sendOn(ctx, c, cfg, e.To, raw)
		if f == nil {
			c.sent++
			m.put(c)
			return Outcome{Result: Delivered, Status: 250}
		}
		c.close()
		// A kept connection the server closed meanwhile: try a fresh one.
		if !(reused && attempt == 0 && f.stage == "sender" && f.result == Retry) {
			break
		}
	}
	if f == nil {
		f = &smtpFailure{result: Retry, stage: "send", err: err}
	}
	return Outcome{Result: f.result, Status: smtpCode(f.err), Err: f}
}

func (m *Mailer) sendOn(ctx context.Context, c *smtpConn, cfg SMTPConfig, to string, raw []byte) *smtpFailure {
	deadline := time.Now().Add(m.timeout())
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = c.conn.SetDeadline(deadline)
	if c.sent > 0 {
		if err := c.c.Reset(); err != nil {
			return fail("sender", err, ConfigError)
		}
	}
	if err := c.c.Mail(cfg.From); err != nil {
		return fail("sender", err, ConfigError)
	}
	if err := c.c.Rcpt(to); err != nil {
		return fail("recipient", err, Rejected)
	}
	w, err := c.c.Data()
	if err != nil {
		return fail("message", err, ConfigError)
	}
	if _, err := w.Write(raw); err != nil {
		return fail("message", err, ConfigError)
	}
	if err := w.Close(); err != nil {
		return fail("message", err, ConfigError)
	}
	return nil
}

// build renders the message as it goes over the wire.
func (e Email) build(cfg SMTPConfig, now time.Time) ([]byte, error) {
	name := oneLine(e.FromName, 80)
	if cfg.FromName != "" {
		name = cfg.FromName
	}
	_, domain, _ := strings.Cut(cfg.From, "@")
	var b bytes.Buffer
	header := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	header("From", (&mail.Address{Name: name, Address: cfg.From}).String())
	header("To", "<"+e.To+">")
	header("Subject", mime.QEncoding.Encode("utf-8", oneLine(e.Subject, 200)))
	header("Date", now.UTC().Format(time.RFC1123Z))
	header("Message-ID", "<"+randomID()+"@"+domain+">")
	header("MIME-Version", "1.0")
	header("Auto-Submitted", "auto-generated")
	if e.Unsubscribe != "" && !strings.ContainsAny(e.Unsubscribe, "<>\r\n ") {
		header("List-Unsubscribe", "<"+e.Unsubscribe+">")
		header("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
	}
	mw := multipart.NewWriter(&b)
	header("Content-Type", `multipart/alternative; boundary="`+mw.Boundary()+`"`)
	b.WriteString("\r\n")
	part := func(ctype, body string) error {
		w, err := mw.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {ctype + "; charset=utf-8"},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return err
		}
		q := quotedprintable.NewWriter(w)
		if _, err := q.Write([]byte(body)); err != nil {
			return err
		}
		return q.Close()
	}
	if err := part("text/plain", strings.ReplaceAll(e.Text, "\r\n", "\n")); err != nil {
		return nil, err
	}
	if e.HTML != "" {
		if err := part("text/html", e.HTML); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// EmailButton is a link shown as a button.
type EmailButton struct {
	Label string
	URL   string
}

// EmailContent is what a notification email shows.
type EmailContent struct {
	AppName  string
	Title    string
	BodyHTML string // already safe HTML
	BodyText string
	ImageURL string
	Level    string
	Dir      string // ltr or rtl
	Lang     string
	Buttons  []EmailButton // the first one is the main link
	// Footer says why the recipient gets this; UnsubscribeLabel and
	// UnsubscribeURL add the way out.
	Footer           string
	UnsubscribeLabel string
	UnsubscribeURL   string
}

var levelColor = map[string]string{"info": "#2563eb", "success": "#16a34a", "warning": "#d97706", "error": "#dc2626"}

var emailTmpl = template.Must(template.New("email").Parse(`<!doctype html>
<html lang="{{.Lang}}" dir="{{.Dir}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>{{.Title}}</title>
</head>
<body style="margin:0;padding:0;background:#f3f4f6;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f3f4f6;">
<tr><td align="center" style="padding:24px 12px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;background:#ffffff;border-radius:12px;overflow:hidden;font-family:-apple-system,'Segoe UI',Roboto,Tahoma,Arial,sans-serif;color:#1c2024;">
<tr><td style="height:4px;background:{{.Color}};font-size:0;line-height:0;">&nbsp;</td></tr>
<tr><td dir="{{.Dir}}" style="padding:24px 24px 8px;text-align:{{.Align}};">
<div style="font-size:13px;color:#6b7280;margin-bottom:10px;">{{.AppName}}</div>
{{if .Title}}<h1 style="font-size:20px;line-height:1.4;margin:0 0 10px;">{{.Title}}</h1>{{end}}
{{if .Body}}<div style="font-size:15px;line-height:1.7;">{{.Body}}</div>{{end}}
</td></tr>
{{if .ImageURL}}<tr><td style="padding:8px 24px;"><img src="{{.ImageURL}}" alt="" width="512" style="display:block;width:100%;max-width:512px;height:auto;border-radius:8px;border:0;"></td></tr>{{end}}
{{if .Buttons}}<tr><td dir="{{.Dir}}" style="padding:12px 24px 8px;text-align:{{.Align}};">
{{range $i, $b := .Buttons}}<a href="{{$b.URL}}" style="display:inline-block;margin:0 0 8px;padding:10px 18px;border-radius:8px;font-size:15px;font-weight:600;text-decoration:none;{{if eq $i 0}}background:{{$.Color}};color:#ffffff;{{else}}background:#eef0f3;color:#1c2024;{{end}}">{{$b.Label}}</a>&nbsp;
{{end}}</td></tr>{{end}}
<tr><td dir="{{.Dir}}" style="padding:16px 24px 22px;text-align:{{.Align}};font-size:12px;line-height:1.6;color:#6b7280;border-top:1px solid #eef0f3;">
{{.Footer}}{{if .UnsubscribeURL}} <a href="{{.UnsubscribeURL}}" style="color:#6b7280;text-decoration:underline;">{{.UnsubscribeLabel}}</a>{{end}}
</td></tr>
</table>
</td></tr>
</table>
</body>
</html>
`))

// Render returns the HTML and the plain text of a notification email.
func (c EmailContent) Render() (htmlBody, text string) {
	if c.Dir != "rtl" {
		c.Dir = "ltr"
	}
	align := "left"
	if c.Dir == "rtl" {
		align = "right"
	}
	color := levelColor[c.Level]
	if color == "" {
		color = levelColor["info"]
	}
	var buttons []EmailButton
	for _, b := range c.Buttons {
		if (strings.HasPrefix(b.URL, "https://") || strings.HasPrefix(b.URL, "http://")) && strings.TrimSpace(b.Label) != "" {
			buttons = append(buttons, b)
		}
	}
	image := c.ImageURL
	if !strings.HasPrefix(image, "https://") {
		image = "" // mail clients do not load anything else
	}
	var out bytes.Buffer
	_ = emailTmpl.Execute(&out, map[string]any{
		"Lang": c.Lang, "Dir": c.Dir, "Align": align, "Color": template.CSS(color), "AppName": c.AppName,
		"Title": c.Title, "Body": template.HTML(c.BodyHTML), "ImageURL": image, "Buttons": buttons,
		"Footer": c.Footer, "UnsubscribeLabel": c.UnsubscribeLabel, "UnsubscribeURL": c.UnsubscribeURL,
	})

	var t strings.Builder
	if c.Title != "" {
		t.WriteString(c.Title + "\n\n")
	}
	if c.BodyText != "" {
		t.WriteString(strings.TrimSpace(c.BodyText) + "\n\n")
	}
	for _, b := range buttons {
		t.WriteString(b.Label + ": " + b.URL + "\n")
	}
	t.WriteString("\n-- \n" + c.AppName + "\n" + c.Footer)
	if c.UnsubscribeURL != "" {
		t.WriteString("\n" + c.UnsubscribeLabel + ": " + c.UnsubscribeURL)
	}
	t.WriteString("\n")
	return out.String(), t.String()
}
