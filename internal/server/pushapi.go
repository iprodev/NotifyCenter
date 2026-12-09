package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/push"
	"github.com/iprodev/notifycenter/internal/store"
)

// ---------------------------------------------------------------------------
// Client API (public key)

func (s *Server) handlePushConfig(w http.ResponseWriter, r *http.Request) {
	app := appFrom(r.Context())
	bot, _, _ := s.telegramState()
	writeJSON(w, http.StatusOK, map[string]any{
		"webPush":  map[string]any{"enabled": true, "publicKey": s.push.vapid.PublicKey()},
		"fcm":      map[string]any{"enabled": app.FCM.Configured},
		"telegram": map[string]any{"enabled": bot != "", "bot": bot},
	})
}

type pushSubscribeRequest struct {
	User         string             `json:"user"`
	UserHash     string             `json:"userHash"`
	Type         string             `json:"type"`
	Subscription *push.Subscription `json:"subscription"`
	Token        string             `json:"token"`
	Platform     string             `json:"platform"`
	Locale       string             `json:"locale"`
	Version      string             `json:"version"`
	Tags         []string           `json:"tags"`
	Label        string             `json:"label"`
}

func trimTo(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = s[:n]
	}
	return s
}

// handlePushSubscribe registers a browser (Web Push) or an app install
// (FCM) of a user.
func (s *Server) handlePushSubscribe(w http.ResponseWriter, r *http.Request) {
	app := appFrom(r.Context())
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req pushSubscribeRequest
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	c, err := clientQuery{User: req.User, Platform: req.Platform, Locale: req.Locale, Version: req.Version, Tags: req.Tags}.context()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	if req.UserHash == "" {
		req.UserHash = hashFromRequest(r)
	}
	if _, err := userAccess(app, c.User, req.UserHash); err != nil {
		writeUserHashError(w)
		return
	}
	if !s.allowDevice(w, r) {
		return
	}
	sub := store.Subscription{
		App: app.ID, User: c.User, Platform: c.Platform, Locale: c.Locale, Version: c.Version,
		Tags: c.Tags, Label: trimTo(req.Label, 80),
	}
	switch strings.ToLower(req.Type) {
	case store.KindWebPush:
		if req.Subscription == nil {
			writeError(w, http.StatusBadRequest, "invalid_subscription", "Send the browser's PushSubscription as subscription.")
			return
		}
		if err := req.Subscription.Validate(s.push.hosts); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_subscription", err.Error())
			return
		}
		keys, _ := json.Marshal(req.Subscription.Keys)
		sub.Kind, sub.Address, sub.Keys = store.KindWebPush, req.Subscription.Endpoint, string(keys)
		if sub.Platform == "" {
			sub.Platform = "web"
		}
	case store.KindFCM:
		token := strings.TrimSpace(req.Token)
		if !validFCMToken(token) {
			writeError(w, http.StatusBadRequest, "invalid_token", "Send the FCM registration token as token.")
			return
		}
		sub.Kind, sub.Address = store.KindFCM, token
		if sub.Platform == "" {
			sub.Platform = "android"
		}
	default:
		writeError(w, http.StatusBadRequest, "invalid_type", `type must be "webpush" or "fcm". For Telegram, use /v1/push/telegram/link.`)
		return
	}
	saved, err := s.store.UpsertSubscription(r.Context(), sub)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": saved.ID, "type": saved.Kind, "fcmConfigured": app.FCM.Configured})
}

// allowDevice limits how fast one address can register devices or ask for
// Telegram links, on top of the general client limit.
func (s *Server) allowDevice(w http.ResponseWriter, r *http.Request) bool {
	if ok, wait := s.deviceLimit.allow(limitKey(s.px.clientIP(r))); !ok {
		retryAfter(w, wait)
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many devices registered from this address. Try again later.")
		return false
	}
	return true
}

// validFCMToken accepts what Firebase hands out: letters, digits and
// -_:. only, with a sane length.
func validFCMToken(t string) bool {
	if len(t) < 16 || len(t) > 4096 {
		return false
	}
	for _, c := range t {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == ':' || c == '.') {
			return false
		}
	}
	return true
}

