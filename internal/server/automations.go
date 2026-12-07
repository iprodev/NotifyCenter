package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/iprodev/notifycenter/internal/analytics"
	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/store"
)

// automationState keeps the enabled automations in memory, so checking a
// page view or event against them costs nothing.
type automationState struct {
	mu           sync.RWMutex
	byApp        map[string][]model.Automation
	kick         chan struct{}
	lastInactive time.Time
}

func (s *Server) reloadAutomations(ctx context.Context) {
	list, err := s.store.ListAutomations(ctx, "", true)
	if err != nil {
		s.log.Warn("load automations", "error", err)
		return
	}
	by := map[string][]model.Automation{}
	for _, a := range list {
		by[a.App] = append(by[a.App], a)
	}
	s.auto.mu.Lock()
	s.auto.byApp = by
	s.auto.mu.Unlock()
}

func (s *Server) kickAutomations() {
	select {
	case s.auto.kick <- struct{}{}:
	default:
	}
}

// automationHits starts the automations that a known user's page views and
// events trigger.
func (s *Server) automationHits(ctx context.Context, app, user string, inputs []analytics.Input) {
	s.auto.mu.RLock()
	list := s.auto.byApp[app]
	s.auto.mu.RUnlock()
	if len(list) == 0 || user == "" {
		return
	}
	now := s.store.Now()
	soon := false
	for _, a := range list {
		for _, in := range inputs {
			name := in.Name
			if in.Kind == analytics.KindPageview {
				name = analytics.PagePath(in.URL)
			}
			if !a.Trigger.Matches(in.Kind, name) {
				continue
			}
			due := now.Add(time.Duration(a.DelayMinutes) * time.Minute)
			if err := s.store.QueueAutomation(ctx, a.ID, user, now, due); err != nil {
				s.log.Warn("queue automation", "automation", a.ID, "error", err)
			}
			soon = soon || a.DelayMinutes == 0
			break
		}
	}
	if soon {
		s.kickAutomations()
	}
}

// runAutomations sends what is due, and finds users who lapsed, until ctx
// ends.
func (s *Server) runAutomations(ctx context.Context) {
	s.reloadAutomations(ctx)
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.auto.kick:
			// Let the batch of hits that triggered it reach the statistics.
			if !sleepCtx(ctx, 1500*time.Millisecond) {
				return
			}
		}
		s.automationsOnce(ctx)
	}
}

func (s *Server) automationsOnce(ctx context.Context) {
	if now := s.store.Now(); now.Sub(s.auto.lastInactive) >= 10*time.Minute {
		s.auto.lastInactive = now
		s.queueLapsed(ctx)
	}
	for {
		n, err := s.sendDueAutomations(ctx)
		if err != nil {
			if ctx.Err() == nil {
				s.log.Warn("automations", "error", err)
			}
			return
		}
		if n < 500 {
			return
		}
	}
}

// queueLapsed queues sends of "inactive" automations for users who crossed
// the line in the last week and have not had it since they were last seen.
func (s *Server) queueLapsed(ctx context.Context) {
	s.auto.mu.RLock()
	var list []model.Automation
	for _, as := range s.auto.byApp {
		for _, a := range as {
			if a.Trigger.Type == model.TriggerInactive {
				list = append(list, a)
			}
		}
	}
	s.auto.mu.RUnlock()
	now := s.store.Now()
	for _, a := range list {
		to := now.AddDate(0, 0, -a.Trigger.Days)
		lapsed, err := s.analytics.LapsedUsers(ctx, a.App, to.AddDate(0, 0, -7), to, 5000)
		if err != nil {
			s.log.Warn("lapsed users", "automation", a.ID, "error", err)
			continue
		}
		users := make([]string, len(lapsed))
		for i, u := range lapsed {
			users[i] = u.User
		}
		last, err := s.store.LastAutomationSends(ctx, a.ID, users)
		if err != nil {
			s.log.Warn("automation sends", "automation", a.ID, "error", err)
			continue
		}
		for _, u := range lapsed {
			if at, ok := last[u.User]; ok && !at.Before(u.LastSeen) {
				continue // already sent since they were last here
			}
			due := now.Add(time.Duration(a.DelayMinutes) * time.Minute)
			if err := s.store.QueueAutomation(ctx, a.ID, u.User, now, due); err != nil {
				s.log.Warn("queue automation", "automation", a.ID, "error", err)
			}
		}
	}
}

