package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/inbox"
	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/store"
)

// principal is who is calling the management API.
type principal struct {
	admin   bool     // may do everything: the admin token, the owner, a member with the admin role
	app     string   // set when calling with an app's secret key or a scoped key
	scopes  []string // nil for the app's own secret key, which may do everything
	keyID   string   // set for scoped keys
	session bool     // signed in through the admin panel
	role    string   // owner, admin, editor or viewer, for sessions
	member  string   // the member's ID; empty for the owner and for keys
	name    string   // who this is, for the activity log
}

// allows reports whether p may use scope.
func (p principal) allows(scope string) bool {
	return p.admin || p.scopes == nil || slices.Contains(p.scopes, scope)
}

// actor is how p is recorded in the activity log.
func (p principal) actor() string {
	switch {
	case p.member != "":
		return p.member
	case p.session:
		return model.RoleOwner
	}
	return "token"
}

type principalKey struct{}

func principalFrom(ctx context.Context) principal { return ctx.Value(principalKey{}).(principal) }

const sessionCookie = "nc_session"

// authenticate works out who sent r. ok is false when no credentials are
// valid.
func (s *Server) authenticate(r *http.Request) (principal, bool, error) {
	if auth := r.Header.Get("Authorization"); auth != "" {
		scheme, token, found := strings.Cut(auth, " ")
		if !found || !strings.EqualFold(scheme, "Bearer") {
			return principal{}, false, nil
		}
		token = strings.TrimSpace(token)
		if s.cfg.AdminToken != "" && ids.Equal(token, s.cfg.AdminToken) {
			return principal{admin: true, name: "admin token"}, true, nil
		}
		if strings.HasPrefix(token, "sk_") {
			app, err := s.store.AppBySecret(r.Context(), token)
			if err == nil {
				return principal{app: app.ID}, true, nil
			}
			if !errors.Is(err, store.ErrNotFound) {
				return principal{}, false, err
			}
			key, err := s.store.KeyByToken(r.Context(), token)
			if errors.Is(err, store.ErrNotFound) {
				return principal{}, false, nil
			}
			if err != nil {
				return principal{}, false, err
			}
			if !key.Active(s.store.Now()) {
				return principal{}, false, nil
			}
			s.touchKey(key.ID)
			return principal{app: key.App, scopes: key.Scopes, keyID: key.ID}, true, nil
		}
		return principal{}, false, nil
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return principal{}, false, nil
	}
	valid, member, err := s.store.SessionMember(r.Context(), c.Value)
	if err != nil || !valid {
		return principal{}, false, err
	}
	if member == "" {
		return principal{admin: true, session: true, role: model.RoleOwner, name: ownerUsername}, true, nil
	}
	m, err := s.store.GetMember(r.Context(), member)
	if errors.Is(err, store.ErrNotFound) || (err == nil && m.Disabled) {
		return principal{}, false, nil
	}
	if err != nil {
		return principal{}, false, err
	}
	return principal{admin: m.Role == model.RoleAdmin, session: true, role: m.Role, member: m.ID, name: m.Username}, true, nil
}

// touchKey records key use at most once a minute per key.
func (s *Server) touchKey(id string) {
	now := time.Now()
	s.keyTouchMu.Lock()
	last, ok := s.keyTouch[id]
	if ok && now.Sub(last) < time.Minute {
		s.keyTouchMu.Unlock()
		return
	}
	s.keyTouch[id] = now
	s.keyTouchMu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.store.TouchKey(ctx, id); err != nil {
			s.log.Warn("record key use", "error", err)
		}
	}()
}

// Who may use a route.
type access int

const (
	accessKeys  access = iota // app keys with the scope, the admin token, and panel users: viewers only to look
	accessLook                // like accessKeys, but changes nothing, so viewers may use it whatever its method
	accessPanel               // the admin token and anyone signed in to the panel, not app keys
	accessAdmin               // the admin token, the owner and members with the admin role
)

