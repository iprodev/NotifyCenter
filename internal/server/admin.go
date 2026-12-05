package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/store"
)

func (s *Server) handleListApps(w http.ResponseWriter, r *http.Request) {
	apps, err := s.store.ListApps(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": apps})
}

func (s *Server) handleGetApp(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.GetApp(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, app)
}

func (s *Server) appError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "No app has this ID.")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "An app with this ID already exists.")
	default:
		s.internal(w, err)
	}
	return true
}

type appWithSecret struct {
	model.App
	SecretKey string `json:"secretKey"`
}

func (s *Server) handleCreateApp(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var in model.AppInput
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	if err := in.Normalize(true); writeValidation(w, err) {
		return
	}
	app, secret, err := s.store.CreateApp(r.Context(), in)
	if s.appError(w, err) {
		return
	}
	s.log.Info("app created", "app", app.ID)
	writeJSON(w, http.StatusCreated, appWithSecret{App: app, SecretKey: secret})
}

func (s *Server) handleUpdateApp(w http.ResponseWriter, r *http.Request) {
	existing, err := s.store.GetApp(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	in := model.AppInput{ID: existing.ID, Name: existing.Name, AllowedOrigins: existing.AllowedOrigins}
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	if in.ID != existing.ID {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "id", Message: "cannot be changed"}}})
		return
	}
	if err := in.Normalize(false); writeValidation(w, err) {
		return
	}
	app, err := s.store.UpdateApp(r.Context(), existing.ID, in)
	if s.appError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, app)
}

func (s *Server) handleDeleteApp(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.appError(w, s.store.DeleteApp(r.Context(), id)) {
		return
	}
	if err := s.analytics.DeleteApp(r.Context(), id); err != nil {
		s.log.Warn("delete app statistics", "app", id, "error", err)
	}
	s.hub.publish(id, "", streamEvent{Type: "changed"})
	s.log.Info("app deleted", "app", id)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRotateSecret(w http.ResponseWriter, r *http.Request) {
	app, secret, err := s.store.RotateSecret(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	s.log.Info("app secret key rotated", "app", app.ID)
	writeJSON(w, http.StatusOK, appWithSecret{App: app, SecretKey: secret})
}

func (s *Server) handleRotatePublicKey(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.RotatePublicKey(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	s.log.Info("app public key rotated", "app", app.ID)
	writeJSON(w, http.StatusOK, app)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	o, err := s.store.Overview(r.Context(), r.URL.Query().Get("app"), days)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

// --- admin sign-in ---

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   s.px.isHTTPS(r),
		SameSite: http.SameSiteStrictMode,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.px.clientIP(r)
	key := limitKey(ip)
	if left := s.guard.locked(key); left > 0 {
		retryAfter(w, left)
		writeError(w, http.StatusTooManyRequests, "locked", "Too many failed attempts. Try again later.")
		return
	}
	if ok, wait := s.loginLimit.allow(key); !ok {
		retryAfter(w, wait)
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Slow down.")
		return
	}
	if r.Header.Get("X-Requested-With") != "NotifyCenter" {
		writeError(w, http.StatusForbidden, "csrf", "Missing the X-Requested-With: NotifyCenter header.")
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	hash, err := s.store.GetMeta(r.Context(), metaPasswordKey)
	if err != nil {
		s.internal(w, err)
		return
	}
	if hash == "" || req.Password == "" || len(req.Password) > 256 || !CheckPassword(hash, req.Password) {
		locked := s.guard.fail(key)
		s.log.Warn("failed admin sign-in", "ip", ip, "locked", locked)
		time.Sleep(300 * time.Millisecond)
		writeError(w, http.StatusUnauthorized, "wrong_password", "The password is wrong.")
		return
	}
	s.guard.succeed(key)
	token, expires, err := s.store.CreateSession(r.Context(), s.cfg.SessionTTL, r.UserAgent())
	if err != nil {
		s.internal(w, err)
		return
	}
	s.setSessionCookie(w, r, token, expires)
	s.log.Info("admin signed in", "ip", ip)
	// Learn the public address for open links from the first sign-in that
	// uses one. Local and private addresses are skipped: links built from
	// them would not work for anyone else.
	if s.cfg.PublicURL == "" {
		if base := s.baseURL(r); publicAddress(base) {
			if u, _ := s.store.GetMeta(r.Context(), metaPublicURL); u == "" {
				_ = s.store.SetMeta(r.Context(), metaPublicURL, base)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "expiresAt": expires.UTC()})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = s.store.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: s.px.isHTTPS(r), SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": false})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	authenticated := false
	if c, err := r.Cookie(sessionCookie); err == nil {
		valid, err := s.store.SessionValid(r.Context(), c.Value)
		if err != nil {
			s.internal(w, err)
			return
		}
		authenticated = valid
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":   authenticated,
		"version":         s.version,
		"passwordManaged": s.cfg.AdminPassword != "",
	})
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	if !p.session {
		writeError(w, http.StatusForbidden, "forbidden", "Change the password from the admin panel.")
		return
	}
	if s.cfg.AdminPassword != "" {
		writeError(w, http.StatusConflict, "password_managed", "The password is set by NC_ADMIN_PASSWORD. Change it there and restart.")
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	hash, err := s.store.GetMeta(r.Context(), metaPasswordKey)
	if err != nil {
		s.internal(w, err)
		return
	}
	if !CheckPassword(hash, req.Current) {
		writeError(w, http.StatusUnauthorized, "wrong_password", "The current password is wrong.")
		return
	}
	if len(req.New) < 8 || len(req.New) > 256 {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "new", Message: "must be 8 to 256 characters"}}})
		return
	}
	if err := SetAdminPassword(r.Context(), s.store, req.New); err != nil {
		s.internal(w, err)
		return
	}
	token, expires, err := s.store.CreateSession(r.Context(), s.cfg.SessionTTL, r.UserAgent())
	if err != nil {
		s.internal(w, err)
		return
	}
	s.setSessionCookie(w, r, token, expires)
	s.log.Info("admin password changed")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRotateSigningSecret(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.RotateSigningSecret(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	s.log.Info("app signing secret rotated", "app", app.ID)
	writeJSON(w, http.StatusOK, app)
}

func (s *Server) handleListKeys(w http.ResponseWriter, r *http.Request) {
	if _, err := s.store.GetApp(r.Context(), r.PathValue("id")); s.appError(w, err) {
		return
	}
	keys, err := s.store.ListKeys(r.Context(), r.PathValue("id"))
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": keys})
}

func (s *Server) handleCreateKey(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var in model.KeyInput
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	if err := in.Normalize(); writeValidation(w, err) {
		return
	}
	key, token, err := s.store.CreateKey(r.Context(), r.PathValue("id"), in)
	if s.appError(w, err) {
		return
	}
	s.log.Info("key created", "app", key.App, "key", key.ID, "scopes", key.Scopes)
	writeJSON(w, http.StatusCreated, map[string]any{"key": key, "token": token})
}

func (s *Server) handleRevokeKey(w http.ResponseWriter, r *http.Request) {
	key, err := s.store.RevokeKey(r.Context(), r.PathValue("id"), r.PathValue("key"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "This app has no key with this ID.")
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	s.log.Info("key revoked", "app", key.App, "key", key.ID)
	writeJSON(w, http.StatusOK, key)
}