// handlePushUnsubscribe removes a browser or app install. Knowing the
// endpoint or token is the proof of ownership.
func (s *Server) handlePushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	app := appFrom(r.Context())
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Type     string `json:"type"`
		Endpoint string `json:"endpoint"`
		Token    string `json:"token"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	kind, address := strings.ToLower(req.Type), req.Endpoint
	if kind == store.KindFCM {
		address = req.Token
	}
	if (kind != store.KindWebPush && kind != store.KindFCM) || address == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", `Send type "webpush" with endpoint, or type "fcm" with token.`)
		return
	}
	removed, err := s.store.DeleteSubscriptionAddress(r.Context(), app.ID, kind, strings.TrimSpace(address))
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"removed": removed})
}

// handleTelegramLink returns a t.me link that connects a Telegram chat to
// the user when opened.
func (s *Server) handleTelegramLink(w http.ResponseWriter, r *http.Request) {
	app := appFrom(r.Context())
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		User     string `json:"user"`
		UserHash string `json:"userHash"`
		Locale   string `json:"locale"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	c, err := clientQuery{User: req.User, Locale: req.Locale}.context()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	if req.UserHash == "" {
		req.UserHash = hashFromRequest(r)
	}
	if _, err := userAccess(app, c.User, req.UserHash); err != nil {
		writeUserHashError(w)
		return
	}
	if !s.allowDevice(w, r) {
		return
	}
	bot, _, _ := s.telegramState()
	if bot == "" {
		writeError(w, http.StatusServiceUnavailable, "telegram_not_configured", "No Telegram bot is connected. Add one in the admin panel under Settings.")
		return
	}
	code, expires, err := s.store.CreateTelegramLink(r.Context(), app.ID, c.User, c.Locale, telegramLinkTTL)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"url": "https://t.me/" + bot + "?start=" + code, "bot": bot, "expiresAt": expires.UTC(),
	})
}

// ---------------------------------------------------------------------------
// Admin API

func (s *Server) pushSettings(ctx context.Context) map[string]any {
	bot, errText, running := s.telegramState()
	return map[string]any{
		"webPush": map[string]any{
			"publicKey": s.push.vapid.PublicKey(),
			"contact":   s.webPushContact(ctx),
			"managed":   s.cfg.WebPushContact != "",
		},
		"publicUrl": map[string]any{
			"value":   s.publicURL(ctx),
			"managed": s.cfg.PublicURL != "",
		},
		"telegram": map[string]any{
			"configured": s.telegramToken(ctx) != "",
			"managed":    s.cfg.TelegramBotToken != "",
			"running":    running,
			"bot":        bot,
			"error":      errText,
		},
		"email": s.emailSettings(ctx),
	}
}

func (s *Server) handleGetPushSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.pushSettings(r.Context()))
}

