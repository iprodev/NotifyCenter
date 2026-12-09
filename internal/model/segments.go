package model

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Kinds of segment conditions.
const (
	CondActive     = "active"     // seen in the last Days days
	CondInactive   = "inactive"   // seen before, but not in the last Days days
	CondNew        = "new"        // first seen in the last Days days
	CondVisited    = "visited"    // viewed Path in the last Days days
	CondNotVisited = "notVisited" // did not view Path in the last Days days
	CondDid        = "did"        // did Event at least Min times in the last Days days
	CondDidNot     = "didNot"     // did not do Event in the last Days days
	CondProp       = "prop"       // has a property: Key Op Value
)

// Conditions lists the condition kinds.
var Conditions = []string{CondActive, CondInactive, CondNew, CondVisited, CondNotVisited, CondDid, CondDidNot, CondProp}

// EventNameRe matches names of statistics events.
var EventNameRe = regexp.MustCompile(`^[\p{L}\p{N}_.:\- ]{1,80}$`)

// Limits of segments and automations.
const (
	MaxConditions      = 10
	MaxConditionDays   = 400
	MaxSegmentUsers    = 200000 // users one notification to a segment can reach
	MaxAutomationDelay = 30 * 24 * 60
	MaxCooldownDays    = 365
	MaxAutomationSteps = 5 // follow-ups after the first notification
)

// Condition is one rule of a segment. Only known users count: signed-in
// users, and anonymous devices the site counts with consent.
type Condition struct {
	Type  string `json:"type"`
	Days  int    `json:"days"`
	Path  string `json:"path,omitempty"`
	Match string `json:"match,omitempty"` // "exact" (default) or "prefix", for paths and event names
	Event string `json:"event,omitempty"`
	// Props, for did and didNot, counts only the events with these values.
	Props map[string]any `json:"props,omitempty"`
	Min   int            `json:"min,omitempty"` // for did: how many times, at least
	// For prop: the property, how it is compared (see PropOps) and with what.
	Key   string `json:"key,omitempty"`
	Op    string `json:"op,omitempty"`
	Value string `json:"value,omitempty"`
}

// SegmentRules combine conditions: all of them, or any.
type SegmentRules struct {
	Match      string      `json:"match"` // "all" (default) or "any"
	Conditions []Condition `json:"conditions"`
}

// Segment is a saved group of users, worked out from site statistics when
// it is used.
type Segment struct {
	ID        string       `json:"id"`
	App       string       `json:"app"`
	Name      string       `json:"name"`
	Rules     SegmentRules `json:"rules"`
	CreatedAt time.Time    `json:"createdAt"`
	UpdatedAt time.Time    `json:"updatedAt"`
	// Users is how many users it has now, when asked for.
	Users *int `json:"users,omitempty"`
}

// SegmentInput is the body of a segment create or update request.
type SegmentInput struct {
	App   string       `json:"app"`
	Name  string       `json:"name"`
	Rules SegmentRules `json:"rules"`
}

// Normalize validates the input.
func (in *SegmentInput) Normalize() error {
	ve := &ValidationError{}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		ve.add("name", "must be 1 to 80 characters")
	}
	in.Rules.normalize("rules", ve)
	return ve.orNil()
}

func (r *SegmentRules) normalize(field string, ve *ValidationError) {
	r.Match = strings.ToLower(strings.TrimSpace(r.Match))
	if r.Match == "" {
		r.Match = "all"
	}
	if r.Match != "all" && r.Match != "any" {
		ve.add(field+".match", `must be "all" or "any"`)
	}
	if len(r.Conditions) == 0 || len(r.Conditions) > MaxConditions {
		ve.add(field+".conditions", "add 1 to %d conditions", MaxConditions)
	}
	for i := range r.Conditions {
		r.Conditions[i].normalize(field+".conditions["+itoa(i)+"]", ve)
	}
}

