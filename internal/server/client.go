package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/inbox"
	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/store"
)

type appKey struct{}

func appFrom(ctx context.Context) model.App { return ctx.Value(appKey{}).(model.App) }

const clientAllowHeaders = "Content-Type, X-App-Key, X-User-Hash, If-None-Match, Last-Event-ID"

// AnonymousPrefix marks user IDs of signed-out visitors. When an app requires
// signed users, such IDs need no signature but never see notifications aimed
// at specific users.
const AnonymousPrefix = "anon-"

var errUserHash = errors.New("this app requires signed user IDs: send userHash, the HMAC-SHA256 of the user ID with the app's signing secret, computed on your server")

// userAccess checks the user signature when the app requires one. It
// reports whether notifications aimed at specific users may be shown.
func userAccess(app model.App, user, hash string) (targeted bool, err error) {
	if !app.RequireSignedUsers {
		return true, nil
	}
	if strings.HasPrefix(user, AnonymousPrefix) {
		return false, nil
	}
	if hash == "" || !ids.Equal(strings.ToLower(strings.TrimSpace(hash)), ids.UserSignature(app.SigningSecret, user)) {
		return false, errUserHash
	}
	return true, nil
}

func writeUserHashError(w http.ResponseWriter) {
	writeError(w, http.StatusUnauthorized, "invalid_user_hash", errUserHash.Error())
}

func hashFromRequest(r *http.Request) string {
	if h := r.Header.Get("X-User-Hash"); h != "" {
		return h
	}
	return r.URL.Query().Get("userHash")
}

func (s *Server) handlePreflight(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	origin := r.Header.Get("Origin")
	if origin == "" {
		origin = "*"
	}
	h.Set("Access-Control-Allow-Origin", origin)
	h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	h.Set("Access-Control-Allow-Headers", clientAllowHeaders)
	h.Set("Access-Control-Max-Age", "86400")
	h.Add("Vary", "Origin")
	w.WriteHeader(http.StatusNoContent)
}

// client wraps a client API handler: it resolves the app from its public
// key, enforces the app's allowed origins and rate limits by IP.
func (s *Server) client(next http.HandlerFunc) http.Handler {
	return s.clientWith(s.clientLimit, next)
}

// clientWith is client with its own rate limit.
func (s *Server) clientWith(limit *limiter, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		origin := r.Header.Get("Origin")
		h.Add("Vary", "Origin")
		h.Set("Access-Control-Expose-Headers", "ETag, Retry-After")
		if origin != "" {
			h.Set("Access-Control-Allow-Origin", "*")
		}

		if ok, wait := limit.allow(limitKey(s.px.clientIP(r))); !ok {
			retryAfter(w, wait)
			writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Slow down.")
			return
		}

		key := r.Header.Get("X-App-Key")
		if key == "" {
			key = r.URL.Query().Get("key")
		}
		if !strings.HasPrefix(key, "pk_") {
			writeError(w, http.StatusUnauthorized, "missing_key", "Send the app's public key in the X-App-Key header or the key query parameter.")
			return
		}
		app, err := s.store.AppByPublicKey(r.Context(), key)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid_key", "This public key does not belong to any app.")
			return
		} else if err != nil {
			s.internal(w, err)
			return
		}
		if origin != "" && len(app.AllowedOrigins) > 0 && !slices.Contains(app.AllowedOrigins, "*") {
			if !slices.Contains(app.AllowedOrigins, strings.ToLower(origin)) {
				writeError(w, http.StatusForbidden, "origin_not_allowed", "This website is not allowed to use this app's key.")
				return
			}
			h.Set("Access-Control-Allow-Origin", origin)
		}
		next(w, r.WithContext(context.WithValue(r.Context(), appKey{}, app)))
	})
}

// clientQuery is the user and device context a client sends.
type clientQuery struct {
	User     string   `json:"user"`
	UserHash string   `json:"userHash"`
	Platform string   `json:"platform"`
	Locale   string   `json:"locale"`
	Version  string   `json:"version"`
	Tags     []string `json:"tags"`
}

