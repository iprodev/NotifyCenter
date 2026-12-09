package model

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Kinds of funnel steps.
const (
	StepPage  = "page"  // views Path
	StepEvent = "event" // does Event
)

// Limits of funnels.
const (
	MinFunnelSteps = 2
	MaxFunnelSteps = 6
)

// FunnelStep is one stage of a funnel: a page viewed or an event done.
type FunnelStep struct {
	Type  string `json:"type"`
	Path  string `json:"path,omitempty"`
	Match string `json:"match,omitempty"` // "exact" (default) or "prefix", for pages and event names
	Event string `json:"event,omitempty"`
	// Props, for events, counts only the events with these values.
	Props map[string]any `json:"props,omitempty"`
}

// EventFilter returns the events an event step counts.
func (st FunnelStep) EventFilter() EventFilter {
	return EventFilter{Event: st.Event, Match: st.Match, Props: st.Props}
}

// Funnel is a saved path through a site: how many visitors take each step,
// in order, and where they drop out.
type Funnel struct {
	ID        string       `json:"id"`
	App       string       `json:"app"`
	Name      string       `json:"name"`
	Steps     []FunnelStep `json:"steps"`
	CreatedAt time.Time    `json:"createdAt"`
	UpdatedAt time.Time    `json:"updatedAt"`
}

// FunnelInput is the body of a funnel create, update or preview request.
type FunnelInput struct {
	App   string       `json:"app"`
	Name  string       `json:"name"`
	Steps []FunnelStep `json:"steps"`
}

// Normalize validates the input. A preview needs no name.
func (in *FunnelInput) Normalize(needName bool) error {
	ve := &ValidationError{}
	in.Name = strings.TrimSpace(in.Name)
	if (needName && in.Name == "") || utf8.RuneCountInString(in.Name) > 80 {
		ve.add("name", "must be 1 to 80 characters")
	}
	if len(in.Steps) < MinFunnelSteps || len(in.Steps) > MaxFunnelSteps {
		ve.add("steps", "add %d to %d steps", MinFunnelSteps, MaxFunnelSteps)
	}
	for i := range in.Steps {
		st := &in.Steps[i]
		field := "steps[" + itoa(i) + "]"
		switch st.Type {
		case StepPage:
			st.Path = strings.TrimSpace(st.Path)
			if !strings.HasPrefix(st.Path, "/") || len(st.Path) > 300 {
				ve.add(field+".path", "must be a path starting with /")
			}
			if len(st.Path) > 1 {
				st.Path = strings.TrimRight(st.Path, "/")
			}
			if st.Match == "" {
				st.Match = "exact"
			}
			if st.Match != "exact" && st.Match != "prefix" {
				ve.add(field+".match", `must be "exact" or "prefix"`)
			}
			st.Event, st.Props = "", nil
		case StepEvent:
			normalizeEventFilter(field+".event", field+".match", field+".props", &st.Event, &st.Match, &st.Props, ve)
			st.Path = ""
		default:
			ve.add(field+".type", "must be page or event")
		}
	}
	return ve.orNil()
}
