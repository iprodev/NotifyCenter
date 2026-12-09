package server

import (
	"context"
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
	visitor, user, credit, err := s.collectVisitor(r, app, req)
	if err != nil {
		s.internal(w, err)
		return
	}
	notification, arm := "", 0
	for _, in := range inputs {
		if in.Kind == analytics.KindEvent && credit != "" {
			if notification, arm, err = s.creditedTo(r.Context(), app, credit); err != nil {
				s.internal(w, err)
				return
			}
			break
		}
	}
	country := ""
	if s.px.viaProxy(r) {
		if c := strings.ToUpper(strings.TrimSpace(r.Header.Get("CF-IPCountry"))); len(c) == 2 && c != "XX" && c != "T1" {
			country = c
		}
	}
	for _, in := range inputs {
		in.App, in.Visitor, in.User, in.Agent, in.Country = app.ID, visitor, user, agent, country
		if in.Kind == analytics.KindEvent {
			in.Notification, in.Arm = notification, arm
		}
		s.collector.Add(in)
	}
	s.automationHits(r.Context(), app.ID, user, inputs)
	writeJSON(w, http.StatusAccepted, map[string]any{"accepted": len(inputs)})
}

// collectVisitor decides who is counted. Signed-in users (with a valid
// userHash when the app requires one) are counted by their ID and can be
// segmented; others by a daily hash, unless the site says the visitor
// agreed to be counted by device ID. credit is the ID whose notification
// clicks events are credited to: it is used for that lookup only and not
// kept for anonymous visitors.
func (s *Server) collectVisitor(r *http.Request, app model.App, req collectRequest) (visitor, user, credit string, err error) {
	id := strings.TrimSpace(req.User)
	if id != "" && model.ValidUserID(id) {
		if strings.HasPrefix(id, AnonymousPrefix) {
			credit = id
			if req.Anonymous {
				return "u:" + id, id, credit, nil
			}
		} else {
			if req.UserHash == "" {
				req.UserHash = hashFromRequest(r)
			}
			if _, err := userAccess(app, id, req.UserHash); err == nil {
				return "u:" + id, id, id, nil
			}
		}
	}
	v, err := s.collector.AnonymousVisitor(r.Context(), app.ID, s.px.clientIP(r), r.UserAgent())
	return v, "", credit, err
}

// creditedTo returns the notification of app that user clicked last within
// the app's attribution window, or "", and which content of its A/B test
// the user had (see store.LastClick).
func (s *Server) creditedTo(ctx context.Context, app model.App, user string) (string, int, error) {
	hours := app.Analytics.AttributionHours
	if hours <= 0 {
		hours = model.DefaultAttributionHours
	}
	return s.store.LastClick(ctx, app.ID, user, s.store.Now().Add(-time.Duration(hours)*time.Hour))
}

type trackRequest struct {
	App    string          `json:"app"`
	User   string          `json:"user"`
	Name   string          `json:"name"`
	Props  json.RawMessage `json:"props"`
	Value  *float64        `json:"value"`
	Events []collectEvent  `json:"events"`
}