func (s *Server) handleUpdatePushSettings(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		TelegramBotToken *string             `json:"telegramBotToken"`
		WebPushContact   *string             `json:"webPushContact"`
		PublicURL        *string             `json:"publicUrl"`
		Email            *emailSettingsInput `json:"email"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	ctx := r.Context()
	if c := req.WebPushContact; c != nil {
		v := strings.TrimSpace(*c)
		if s.cfg.WebPushContact != "" {
			writeError(w, http.StatusConflict, "managed", "The contact is set with NC_WEBPUSH_CONTACT on the server.")
			return
		}
		if v != "" && !strings.HasPrefix(v, "mailto:") && !strings.HasPrefix(v, "https://") {
			writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "webPushContact", Message: "must start with mailto: or https://"}}})
			return
		}
		if err := s.store.SetMeta(ctx, metaWebPushContact, v); err != nil {
			s.internal(w, err)
			return
		}
	}
	if u := req.PublicURL; u != nil {
		v := strings.TrimRight(strings.TrimSpace(*u), "/")
		if s.cfg.PublicURL != "" {
			writeError(w, http.StatusConflict, "managed", "The public URL is set with NC_PUBLIC_URL on the server.")
			return
		}
		if v != "" {
			if pu, err := url.Parse(v); err != nil || (pu.Scheme != "https" && pu.Scheme != "http") || pu.Host == "" || pu.Path != "" || pu.RawQuery != "" {
				writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "publicUrl", Message: "use the address of this server, like https://notify.example.com"}}})
				return
			}
		}
		if err := s.store.SetMeta(ctx, metaPublicURL, v); err != nil {
			s.internal(w, err)
			return
		}
	}
	if req.Email != nil && !s.saveEmailSettings(w, r, *req.Email) {
		return
	}
	if t := req.TelegramBotToken; t != nil {
		if s.cfg.TelegramBotToken != "" {
			writeError(w, http.StatusConflict, "managed", "The bot token is set with NC_TELEGRAM_BOT_TOKEN on the server.")
			return
		}
		token := strings.TrimSpace(*t)
		if token != "" {
			cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			_, err := s.telegram(token, false).GetMe(cctx)
			cancel()
			if err != nil {
				writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "telegramBotToken", Message: "Telegram did not accept this token: " + err.Error()}}})
				return
			}
		}
		if err := s.store.SetMeta(ctx, metaTelegramToken, token); err != nil {
			s.internal(w, err)
			return
		}
		s.restartTelegram(ctx)
		// Give the bot a moment to connect so the answer shows its name.
		for range 20 {
			if bot, errText, _ := s.telegramState(); bot != "" || errText != "" || token == "" {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	writeJSON(w, http.StatusOK, s.pushSettings(ctx))
}

func (s *Server) handleAppPush(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.GetApp(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	counts, err := s.store.PushCounts(r.Context(), app.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	subs, err := s.store.AppSubscriptions(r.Context(), app.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	if len(subs) > 200 {
		subs = subs[:200]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"fcm": app.FCM, "smtp": app.SMTP, "email": s.appEmailStatus(r.Context(), app.ID), "counts": counts, "subscriptions": subs,
	})
}

func (s *Server) handleSetFCM(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.store.GetApp(r.Context(), id); s.appError(w, err) {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Credentials json.RawMessage `json:"credentials"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	raw := []byte(req.Credentials)
	var asString string
	if json.Unmarshal(raw, &asString) == nil {
		raw = []byte(asString) // pasted as a JSON string
	}
	sa, err := push.ParseServiceAccount(raw)
	if err != nil {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "credentials", Message: err.Error()}}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if _, err := s.push.fcm.Token(ctx, sa); err != nil {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "credentials", Message: err.Error()}}})
		return
	}
	compact, _ := json.Marshal(sa)
	app, err := s.store.SetFCMCredentials(r.Context(), id, string(compact))
	if s.appError(w, err) {
		return
	}
	s.log.Info("FCM credentials set", "app", id, "project", sa.ProjectID)
	writeJSON(w, http.StatusOK, app)
}

func (s *Server) handleDeleteFCM(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.SetFCMCredentials(r.Context(), r.PathValue("id"), "")
	if s.appError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, app)
}

// handleOwnerTelegram links a chat (yours, a group or a channel) that
// receives every notification the app pushes.
func (s *Server) handleOwnerTelegram(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.GetApp(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		ChatID   string `json:"chatId"`
		Label    string `json:"label"`
		Receives string `json:"receives"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	if !validReceives(w, &req.Receives) {
		return
	}
	chat := strings.TrimSpace(req.ChatID)
	if chat == "" || len(chat) > 64 || strings.ContainsAny(chat, " /?#") {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "chatId", Message: "use a numeric chat ID or @channelname"}}})
		return
	}
	token := s.telegramToken(r.Context())
	if token == "" {
		writeError(w, http.StatusConflict, "telegram_not_configured", "Connect a Telegram bot in Settings first.")
		return
	}
	if err := s.push.tgLimit.Wait(r.Context(), chat); err != nil {
		return
	}
	o := s.telegram(token, false).SendMessage(r.Context(), chat,
		push.TelegramText("success", "NotifyCenter", "This chat now receives the push notifications of "+app.Name+".", ""), nil)
	if o.Result != push.Delivered {
		msg := "Telegram could not deliver to this chat. Add the bot to the group or channel first."
		if o.Err != nil {
			msg += " (" + o.Err.Error() + ")"
		}
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "chatId", Message: msg}}})
		return
	}
	label := trimTo(req.Label, 80)
	if label == "" {
		label = chat
	}
	sub, err := s.store.UpsertSubscription(r.Context(), store.Subscription{
		App: app.ID, Kind: store.KindTelegram, Address: chat, Owner: true, Label: label, Receives: req.Receives,
	})
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sub)
}

// handleOwnerWebPush registers the admin's own browser for an app.
func (s *Server) handleOwnerWebPush(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.GetApp(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Subscription *push.Subscription `json:"subscription"`
		Label        string             `json:"label"`
		Receives     string             `json:"receives"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	if !validReceives(w, &req.Receives) {
		return
	}
	if req.Subscription == nil {
		writeError(w, http.StatusBadRequest, "invalid_subscription", "Send the browser's PushSubscription as subscription.")
		return
	}
	if err := req.Subscription.Validate(s.push.hosts); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_subscription", err.Error())
		return
	}
	keys, _ := json.Marshal(req.Subscription.Keys)
	sub, err := s.store.UpsertSubscription(r.Context(), store.Subscription{
		App: app.ID, Kind: store.KindWebPush, Address: req.Subscription.Endpoint, Keys: string(keys),
		Owner: true, Platform: "web", Label: trimTo(req.Label, 80), Receives: req.Receives,
	})
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sub)
}