func (c *Condition) normalize(field string, ve *ValidationError) {
	if !slices.Contains(Conditions, c.Type) {
		ve.add(field+".type", "must be one of %s", strings.Join(Conditions, ", "))
		return
	}
	if c.Type == CondProp {
		c.normalizeProp(field, ve)
		return
	}
	c.Key, c.Op, c.Value = "", "", ""
	if c.Days < 1 || c.Days > MaxConditionDays {
		ve.add(field+".days", "must be 1 to %d", MaxConditionDays)
	}
	switch c.Type {
	case CondVisited, CondNotVisited:
		c.Path = strings.TrimSpace(c.Path)
		if !strings.HasPrefix(c.Path, "/") || len(c.Path) > 300 {
			ve.add(field+".path", "must be a path starting with /")
		}
		if len(c.Path) > 1 {
			c.Path = strings.TrimRight(c.Path, "/")
		}
		if c.Match == "" {
			c.Match = "exact"
		}
		if c.Match != "exact" && c.Match != "prefix" {
			ve.add(field+".match", `must be "exact" or "prefix"`)
		}
		c.Event, c.Min = "", 0
	case CondDid, CondDidNot:
		normalizeEventFilter(field+".event", field+".match", field+".props", &c.Event, &c.Match, &c.Props, ve)
		if c.Type == CondDid && c.Min == 0 {
			c.Min = 1
		}
		if c.Min < 0 || c.Min > 10000 {
			ve.add(field+".min", "must be 1 to 10000")
		}
		if c.Type == CondDidNot {
			c.Min = 0
		}
		c.Path = ""
	default:
		c.Path, c.Match, c.Event, c.Min, c.Props = "", "", "", 0, nil
	}
	if c.Type == CondVisited || c.Type == CondNotVisited {
		c.Props = nil
	}
}

// EventFilter returns what a did or didNot condition counts.
func (c Condition) EventFilter() EventFilter {
	return EventFilter{Event: c.Event, Match: c.Match, Props: c.Props}
}

// Kinds of automation triggers.
const (
	TriggerEvent    = "event"    // the user does Event
	TriggerPageview = "pageview" // the user views Path
	TriggerInactive = "inactive" // the user has not come back for Days days
)

// Trigger starts an automation for one user.
type Trigger struct {
	Type  string `json:"type"`
	Event string `json:"event,omitempty"`
	Path  string `json:"path,omitempty"`
	Match string `json:"match,omitempty"` // exact or prefix, for paths and event names
	// Props, for events, starts it only for events with these values.
	Props map[string]any `json:"props,omitempty"`
	Days  int            `json:"days,omitempty"`
}

// Matches reports whether a page view (kind "pageview", name = path) or an
// event (kind "event", name = event name, with props) starts t.
func (t Trigger) Matches(kind, name string, props json.RawMessage) bool {
	switch t.Type {
	case TriggerEvent:
		return kind == "event" && EventFilter{Event: t.Event, Match: t.Match, Props: t.Props}.Matches(name, props)
	case TriggerPageview:
		if kind != "pageview" {
			return false
		}
		if t.Match == "prefix" {
			return strings.HasPrefix(name, t.Path)
		}
		return name == t.Path
	}
	return false
}

// UnlessFilter returns the events that cancel a send, or false when
// nothing does.
func (a Automation) UnlessFilter() (EventFilter, bool) {
	return EventFilter{Event: a.Unless, Match: a.UnlessMatch, Props: a.UnlessProps}, a.Unless != ""
}

// Automation sends a notification to a user some time after something
// they did, or did not do.
type Automation struct {
	ID      string  `json:"id"`
	App     string  `json:"app"`
	Name    string  `json:"name"`
	Enabled bool    `json:"enabled"`
	Trigger Trigger `json:"trigger"`
	// DelayMinutes waits before sending; 0 sends at once.
	DelayMinutes int `json:"delayMinutes"`
	// Unless cancels the send when the user does this event meanwhile:
	// one with this name, or whose name starts with it when UnlessMatch is
	// "prefix", and with the values of UnlessProps.
	Unless      string         `json:"unless"`
	UnlessMatch string         `json:"unlessMatch,omitempty"`
	UnlessProps map[string]any `json:"unlessProps,omitempty"`
	// CooldownDays: a user gets this automation at most once in this many
	// days. 0 allows every time.
	CooldownDays int `json:"cooldownDays"`
	// Notification is what is sent. Its target is the user.
	Notification NotificationInput `json:"notification"`
	// Steps are follow-ups: each is sent some time after the one before
	// it, to the users who got that one, unless they did Unless meanwhile.
	Steps      []AutomationStep `json:"steps"`
	Sent       int              `json:"sent"`
	Pending    int              `json:"pending"`
	LastSentAt *time.Time       `json:"lastSentAt"`
	CreatedAt  time.Time        `json:"createdAt"`
	UpdatedAt  time.Time        `json:"updatedAt"`
}

// AutomationStep is a follow-up of an automation.
type AutomationStep struct {
	// DelayMinutes after the notification before it was sent.
	DelayMinutes int               `json:"delayMinutes"`
	Notification NotificationInput `json:"notification"`
}

