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
	if !principalFrom(r.Context()).admin {
		for i := range apps {
			apps[i].SigningSecret = ""
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": apps})
}

func (s *Server) handleGetApp(w http.ResponseWriter, r *http.Request) {
	app, err := s.store.GetApp(r.Context(), r.PathValue("id"))
	if s.appError(w, err) {
		return
	}
	if !principalFrom(r.Context()).admin {
		app.SigningSecret = ""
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
	s.note(r, app.ID, app.Name)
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
	if in.Delivery != nil && in.Delivery.OwnerDevices == "" {
		in.Delivery.OwnerDevices = existing.Delivery.OwnerDevices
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
