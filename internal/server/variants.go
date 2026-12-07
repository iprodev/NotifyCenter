package server

import (
	"net/http"
	"strconv"

	"github.com/iprodev/notifycenter/internal/analytics"
	"github.com/iprodev/notifycenter/internal/model"
)

// variantResult is how one content of an A/B test did.
type variantResult struct {
	Variant int    `json:"variant"`
	Name    string `json:"name"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	URL     string `json:"url"`
	// Users who saw, read, clicked or dismissed this content.
	Stats model.Stats `json:"stats"`
	// ClickRate is clicks per user who saw it.
	ClickRate float64 `json:"clickRate"`
	// Conversions credited to clicks on this content, and their value.
	Conversions int                    `json:"conversions"`
	Amount      float64                `json:"amount"`
	Events      []analytics.Conversion `json:"events"`
	// ConversionRate is conversions per user who saw it.
	ConversionRate float64 `json:"conversionRate"`
}

// minVariantSeen is how many users must have seen every content before one
// is named as leading: below it the difference is mostly chance.
const minVariantSeen = 30

// handleVariants reports the A/B test of a notification: one entry per
// content, and which one leads.
func (s *Server) handleVariants(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadOwned(w, r)
	if !ok {
		return
	}
	stats, err := s.store.VariantStats(r.Context(), n.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	convs, err := s.analytics.VariantConversions(r.Context(), n.ID)
	if err != nil {
		s.internal(w, err)
		return
	}
	items := make([]variantResult, 0, len(n.Variants)+1)
	enough := len(n.Variants) > 0
	for v := 0; v <= len(n.Variants); v++ {
		c := n.WithVariant(v)
		res := variantResult{Variant: v, Name: model.VariantName(v), Title: c.Title, Body: c.Body, URL: c.URL,
			Stats: stats[v], Events: convs[v]}
		if res.Events == nil {
			res.Events = []analytics.Conversion{}
		}
		for _, e := range res.Events {
			res.Conversions += e.Count
			res.Amount += e.Amount
		}
		if res.Stats.Seen > 0 {
			res.ClickRate = float64(res.Stats.Clicked) / float64(res.Stats.Seen)
			res.ConversionRate = float64(res.Conversions) / float64(res.Stats.Seen)
		}
		if res.Stats.Seen < minVariantSeen {
			enough = false
		}
		items = append(items, res)
	}
	// The leader converts best; without conversions, it is clicked most.
	// A tie has no leader.
	leader := -1
	if enough {
		score := func(v variantResult) (float64, float64) { return v.ConversionRate, v.ClickRate }
		best, tie := 0, false
		for i := 1; i < len(items); i++ {
			bc, bk := score(items[best])
			c, k := score(items[i])
			switch {
			case c > bc || (c == bc && k > bk):
				best, tie = i, false
			case c == bc && k == bk:
				tie = true
			}
		}
		if !tie {
			leader = best
		}
	}
	out := map[string]any{"notification": n.ID, "items": items, "minSeen": minVariantSeen, "leader": nil}
	if leader >= 0 {
		out["leader"] = leader
	}
	writeJSON(w, http.StatusOK, out)
}

// handlePickVariant ends an A/B test: the chosen content becomes the
// notification's own, for everyone.
func (s *Server) handlePickVariant(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadOwned(w, r)
	if !ok {
		return
	}
	v, err := strconv.Atoi(r.PathValue("variant"))
	if err != nil || v < 0 || v > len(n.Variants) || len(n.Variants) == 0 {
		writeError(w, http.StatusNotFound, "not_found", "This notification has no such variant.")
		return
	}
	picked := n.WithVariant(v)
	in := picked.ToInput()
	in.Variants = nil
	// The users it was sent to stay as they are.
	if n.Target.Segment != "" {
		in.KeepUsers = true
	}
	if err := in.Normalize(s.store.Now()); writeValidation(w, err) {
		return
	}
	updated, err := s.store.UpdateNotification(r.Context(), n.ID, in)
	if err != nil {
		s.internal(w, err)
		return
	}
	s.changed(updated)
	writeJSON(w, http.StatusOK, updated)
}
