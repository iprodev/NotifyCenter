package server

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/iprodev/notifycenter/internal/inbox"
	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/push"
	"github.com/iprodev/notifycenter/internal/store"
)

const metaSMTP = "smtp"

// ---------------------------------------------------------------------------
// Mail server settings

// smtpFromEnv is the mail server given with NC_SMTP_HOST and friends.
func (s *Server) smtpFromEnv() (push.SMTPConfig, error) {
	c := push.SMTPConfig{
		Host: s.cfg.SMTPHost, Port: s.cfg.SMTPPort, Security: s.cfg.SMTPSecurity, Username: s.cfg.SMTPUsername,
		Password: s.cfg.SMTPPassword, From: s.cfg.SMTPFrom, FromName: s.cfg.SMTPFromName,
	}
	return c, c.Normalize()
}

// smtpConfig returns the mail server to send through, and whether one is
// set: the one from the environment, or the one saved in the admin panel.
func (s *Server) smtpConfig(ctx context.Context) (push.SMTPConfig, bool) {
	if s.cfg.SMTPHost != "" {
		return s.push.smtpEnv, true
	}
	raw, _ := s.store.GetMeta(ctx, metaSMTP)
	if raw == "" {
		return push.SMTPConfig{}, false
	}
	var c push.SMTPConfig
	if json.Unmarshal([]byte(raw), &c) != nil || c.Host == "" {
		return push.SMTPConfig{}, false
	}
	return c, true
}

func (s *Server) emailSettings(ctx context.Context) map[string]any {
	c, ok := s.smtpConfig(ctx)
	return map[string]any{
		"configured": ok, "managed": s.cfg.SMTPHost != "",
		"host": c.Host, "port": c.Port, "security": c.Security, "username": c.Username,
		"hasPassword": c.Password != "", "from": c.From, "fromName": c.FromName,
	}
}

// appSMTP returns the mail server an app has of its own.
func (s *Server) appSMTP(ctx context.Context, app string) (push.SMTPConfig, bool) {
	raw, err := s.store.AppSMTP(ctx, app)
	if err != nil || raw == "" {
		return push.SMTPConfig{}, false
	}
	var c push.SMTPConfig
	if json.Unmarshal([]byte(raw), &c) != nil || c.Host == "" {
		return push.SMTPConfig{}, false
	}
	return c, true
}

// Where the mail server of an app comes from.
const (
	smtpOfApp    = "app"    // its own
	smtpOfServer = "server" // the server's, for apps without one
)

// smtpFor returns the mail server the emails of an app go through: its
// own, or else the server's. source says which, and is empty with none.
func (s *Server) smtpFor(ctx context.Context, app string) (cfg push.SMTPConfig, source string) {
	if c, ok := s.appSMTP(ctx, app); ok {
		return c, smtpOfApp
	}
	if c, ok := s.smtpConfig(ctx); ok {
		return c, smtpOfServer
	}
	return push.SMTPConfig{}, ""
}

// appEmailStatus tells the panel what an app's emails are sent with.
func (s *Server) appEmailStatus(ctx context.Context, app string) map[string]any {
	c, source := s.smtpFor(ctx, app)
	return map[string]any{"configured": source != "", "source": source, "from": c.From, "fromName": c.FromName}
}

// emailSettingsInput is the "email" part of a push settings update. An
// empty host removes the mail server; a missing password keeps the saved
// one.
type emailSettingsInput struct {
	Host     string  `json:"host"`
	Port     int     `json:"port"`
	Security string  `json:"security"`
	Username string  `json:"username"`
	Password *string `json:"password"`
	From     string  `json:"from"`
	FromName string  `json:"fromName"`
}

