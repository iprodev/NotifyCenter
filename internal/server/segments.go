package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/store"
)

func segmentError(msg string) error {
	return &model.ValidationError{Fields: []model.FieldError{{Field: "target.segment", Message: msg}}}
}

// segmentAudience works out the users of a segment of app, for a send.
func (s *Server) segmentAudience(ctx context.Context, app, id string) ([]string, error) {
	g, err := s.store.GetSegment(ctx, id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && g.App != app) {
		return nil, segmentError("no segment of this app has this ID")
	} else if err != nil {
		return nil, err
	}
	users, total, err := s.analytics.SegmentUsers(ctx, app, g.Rules, model.MaxSegmentUsers)
	if err != nil {
		return nil, err
	}
	if total == 0 {
		return nil, segmentError("the segment has no users right now")
	}
	if total > model.MaxSegmentUsers {
		return nil, segmentError(fmt.Sprintf("the segment has %d users; one notification reaches at most %d", total, model.MaxSegmentUsers))
	}
	return users, nil
}

// ownedApp returns the app a request may work with: the key's own app, or
// the one named with the admin token.
func (s *Server) ownedApp(w http.ResponseWriter, r *http.Request, named string) (string, bool) {
	p := principalFrom(r.Context())
	if p.app != "" {
		return p.app, true
	}
	if named == "" {
		writeError(w, http.StatusBadRequest, "missing_app", "Name the app with the admin token.")
		return "", false
	}
	if _, err := s.store.GetApp(r.Context(), named); s.appError(w, err) {
		return "", false
	}
	return named, true
}

func (s *Server) loadSegment(w http.ResponseWriter, r *http.Request) (model.Segment, bool) {
	g, err := s.store.GetSegment(r.Context(), r.PathValue("id"))
	p := principalFrom(r.Context())
	if errors.Is(err, store.ErrNotFound) || (err == nil && p.app != "" && g.App != p.app) {
		writeError(w, http.StatusNotFound, "not_found", "No segment has this ID.")
		return g, false
	} else if err != nil {
		s.internal(w, err)
		return g, false
	}
	s.note(r, g.App, g.Name)
	return g, true
}

func (s *Server) countSegment(ctx context.Context, g *model.Segment, sample int) ([]string, error) {
	users, total, err := s.analytics.SegmentUsers(ctx, g.App, g.Rules, sample)
	if err != nil {
		return nil, err
	}
	g.Users = &total
	if users == nil {
		users = []string{}
	}
	return users, nil
}

func (s *Server) handleListSegments(w http.ResponseWriter, r *http.Request) {
	app, ok := s.ownedApp(w, r, r.URL.Query().Get("app"))
	if !ok {
		return
	}
	list, err := s.store.ListSegments(r.Context(), app)
	if err != nil {
		s.internal(w, err)
		return
	}
	if r.URL.Query().Get("count") != "" {
		for i := range list {
			if _, err := s.countSegment(r.Context(), &list[i], 0); err != nil {
				s.internal(w, err)
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleCreateSegment(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var in model.SegmentInput
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	app, ok := s.ownedApp(w, r, in.App)
	if !ok {
		return
	}
	in.App = app
	if err := in.Normalize(); writeValidation(w, err) {
		return
	}
	g, err := s.store.CreateSegment(r.Context(), in)
	if writeValidation(w, err) {
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	if _, err := s.countSegment(r.Context(), &g, 0); err != nil {
		s.internal(w, err)
		return
	}
	s.note(r, g.App, g.Name)
	writeJSON(w, http.StatusCreated, g)
}

func (s *Server) handleGetSegment(w http.ResponseWriter, r *http.Request) {
	g, ok := s.loadSegment(w, r)
	if !ok {
		return
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("users"))
	users, err := s.countSegment(r.Context(), &g, min(max(n, 0), 1000))
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"segment": g, "users": users})
}

func (s *Server) handleUpdateSegment(w http.ResponseWriter, r *http.Request) {
	g, ok := s.loadSegment(w, r)
	if !ok {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	in := model.SegmentInput{App: g.App, Name: g.Name, Rules: g.Rules}
	if sent(body, "rules") {
		in.Rules = model.SegmentRules{} // replaced as a whole
	}
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	if in.App != g.App {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "app", Message: "cannot be changed"}}})
		return
	}
	if err := in.Normalize(); writeValidation(w, err) {
		return
	}
	g, err := s.store.UpdateSegment(r.Context(), g.ID, in)
	if err != nil {
		s.internal(w, err)
		return
	}
	if _, err := s.countSegment(r.Context(), &g, 0); err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) handleDeleteSegment(w http.ResponseWriter, r *http.Request) {
	g, ok := s.loadSegment(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteSegment(r.Context(), g.ID); err != nil {
		s.internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handlePreviewSegment counts the users of unsaved rules.
func (s *Server) handlePreviewSegment(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var in model.SegmentInput
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	app, ok := s.ownedApp(w, r, in.App)
	if !ok {
		return
	}
	in.App = app
	if in.Name == "" {
		in.Name = "preview"
	}
	if err := in.Normalize(); writeValidation(w, err) {
		return
	}
	users, total, err := s.analytics.SegmentUsers(r.Context(), app, in.Rules, 20)
	if err != nil {
		s.internal(w, err)
		return
	}
	if users == nil {
		users = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": total, "sample": users})
}