func (q clientQuery) context() (model.ClientContext, error) {
	user := strings.TrimSpace(q.User)
	if user == "" {
		return model.ClientContext{}, errors.New("user is required; send an anonymous device ID when nobody is signed in")
	}
	if !model.ValidUserID(user) {
		return model.ClientContext{}, fmt.Errorf("user must be 1 to %d characters without commas", model.MaxUserID)
	}
	var tags []string
	for _, t := range q.Tags {
		if t = strings.TrimSpace(t); t != "" && model.ValidTag(t) {
			tags = append(tags, t)
		}
		if len(tags) >= model.MaxListItems {
			break
		}
	}
	trim := func(s string, n int) string {
		s = strings.TrimSpace(s)
		if len(s) > n {
			s = s[:n]
		}
		return s
	}
	return model.ClientContext{
		User:     user,
		Platform: model.NormalizePlatform(trim(q.Platform, 20)),
		Locale:   model.NormalizeLocale(trim(q.Locale, 35)),
		Version:  trim(q.Version, 64),
		Tags:     tags,
	}, nil
}

func queryFromURL(r *http.Request) clientQuery {
	v := r.URL.Query()
	return clientQuery{
		User:     v.Get("user"),
		Platform: v.Get("platform"),
		Locale:   v.Get("locale"),
		Version:  v.Get("version"),
		Tags:     splitList(v.Get("tags")),
	}
}

type inboxResponse struct {
	Items     []inbox.Item `json:"items"`
	Unread    int          `json:"unread"`
	PollAfter int          `json:"pollAfter"`
	// Analytics tells the SDK to send page views and events.
	Analytics bool `json:"analytics,omitempty"`
}

func (s *Server) buildInbox(ctx context.Context, app model.App, c model.ClientContext, includeDismissed, targeted bool) ([]inbox.Item, int, error) {
	cands, err := s.store.Candidates(ctx, app.ID, c.User, targeted)
	if err != nil {
		return nil, 0, err
	}
	items, unread := inbox.Build(cands, c, includeDismissed, app.Appearance, s.candidateProps(ctx, app.ID, c.User, cands))
	return items, unread, nil
}

