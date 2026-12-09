package server

import (
	"context"
	"encoding/csv"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/iprodev/notifycenter/internal/analytics"
	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/store"
)

// reportTimeout bounds a funnel, retention or export query, which read
// the raw page views and events.
const reportTimeout = 30 * time.Second

// ---------------------------------------------------------------------------
// Funnels

// funnelReport is a funnel with its numbers for a period.
type funnelReport struct {
	model.Funnel
	Result analytics.FunnelResult `json:"result"`
	// KeptDays is how long raw page views and events are kept: a longer
	// period only sees that much.
	KeptDays int `json:"keptDays"`
}

func (s *Server) runFunnel(w http.ResponseWriter, r *http.Request, f model.Funnel) (funnelReport, bool) {
	out := funnelReport{Funnel: f, KeptDays: s.cfg.AnalyticsDays}
	from, to, ok := s.period(w, r, 30)
	if !ok {
		return out, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), reportTimeout)
	defer cancel()
	res, err := s.analytics.Funnel(ctx, f.App, f.Steps, from, to)
	if err != nil {
		s.reportError(w, err)
		return out, false
	}
	out.Result = res
	return out, true
}

func (s *Server) reportError(w http.ResponseWriter, err error) {
	if errors.Is(err, context.DeadlineExceeded) {
		writeError(w, http.StatusServiceUnavailable, "too_slow", "This report takes too long. Try a shorter period.")
		return
	}
	s.internal(w, err)
}

func (s *Server) loadFunnel(w http.ResponseWriter, r *http.Request) (model.Funnel, bool) {
	f, err := s.store.GetFunnel(r.Context(), r.PathValue("id"))
	p := principalFrom(r.Context())
	if errors.Is(err, store.ErrNotFound) || (err == nil && p.app != "" && f.App != p.app) {
		writeError(w, http.StatusNotFound, "not_found", "No funnel has this ID.")
		return f, false
	} else if err != nil {
		s.internal(w, err)
		return f, false
	}
	s.note(r, f.App, f.Name)
	return f, true
}

func (s *Server) handleListFunnels(w http.ResponseWriter, r *http.Request) {
	app, ok := s.ownedApp(w, r, r.URL.Query().Get("app"))
	if !ok {
		return
	}
	list, err := s.store.ListFunnels(r.Context(), app)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) funnelInput(w http.ResponseWriter, r *http.Request, in *model.FunnelInput) bool {
	body, ok := readBody(w, r)
	if !ok {
		return false
	}
	if sent(body, "steps") {
		in.Steps = nil // replaced as a whole
	}
	if err := decodeStrict(body, in); err != nil {
		badJSON(w, err)
		return false
	}
	return true
}

func (s *Server) handleCreateFunnel(w http.ResponseWriter, r *http.Request) {
	var in model.FunnelInput
	if !s.funnelInput(w, r, &in) {
		return
	}
	app, ok := s.ownedApp(w, r, in.App)
	if !ok {
		return
	}
	in.App = app
	if err := in.Normalize(true); writeValidation(w, err) {
		return
	}
	f, err := s.store.CreateFunnel(r.Context(), in)
	if writeValidation(w, err) {
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	s.note(r, f.App, f.Name)
	writeJSON(w, http.StatusCreated, f)
}

// handleGetFunnel returns a funnel with its numbers for ?days= (30).
func (s *Server) handleGetFunnel(w http.ResponseWriter, r *http.Request) {
	f, ok := s.loadFunnel(w, r)
	if !ok {
		return
	}
	if out, ok := s.runFunnel(w, r, f); ok {
		writeJSON(w, http.StatusOK, out)
	}
}

func (s *Server) handleUpdateFunnel(w http.ResponseWriter, r *http.Request) {
	f, ok := s.loadFunnel(w, r)
	if !ok {
		return
	}
	in := model.FunnelInput{App: f.App, Name: f.Name, Steps: f.Steps}
	if !s.funnelInput(w, r, &in) {
		return
	}
	if in.App != f.App {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "app", Message: "cannot be changed"}}})
		return
	}
	if err := in.Normalize(true); writeValidation(w, err) {
		return
	}
	f, err := s.store.UpdateFunnel(r.Context(), f.ID, in)
	if err != nil {
		s.internal(w, err)
		return
	}
	s.note(r, f.App, f.Name)
	writeJSON(w, http.StatusOK, f)
}

