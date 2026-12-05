package model

import (
	"slices"
	"strings"
)

// Appearance controls how a toast, banner or modal is shown. Every field
// is optional: unset fields fall back to the app's defaults for the
// display type, then to the client's own settings.
type Appearance struct {
	// Position is where it appears. Toasts: top-start, top-center,
	// top-end, bottom-start, bottom-center or bottom-end. Banners: top or
	// bottom. Modals: center, top or bottom.
	Position string `json:"position,omitempty"`
	// Size is small, medium or large.
	Size string `json:"size,omitempty"`
	// Duration is how many seconds it stays before closing by itself; 0
	// keeps it until it is closed. A banner or modal with a duration is
	// shown once, like a toast.
	Duration *int `json:"duration,omitempty"`
	// Delay is how many seconds to wait before showing it.
	Delay *int `json:"delay,omitempty"`
}

// Limits of appearance values, in seconds.
const (
	MaxShowDuration = 3600
	MaxShowDelay    = 3600
)

// Sizes lists the accepted sizes.
var Sizes = []string{"small", "medium", "large"}

// Positions lists the positions each display type accepts.
var Positions = map[string][]string{
	DisplayToast:  {"top-start", "top-center", "top-end", "bottom-start", "bottom-center", "bottom-end"},
	DisplayBanner: {"top", "bottom"},
	DisplayModal:  {"center", "top", "bottom"},
}

// IsZero reports whether no field is set.
func (a Appearance) IsZero() bool {
	return a.Position == "" && a.Size == "" && a.Duration == nil && a.Delay == nil
}

// Over returns a with unset fields taken from base.
func (a Appearance) Over(base Appearance) Appearance {
	if a.Position == "" {
		a.Position = base.Position
	}
	if a.Size == "" {
		a.Size = base.Size
	}
	if a.Duration == nil {
		a.Duration = base.Duration
	}
	if a.Delay == nil {
		a.Delay = base.Delay
	}
	return a
}

// normalize cleans a and reports problems under field. Inbox-only
// notifications have no appearance.
func (a *Appearance) normalize(display, field string, ve *ValidationError) {
	a.Position = strings.ToLower(strings.TrimSpace(a.Position))
	a.Size = strings.ToLower(strings.TrimSpace(a.Size))
	positions, ok := Positions[display]
	if !ok {
		*a = Appearance{}
		return
	}
	if a.Position != "" && !slices.Contains(positions, a.Position) {
		ve.add(field+".position", "must be one of %s for a %s", strings.Join(positions, ", "), display)
	}
	if a.Size != "" && !slices.Contains(Sizes, a.Size) {
		ve.add(field+".size", "must be one of %s", strings.Join(Sizes, ", "))
	}
	if a.Duration != nil && (*a.Duration < 0 || *a.Duration > MaxShowDuration) {
		ve.add(field+".duration", "must be between 0 and %d seconds", MaxShowDuration)
	}
	if a.Delay != nil && (*a.Delay < 0 || *a.Delay > MaxShowDelay) {
		ve.add(field+".delay", "must be between 0 and %d seconds", MaxShowDelay)
	}
}

// AppAppearance holds an app's default appearance per display type.
type AppAppearance map[string]Appearance

// For returns the defaults of one display type.
func (d AppAppearance) For(display string) Appearance { return d[display] }

// normalize validates the defaults and drops empty entries.
func (d AppAppearance) normalize(ve *ValidationError) {
	for display, a := range d {
		if _, ok := Positions[display]; !ok {
			ve.add("appearance."+display, "display types with an appearance are toast, banner and modal")
			continue
		}
		a.normalize(display, "appearance."+display, ve)
		if a.IsZero() {
			delete(d, display)
		} else {
			d[display] = a
		}
	}
}