// saveEmailSettings checks and stores the mail server. It reports false
// after writing an error.
func (s *Server) saveEmailSettings(w http.ResponseWriter, r *http.Request, in emailSettingsInput) bool {
	ctx := r.Context()
	if s.cfg.SMTPHost != "" {
		writeError(w, http.StatusConflict, "managed", "The mail server is set with NC_SMTP_HOST on the server.")
		return false
	}
	if strings.TrimSpace(in.Host) == "" {
		if err := s.store.SetMeta(ctx, metaSMTP, ""); err != nil {
			s.internal(w, err)
			return false
		}
		s.push.mail.Close()
		return true
	}
	old, _ := s.smtpConfig(ctx)
	c, ok := s.checkSMTP(w, r, in, old, "email")
	if !ok {
		return false
	}
	raw, _ := json.Marshal(c)
	if err := s.store.SetMeta(ctx, metaSMTP, string(raw)); err != nil {
		s.internal(w, err)
		return false
	}
	s.push.mail.Close()
	s.log.Info("mail server set", "host", c.Host, "port", c.Port)
	return true
}

// checkSMTP makes mail server settings out of what was sent, and tries
// them by signing in to the mail server. A missing password keeps the one
// of old. field is the name the errors are reported under. It reports
// false after writing an error.
func (s *Server) checkSMTP(w http.ResponseWriter, r *http.Request, in emailSettingsInput, old push.SMTPConfig, field string) (push.SMTPConfig, bool) {
	c := push.SMTPConfig{Host: in.Host, Port: in.Port, Security: in.Security, Username: in.Username, From: in.From, FromName: in.FromName}
	if in.Password != nil {
		c.Password = *in.Password
	} else {
		c.Password = old.Password
	}
	invalid := func(field, msg string) (push.SMTPConfig, bool) {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: field, Message: msg}}})
		return push.SMTPConfig{}, false
	}
	if err := c.Normalize(); err != nil {
		name, msg, _ := strings.Cut(err.Error(), ": ")
		if field != "" {
			name = field + "." + name
		}
		return invalid(name, msg)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	err := s.push.mail.Check(ctx, c)
	cancel()
	if err != nil {
		if field == "" {
			field = "host"
		}
		return invalid(field, "The mail server did not accept these settings ("+err.Error()+")")
	}
	return c, true
}