func (s *Server) handleDeleteFunnel(w http.ResponseWriter, r *http.Request) {
	f, ok := s.loadFunnel(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteFunnel(r.Context(), f.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handlePreviewFunnel counts the steps of a funnel that is not saved.
func (s *Server) handlePreviewFunnel(w http.ResponseWriter, r *http.Request) {
	var in model.FunnelInput
	if !s.funnelInput(w, r, &in) {
		return
	}
	app, ok := s.ownedApp(w, r, in.App)
	if !ok {
		return
	}
	in.App = app
	if err := in.Normalize(false); writeValidation(w, err) {
		return
	}
	if out, ok := s.runFunnel(w, r, model.Funnel{App: app, Name: in.Name, Steps: in.Steps}); ok {
		writeJSON(w, http.StatusOK, out)
	}
}

// ---------------------------------------------------------------------------
// Retention

// handleRetention returns weekly cohorts: of the users first seen in a
// week, how many came back in each week after.
func (s *Server) handleRetention(w http.ResponseWriter, r *http.Request) {
	app, ok := s.ownedApp(w, r, r.URL.Query().Get("app"))
	if !ok {
		return
	}
	weeks := 8
	if v := r.URL.Query().Get("weeks"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 26 {
			writeError(w, http.StatusBadRequest, "invalid_weeks", "weeks must be 1 to 26.")
			return
		}
		weeks = n
	}
	ctx, cancel := context.WithTimeout(r.Context(), reportTimeout)
	defer cancel()
	cohorts, err := s.analytics.Retention(ctx, app, weeks)
	if err != nil {
		s.reportError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"app": app, "weeks": cohorts, "keptDays": s.cfg.AnalyticsDays})
}

// ---------------------------------------------------------------------------
// CSV export

// exportRows is how many lines an export has at most.
const exportRows = 50000

// csvCell keeps a spreadsheet from reading a value as a formula.
func csvCell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

// handleExport downloads statistics, or the notifications with their
// numbers, as a CSV file that spreadsheets open.
func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	app, ok := s.ownedApp(w, r, q.Get("app"))
	if !ok {
		return
	}
	what := q.Get("what")
	if what == "" {
		what = "days"
	}
	if what != "days" && what != "notifications" && !slices.Contains(analytics.Dimensions, what) {
		writeError(w, http.StatusBadRequest, "invalid_what", "what must be days, notifications or one of "+strings.Join(analytics.Dimensions, ", ")+".")
		return
	}
	from, to, ok := s.period(w, r, 30)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), reportTimeout)
	defer cancel()

	var rows [][]string
	num := strconv.Itoa
	if what == "event" && q.Get("event") != "" {
		// One event, per value of a property, or per day.
		f, by, ok := eventQuery(w, r, q.Get("event"))
		if !ok {
			return
		}
		b, err := s.analytics.EventBreakdown(ctx, app, f, by, from, to, analytics.MaxBreakdownRows)
		if err != nil {
			s.reportError(w, err)
			return
		}
		rows, what = breakdownCSV(b), "event-"+f.Event
		if by != "" {
			what += "-by-" + by
		}
	}
	switch {
	case rows != nil:
	case what == "days":
		days, err := s.analytics.Days(ctx, app, from, to)
		if err != nil {
			s.reportError(w, err)
			return
		}
		rows = append(rows, []string{"day", "visitors", "pageviews", "visits", "events"})
		for _, d := range days {
			rows = append(rows, []string{d.Day, num(d.Visitors), num(d.Pageviews), num(d.Sessions), num(d.Events)})
		}
	case what == "notifications":
		rows = append(rows, []string{"id", "title", "display", "level", "status", "starts", "ends", "push", "seen", "read", "clicked", "dismissed", "push_delivered", "push_failed", "push_opened"})
		cursor := ""
		for len(rows) <= exportRows {
			list, next, err := s.store.ListNotifications(ctx, store.ListFilter{App: app, Status: "all", Limit: 200, Cursor: cursor})
			if err != nil {
				s.reportError(w, err)
				return
			}
			for _, n := range list {
				st := model.Stats{}
				if n.Stats != nil {
					st = *n.Stats
				}
				ends := ""
				if n.EndsAt != nil {
					ends = n.EndsAt.UTC().Format(time.RFC3339)
				}
				rows = append(rows, []string{n.ID, n.Title, n.Display, n.Level, n.Status, n.StartsAt.UTC().Format(time.RFC3339), ends, strconv.FormatBool(n.Push),
					num(st.Seen), num(st.Read), num(st.Clicked), num(st.Dismissed), num(st.PushSent), num(st.PushFailed), num(st.PushOpened)})
			}
			if cursor = next; cursor == "" {
				break
			}
		}
	default:
		list, err := s.analytics.DimRows(ctx, app, what, from, to, exportRows)
		if err != nil {
			s.reportError(w, err)
			return
		}
		// What the two counts mean depends on the list.
		head := []string{what, "visits"}
		switch what {
		case "page":
			head = []string{"page", "pageviews"}
		case "entry":
			head = []string{"entry page", "visits"}
		case "event":
			head = []string{"event", "count", "value"}
		case "conversion":
			head = []string{"notification", "conversions", "value"}
		}
		rows = append(rows, head)
		for _, row := range list {
			line := []string{row.Value, num(row.Sessions)}
			switch what {
			case "page":
				line[1] = num(row.Hits)
			case "event", "conversion":
				line = []string{row.Value, num(row.Hits), strconv.FormatFloat(row.Amount, 'f', -1, 64)}
			}
			rows = append(rows, line)
		}
	}

	name := app + "-" + what + "-" + from.Format("2006-01-02") + "_" + to.Format("2006-01-02") + ".csv"
	if what == "notifications" {
		name = app + "-notifications-" + s.store.Now().UTC().Format("2006-01-02") + ".csv"
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+strings.NewReplacer(`"`, "", "\\", "", "\r", "", "\n", "").Replace(name)+`"`)
	h.Set("Cache-Control", "no-store")
	// The byte order mark makes Excel read the file as UTF-8.
	_, _ = w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	for i, row := range rows {
		if i > 0 {
			for j := range row {
				row[j] = csvCell(row[j])
			}
		}
		_ = cw.Write(row)
	}
	cw.Flush()
}
