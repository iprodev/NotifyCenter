package server

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"strconv"
	"strings"

	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/push"
	"github.com/iprodev/notifycenter/internal/store"
)

// ---------------------------------------------------------------------------
// Opens

// recordOpen marks a delivery as opened and, for a user's device, records
// a click on the notification for that user.
func (s *Server) recordOpen(ctx context.Context, id int64) (store.Delivery, error) {
	d, first, err := s.store.MarkOpened(ctx, id)
	if err != nil || !first {
		return d, err
	}
	if d.User != "" && !d.Owner {
		applied, err := s.store.RecordEvents(ctx, d.App, d.User, []store.Event{{ID: d.NotificationID, Type: model.EventClick}})
		if err == nil && applied > 0 {
			s.hub.publish(d.App, d.User, streamEvent{Type: "state"})
		}
	}
	return d, nil
}

// handlePushOpen records the open of a push message and forwards to the
// notification's link, or to the link of button ?a=N.
func (s *Server) handlePushOpen(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := s.parseDeliveryToken(r.PathValue("token"))
	if !ok {
		openPage(w, http.StatusNotFound, "This link is not valid.", "")
		return
	}
	d, err := s.recordOpen(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		openPage(w, http.StatusNotFound, "This notification no longer exists.", "")
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	n, err := s.store.GetNotification(r.Context(), d.NotificationID)
	if err != nil {
		openPage(w, http.StatusNotFound, "This notification no longer exists.", "")
		return
	}
	if !d.Owner {
		n = s.personalized(r.Context(), n.WithVariant(n.VariantOf(d.User)), d.User)
	} else {
		n = n.Personalized(nil)
	}
	target := n.URL
	if a, err := strconv.Atoi(r.URL.Query().Get("a")); err == nil && a >= 0 && a < len(n.Actions) {
		target = n.Actions[a].URL
	}
	if target != "" && !strings.HasPrefix(target, "/") {
		http.Redirect(w, r, target, http.StatusFound)
		return
	}
	openPage(w, http.StatusOK, n.Title, n.Body)
}

func openPage(w http.ResponseWriter, status int, title, body string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	w.WriteHeader(status)
	w.Write([]byte(`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">` +
		`<title>` + html.EscapeString(title) + `</title><style>body{font:16px/1.6 system-ui,sans-serif;max-width:560px;margin:15vh auto;padding:0 20px;color:#1c2024}` +
		`@media(prefers-color-scheme:dark){body{background:#111113;color:#edeef0}}h1{font-size:20px}p{white-space:pre-wrap}</style>` +
		`<h1 dir="auto">` + html.EscapeString(title) + `</h1><p dir="auto">` + html.EscapeString(body) + `</p>`))
}

// handlePushOpened records an open reported by a service worker or an app,
// with the delivery token of the push message.
func (s *Server) handlePushOpened(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Delivery string `json:"delivery"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	id, ok := s.parseDeliveryToken(req.Delivery)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_delivery", "delivery must be the delivery token of a push message.")
		return
	}
	if _, err := s.recordOpen(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "This delivery no longer exists.")
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handlePreflight(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	h.Set("Access-Control-Allow-Headers", "Content-Type")
	h.Set("Access-Control-Max-Age", "86400")
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Delivery report

// handleDeliveries reports where a notification was pushed: counts per
// channel and the deliveries themselves, newest first.
func (s *Server) handleDeliveries(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadOwned(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	cursor, _ := strconv.ParseInt(q.Get("cursor"), 10, 64)
	f := store.DeliveryFilter{Status: q.Get("status"), Kind: q.Get("kind"), User: q.Get("user"), Limit: limit, Cursor: cursor}
	total, byKind, pruned, err := s.store.DeliveryReport(r.Context(), n.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	items, next, err := s.store.ListDeliveries(r.Context(), n.ID, f)
	if err != nil {
		s.internal(w, err)
		return
	}
	nextCursor := ""
	if next > 0 {
		nextCursor = strconv.FormatInt(next, 10)
	}
	// The per-device log is kept for NC_DELIVERY_DAYS; after that the
	// counts per channel remain. Pushes from before the counters existed
	// only have the totals in the stats.
	if st := n.Stats; total.Total == 0 && st != nil && st.PushSent+st.PushFailed > 0 {
		pruned = true
		total = store.DeliveryCounts{Total: st.PushSent + st.PushFailed, Delivered: st.PushSent, Failed: st.PushFailed, Opened: st.PushOpened}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"notification": n.ID, "push": n.Push, "pushedAt": n.PushedAt,
		"summary": total, "byKind": byKind, "items": items, "nextCursor": nextCursor,
		"pruned": pruned, "detailsDays": s.cfg.DeliveryDays,
	})
}

// ---------------------------------------------------------------------------
// Webhooks

// handleCreateWebhook adds a Discord, Slack or JSON webhook to an app. A
// first message is sent to check it.
func (s *Server) handleCreateWebhook(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.GetApp(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		URL              string `json:"url"`
		Format           string `json:"format"`
		Label            string `json:"label"`
		Locale           string `json:"locale"`
		AllNotifications bool   `json:"allNotifications"`
		Targeted         bool   `json:"targeted"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	req.URL = strings.TrimSpace(req.URL)
	if err := push.ValidateWebhookURL(req.URL); err != nil {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "url", Message: err.Error()}}})
		return
	}
	if req.Format == "" {
		req.Format = push.GuessFormat(req.URL)
	}
	valid := false
	for _, f := range push.WebhookFormats {
		valid = valid || f == req.Format
	}
	if !valid {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "format", Message: "use discord, slack or json"}}})
		return
	}
	c, err := clientQuery{User: "webhook", Locale: req.Locale}.context()
	if err != nil {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "locale", Message: err.Error()}}})
		return
	}
	cfg := push.WebhookConfig{Format: req.Format, Targeted: req.Targeted}
	if cfg.Format == push.FormatJSON {
		cfg.Secret = ids.Token("whsec_", 32)
	}
	ping := push.WebhookMessage{
		Event: "ping", App: app.ID, AppName: app.Name, Level: "success", Title: "NotifyCenter",
		Text: "This channel now receives the notifications of " + app.Name + ".",
	}
	if o := s.push.hooks.Send(r.Context(), req.URL, cfg, ping); o.Result != push.Delivered {
		msg := "The webhook did not accept a test message"
		if o.Err != nil {
			msg += ": " + o.Err.Error()
		}
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "url", Message: msg}}})
		return
	}
	label := trimTo(req.Label, 80)
	if label == "" {
		label = push.WebhookLabel(req.URL)
	}
	keys, _ := json.Marshal(cfg)
	sub, err := s.store.UpsertSubscription(r.Context(), store.Subscription{
		App: app.ID, Kind: store.KindWebhook, Address: req.URL, Keys: string(keys), Owner: true,
		Platform: cfg.Format, Locale: c.Locale, Label: label, AllNotifications: req.AllNotifications,
	})
	if err != nil {
		s.internal(w, err)
		return
	}
	out := map[string]any{"subscription": sub}
	if cfg.Secret != "" {
		out["secret"] = cfg.Secret
	}
	writeJSON(w, http.StatusCreated, out)
}