// handleSetAppSMTP gives an app a mail server of its own: its emails go
// out through it, from its address. The settings are tried first.
func (s *Server) handleSetAppSMTP(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.store.GetApp(r.Context(), id); s.appError(w, err) {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var in emailSettingsInput
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	old, _ := s.appSMTP(r.Context(), id)
	c, ok := s.checkSMTP(w, r, in, old, "")
	if !ok {
		return
	}
	raw, _ := json.Marshal(c)
	app, err := s.store.SetAppSMTP(r.Context(), id, string(raw))
	if s.appError(w, err) {
		return
	}
	s.push.mail.Close()
	s.noteTarget(r, c.From, c.Host)
	s.log.Info("mail server set", "app", id, "host", c.Host, "port", c.Port)
	writeJSON(w, http.StatusOK, app)
}

// handleDeleteAppSMTP removes an app's own mail server. Its emails go
// through the server's again, if that has one.
func (s *Server) handleDeleteAppSMTP(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.SetAppSMTP(r.Context(), r.PathValue("id"), "")
	if s.appError(w, err) {
		return
	}
	s.push.mail.Close()
	writeJSON(w, http.StatusOK, app)
}

// testEmail sends a message that says email works, and reports how it went.
func (s *Server) testEmail(w http.ResponseWriter, r *http.Request, cfg push.SMTPConfig, name string) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		To string `json:"to"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	to, err := push.CleanEmail(req.To)
	if err != nil {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "to", Message: "must be an email address"}}})
		return
	}
	htmlBody, text := push.EmailContent{
		AppName: name, Title: "Email works", Level: "success", Lang: "en",
		BodyHTML: "<p>This is a test from your NotifyCenter server. Notifications can now go out as email.</p>",
		BodyText: "This is a test from your NotifyCenter server. Notifications can now go out as email.",
		Footer:   "Sent because someone pressed “Send a test” in the admin panel.",
	}.Render()
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	o := s.push.mail.Send(ctx, cfg, push.Email{To: to, FromName: name, Subject: name + ": email works", Text: text, HTML: htmlBody})
	res := map[string]any{"result": o.Result.String()}
	if o.Err != nil {
		res["error"] = o.Err.Error()
	}
	writeJSON(w, http.StatusOK, res)
}

// handleEmailTest sends a test message through the server's mail server.
func (s *Server) handleEmailTest(w http.ResponseWriter, r *http.Request) {
	cfg, ok := s.smtpConfig(r.Context())
	if !ok {
		writeError(w, http.StatusConflict, "email_not_configured", "Set up a mail server in Settings first.")
		return
	}
	s.testEmail(w, r, cfg, "NotifyCenter")
}

// handleAppEmailTest sends a test message the way the app's emails go out:
// through its own mail server, or the server's when it has none.
func (s *Server) handleAppEmailTest(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.GetApp(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	cfg, source := s.smtpFor(r.Context(), app.ID)
	if source == "" {
		writeError(w, http.StatusConflict, "email_not_configured", "Set up a mail server for this app first.")
		return
	}
	s.testEmail(w, r, cfg, app.Name)
}

// ---------------------------------------------------------------------------
// Messages

// emailText holds the few fixed words of an email, by language.
type emailText struct {
	reason, unsubscribe, ask, done, invalid string
}

var emailTexts = map[string]emailText{
	"en": {
		"You get this email because you are subscribed to notifications from {app}.", "Unsubscribe",
		"Stop emails from {app}?", "Done. You will get no more emails from {app}.", "This link is not valid or was already used.",
	},
	"fa": {
		"این ایمیل را دریافت می‌کنید چون مشترک اعلان‌های {app} هستید.", "لغو اشتراک",
		"ایمیل‌های {app} دیگر فرستاده نشود؟", "انجام شد. دیگر ایمیلی از {app} دریافت نمی‌کنید.", "این پیوند معتبر نیست یا قبلاً استفاده شده است.",
	},
	"ckb": {
		"ئەم ئیمەیڵەت پێدەگات چونکە بەشداری ئاگادارکردنەوەکانی {app}یت.", "هەڵوەشاندنەوەی بەشداری",
		"ئیمەیڵەکانی {app} ئیتر نەنێردرێن؟", "ئەنجام درا. ئیتر هیچ ئیمەیڵێک لە {app}ـەوە وەرناگریت.", "ئەم بەستەرە دروست نییە یان پێشتر بەکارهاتووە.",
	},
	"ar": {
		"تصلك هذه الرسالة لأنك مشترك في إشعارات {app}.", "إلغاء الاشتراك",
		"إيقاف رسائل {app}؟", "تم. لن تصلك رسائل أخرى من {app}.", "هذا الرابط غير صالح أو استُخدم من قبل.",
	},
	"sv": {
		"Du får det här mejlet eftersom du prenumererar på aviseringar från {app}.", "Avsluta prenumerationen",
		"Sluta få mejl från {app}?", "Klart. Du får inga fler mejl från {app}.", "Länken är ogiltig eller har redan använts.",
	},
	"de": {
		"Sie erhalten diese E-Mail, weil Sie Benachrichtigungen von {app} abonniert haben.", "Abbestellen",
		"E-Mails von {app} abbestellen?", "Erledigt. Sie erhalten keine weiteren E-Mails von {app}.", "Dieser Link ist ungültig oder wurde bereits verwendet.",
	},
	"tr": {
		"Bu e-postayı {app} bildirimlerine abone olduğunuz için alıyorsunuz.", "Abonelikten çık",
		"{app} e-postaları durdurulsun mu?", "Tamam. {app} artık size e-posta göndermeyecek.", "Bu bağlantı geçersiz veya daha önce kullanılmış.",
	},
}

// emailWords returns the fixed words for a locale, and the language used.
func emailWords(locale string) (emailText, string) {
	lang := strings.ToLower(strings.TrimSpace(locale))
	if i := strings.IndexAny(lang, "-_,;"); i >= 0 {
		lang = lang[:i]
	}
	if t, ok := emailTexts[lang]; ok {
		return t, lang
	}
	return emailTexts["en"], "en"
}

func rtlLang(lang string) bool { return lang == "fa" || lang == "ckb" || lang == "ar" }

func forApp(s, app string) string { return strings.ReplaceAll(s, "{app}", app) }

// subToken identifies an email subscription in unsubscribe links. It is
// signed, so nobody can unsubscribe somebody else.
func (s *Server) subToken(id string) string {
	m := hmac.New(sha256.New, s.push.openKey)
	m.Write([]byte("unsubscribe:" + id))
	return id + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:12])
}

func (s *Server) parseSubToken(tok string) (string, bool) {
	i := strings.LastIndexByte(tok, '.')
	if i <= 0 || len(tok) > 100 {
		return "", false
	}
	id := tok[:i]
	if !hmac.Equal([]byte(s.subToken(id)), []byte(tok)) {
		return "", false
	}
	return id, true
}

// unsubscribeLink is the address that removes an email subscription, or
// empty when the server does not know its own address.
func (s *Server) unsubscribeLink(ctx context.Context, sub store.Subscription) string {
	base := s.publicURL(ctx)
	if base == "" || sub.ID == "" {
		return ""
	}
	return strings.TrimRight(base, "/") + "/v1/email/unsubscribe/" + s.subToken(sub.ID)
}

// emailFor builds the email of a notification for one subscription. Links
// go through this server when its address is known, so opens are counted.
func (s *Server) emailFor(ctx context.Context, app model.App, n model.Notification, item inbox.Item, sub store.Subscription, delivery int64) push.Email {
	locale := item.Locale
	if locale == "" {
		locale = sub.Locale
	}
	if locale == "" && item.Dir == "rtl" {
		locale = "fa"
	}
	words, lang := emailWords(locale)
	link := func(u string, action int) string {
		if l := s.openLink(ctx, delivery, action, false); l != "" {
			return l
		}
		return u
	}
	var buttons []push.EmailButton
	if isWebURL(item.URL) {
		buttons = append(buttons, push.EmailButton{Label: openLabel(lang), URL: link(item.URL, -1)})
	}
	for i, a := range item.Actions {
		if isWebURL(a.URL) && a.URL != item.URL {
			buttons = append(buttons, push.EmailButton{Label: a.Label, URL: link(a.URL, i)})
		}
	}
	c := push.EmailContent{
		AppName: app.Name, Title: item.Title, BodyHTML: item.HTML, BodyText: item.Text, ImageURL: item.ImageURL,
		Level: n.Level, Dir: item.Dir, Lang: lang, Buttons: buttons, Footer: forApp(words.reason, app.Name),
	}
	unsubscribe := s.unsubscribeLink(ctx, sub)
	if unsubscribe != "" {
		c.UnsubscribeLabel, c.UnsubscribeURL = words.unsubscribe, unsubscribe
	}
	htmlBody, text := c.Render()
	subject := item.Title
	if strings.TrimSpace(subject) == "" {
		subject = app.Name
	}
	return push.Email{To: sub.Address, FromName: app.Name, Subject: subject, Text: text, HTML: htmlBody, Unsubscribe: unsubscribe}
}

// sendEmail delivers a notification to an email subscription.
func (s *Server) sendEmail(ctx context.Context, app model.App, n model.Notification, item inbox.Item, sub store.Subscription, delivery int64) push.Outcome {
	cfg, source := s.smtpFor(ctx, app.ID)
	if source == "" {
		return push.Outcome{Result: push.ConfigError, Err: errors.New("no mail server is set up for this app")}
	}
	e := s.emailFor(ctx, app, n, item, sub, delivery)
	if e.Unsubscribe == "" && !sub.Owner {
		return push.Outcome{Result: push.ConfigError, Err: errors.New("the public address of this server is not known, so emails cannot carry an unsubscribe link; set it in Settings")}
	}
	return s.push.mail.Send(ctx, cfg, e)
}

// emailTargets applies the app's email setting to the subscriptions a
// notification goes to: users get email always, never, or only when no
// device or chat of theirs gets it. The owner's addresses always do.
func emailTargets(mode string, targets []store.Subscription) []store.Subscription {
	if mode == model.EmailAlways {
		return targets
	}
	reached := map[string]bool{}
	for _, t := range targets {
		if !t.Owner && t.User != "" && t.Kind != store.KindEmail && t.Kind != store.KindWebhook {
			reached[t.User] = true
		}
	}
	out := targets[:0]
	for _, t := range targets {
		if t.Kind == store.KindEmail && !t.Owner && (mode == model.EmailOff || reached[t.User]) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// ---------------------------------------------------------------------------
// Unsubscribing

func emailPage(w http.ResponseWriter, status int, lang, title, button string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	dir := "ltr"
	if rtlLang(lang) {
		dir = "rtl"
	}
	form := ""
	if button != "" {
		form = `<form method="post"><button type="submit">` + html.EscapeString(button) + `</button></form>`
	}
	w.WriteHeader(status)
	w.Write([]byte(`<!doctype html><html lang="` + lang + `" dir="` + dir + `"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">` +
		`<meta name="robots" content="noindex"><title>` + html.EscapeString(title) + `</title>` +
		`<style>body{font:16px/1.6 system-ui,sans-serif;max-width:560px;margin:15vh auto;padding:0 20px;color:#1c2024}` +
		`@media(prefers-color-scheme:dark){body{background:#111113;color:#edeef0}}h1{font-size:20px}` +
		`button{font:inherit;font-weight:600;padding:10px 18px;border:0;border-radius:8px;background:#dc2626;color:#fff;cursor:pointer}</style>` +
		`<h1>` + html.EscapeString(title) + `</h1>` + form + `</html>`))
}