// sendDueAutomations sends one batch of due jobs: one notification per
// automation, to the users that still qualify.
func (s *Server) sendDueAutomations(ctx context.Context) (int, error) {
	jobs, err := s.store.DueAutomationJobs(ctx, 500)
	if err != nil || len(jobs) == 0 {
		return 0, err
	}
	byAuto := map[string][]store.AutomationJob{}
	var order []string
	for _, j := range jobs {
		if _, ok := byAuto[j.Automation]; !ok {
			order = append(order, j.Automation)
		}
		byAuto[j.Automation] = append(byAuto[j.Automation], j)
	}
	now := s.store.Now()
	for _, id := range order {
		group := byAuto[id]
		handled := make([]string, len(group))
		for i, j := range group {
			handled[i] = j.User
		}
		a, err := s.store.GetAutomation(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return 0, err
		}
		if !a.Enabled {
			if err := s.store.FinishAutomationJobs(ctx, id, handled, nil); err != nil {
				return 0, err
			}
			continue
		}
		last, err := s.store.LastAutomationSends(ctx, id, handled)
		if err != nil {
			return 0, err
		}
		var send []string
		for _, j := range group {
			if at, ok := last[j.User]; ok && a.CooldownDays > 0 && now.Sub(at) < time.Duration(a.CooldownDays)*24*time.Hour {
				continue
			}
			if a.Unless != "" {
				did, err := s.analytics.DidSince(ctx, a.App, j.User, a.Unless, j.TriggerAt)
				if err != nil {
					return 0, err
				}
				if did {
					continue
				}
			}
			send = append(send, j.User)
		}
		// The app's daily cap: users who already got that many automatic
		// notifications in the last 24 hours are skipped.
		if len(send) > 0 {
			app, err := s.store.GetApp(ctx, a.App)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return 0, err
			}
			if max := app.Delivery.MaxPerDay; max > 0 {
				got, err := s.store.AutomatedSince(ctx, a.App, send, now.Add(-24*time.Hour))
				if err != nil {
					return 0, err
				}
				send = slices.DeleteFunc(send, func(u string) bool { return got[u] >= max })
			}
		}
		if len(send) > 0 {
			in := a.Notification
			in.App, in.Target, in.Automation = a.App, model.Target{Users: send}, a.ID
			in.StartsAt, in.EndsAt, in.Draft = nil, nil, false
			if err := in.Normalize(now); err != nil {
				s.log.Warn("automation notification is not valid", "automation", id, "error", err)
				send = nil
			} else {
				n, _, err := s.store.CreateNotification(ctx, in, "")
				if err != nil {
					return 0, err
				}
				s.changed(n)
				s.log.Info("automation sent", "automation", id, "users", len(send), "notification", n.ID)
			}
		}
		if err := s.store.FinishAutomationJobs(ctx, id, handled, send); err != nil {
			return 0, err
		}
	}
	return len(jobs), nil
}

// ---------------------------------------------------------------------------
// API

func (s *Server) loadAutomation(w http.ResponseWriter, r *http.Request) (model.Automation, bool) {
	a, err := s.store.GetAutomation(r.Context(), r.PathValue("id"))
	p := principalFrom(r.Context())
	if errors.Is(err, store.ErrNotFound) || (err == nil && p.app != "" && a.App != p.app) {
		writeError(w, http.StatusNotFound, "not_found", "No automation has this ID.")
		return a, false
	} else if err != nil {
		s.internal(w, err)
		return a, false
	}
	return a, true
}

func (s *Server) handleListAutomations(w http.ResponseWriter, r *http.Request) {
	app, ok := s.ownedApp(w, r, r.URL.Query().Get("app"))
	if !ok {
		return
	}
	list, err := s.store.ListAutomations(r.Context(), app, false)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) handleCreateAutomation(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var in model.AutomationInput
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	app, ok := s.ownedApp(w, r, in.App)
	if !ok {
		return
	}
	in.App = app
	if err := in.Normalize(s.store.Now()); writeValidation(w, err) {
		return
	}
	a, err := s.store.CreateAutomation(r.Context(), in)
	if writeValidation(w, err) {
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	s.reloadAutomations(r.Context())
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) handleGetAutomation(w http.ResponseWriter, r *http.Request) {
	if a, ok := s.loadAutomation(w, r); ok {
		writeJSON(w, http.StatusOK, a)
	}
}

func (s *Server) handleUpdateAutomation(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAutomation(w, r)
	if !ok {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	enabled, cooldown := a.Enabled, a.CooldownDays
	in := model.AutomationInput{App: a.App, Name: a.Name, Enabled: &enabled, Trigger: a.Trigger, DelayMinutes: a.DelayMinutes,
		Unless: a.Unless, CooldownDays: &cooldown, Notification: a.Notification}
	if err := decodeStrict(body, &in); err != nil {
		badJSON(w, err)
		return
	}
	if in.App != a.App {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "app", Message: "cannot be changed"}}})
		return
	}
	if err := in.Normalize(s.store.Now()); writeValidation(w, err) {
		return
	}
	updated, err := s.store.UpdateAutomation(r.Context(), a.ID, in)
	if err != nil {
		s.internal(w, err)
		return
	}
	s.reloadAutomations(r.Context())
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteAutomation(w http.ResponseWriter, r *http.Request) {
	a, ok := s.loadAutomation(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteAutomation(r.Context(), a.ID); err != nil {
		s.internal(w, err)
		return
	}
	s.reloadAutomations(r.Context())
	w.WriteHeader(http.StatusNoContent)
}
