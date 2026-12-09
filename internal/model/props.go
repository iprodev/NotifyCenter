package model

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Limits of user properties.
const (
	MaxProps     = 50
	MaxPropValue = 200
)

// PropKeyRe matches the names of user properties.
var PropKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// Kinds of user property values. Text is stored with no kind.
const (
	PropNumber  = "number"
	PropBoolean = "boolean"
)

// Prop is a user property as it is stored: its text and what it was.
type Prop struct {
	Text string
	Kind string // "" for text, PropNumber or PropBoolean
}

// Value returns the property as it was given: text, a number or a boolean.
func (p Prop) Value() any {
	switch p.Kind {
	case PropNumber:
		if f, err := strconv.ParseFloat(p.Text, 64); err == nil {
			return f
		}
	case PropBoolean:
		return p.Text == "true"
	}
	return p.Text
}

// NormalizeProps turns a JSON object of user properties into what to store
// and what to remove. Values are text, numbers or booleans, and keep what
// they are; null removes a property.
func NormalizeProps(raw map[string]any) (set map[string]Prop, remove []string, err error) {
	ve := &ValidationError{}
	set = map[string]Prop{}
	if len(raw) > MaxProps {
		ve.add("props", "at most %d properties are allowed", MaxProps)
	}
	for key, v := range raw {
		k := strings.ToLower(strings.TrimSpace(key))
		if !PropKeyRe.MatchString(k) {
			ve.add("props."+key, "names are lowercase letters, digits and _, starting with a letter")
			continue
		}
		switch x := v.(type) {
		case nil:
			remove = append(remove, k)
		case string:
			x = strings.TrimSpace(x)
			if utf8.RuneCountInString(x) > MaxPropValue {
				ve.add("props."+key, "must be at most %d characters", MaxPropValue)
			} else if x == "" {
				remove = append(remove, k)
			} else {
				set[k] = Prop{Text: x}
			}
		case float64:
			set[k] = Prop{Text: strconv.FormatFloat(x, 'f', -1, 64), Kind: PropNumber}
		case bool:
			set[k] = Prop{Text: strconv.FormatBool(x), Kind: PropBoolean}
		default:
			ve.add("props."+key, "must be text, a number, true, false or null")
		}
	}
	return set, remove, ve.orNil()
}

var placeholderRe = regexp.MustCompile(`\{\{\s*([A-Za-z][A-Za-z0-9_]*)\s*(?:\|([^{}]*))?\}\}`)

// HasPlaceholders reports whether n has {{property}} placeholders to fill.
func (n *Notification) HasPlaceholders() bool {
	has := func(s string) bool { return strings.Contains(s, "{{") }
	if has(n.Title) || has(n.Body) || has(n.URL) {
		return true
	}
	for _, a := range n.Actions {
		if has(a.Label) || has(a.URL) {
			return true
		}
	}
	for _, tr := range n.Translations {
		if has(tr.Title) || has(tr.Body) {
			return true
		}
	}
	for _, v := range n.Variants {
		if has(v.Title) || has(v.Body) || has(v.URL) {
			return true
		}
		for _, tr := range v.Translations {
			if has(tr.Title) || has(tr.Body) {
				return true
			}
		}
	}
	return false
}

// fill replaces {{key}} and {{key|fallback}} with the user's properties.
// A property the user does not have becomes the fallback, or nothing.
func fill(s string, props map[string]string, escape func(string) string) string {
	if !strings.Contains(s, "{{") {
		return s
	}
	return placeholderRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := placeholderRe.FindStringSubmatch(m)
		v, ok := props[strings.ToLower(sub[1])]
		if !ok || v == "" {
			v = strings.TrimSpace(sub[2])
		}
		if escape != nil {
			v = escape(v)
		}
		return v
	})
}

// Personalized returns n with its {{property}} placeholders filled from
// props: in the title, text, links and button labels, in every language
// and variant. Values in links are escaped.
func (n Notification) Personalized(props map[string]string) Notification {
	if !n.HasPlaceholders() {
		return n
	}
	text := func(s string) string { return fill(s, props, nil) }
	link := func(s string) string { return fill(s, props, url.QueryEscape) }
	n.Title, n.Body, n.URL = text(n.Title), text(n.Body), link(n.URL)
	if len(n.Actions) > 0 {
		actions := make([]Action, len(n.Actions))
		for i, a := range n.Actions {
			a.Label, a.URL = text(a.Label), link(a.URL)
			actions[i] = a
		}
		n.Actions = actions
	}
	trs := func(in map[string]Translation) map[string]Translation {
		if len(in) == 0 {
			return in
		}
		out := make(map[string]Translation, len(in))
		for loc, tr := range in {
			tr.Title, tr.Body = text(tr.Title), text(tr.Body)
			if len(tr.Actions) > 0 {
				labels := make([]string, len(tr.Actions))
				for i, l := range tr.Actions {
					labels[i] = text(l)
				}
				tr.Actions = labels
			}
			out[loc] = tr
		}
		return out
	}
	n.Translations = trs(n.Translations)
	if len(n.Variants) > 0 {
		vs := make([]Variant, len(n.Variants))
		for i, v := range n.Variants {
			v.Title, v.Body, v.URL, v.Translations = text(v.Title), text(v.Body), link(v.URL), trs(v.Translations)
			vs[i] = v
		}
		n.Variants = vs
	}
	return n
}

// Operators of a property condition.
var PropOps = []string{"is", "isNot", "contains", "gt", "lt", "exists", "notExists"}

func (c *Condition) normalizeProp(field string, ve *ValidationError) {
	c.Key = strings.ToLower(strings.TrimSpace(c.Key))
	c.Value = strings.TrimSpace(c.Value)
	if !PropKeyRe.MatchString(c.Key) {
		ve.add(field+".key", "must be a property name")
	}
	if c.Op == "" {
		c.Op = "is"
	}
	switch c.Op {
	case "is", "isNot", "contains":
		if c.Value == "" || utf8.RuneCountInString(c.Value) > MaxPropValue {
			ve.add(field+".value", "is required and at most %d characters", MaxPropValue)
		}
	case "gt", "lt":
		if _, err := strconv.ParseFloat(c.Value, 64); err != nil {
			ve.add(field+".value", "must be a number")
		}
	case "exists", "notExists":
		c.Value = ""
	default:
		ve.add(field+".op", "must be one of %s", strings.Join(PropOps, ", "))
	}
	c.Days, c.Path, c.Match, c.Event, c.Min = 0, "", "", "", 0
}
