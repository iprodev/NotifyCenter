package model

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxEventProps is how many property values an event filter can ask for.
const MaxEventProps = 5

// EventPropKeyRe matches the event properties that filters and breakdowns
// can name.
var EventPropKeyRe = regexp.MustCompile(`^[\p{L}\p{N}_.\-]{1,64}$`)

// PropText is the text form of a property value, which is what filters
// compare: text as it is, numbers without trailing zeros, true and false.
// It reports false for null, objects and lists.
func PropText(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return "", false
		}
		return strconv.FormatFloat(f, 'f', -1, 64), true
	case bool:
		return strconv.FormatBool(x), true
	case int:
		return strconv.Itoa(x), true
	}
	return "", false
}

// EventFilter picks events: by name, or by the start of their name, and
// by the values of their properties.
type EventFilter struct {
	Event string
	Match string // "exact" or "prefix"
	Props map[string]any
}

// MatchesName reports whether an event called name is one f picks, not
// looking at properties.
func (f EventFilter) MatchesName(name string) bool {
	if f.Match == "prefix" {
		return strings.HasPrefix(name, f.Event)
	}
	return name == f.Event
}

// Matches reports whether an event called name, with props (a JSON object,
// or nothing), is one f picks.
func (f EventFilter) Matches(name string, props json.RawMessage) bool {
	return f.MatchesName(name) && PropsMatch(f.Props, props)
}

// PropsMatch reports whether props (a JSON object) has every value of want,
// comparing text forms: {"level": "2"} matches {"level": 2}.
func PropsMatch(want map[string]any, props json.RawMessage) bool {
	if len(want) == 0 {
		return true
	}
	if len(props) == 0 {
		return false
	}
	var got map[string]any
	if json.Unmarshal(props, &got) != nil {
		return false
	}
	for k, w := range want {
		wt, _ := PropText(w)
		gt, ok := PropText(got[k])
		if !ok || gt != wt {
			return false
		}
	}
	return true
}

// SortedKeys returns the keys of m in order, so queries built from it are
// always the same.
func SortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// normalizeEventFilter checks an event name, how it is matched and the
// properties it asks for. Errors name the fields field, matchField and
// propsField.
func normalizeEventFilter(field, matchField, propsField string, event *string, match *string, props *map[string]any, ve *ValidationError) {
	*event = strings.TrimSpace(*event)
	if !EventNameRe.MatchString(*event) {
		ve.add(field, "must be an event name")
	}
	m := strings.TrimSpace(*match)
	if m == "" {
		m = "exact"
	}
	if m != "exact" && m != "prefix" {
		ve.add(matchField, `must be "exact" or "prefix"`)
	}
	*match = m
	*props = normalizeEventProps(propsField, *props, ve)
}

// normalizeEventProps checks the properties of an event filter: up to
// MaxEventProps names, each with text, a number or true or false.
func normalizeEventProps(field string, in map[string]any, ve *ValidationError) map[string]any {
	if len(in) == 0 {
		return nil
	}
	if len(in) > MaxEventProps {
		ve.add(field, "at most %d properties", MaxEventProps)
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		key := strings.TrimSpace(k)
		if !EventPropKeyRe.MatchString(key) {
			ve.add(field+"."+k, "names are up to 64 letters, digits and _ . -")
			continue
		}
		switch x := v.(type) {
		case string:
			x = strings.TrimSpace(x)
			if x == "" || utf8.RuneCountInString(x) > MaxPropValue {
				ve.add(field+"."+k, "must be 1 to %d characters", MaxPropValue)
				continue
			}
			out[key] = x
		case float64, bool:
			out[key] = x
		default:
			ve.add(field+"."+k, "must be text, a number, true or false")
		}
	}
	return out
}