// ---------------------------------------------------------------------------
// One user

// userApp is the app a per-user request is about: the key's app, or ?app=
// for the admin.
func (s *Server) userApp(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	user := strings.TrimSpace(r.PathValue("user"))
	if user == "" || !model.ValidUserID(user) {
		writeError(w, http.StatusBadRequest, "invalid_user", "The user ID must not be empty or contain commas.")
		return "", "", false
	}
	p := principalFrom(r.Context())
	app := p.app
	if app == "" {
		app = r.URL.Query().Get("app")
		if app == "" {
			writeError(w, http.StatusBadRequest, "invalid_query", "Add ?app= with the admin token.")
			return "", "", false
		}
		if _, err := s.store.GetApp(r.Context(), app); s.appError(w, err) {
			return "", "", false
		}
	}
	return app, user, true
}

// handleUserDevices lists the browsers, app installs and Telegram chats of
// one user.
func (s *Server) handleUserDevices(w http.ResponseWriter, r *http.Request) {
	app, user, ok := s.userApp(w, r)
	if !ok {
		return
	}
	subs, err := s.store.UserSubscriptions(r.Context(), app, user)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"app": app, "user": user, "items": subs})
}

// handleDeleteUserDevices removes every device of a user, for example when
// the account is deleted.
func (s *Server) handleDeleteUserDevices(w http.ResponseWriter, r *http.Request) {
	app, user, ok := s.userApp(w, r)
	if !ok {
		return
	}
	n, err := s.store.DeleteUserSubscriptions(r.Context(), app, user)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"removed": n})
}

// handleNotifyUser publishes a notification to one user: their inbox, and
// unless "push": false, every device and chat they registered.
func (s *Server) handleNotifyUser(w http.ResponseWriter, r *http.Request) {
	app, user, ok := s.userApp(w, r)
	if !ok {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var present map[string]json.RawMessage
	if err := json.Unmarshal(body, &present); err != nil {
		badJSON(w, jsonProblem(err))
		return
	}
	var in model.NotificationInput
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	if in.App != "" && in.App != app {
		writeError(w, http.StatusForbidden, "forbidden", "The app in the body does not match.")
		return
	}
	in.App = app
	if _, ok := present["push"]; !ok {
		in.Push = true
	}
	in.Target.Users = []string{user}
	in.Target.Segment = ""
	s.createNotification(w, r, in)
}
