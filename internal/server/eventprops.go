package server

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/iprodev/notifycenter/internal/analytics"
	"github.com/iprodev/notifycenter/internal/model"
)

// eventQuery reads which events a breakdown is about: the event of the
// path or of ?event=, ?match=prefix, ?by= and any number of
// ?where=key:value. It reports false after writing an error.
func eventQuery(w http.ResponseWriter, r *http.Request, event string) (f model.EventFilter, by string, ok bool) {
	q := r.URL.Query()
	f.Event = strings.TrimSpace(event)
	if !model.EventNameRe.MatchString(f.Event) {
		writeError(w, http.StatusBadRequest, "invalid_event", "Name an event: up to 80 letters, digits, spaces and _ . : -.")
		return f, "", false
	}
	switch m := q.Get("match"); m {
	case "", "exact":
	case "prefix":
		f.Match = "prefix"
	default:
		writeError(w, http.StatusBadRequest, "invalid_match", `match must be "exact" or "prefix".`)
		return f, "", false
	}
	by = strings.TrimSpace(q.Get("by"))
	if by != "" && !model.EventPropKeyRe.MatchString(by) {
		writeError(w, http.StatusBadRequest, "invalid_by", "by must be a property name: up to 64 letters, digits and _ . -.")
		return f, "", false
	}
	where := q["where"]
	if len(where) > model.MaxEventProps {
		writeError(w, http.StatusBadRequest, "invalid_where", "At most "+strconv.Itoa(model.MaxEventProps)+" where filters.")
		return f, "", false
	}
	for _, wv := range where {
		k, v, found := strings.Cut(wv, ":")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !found || !model.EventPropKeyRe.MatchString(k) || v == "" || len(v) > 800 {
			writeError(w, http.StatusBadRequest, "invalid_where", "where is property:value, like where=lang:fa.")
			return f, "", false
		}
		if f.Props == nil {
			f.Props = map[string]any{}
		}
		f.Props[k] = v
	}
	return f, by, true
}

// eventBreakdown is a breakdown with how long the events it reads are kept.
type eventBreakdown struct {
	analytics.Breakdown
	App      string `json:"app"`
	KeptDays int    `json:"keptDays"`
}

// handleEventBreakdown counts an event over a period, in total and per
// value of one of its properties.
func (s *Server) handleEventBreakdown(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	app, ok := s.ownedApp(w, r, q.Get("app"))
	if !ok {
		return
	}
	f, by, ok := eventQuery(w, r, r.PathValue("name"))
	if !ok {
		return
	}
	from, to, ok := s.period(w, r, 30)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	ctx, cancel := context.WithTimeout(r.Context(), reportTimeout)
	defer cancel()
	b, err := s.analytics.EventBreakdown(ctx, app, f, by, from, to, limit)
	if err != nil {
		s.reportError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, eventBreakdown{Breakdown: b, App: app, KeptDays: s.cfg.AnalyticsDays})
}

// handleEventProps lists the properties an event has been sent with.
func (s *Server) handleEventProps(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	app, ok := s.ownedApp(w, r, q.Get("app"))
	if !ok {
		return
	}
	event := strings.TrimSpace(r.PathValue("name"))
	if !model.EventNameRe.MatchString(event) {
		writeError(w, http.StatusBadRequest, "invalid_event", "Name an event: up to 80 letters, digits, spaces and _ . : -.")
		return
	}
	from, to, ok := s.period(w, r, 30)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), reportTimeout)
	defer cancel()
	keys, sampled, err := s.analytics.EventPropKeys(ctx, app, event, from, to)
	if err != nil {
		s.reportError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"app": app, "event": event, "from": from.UTC().Format("2006-01-02"), "to": to.UTC().Format("2006-01-02"),
		"props": keys, "sampled": sampled, "keptDays": s.cfg.AnalyticsDays,
	})
}

// breakdownCSV is the rows of a breakdown for the CSV export.
func breakdownCSV(b analytics.Breakdown) [][]string {
	num := strconv.Itoa
	amount := func(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
	if b.By == "" {
		rows := [][]string{{"day", b.Event, "value"}}
		for i, d := range b.Days {
			rows = append(rows, []string{d, num(b.Total.Daily[i]), ""})
		}
		rows = append(rows, []string{"total", num(b.Total.Hits), amount(b.Total.Amount)})
		return rows
	}
	rows := [][]string{{b.By, "count", "visitors", "value"}}
	for _, r := range b.Rows {
		v := "(not set)"
		if r.Value != nil {
			v = *r.Value
		}
		rows = append(rows, []string{v, num(r.Hits), num(r.Visitors), amount(r.Amount)})
	}
	return rows
}