// AutomationInput is the body of an automation create or update request.
type AutomationInput struct {
	App          string            `json:"app"`
	Name         string            `json:"name"`
	Enabled      *bool             `json:"enabled"`
	Trigger      Trigger           `json:"trigger"`
	DelayMinutes int               `json:"delayMinutes"`
	Unless       string            `json:"unless"`
	UnlessMatch  string            `json:"unlessMatch"`
	UnlessProps  map[string]any    `json:"unlessProps"`
	CooldownDays *int              `json:"cooldownDays"`
	Notification NotificationInput `json:"notification"`
	Steps        []AutomationStep  `json:"steps"`
}

// Normalize validates the input and its notifications.
func (in *AutomationInput) Normalize(now time.Time) error {
	ve := &ValidationError{}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		ve.add("name", "must be 1 to 80 characters")
	}
	if in.Enabled == nil {
		t := true
		in.Enabled = &t
	}
	t := &in.Trigger
	switch t.Type {
	case TriggerEvent:
		normalizeEventFilter("trigger.event", "trigger.match", "trigger.props", &t.Event, &t.Match, &t.Props, ve)
		t.Path, t.Days = "", 0
	case TriggerPageview:
		t.Path = strings.TrimSpace(t.Path)
		if !strings.HasPrefix(t.Path, "/") || len(t.Path) > 300 {
			ve.add("trigger.path", "must be a path starting with /")
		}
		if len(t.Path) > 1 && t.Match != "prefix" {
			t.Path = strings.TrimRight(t.Path, "/")
		}
		if t.Match == "" {
			t.Match = "exact"
		}
		if t.Match != "exact" && t.Match != "prefix" {
			ve.add("trigger.match", `must be "exact" or "prefix"`)
		}
		t.Event, t.Days, t.Props = "", 0, nil
	case TriggerInactive:
		if t.Days < 1 || t.Days > 365 {
			ve.add("trigger.days", "must be 1 to 365")
		}
		t.Event, t.Path, t.Match, t.Props = "", "", "", nil
	default:
		ve.add("trigger.type", `must be "event", "pageview" or "inactive"`)
	}
	if in.DelayMinutes < 0 || in.DelayMinutes > MaxAutomationDelay {
		ve.add("delayMinutes", "must be 0 to %d", MaxAutomationDelay)
	}
	in.Unless = strings.TrimSpace(in.Unless)
	if in.Unless != "" {
		normalizeEventFilter("unless", "unlessMatch", "unlessProps", &in.Unless, &in.UnlessMatch, &in.UnlessProps, ve)
		if in.UnlessMatch == "exact" {
			in.UnlessMatch = ""
		}
	} else {
		in.UnlessMatch, in.UnlessProps = "", nil
	}
	if in.CooldownDays == nil {
		d := 7
		in.CooldownDays = &d
	}
	if *in.CooldownDays < 0 || *in.CooldownDays > MaxCooldownDays {
		ve.add("cooldownDays", "must be 0 to %d", MaxCooldownDays)
	}
	normalizeTemplate(&in.Notification, in.App, now, "notification", ve)
	if len(in.Steps) > MaxAutomationSteps {
		ve.add("steps", "at most %d follow-ups are allowed", MaxAutomationSteps)
	}
	if in.Steps == nil {
		in.Steps = []AutomationStep{}
	}
	for i := range in.Steps {
		st := &in.Steps[i]
		field := "steps[" + itoa(i) + "]"
		if st.DelayMinutes < 1 || st.DelayMinutes > MaxAutomationDelay {
			ve.add(field+".delayMinutes", "must be 1 to %d", MaxAutomationDelay)
		}
		normalizeTemplate(&st.Notification, in.App, now, field+".notification", ve)
	}
	return ve.orNil()
}

// normalizeTemplate validates the notification an automation sends. Its
// app, target and schedule are set when it is sent; ttl is kept, so each
// send ends that long after it is made.
func normalizeTemplate(n *NotificationInput, app string, now time.Time, field string, ve *ValidationError) {
	n.App = app
	n.Target = Target{}
	n.StartsAt, n.EndsAt, n.Draft = nil, nil, false
	ttl := n.TTL
	defer func() { n.TTL, n.EndsAt = ttl, nil }()
	if err := n.Normalize(now); err != nil {
		var nve *ValidationError
		if asValidation(err, &nve) {
			for _, f := range nve.Fields {
				if f.Field == "app" {
					continue
				}
				ve.add(field+"."+f.Field, "%s", f.Message)
			}
		}
	}
}

func asValidation(err error, out **ValidationError) bool {
	ve, ok := err.(*ValidationError)
	if ok {
		*out = ve
	}
	return ok
}

func itoa(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return itoa(i/10) + string(rune('0'+i%10))
}
