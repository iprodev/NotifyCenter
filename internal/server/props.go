package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/iprodev/notifycenter/internal/analytics"
	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/store"
)

// personalized fills the {{property}} placeholders of n for user. The
// properties are only read when n has placeholders; without a user, or
// when reading fails, placeholders show their fallback.
func (s *Server) personalized(ctx context.Context, n model.Notification, user string) model.Notification {
	if !n.HasPlaceholders() {
		return n
	}
	props, err := s.analytics.Props(ctx, n.App, user)
	if err != nil {
		s.warnOnce("props", "user properties", "error", err)
	}
	return n.Personalized(props)
}

// candidateProps reads the user's properties when one of the candidates
// needs them.
func (s *Server) candidateProps(ctx context.Context, app, user string, cands []store.Candidate) map[string]string {
	for i := range cands {
		if cands[i].HasPlaceholders() {
			props, err := s.analytics.Props(ctx, app, user)
			if err != nil {
				s.warnOnce("props", "user properties", "error", err)
			}
			return props
		}
	}
	return nil
}

func (s *Server) setProps(w http.ResponseWriter, r *http.Request, app, user string, raw map[string]any) {
	set, remove, err := model.NormalizeProps(raw)
	if writeValidation(w, err) {
		return
	}
	props, err := s.analytics.SetProps(r.Context(), app, user, set, remove)
	if errors.Is(err, analytics.ErrTooManyProps) {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "props", Message: err.Error()}}})
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "props": props})
}

// handleIdentify lets a site or app tell about its user: a name, a plan.
// The user ID is proven like for the inbox.
func (s *Server) handleIdentify(w http.ResponseWriter, r *http.Request) {
	app := appFrom(r.Context())
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		User     string         `json:"user"`
		UserHash string         `json:"userHash"`
		Props    map[string]any `json:"props"`
	}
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
	if len(req.Props) == 0 {
		writeError(w, http.StatusBadRequest, "no_props", "Send at least one property in props.")
		return
	}
	s.setProps(w, r, app.ID, user, req.Props)
}

// handleUserProps returns what is known about one user.
func (s *Server) handleUserProps(w http.ResponseWriter, r *http.Request) {
	app, user, ok := s.userApp(w, r)
	if !ok {
		return
	}
	props, err := s.analytics.TypedProps(r.Context(), app, user)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "props": props})
}

// handleSetUserProps sets properties of one user from a server. The body
// is the properties themselves; null removes one.
func (s *Server) handleSetUserProps(w http.ResponseWriter, r *http.Request) {
	app, user, ok := s.userApp(w, r)
	if !ok {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		badJSON(w, jsonProblem(err))
		return
	}
	if len(raw) == 0 {
		writeError(w, http.StatusBadRequest, "no_props", "Send at least one property.")
		return
	}
	s.setProps(w, r, app, user, raw)
}