// handleTrack records events from your server, such as a confirmed
// purchase. They belong to a user and are credited to the notification
// the user clicked last, like events from the SDK.
func (s *Server) handleTrack(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req trackRequest
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	appID := p.app
	if appID == "" {
		appID = req.App
	}
	if appID == "" {
		writeError(w, http.StatusBadRequest, "missing_app", "Send app with the admin token.")
		return
	}
	app, err := s.store.GetApp(r.Context(), appID)
	if s.appError(w, err) {
		return
	}
	user := strings.TrimSpace(req.User)
	if !model.ValidUserID(user) {
		writeError(w, http.StatusBadRequest, "invalid_user", "user is required and must not contain commas.")
		return
	}
	events := req.Events
	if req.Name != "" {
		events = append(events, collectEvent{Name: req.Name, Props: req.Props, Value: req.Value})
	}
	if len(events) == 0 || len(events) > MaxCollectEvents {
		writeError(w, http.StatusBadRequest, "invalid_events", "Send name, or 1 to 50 events.")
		return
	}
	inputs := make([]analytics.Input, 0, len(events))
	for i, ev := range events {
		if ev.Type == "" {
			ev.Type = analytics.KindEvent
		}
		if ev.Type != analytics.KindEvent {
			writeError(w, http.StatusBadRequest, "invalid_event", "events["+strconv.Itoa(i)+"]: only events can be sent from a server")
			return
		}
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
	notification, arm, err := s.creditedTo(r.Context(), app, user)
	if err != nil {
		s.internal(w, err)
		return
	}
	for _, in := range inputs {
		in.App, in.Visitor, in.User, in.Notification, in.Arm, in.NoSession = app.ID, "u:"+user, user, notification, arm, true
		s.collector.Add(in)
	}
	s.automationHits(r.Context(), app.ID, user, inputs)
	writeJSON(w, http.StatusAccepted, map[string]any{"accepted": len(inputs), "notification": notification})
}

// handleConversions lists the events credited to a notification.
func (s *Server) handleConversions(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadOwned(w, r)
	if !ok {
		return
	}
	app, err := s.store.GetApp(r.Context(), n.App)
	if s.appError(w, err) {
		return
	}
	list, err := s.analytics.Conversions(r.Context(), n.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	var total analytics.Conversion
	for _, c := range list {
		total.Count += c.Count
		total.Amount += c.Amount
	}
	clicked := 0
	if n.Stats != nil {
		clicked = n.Stats.Clicked
	}
	rate := 0.0
	if clicked > 0 {
		rate = float64(total.Count) / float64(clicked)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"notification": n.ID, "enabled": app.Analytics.Enabled, "attributionHours": app.Analytics.AttributionHours,
		"clicked": clicked, "conversions": total.Count, "amount": total.Amount, "rate": rate, "events": list,
	})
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
	from, to, ok := s.period(w, r, 1)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	rep, err := s.analytics.Report(r.Context(), app, from, to, limit)
	if err != nil {
		s.internal(w, err)
		return
	}
	rep.Current = s.collector.Current(app)
	if conv := rep.Lists["conversion"]; len(conv) > 0 {
		rep.Titles = map[string]string{}
		for _, row := range conv {
			if n, err := s.store.GetNotification(r.Context(), row.Value); err == nil {
				rep.Titles[row.Value] = n.Title
			}
		}
	}
	writeJSON(w, http.StatusOK, rep)
}

// period reads the days a report covers from ?days= (so many days ending
// today), or ?from= and ?to=. Without them it is the last def days.
func (s *Server) period(w http.ResponseWriter, r *http.Request, def int) (from, to time.Time, ok bool) {
	q := r.URL.Query()
	now := s.analytics.Now().UTC()
	to, from = now, now.AddDate(0, 0, -(def-1))
	if d := q.Get("days"); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < 1 || n > 400 {
			writeError(w, http.StatusBadRequest, "invalid_days", "days must be 1 to 400.")
			return from, to, false
		}
		from = now.AddDate(0, 0, -(n - 1))
	}
	if v := q.Get("from"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_from", "from must be a date like 2026-12-01.")
			return from, to, false
		}
		from = t
	}
	if v := q.Get("to"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_to", "to must be a date like 2026-12-31.")
			return from, to, false
		}
		to = t
	}
	if to.Before(from) || to.Sub(from) > 400*24*time.Hour {
		writeError(w, http.StatusBadRequest, "invalid_period", "The period must run forward and be at most 400 days.")
		return from, to, false
	}
	return from, to, true
}

// handleDeleteUserAnalytics removes a user's page views, events and
// profile, for example when the account is deleted.
func (s *Server) handleDeleteUserAnalytics(w http.ResponseWriter, r *http.Request) {
	app, user, ok := s.userApp(w, r)
	if !ok {
		return
	}
	// What came in during the last second is still waiting to be written;
	// write it first so it is removed too, not added back afterwards.
	s.collector.Forget(app, "u:"+user)
	if err := s.collector.Flush(r.Context()); err != nil {
		s.internal(w, err)
		return
	}
	n, err := s.analytics.DeleteUser(r.Context(), app, user)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": n})
}