// handleUnsubscribe shows the question (GET) and removes the address
// (POST). Mail programs send the POST themselves for their own
// "unsubscribe" button.
func (s *Server) handleUnsubscribe(w http.ResponseWriter, r *http.Request) {
	id, ok := s.parseSubToken(r.PathValue("token"))
	if !ok {
		words, lang := emailWords(r.Header.Get("Accept-Language"))
		emailPage(w, http.StatusNotFound, lang, words.invalid, "")
		return
	}
	ctx := r.Context()
	sub, err := s.store.GetSubscription(ctx, id)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.internal(w, err)
		return
	}
	found := err == nil && sub.Kind == store.KindEmail
	name := ""
	if found {
		if app, err := s.store.GetApp(ctx, sub.App); err == nil {
			name = app.Name
		}
	}
	locale := r.Header.Get("Accept-Language")
	if found && sub.Locale != "" {
		locale = sub.Locale
	}
	words, lang := emailWords(locale)
	if !found {
		// Already removed: nothing more to do.
		emailPage(w, http.StatusOK, lang, words.invalid, "")
		return
	}
	if r.Method == http.MethodGet {
		emailPage(w, http.StatusOK, lang, forApp(words.ask, name), words.unsubscribe)
		return
	}
	if err := s.store.EmailOptOut(ctx, sub.App, sub.Address); err != nil {
		s.internal(w, err)
		return
	}
	s.log.Info("email address unsubscribed", "app", sub.App, "subscription", sub.ID)
	emailPage(w, http.StatusOK, lang, forApp(words.done, name), "")
}

