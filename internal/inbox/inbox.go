// Package inbox turns stored notifications into what one client sees:
// targeting is applied, text is localized and bodies are rendered.
package inbox

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/store"
	"github.com/iprodev/notifycenter/internal/textfmt"
	"github.com/iprodev/notifycenter/internal/version"
)

// Item is a notification as a client receives it.
type Item struct {
	ID          string          `json:"id"`
	Display     string          `json:"display"`
	Level       string          `json:"level"`
	Title       string          `json:"title"`
	HTML        string          `json:"html"`
	Text        string          `json:"text"`
	Locale      string          `json:"locale"`
	Dir         string          `json:"dir"`
	ImageURL    string          `json:"imageUrl,omitempty"`
	URL         string          `json:"url,omitempty"`
	Actions     []model.Action  `json:"actions"`
	Data        json.RawMessage `json:"data"`
	Priority    int             `json:"priority"`
	Dismissible bool            `json:"dismissible"`
	Inbox       bool            `json:"inbox"`
	// Appearance is the notification's display settings merged over the
	// app's defaults for its display type. Absent when nothing is set.
	Appearance *model.Appearance `json:"appearance,omitempty"`
	CreatedAt  time.Time         `json:"createdAt"`
	EndsAt     *time.Time        `json:"endsAt,omitempty"`
	State      model.UserState   `json:"state"`
}

// Matches reports whether a client fits the target of a notification.
// User targeting is handled by the store query.
func Matches(t model.Target, c model.ClientContext) bool {
	if len(t.Platforms) > 0 && !slices.Contains(t.Platforms, model.NormalizePlatform(c.Platform)) {
		return false
	}
	if len(t.Locales) > 0 && !localeMatches(t.Locales, model.NormalizeLocale(c.Locale)) {
		return false
	}
	if len(t.Tags) > 0 && !tagsMatch(t, c.Tags) {
		return false
	}
	return version.InRange(c.Version, t.MinVersion, t.MaxVersion)
}

func localeMatches(targets []string, locale string) bool {
	if locale == "" {
		return false
	}
	base, _, _ := strings.Cut(locale, "-")
	for _, t := range targets {
		if t == locale || t == base {
			return true
		}
	}
	return false
}

// tagsMatch reports whether a client with the tags have is in the target:
// with one of its tags, or with every one when TagsMatch is all.
func tagsMatch(t model.Target, have []string) bool {
	if t.TagsMatch == model.TagsAll {
		for _, tag := range t.Tags {
			if !anyTag([]string{tag}, have) {
				return false
			}
		}
		return true
	}
	return anyTag(t.Tags, have)
}

func anyTag(targets, have []string) bool {
	for _, t := range targets {
		for _, h := range have {
			if strings.EqualFold(t, h) {
				return true
			}
		}
	}
	return false
}

// Localize picks the text of n for locale: an exact translation first,
// then one for the base language, then the default content. It returns the
// locale that was used, or "" for the default content.
func Localize(n model.Notification, locale string) (title, body string, actions []model.Action, used string) {
	title, body = n.Title, n.Body
	actions = slices.Clone(n.Actions)
	if actions == nil {
		actions = []model.Action{}
	}
	locale = model.NormalizeLocale(locale)
	if locale == "" || len(n.Translations) == 0 {
		return title, body, actions, ""
	}
	tr, ok := n.Translations[locale]
	used = locale
	if !ok {
		base, _, _ := strings.Cut(locale, "-")
		tr, ok = n.Translations[base]
		used = base
	}
	if !ok {
		return title, body, actions, ""
	}
	if tr.Title != "" {
		title = tr.Title
	}
	if tr.Body != "" {
		body = tr.Body
	}
	for i, label := range tr.Actions {
		if i < len(actions) && label != "" {
			actions[i].Label = label
		}
	}
	return title, body, actions, used
}

// ToItem renders one notification for a client. defaults are the app's
// display settings per display type; nil is fine.
func ToItem(n model.Notification, state model.UserState, locale string, defaults model.AppAppearance) Item {
	title, body, actions, used := Localize(n, locale)
	fallback := "ltr"
	if textfmt.RTLLocale(used) {
		fallback = "rtl"
	}
	data := n.Data
	if len(data) == 0 {
		data = json.RawMessage("{}")
	}
	var appearance *model.Appearance
	if a := n.Appearance.Over(defaults.For(n.Display)); !a.IsZero() && n.Display != model.DisplayInbox {
		appearance = &a
	}
	return Item{
		Appearance:  appearance,
		ID:          n.ID,
		Display:     n.Display,
		Level:       n.Level,
		Title:       title,
		HTML:        textfmt.HTML(body, n.Format),
		Text:        textfmt.Plain(body, n.Format),
		Locale:      used,
		Dir:         textfmt.Dir(title+" "+body, fallback),
		ImageURL:    n.ImageURL,
		URL:         n.URL,
		Actions:     actions,
		Data:        data,
		Priority:    n.Priority,
		Dismissible: n.Dismissible,
		Inbox:       n.Inbox,
		CreatedAt:   n.StartsAt,
		EndsAt:      n.EndsAt,
		State:       state,
	}
}

// Build applies targeting and renders the candidates for one client.
// Dismissed notifications are left out unless includeDismissed is set.
// unread counts inbox notifications the user has neither read nor dismissed.
// props are the user's properties, for {{placeholders}}; nil is fine.
func Build(cands []store.Candidate, c model.ClientContext, includeDismissed bool, defaults model.AppAppearance, props map[string]string) (items []Item, unread int) {
	items = []Item{}
	for _, cand := range cands {
		if !Matches(cand.Target, c) {
			continue
		}
		if cand.Inbox && !cand.State.Read && !cand.State.Dismissed {
			unread++
		}
		if cand.State.Dismissed && !includeDismissed {
			continue
		}
		// In an A/B test each user gets one of the contents.
		n := cand.Notification.WithVariant(cand.Notification.VariantOf(c.User)).Personalized(props)
		items = append(items, ToItem(n, cand.State, c.Locale, defaults))
	}
	return items, unread
}
