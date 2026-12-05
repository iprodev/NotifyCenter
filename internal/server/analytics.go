package server

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/iprodev/notifycenter/internal/analytics"
	"github.com/iprodev/notifycenter/internal/model"
)

// MaxCollectEvents caps the page views and events of one request.
const MaxCollectEvents = 50

var eventNameRe = regexp.MustCompile(`^[\p{L}\p{N}_.:\- ]{1,80}$`)

type collectEvent struct {
	Type     string          `json:"type"`
	Name     string          `json:"name"`
	URL      string          `json:"url"`
	Path     string          `json:"path"`
	Referrer string          `json:"referrer"`
	Props    json.RawMessage `json:"props"`
	Value    *float64        `json:"value"`
}

type collectRequest struct {
	User     string `json:"user"`
	UserHash string `json:"userHash"`
	// Anonymous counts signed-out visitors by their device ID instead of a
	// daily hash. Sites set it only when visitors agreed to it.
	Anonymous bool           `json:"anonymous"`
	Events    []collectEvent `json:"events"`
}

// handleCollect takes page views and events from websites and apps.
func (s *Server) handleCollect(w http.ResponseWriter, r *http.Request) {
	app := appFrom(r.Context())
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req collectRequest
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	if len(req.Events) == 0 || len(req.Events) > MaxCollectEvents {
		writeError(w, http.StatusBadRequest, "invalid_events", "Send 1 to 50 events.")
		return
	}
	inputs := make([]analytics.Input, 0, len(req.Events))
	for i, ev := range req.Events {
		in, err := collectInput(ev)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_event", "events["+strconv.Itoa(i)+"]: "+err.Error())
			return
		}
		inputs = append(inputs, in)
	}
	if !app.Analytics.Enabled {
		writeJSON(w, http.StatusAccepted, map[string]any{"accepted": 0, "reason": "statistics are off for this app"})
		return
	}
	agent := analytics.ParseAgent(r.UserAgent())
	if agent.Bot {
		writeJSON(w, http.StatusAccepted, map[string]any{"accepted": 0, "reason": "bot"})
		return
	}
	visitor, user, err := s.collectVisitor(r, app, req)
	if err != nil {
		s.internal(w, err)
		return
	}
	country := ""
	if s.px.viaProxy(r) {
		if c := strings.ToUpper(strings.TrimSpace(r.Header.Get("CF-IPCountry"))); len(c) == 2 && c != "XX" && c != "T1" {
			country = c
		}
	}
	for _, in := range inputs {
		in.App, in.Visitor, in.User, in.Agent, in.Country = app.ID, visitor, user, agent, country
		s.collector.Add(in)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"accepted": len(inputs)})
}

// collectVisitor decides who is counted. Signed-in users (with a valid
// userHash when the app requires one) are counted by their ID and can be
// segmented; others by a daily hash, unless the site says the visitor
// agreed to be counted by device ID.
func (s *Server) collectVisitor(r *http.Request, app model.App, req collectRequest) (visitor, user string, err error) {
	id := strings.TrimSpace(req.User)
	if id != "" && model.ValidUserID(id) {
		anon := strings.HasPrefix(id, AnonymousPrefix)
		if !anon {
			if req.UserHash == "" {
				req.UserHash = hashFromRequest(r)
			}
			if _, err := userAccess(app, id, req.UserHash); err == nil {
				return "u:" + id, id, nil
			}
		} else if req.Anonymous {
			return "u:" + id, id, nil
		}
	}
	v, err := s.collector.AnonymousVisitor(r.Context(), app.ID, s.px.clientIP(r), r.UserAgent())
	return v, "", err
}

func collectInput(ev collectEvent) (analytics.Input, error) {
	in := analytics.Input{Kind: strings.ToLower(strings.TrimSpace(ev.Type)), Referrer: ev.Referrer}
	switch in.Kind {
	case analytics.KindPageview:
		switch {
		case ev.Path != "":
			if !strings.HasPrefix(ev.Path, "/") || len(ev.Path) > 2048 {
				return in, errors.New("path must start with /")
			}
			in.URL = "app://app" + ev.Path
		case ev.URL != "" && len(ev.URL) <= 4096:
			in.URL = ev.URL
		default:
			return in, errors.New("a pageview needs url or path")
		}
	case analytics.KindEvent:
		in.Name = strings.TrimSpace(ev.Name)
		if !eventNameRe.MatchString(in.Name) {
			return in, errors.New("an event needs a name of up to 80 letters, digits, spaces and _ . : -")
		}
		in.URL = ev.URL
	default:
		return in, errors.New(`type must be "pageview" or "event"`)
	}
	if len(ev.Referrer) > 4096 {
		in.Referrer = ""
	}
	if len(ev.Props) > 0 && string(ev.Props) != "null" {
		var obj map[string]any
		if len(ev.Props) > 2048 || json.Unmarshal(ev.Props, &obj) != nil {
			return in, errors.New("props must be a JSON object of up to 2 KB")
		}
		in.Props = ev.Props
	}
	if ev.Value != nil {
		if math.IsNaN(*ev.Value) || math.IsInf(*ev.Value, 0) || math.Abs(*ev.Value) > 1e12 {
			return in, errors.New("value must be a number")
		}
		in.Value = ev.Value
	}
	return in, nil
}

// handleAnalytics returns the statistics of an app for a period.
func (s *Server) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	q := r.URL.Query()
	app := q.Get("app")
	if p.app != "" {
		app = p.app
	}
	if app == "" {
		writeError(w, http.StatusBadRequest, "missing_app", "Choose an app with ?app=.")
		return
	}
	if _, err := s.store.GetApp(r.Context(), app); s.appError(w, err) {
		return
	}
	now := s.analytics.Now().UTC()
	to, from := now, now
	if d := q.Get("days"); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < 1 || n > 400 {
			writeError(w, http.StatusBadRequest, "invalid_days", "days must be 1 to 400.")
			return
		}
		from = now.AddDate(0, 0, -(n - 1))
	}
	if v := q.Get("from"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_from", "from must be a date like 2026-12-01.")
			return
		}
		from = t
	}
	if v := q.Get("to"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_to", "to must be a date like 2026-12-31.")
			return
		}
		to = t
	}
	if to.Before(from) || to.Sub(from) > 400*24*time.Hour {
		writeError(w, http.StatusBadRequest, "invalid_period", "The period must run forward and be at most 400 days.")
		return
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	rep, err := s.analytics.Report(r.Context(), app, from, to, limit)
	if err != nil {
		s.internal(w, err)
		return
	}
	rep.Current = s.collector.Current(app)
	writeJSON(w, http.StatusOK, rep)
}

// handleDeleteUserAnalytics removes a user's page views, events and
// profile, for example when the account is deleted.
func (s *Server) handleDeleteUserAnalytics(w http.ResponseWriter, r *http.Request) {
	app, user, ok := s.userApp(w, r)
	if !ok {
		return
	}
	n, err := s.analytics.DeleteUser(r.Context(), app, user)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": n})
}