// validReceives checks what an owner subscription asked to get; "" follows
// its app.
func validReceives(w http.ResponseWriter, v *string) bool {
	*v = strings.ToLower(strings.TrimSpace(*v))
	if *v != "" && !slices.Contains(model.OwnerModes, *v) {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "receives", Message: "must be all, everyone or tests, or empty to follow the app"}}})
		return false
	}
	return true
}

// handleUpdateSubscription changes what one of the owner's devices or
// chats gets.
func (s *Server) handleUpdateSubscription(w http.ResponseWriter, r *http.Request) {
	sub, err := s.store.GetSubscription(r.Context(), r.PathValue("sub"))
	if errors.Is(err, store.ErrNotFound) || (err == nil && sub.App != r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "not_found", "This app has no such subscription.")
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Receives *string `json:"receives"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	if !sub.Owner || sub.Kind == store.KindWebhook {
		writeError(w, http.StatusConflict, "not_owner", "Only the owner's devices and chats choose what they get here; users get what is sent to them, and webhooks choose when they are added.")
		return
	}
	if req.Receives == nil {
		writeJSON(w, http.StatusOK, sub)
		return
	}
	if !validReceives(w, req.Receives) {
		return
	}
	sub, err = s.store.SetReceives(r.Context(), sub.ID, *req.Receives)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

func (s *Server) handleDeleteSubscription(w http.ResponseWriter, r *http.Request) {
	sub, err := s.store.GetSubscription(r.Context(), r.PathValue("sub"))
	if errors.Is(err, store.ErrNotFound) || (err == nil && sub.App != r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "not_found", "This app has no such subscription.")
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	if err := s.store.DeleteSubscription(r.Context(), sub.ID); err != nil {
		s.internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handlePushTest sends a test message right away to the app's owner
// subscriptions, or to one subscription, and reports what happened.
func (s *Server) handlePushTest(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.GetApp(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Subscription string `json:"subscription"`
	}
	if len(strings.TrimSpace(string(body))) > 0 {
		if err := decodeStrict(body, &req); err != nil {
			badJSON(w, err)
			return
		}
	}
	var targets []store.Subscription
	if req.Subscription != "" {
		sub, err := s.store.GetSubscription(r.Context(), req.Subscription)
		if err != nil || sub.App != app.ID {
			writeError(w, http.StatusNotFound, "not_found", "This app has no such subscription.")
			return
		}
		targets = append(targets, sub)
	} else {
		all, err := s.store.AppSubscriptions(r.Context(), app.ID)
		if err != nil {
			s.internal(w, err)
			return
		}
		for _, sub := range all {
			if sub.Owner {
				targets = append(targets, sub)
			}
		}
	}
	now := s.store.Now()
	n := model.Notification{
		ID: "test-" + ids.New(), App: app.ID, Display: model.DisplayToast, Level: "success",
		Title: "🔔 NotifyCenter", Body: "Push works for " + app.Name + ".", Format: "text",
		Translations: map[string]model.Translation{"fa": {Title: "🔔 NotifyCenter", Body: "پوش برای " + app.Name + " کار می‌کند."}},
		Actions:      []model.Action{}, Data: json.RawMessage("{}"), StartsAt: now, Dismissible: true,
	}
	results := []map[string]any{}
	for _, sub := range targets {
		o := s.sendPush(r.Context(), app, n, sub, 0)
		res := map[string]any{"id": sub.ID, "kind": sub.Kind, "label": sub.Label, "result": o.Result.String()}
		if o.Err != nil {
			res["error"] = o.Err.Error()
		}
		if o.Result == push.Gone {
			_ = s.store.DeleteSubscription(r.Context(), sub.ID)
		}
		results = append(results, res)
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}