// ---------------------------------------------------------------------------
// Addresses

func emailField(w http.ResponseWriter, field, msg string) {
	writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: field, Message: msg}}})
}

// handleSetUserEmail sets the address a user gets notifications at. Only
// servers can do this; an app or a site cannot, so nobody can make the
// server write to an address that is not theirs.
func (s *Server) handleSetUserEmail(w http.ResponseWriter, r *http.Request) {
	app, user, ok := s.userApp(w, r)
	if !ok {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Email       string   `json:"email"`
		Locale      string   `json:"locale"`
		Tags        []string `json:"tags"`
		Resubscribe bool     `json:"resubscribe"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	addr, err := push.CleanEmail(req.Email)
	if err != nil {
		emailField(w, "email", "must be an email address")
		return
	}
	addr = strings.ToLower(addr)
	c, err := clientQuery{User: user, Locale: req.Locale, Tags: req.Tags}.context()
	if err != nil {
		emailField(w, "locale", err.Error())
		return
	}
	ctx := r.Context()
	out, err := s.store.EmailOptedOut(ctx, app, addr)
	if err != nil {
		s.internal(w, err)
		return
	}
	masked := push.MaskEmail(addr)
	if out && !req.Resubscribe {
		writeJSON(w, http.StatusOK, map[string]any{"user": user, "email": masked, "subscribed": false, "reason": "unsubscribed"})
		return
	}
	if out {
		if err := s.store.ClearEmailOptOut(ctx, app, addr); err != nil {
			s.internal(w, err)
			return
		}
	}
	if _, err := s.store.SetUserEmail(ctx, store.Subscription{
		App: app, Address: addr, User: user, Locale: c.Locale, Tags: c.Tags, Label: masked,
	}); err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "email": masked, "subscribed": true})
}

// handleUserEmail tells whether a user has an address, without showing it
// in full.
func (s *Server) handleUserEmail(w http.ResponseWriter, r *http.Request) {
	app, user, ok := s.userApp(w, r)
	if !ok {
		return
	}
	sub, err := s.store.UserEmail(r.Context(), app, user)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"user": user, "email": "", "subscribed": false})
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "email": push.MaskEmail(sub.Address), "subscribed": true})
}

func (s *Server) handleDeleteUserEmail(w http.ResponseWriter, r *http.Request) {
	app, user, ok := s.userApp(w, r)
	if !ok {
		return
	}
	n, err := s.store.DeleteUserEmail(r.Context(), app, user)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"removed": n})
}

// handleOwnerEmail adds an address of yours that gets every notification
// the app pushes. A first message checks that mail reaches it.
func (s *Server) handleOwnerEmail(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.GetApp(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Email    string `json:"email"`
		Label    string `json:"label"`
		Locale   string `json:"locale"`
		Receives string `json:"receives"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	if !validReceives(w, &req.Receives) {
		return
	}
	addr, err := push.CleanEmail(req.Email)
	if err != nil {
		emailField(w, "email", "must be an email address")
		return
	}
	addr = strings.ToLower(addr)
	c, err := clientQuery{User: "owner", Locale: req.Locale}.context()
	if err != nil {
		emailField(w, "locale", err.Error())
		return
	}
	cfg, source := s.smtpFor(r.Context(), app.ID)
	if source == "" {
		writeError(w, http.StatusConflict, "email_not_configured", "Set up a mail server for this app first.")
		return
	}
	text := "This address now receives the push notifications of " + app.Name + "."
	htmlBody, plain := push.EmailContent{
		AppName: app.Name, Title: "NotifyCenter", Level: "success", Lang: "en",
		BodyHTML: "<p>" + html.EscapeString(text) + "</p>", BodyText: text, Footer: "Added in the NotifyCenter admin panel.",
	}.Render()
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	if o := s.push.mail.Send(ctx, cfg, push.Email{To: addr, FromName: app.Name, Subject: "NotifyCenter: " + app.Name, Text: plain, HTML: htmlBody}); o.Result != push.Delivered {
		msg := "The mail server did not take a message for this address"
		if o.Err != nil {
			msg += " (" + o.Err.Error() + ")"
		}
		emailField(w, "email", msg)
		return
	}
	if err := s.store.ClearEmailOptOut(r.Context(), app.ID, addr); err != nil {
		s.internal(w, err)
		return
	}
	label := trimTo(req.Label, 80)
	if label == "" {
		label = addr
	}
	sub, err := s.store.UpsertSubscription(r.Context(), store.Subscription{
		App: app.ID, Kind: store.KindEmail, Address: addr, Owner: true, Locale: c.Locale, Label: label, Receives: req.Receives,
	})
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sub)
}