func (s *Server) guardManage(level access, scope string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := s.manageLimit.allow(limitKey(s.px.clientIP(r))); !ok {
			retryAfter(w, wait)
			writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Slow down.")
			return
		}
		p, ok, err := s.authenticate(r)
		if err != nil {
			s.internal(w, err)
			return
		}
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="NotifyCenter"`)
			writeError(w, http.StatusUnauthorized, "unauthorized", "Sign in, or send an app secret key as a Bearer token.")
			return
		}
		// A custom header cannot be sent cross-site without a CORS
		// preflight, which this API never grants, so it stops CSRF.
		reads := r.Method == http.MethodGet || r.Method == http.MethodHead
		if p.session && !reads && r.Header.Get("X-Requested-With") != "NotifyCenter" {
			writeError(w, http.StatusForbidden, "csrf", "Missing the X-Requested-With: NotifyCenter header.")
			return
		}
		panel := p.session || p.admin
		switch {
		case level == accessAdmin && !p.admin, level == accessPanel && !panel:
			msg := "App keys can only manage notifications. Use the admin panel or admin token."
			if p.session {
				msg = "Only an admin can do this."
			}
			writeError(w, http.StatusForbidden, "forbidden", msg)
			return
		case p.role == model.RoleViewer && !reads && level != accessLook:
			writeError(w, http.StatusForbidden, "read_only", "Your account can look but not change things. Ask an admin for the editor role.")
			return
		}
		if scope != "" && !p.allows(scope) {
			writeError(w, http.StatusForbidden, "forbidden", "This key does not have the "+scope+" scope.")
			return
		}
		ctx := context.WithValue(r.Context(), principalKey{}, p)
		if reads || !panel || level == accessLook {
			next(w, r.WithContext(ctx))
			return
		}
		// What panel users and the admin token change goes into the activity log.
		note := &auditNote{}
		r = r.WithContext(context.WithValue(ctx, auditKey{}, note))
		next(w, r)
		if sw, ok := w.(*statusWriter); ok && sw.status < 400 {
			s.audit(r, p, note)
		}
	})
}

// manage allows the admin, the app's secret key and scoped keys with scope.
func (s *Server) manage(scope string, next http.HandlerFunc) http.Handler {
	return s.guardManage(accessKeys, scope, next)
}

// look is manage for requests that change nothing though they are not GETs.
func (s *Server) look(scope string, next http.HandlerFunc) http.Handler {
	return s.guardManage(accessLook, scope, next)
}

// panel allows the admin token and anyone signed in to the panel.
func (s *Server) panel(next http.HandlerFunc) http.Handler {
	return s.guardManage(accessPanel, "", next)
}

// admin allows the admin token, the owner and members with the admin role.
func (s *Server) admin(next http.HandlerFunc) http.Handler {
	return s.guardManage(accessAdmin, "", next)
}

// loadOwned loads a notification the caller may access.
func (s *Server) loadOwned(w http.ResponseWriter, r *http.Request) (model.Notification, bool) {
	p := principalFrom(r.Context())
	n, err := s.store.GetNotification(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) || (err == nil && p.app != "" && n.App != p.app) {
		writeError(w, http.StatusNotFound, "not_found", "No notification has this ID.")
		return n, false
	}
	if err != nil {
		s.internal(w, err)
		return n, false
	}
	s.note(r, n.App, n.Title)
	return n, true
}

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	f := store.ListFilter{
		App:    q.Get("app"),
		Status: q.Get("status"),
		Query:  q.Get("q"),
		Limit:  limit,
		Cursor: q.Get("cursor"),
	}
	if p.app != "" {
		if f.App != "" && f.App != p.app {
			writeError(w, http.StatusForbidden, "forbidden", "This key belongs to another app.")
			return
		}
		f.App = p.app
	}
	list, next, err := s.store.ListNotifications(r.Context(), f)
	if writeValidation(w, err) {
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "nextCursor": next})
}

func (s *Server) handleGetNotification(w http.ResponseWriter, r *http.Request) {
	if n, ok := s.loadOwned(w, r); ok {
		writeJSON(w, http.StatusOK, n)
	}
}

func (s *Server) handleCreateNotification(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var in model.NotificationInput
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	if p.app != "" {
		if in.App != "" && in.App != p.app {
			writeError(w, http.StatusForbidden, "forbidden", "This key belongs to another app.")
			return
		}
		in.App = p.app
	}
	s.createNotification(w, r, in)
}

// createNotification validates and stores a new notification and answers
// the request.
func (s *Server) createNotification(w http.ResponseWriter, r *http.Request, in model.NotificationInput) {
	if err := in.Normalize(s.store.Now()); writeValidation(w, err) {
		return
	}
	if in.Target.Segment != "" {
		users, err := s.segmentAudience(r.Context(), in.App, in.Target.Segment)
		if writeValidation(w, err) {
			return
		} else if err != nil {
			s.internal(w, err)
			return
		}
		in.Target.Users = users
	}
	idem := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(idem) > 200 {
		writeError(w, http.StatusBadRequest, "invalid_idempotency_key", "Idempotency-Key must be at most 200 characters.")
		return
	}
	n, replayed, err := s.store.CreateNotification(r.Context(), in, idem)
	if writeValidation(w, err) {
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	if replayed {
		w.Header().Set("Idempotent-Replayed", "true")
		writeJSON(w, http.StatusOK, n)
		return
	}
	s.changed(n)
	s.note(r, n.App, n.Title)
	if nt := noteOf(r); nt != nil {
		nt.target = n.ID
	}
	w.Header().Set("Location", "/v1/notifications/"+n.ID)
	writeJSON(w, http.StatusCreated, n)
}

// handleUpdateNotification applies a partial update. Fields left out keep
// their value; translations, data and actions are replaced as a whole when
// present.
func (s *Server) handleUpdateNotification(w http.ResponseWriter, r *http.Request) {
	existing, ok := s.loadOwned(w, r)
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
	in := existing.ToInput()
	for _, field := range []string{"translations", "data", "actions", "variants"} {
		if _, ok := present[field]; ok {
			switch field {
			case "variants":
				in.Variants = nil
			case "translations":
				in.Translations = nil
			case "data":
				in.Data = nil
			case "actions":
				in.Actions = nil
			}
		}
	}
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	if in.App != existing.App {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "app", Message: "cannot be changed"}}})
		return
	}
	// A send to a segment keeps the users it was worked out for, unless
	// the patch names another segment.
	if in.Target.Segment != "" && in.Target.Segment == existing.Target.Segment && len(in.Target.Users) == 0 {
		in.KeepUsers = true
	}
	if err := in.Normalize(s.store.Now()); writeValidation(w, err) {
		return
	}
	if in.Target.Segment != "" && !in.KeepUsers {
		users, err := s.segmentAudience(r.Context(), in.App, in.Target.Segment)
		if writeValidation(w, err) {
			return
		} else if err != nil {
			s.internal(w, err)
			return
		}
		in.Target.Users = users
	}
	n, err := s.store.UpdateNotification(r.Context(), existing.ID, in)
	if err != nil {
		s.internal(w, err)
		return
	}
	s.changed(n)
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) handleDeleteNotification(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadOwned(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteNotification(r.Context(), n.ID); err != nil {
		s.internal(w, err)
		return
	}
	s.changed(n)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleArchive(archive bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		n, ok := s.loadOwned(w, r)
		if !ok {
			return
		}
		updated, err := s.store.SetArchived(r.Context(), n.ID, archive)
		if err != nil {
			s.internal(w, err)
			return
		}
		s.changed(updated)
		writeJSON(w, http.StatusOK, updated)
	}
}

// changed tells live clients of the notification's app to fetch again,
// and wakes the push worker.
func (s *Server) changed(n model.Notification) {
	s.hub.publish(n.App, "", streamEvent{Type: "changed", ID: n.ID})
	s.kickPush()
}

type broadcastInput struct {
	model.NotificationInput
	Apps    []string `json:"apps"`
	AllApps bool     `json:"allApps"`
}

// handleBroadcast creates the same notification in several apps.
func (s *Server) handleBroadcast(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var in broadcastInput
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	if in.App != "" {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "app", Message: "use apps or allApps here"}}})
		return
	}
	if in.Target.Segment != "" {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "target.segment", Message: "a segment belongs to one app; send to it with POST /v1/notifications"}}})
		return
	}
	apps, err := s.store.ListApps(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	var targets []string
	switch {
	case in.AllApps && len(in.Apps) > 0:
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "apps", Message: "send either apps or allApps, not both"}}})
		return
	case in.AllApps:
		for _, a := range apps {
			targets = append(targets, a.ID)
		}
	default:
		known := map[string]bool{}
		for _, a := range apps {
			known[a.ID] = true
		}
		seen := map[string]bool{}
		for _, id := range in.Apps {
			if !known[id] {
				writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "apps", Message: fmt.Sprintf("app %q does not exist", id)}}})
				return
			}
			if !seen[id] {
				seen[id] = true
				targets = append(targets, id)
			}
		}
	}
	if len(targets) == 0 {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "apps", Message: "choose at least one app, or send allApps: true"}}})
		return
	}
	now := s.store.Now()
	// Validate once, so an invalid body fails before anything is created.
	check := in.NotificationInput
	check.App = targets[0]
	if err := check.Normalize(now); writeValidation(w, err) {
		return
	}
	idem := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(idem) > 180 {
		writeError(w, http.StatusBadRequest, "invalid_idempotency_key", "Idempotency-Key must be at most 180 characters here.")
		return
	}
	created := make([]model.Notification, 0, len(targets))
	for _, app := range targets {
		one := in.NotificationInput
		one.App = app
		one.Translations = check.Translations
		one.Actions = slices.Clone(check.Actions)
		one.Data = check.Data
		one.Target = check.Target
		if err := one.Normalize(now); writeValidation(w, err) {
			return
		}
		key := ""
		if idem != "" {
			key = idem + ":" + app
		}
		n, replayed, err := s.store.CreateNotification(r.Context(), one, key)
		if err != nil {
			s.internal(w, err)
			return
		}
		if !replayed {
			s.changed(n)
		}
		created = append(created, n)
	}
	s.noteTarget(r, strings.Join(targets, ", "), check.Title)
	writeJSON(w, http.StatusCreated, map[string]any{"notifications": created})
}

// handlePreview renders an unsaved notification the way a client in the
// given locale would receive it.
func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var in model.NotificationInput
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	switch {
	case p.app != "":
		in.App = p.app
	case in.App == "":
		in.App = "preview"
	}
	now := s.store.Now()
	if in.StartsAt == nil || in.StartsAt.After(now) {
		in.StartsAt = &now
	}
	in.EndsAt = nil
	in.TTL = 0
	if strings.TrimSpace(in.Title) == "" {
		in.Title = "…"
	}
	if err := in.Normalize(now); writeValidation(w, err) {
		return
	}
	n := model.Notification{
		ID: "preview", App: in.App, Display: in.Display, Level: in.Level, Title: in.Title, Body: in.Body,
		Format: in.Format, Translations: in.Translations, ImageURL: in.ImageURL, URL: in.URL, Actions: in.Actions,
		Data: in.Data, Priority: in.Priority, Dismissible: *in.Dismissible, Inbox: *in.Inbox,
		Appearance: in.Appearance, Target: in.Target, StartsAt: now.Add(-time.Minute), Variants: in.Variants,
	}
	// ?variant=1 shows the first variant of an A/B test, and so on.
	if v, err := strconv.Atoi(r.URL.Query().Get("variant")); err == nil {
		n = n.WithVariant(v)
	}
	// ?user=42 fills the placeholders with that user's properties;
	// without it they show their fallbacks.
	if user := r.URL.Query().Get("user"); user != "" && in.App != "preview" {
		n = s.personalized(r.Context(), n, user)
	} else {
		n = n.Personalized(nil)
	}
	var defaults model.AppAppearance
	if app, err := s.store.GetApp(r.Context(), in.App); err == nil {
		defaults = app.Appearance
	}
	item := inbox.ToItem(n, model.UserState{}, r.URL.Query().Get("locale"), defaults)
	writeJSON(w, http.StatusOK, item)
}