// handleInbox returns the live notifications for one user and device.
func (s *Server) handleInbox(w http.ResponseWriter, r *http.Request) {
	app := appFrom(r.Context())
	c, err := queryFromURL(r).context()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	targeted, err := userAccess(app, c.User, hashFromRequest(r))
	if err != nil {
		writeUserHashError(w)
		return
	}
	includeDismissed := r.URL.Query().Get("dismissed") == "1" || r.URL.Query().Get("dismissed") == "true"
	items, unread, err := s.buildInbox(r.Context(), app, c, includeDismissed, targeted)
	if err != nil {
		s.internal(w, err)
		return
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(inboxResponse{Items: items, Unread: unread, PollAfter: int(s.cfg.PollInterval.Seconds()), Analytics: app.Analytics.Enabled}); err != nil {
		s.internal(w, err)
		return
	}
	body := buf.Bytes()
	sum := sha256.Sum256(body)
	etag := `W/"` + hex.EncodeToString(sum[:12]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache")
	if inm := r.Header.Get("If-None-Match"); inm != "" && strings.Contains(inm, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write(body)
}

type eventsRequest struct {
	User     string        `json:"user"`
	UserHash string        `json:"userHash"`
	ID       string        `json:"id"`
	Type     string        `json:"type"`
	Events   []store.Event `json:"events"`
}

// handleEvents records seen, read, click, dismiss and unread events.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	app := appFrom(r.Context())
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req eventsRequest
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	user := strings.TrimSpace(req.User)
	if user == "" || !model.ValidUserID(user) {
		writeError(w, http.StatusBadRequest, "invalid_user", "user is required and must not contain commas.")
		return
	}
	if req.UserHash == "" {
		req.UserHash = hashFromRequest(r)
	}
	if _, err := userAccess(app, user, req.UserHash); err != nil {
		writeUserHashError(w)
		return
	}
	events := req.Events
	if req.ID != "" || req.Type != "" {
		events = append(events, store.Event{ID: req.ID, Type: req.Type})
	}
	if len(events) == 0 {
		writeError(w, http.StatusBadRequest, "no_events", "Send at least one event.")
		return
	}
	if len(events) > 100 {
		writeError(w, http.StatusBadRequest, "too_many_events", "Send at most 100 events at a time.")
		return
	}
	for i, ev := range events {
		events[i].Type = strings.ToLower(strings.TrimSpace(ev.Type))
		if !store.ValidEventType(events[i].Type) || ev.ID == "" || len(ev.ID) > 64 {
			writeError(w, http.StatusBadRequest, "invalid_event",
				fmt.Sprintf("events[%d] needs an id and a type of seen, read, click, dismiss or unread.", i))
			return
		}
	}
	applied, err := s.store.RecordEvents(r.Context(), app.ID, user, events)
	if err != nil {
		s.internal(w, err)
		return
	}
	if applied > 0 {
		s.hub.publish(app.ID, user, streamEvent{Type: "state"})
	}
	writeJSON(w, http.StatusOK, map[string]int{"applied": applied})
}

// handleReadAll marks every inbox notification the user can see as read.
func (s *Server) handleReadAll(w http.ResponseWriter, r *http.Request) {
	app := appFrom(r.Context())
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var q clientQuery
	if err := decodeStrict(body, &q); err != nil {
		badJSON(w, err)
		return
	}
	c, err := q.context()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	if q.UserHash == "" {
		q.UserHash = hashFromRequest(r)
	}
	targeted, err := userAccess(app, c.User, q.UserHash)
	if err != nil {
		writeUserHashError(w)
		return
	}
	items, _, err := s.buildInbox(r.Context(), app, c, false, targeted)
	if err != nil {
		s.internal(w, err)
		return
	}
	var events []store.Event
	for _, it := range items {
		if it.Inbox && !it.State.Read {
			events = append(events, store.Event{ID: it.ID, Type: model.EventRead})
		}
	}
	applied, err := s.store.RecordEvents(r.Context(), app.ID, c.User, events)
	if err != nil {
		s.internal(w, err)
		return
	}
	if applied > 0 {
		s.hub.publish(app.ID, c.User, streamEvent{Type: "state"})
	}
	writeJSON(w, http.StatusOK, map[string]int{"updated": applied})
}

// handleStream is a Server-Sent Events stream that tells a client when to
// fetch its inbox again. It never carries notification content.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	app := appFrom(r.Context())
	user := strings.TrimSpace(r.URL.Query().Get("user"))
	if user == "" || !model.ValidUserID(user) {
		writeError(w, http.StatusBadRequest, "invalid_user", "user is required and must not contain commas.")
		return
	}
	if _, err := userAccess(app, user, hashFromRequest(r)); err != nil {
		writeUserHashError(w)
		return
	}
	sub, err := s.hub.subscribe(app.ID, user, limitKey(s.px.clientIP(r)))
	if err != nil {
		retryAfter(w, 30*time.Second)
		writeError(w, http.StatusServiceUnavailable, "stream_unavailable", err.Error())
		return
	}
	defer s.hub.unsubscribe(sub)

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	write := func(format string, args ...any) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(15 * time.Second))
		if _, err := fmt.Fprintf(w, format, args...); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	if !write("retry: 5000\nevent: ready\ndata: {\"pollAfter\":%d}\n\n", int(s.cfg.PollInterval.Seconds())) {
		return
	}
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-sub.ch:
			if !ok {
				return
			}
			data, _ := json.Marshal(ev)
			if !write("event: %s\ndata: %s\n\n", ev.Type, data) {
				return
			}
		case <-ping.C:
			if !write(": ping\n\n") {
				return
			}
		}
	}
}

func (s *Server) internal(w http.ResponseWriter, err error) {
	s.log.Error("internal error", "error", err)
	writeError(w, http.StatusInternalServerError, "internal", "Something went wrong on the server.")
}
