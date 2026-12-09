package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/iprodev/notifycenter/internal/version"
)

// Limits on notification content.
const (
	MaxTitle        = 200
	MaxBody         = 5000
	MaxActions      = 3
	MaxActionLabel  = 60
	MaxURL          = 2048
	MaxTranslations = 30
	MaxDataBytes    = 8 << 10
	MaxUsers        = 10000
	MaxUserID       = 128
	MaxListItems    = 50
	MaxTag          = 40
	MaxPriority     = 100
	MaxTTL          = 10 * 365 * 24 * 3600
)

// How target.tags match the tags a client sends.
const (
	TagsAny = "any" // one of them (the default)
	TagsAll = "all" // every one of them
)

var (
	appIDRe    = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,38}[a-z0-9])?$`)
	actionIDRe = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,40}$`)
	platformRe = regexp.MustCompile(`^[a-z0-9_-]{1,20}$`)
	localeRe   = regexp.MustCompile(`^[a-z]{2,3}(?:-[a-z0-9]{2,8}){0,2}$`)
	schemeRe   = regexp.MustCompile(`^[a-z][a-z0-9+.-]*$`)
)

// FieldError describes one invalid field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError collects every invalid field of an input.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Message
	}
	return "invalid input: " + strings.Join(parts, "; ")
}

func (e *ValidationError) add(field, format string, args ...any) {
	e.Fields = append(e.Fields, FieldError{Field: field, Message: fmt.Sprintf(format, args...)})
}

func (e *ValidationError) orNil() error {
	if len(e.Fields) == 0 {
		return nil
	}
	return e
}

// ValidAppID reports whether id can name an app.
func ValidAppID(id string) bool { return appIDRe.MatchString(id) }

// NormalizeLocale lowercases a BCP 47 tag and turns underscores into dashes.
func NormalizeLocale(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "_", "-"))
}

// ValidLocale reports whether s (already normalised) is an acceptable tag.
func ValidLocale(s string) bool { return localeRe.MatchString(s) }

// NormalizePlatform lowercases and trims a platform name.
func NormalizePlatform(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// ValidTag reports whether s can be used as a tag or a user ID. They may not
// contain commas or control characters, since clients send them as lists.
func validToken(s string, max int) bool {
	if s == "" || utf8.RuneCountInString(s) > max {
		return false
	}
	for _, r := range s {
		if r == ',' || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// ValidUserID reports whether s can identify a user.
func ValidUserID(s string) bool { return validToken(s, MaxUserID) }

// ValidTag reports whether s can be used as a tag.
func ValidTag(s string) bool { return validToken(s, MaxTag) && !strings.ContainsAny(s, " \t") }

// NotificationInput is the body of a create or update request.
type NotificationInput struct {
	App          string                 `json:"app"`
	Display      string                 `json:"display"`
	Level        string                 `json:"level"`
	Title        string                 `json:"title"`
	Body         string                 `json:"body"`
	Format       string                 `json:"format"`
	Translations map[string]Translation `json:"translations"`
	ImageURL     string                 `json:"imageUrl"`
	URL          string                 `json:"url"`
	Actions      []Action               `json:"actions"`
	Data         json.RawMessage        `json:"data"`
	Priority     int                    `json:"priority"`
	Dismissible  *bool                  `json:"dismissible"`
	Inbox        *bool                  `json:"inbox"`
	// Appearance overrides the app's display settings for this one.
	Appearance Appearance `json:"appearance"`
	// Variants turn the notification into an A/B test: each user gets the
	// notification's own content or one of these.
	Variants []Variant `json:"variants"`
	// Push also delivers the notification as a push message (Web Push,
	// FCM and Telegram) when it starts.
	Push bool `json:"push"`
	// Urgent makes the push ignore the app's quiet hours and daily cap.
	Urgent   bool       `json:"urgent"`
	Target   Target     `json:"target"`
	StartsAt *time.Time `json:"startsAt"`
	EndsAt   *time.Time `json:"endsAt"`
	// TTL is a shortcut for EndsAt, in seconds after StartsAt.
	TTL   int  `json:"ttl,omitempty"`
	Draft bool `json:"draft"`
	// Automation marks a notification sent by an automation; KeepUsers
	// keeps the users of a segment send on update. Set by the server.
	Automation string `json:"-"`
	KeepUsers  bool   `json:"-"`
}

// Normalize fills defaults, cleans values and validates the input. It must
// be called before an input is stored.
func (in *NotificationInput) Normalize(now time.Time) error {
	ve := &ValidationError{}

	in.App = strings.TrimSpace(in.App)
	if !ValidAppID(in.App) {
		ve.add("app", "must be an existing app id")
	}

	in.Display = strings.ToLower(strings.TrimSpace(in.Display))
	if in.Display == "" {
		in.Display = DisplayInbox
	}
	if !slices.Contains(Displays, in.Display) {
		ve.add("display", "must be one of %s", strings.Join(Displays, ", "))
	}

	in.Level = strings.ToLower(strings.TrimSpace(in.Level))
	if in.Level == "" {
		in.Level = "info"
	}
	if !slices.Contains(Levels, in.Level) {
		ve.add("level", "must be one of %s", strings.Join(Levels, ", "))
	}

	in.Format = strings.ToLower(strings.TrimSpace(in.Format))
	if in.Format == "" {
		in.Format = "text"
	}
	if !slices.Contains(Formats, in.Format) {
		ve.add("format", "must be text or markdown")
	}

	in.Title = strings.TrimSpace(in.Title)
	in.Body = strings.TrimSpace(strings.ReplaceAll(in.Body, "\r\n", "\n"))
	if in.Title == "" {
		ve.add("title", "is required")
	} else if utf8.RuneCountInString(in.Title) > MaxTitle {
		ve.add("title", "must be at most %d characters", MaxTitle)
	}
	if utf8.RuneCountInString(in.Body) > MaxBody {
		ve.add("body", "must be at most %d characters", MaxBody)
	}

	in.ImageURL = strings.TrimSpace(in.ImageURL)
	if in.ImageURL != "" {
		if u, err := url.Parse(in.ImageURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(in.ImageURL) > MaxURL {
			ve.add("imageUrl", "must be an http or https URL")
		}
	}

	in.URL = strings.TrimSpace(in.URL)
	if in.URL != "" && !SafeLinkURL(in.URL) {
		ve.add("url", "is not an allowed link")
	}

	if len(in.Actions) > MaxActions {
		ve.add("actions", "at most %d actions are allowed", MaxActions)
	}
	if in.Actions == nil {
		in.Actions = []Action{}
	}
	for i := range in.Actions {
		a := &in.Actions[i]
		a.ID = strings.TrimSpace(a.ID)
		a.Label = strings.TrimSpace(a.Label)
		a.URL = strings.TrimSpace(a.URL)
		field := fmt.Sprintf("actions[%d]", i)
		if a.Label == "" || utf8.RuneCountInString(a.Label) > MaxActionLabel {
			ve.add(field+".label", "is required and at most %d characters", MaxActionLabel)
		}
		if a.ID == "" {
			a.ID = fmt.Sprintf("action-%d", i+1)
		} else if !actionIDRe.MatchString(a.ID) {
			ve.add(field+".id", "may only contain letters, digits and _ . : -")
		}
		if a.URL != "" && !SafeLinkURL(a.URL) {
			ve.add(field+".url", "is not an allowed link")
		}
	}

	if len(in.Translations) > MaxTranslations {
		ve.add("translations", "at most %d translations are allowed", MaxTranslations)
	}
	if len(in.Translations) > 0 {
		clean := make(map[string]Translation, len(in.Translations))
		for loc, tr := range in.Translations {
			key := NormalizeLocale(loc)
			field := "translations." + loc
			if !ValidLocale(key) {
				ve.add(field, "is not a valid locale tag")
				continue
			}
			tr.Title = strings.TrimSpace(tr.Title)
			tr.Body = strings.TrimSpace(strings.ReplaceAll(tr.Body, "\r\n", "\n"))
			if utf8.RuneCountInString(tr.Title) > MaxTitle {
				ve.add(field+".title", "must be at most %d characters", MaxTitle)
			}
			if utf8.RuneCountInString(tr.Body) > MaxBody {
				ve.add(field+".body", "must be at most %d characters", MaxBody)
			}
			if len(tr.Actions) > len(in.Actions) {
				tr.Actions = tr.Actions[:len(in.Actions)]
			}
			for j := range tr.Actions {
				tr.Actions[j] = strings.TrimSpace(tr.Actions[j])
				if utf8.RuneCountInString(tr.Actions[j]) > MaxActionLabel {
					ve.add(fmt.Sprintf("%s.actions[%d]", field, j), "must be at most %d characters", MaxActionLabel)
				}
			}
			if tr.Title == "" && tr.Body == "" && len(tr.Actions) == 0 {
				continue
			}
			clean[key] = tr
		}
		in.Translations = clean
	}
	if in.Translations == nil {
		in.Translations = map[string]Translation{}
	}

	data := bytes.TrimSpace(in.Data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		in.Data = json.RawMessage("{}")
	} else {
		var obj map[string]any
		if err := json.Unmarshal(data, &obj); err != nil {
			ve.add("data", "must be a JSON object")
		} else {
			compact := &bytes.Buffer{}
			_ = json.Compact(compact, data)
			if compact.Len() > MaxDataBytes {
				ve.add("data", "must be at most %d bytes", MaxDataBytes)
			}
			in.Data = json.RawMessage(compact.Bytes())
		}
	}

	if in.Priority < 0 || in.Priority > MaxPriority {
		ve.add("priority", "must be between 0 and %d", MaxPriority)
	}

	if in.Dismissible == nil {
		t := true
		in.Dismissible = &t
	}
	if in.Display == DisplayInbox {
		t := true
		in.Inbox = &t
	} else if in.Inbox == nil {
		def := in.Display == DisplayToast
		in.Inbox = &def
	}

	in.Appearance.normalize(in.Display, "appearance", ve)
	in.Variants = normalizeVariants(in.Variants, ve)

	normalizeTarget(&in.Target, ve)

	if in.StartsAt == nil {
		t := now
		in.StartsAt = &t
	}
	starts := in.StartsAt.UTC().Truncate(time.Millisecond)
	in.StartsAt = &starts
	if in.TTL < 0 || in.TTL > MaxTTL {
		ve.add("ttl", "must be between 0 and %d seconds", MaxTTL)
	} else if in.TTL > 0 {
		e := starts.Add(time.Duration(in.TTL) * time.Second)
		in.EndsAt = &e
		in.TTL = 0
	}
	if in.EndsAt != nil {
		e := in.EndsAt.UTC().Truncate(time.Millisecond)
		in.EndsAt = &e
		if !e.After(starts) {
			ve.add("endsAt", "must be after startsAt")
		}
	}

	return ve.orNil()
}

func normalizeTarget(t *Target, ve *ValidationError) {
	t.Users = cleanList(t.Users, nil)
	t.Segment = strings.TrimSpace(t.Segment)
	t.SegmentUsers = 0
	if t.Segment != "" {
		if len(t.Users) > 0 {
			ve.add("target.segment", "send to users or to a segment, not both")
		}
		if !strings.HasPrefix(t.Segment, "seg_") || len(t.Segment) > 64 {
			ve.add("target.segment", "must be a segment ID")
		}
	}
	if len(t.Users) > MaxUsers {
		ve.add("target.users", "at most %d users are allowed", MaxUsers)
	}
	for _, u := range t.Users {
		if !ValidUserID(u) {
			ve.add("target.users", "user IDs must be 1 to %d characters without commas", MaxUserID)
			break
		}
	}

	t.Platforms = cleanList(t.Platforms, NormalizePlatform)
	for _, p := range t.Platforms {
		if !platformRe.MatchString(p) {
			ve.add("target.platforms", "%q is not a valid platform name", p)
			break
		}
	}
	if len(t.Platforms) > MaxListItems {
		ve.add("target.platforms", "at most %d platforms are allowed", MaxListItems)
	}

	t.Locales = cleanList(t.Locales, NormalizeLocale)
	for _, l := range t.Locales {
		if !ValidLocale(l) {
			ve.add("target.locales", "%q is not a valid locale tag", l)
			break
		}
	}
	if len(t.Locales) > MaxListItems {
		ve.add("target.locales", "at most %d locales are allowed", MaxListItems)
	}

	t.Tags = cleanList(t.Tags, nil)
	for _, tag := range t.Tags {
		if !ValidTag(tag) {
			ve.add("target.tags", "tags must be 1 to %d characters without commas or spaces", MaxTag)
			break
		}
	}
	if len(t.Tags) > MaxListItems {
		ve.add("target.tags", "at most %d tags are allowed", MaxListItems)
	}
	switch t.TagsMatch = strings.ToLower(strings.TrimSpace(t.TagsMatch)); t.TagsMatch {
	case "", TagsAny:
		t.TagsMatch = ""
	case TagsAll:
		if len(t.Tags) < 2 {
			t.TagsMatch = "" // one tag or none: all and any are the same
		}
	default:
		ve.add("target.tagsMatch", "must be any or all")
	}

	t.MinVersion = strings.TrimSpace(t.MinVersion)
	t.MaxVersion = strings.TrimSpace(t.MaxVersion)
	if t.MinVersion != "" && !version.Valid(t.MinVersion) {
		ve.add("target.minVersion", "is not a version number")
	}
	if t.MaxVersion != "" && !version.Valid(t.MaxVersion) {
		ve.add("target.maxVersion", "is not a version number")
	}
	if t.MinVersion != "" && t.MaxVersion != "" && version.Valid(t.MinVersion) && version.Valid(t.MaxVersion) &&
		version.Compare(t.MinVersion, t.MaxVersion) > 0 {
		ve.add("target.maxVersion", "must not be lower than minVersion")
	}
}

// cleanList trims, optionally maps, drops empties and de-duplicates while
// keeping order. It never returns nil.
func cleanList(in []string, norm func(string) string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if norm != nil {
			s = norm(s)
		}
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// SafeLinkURL reports whether u may be used as the link of an action. It
// accepts relative paths, web links, mail and phone links and app deep links,
// and rejects schemes that can run code.
func SafeLinkURL(u string) bool {
	if len(u) > MaxURL || strings.ContainsAny(u, "\x00\n\r\t") {
		return false
	}
	if strings.HasPrefix(u, "/") || strings.HasPrefix(u, "#") || strings.HasPrefix(u, "?") {
		// "//host" and "/\host" look relative but browsers open another site.
		return !strings.HasPrefix(u, "//") && !strings.Contains(u, "\\")
	}
	parsed, err := url.Parse(u)
	if err != nil || parsed.Scheme == "" {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if !schemeRe.MatchString(scheme) {
		return false
	}
	switch scheme {
	case "javascript", "data", "vbscript", "file", "blob", "about":
		return false
	case "http", "https":
		return parsed.Host != ""
	}
	return true
}

// AppInput is the body of an app create or update request.
type AppInput struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	AllowedOrigins     []string `json:"allowedOrigins"`
	RequireSignedUsers *bool    `json:"requireSignedUsers"`
	// Appearance replaces the default display settings when not nil.
	Appearance AppAppearance `json:"appearance"`
	// Analytics replaces the site statistics settings when not nil.
	Analytics *AppAnalytics `json:"analytics"`
	// Delivery replaces the quiet hours and the daily cap when not nil.
	Delivery *AppDelivery `json:"delivery"`
}

// Normalize validates an app input. When creating, the ID is required.
func (in *AppInput) Normalize(creating bool) error {
	ve := &ValidationError{}
	in.ID = strings.ToLower(strings.TrimSpace(in.ID))
	in.Name = strings.TrimSpace(in.Name)
	if creating && !ValidAppID(in.ID) {
		ve.add("id", "use 1 to 40 lowercase letters, digits and dashes")
	}
	if in.Name == "" {
		in.Name = in.ID
	}
	if utf8.RuneCountInString(in.Name) > 80 {
		ve.add("name", "must be at most 80 characters")
	}
	origins := cleanList(in.AllowedOrigins, func(s string) string { return strings.TrimRight(strings.ToLower(s), "/") })
	for _, o := range origins {
		if o == "*" {
			continue
		}
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" {
			ve.add("allowedOrigins", "%q must look like https://example.com", o)
			break
		}
	}
	if len(origins) > MaxListItems {
		ve.add("allowedOrigins", "at most %d origins are allowed", MaxListItems)
	}
	sort.Strings(origins)
	in.AllowedOrigins = origins
	if in.Appearance != nil {
		in.Appearance.normalize(ve)
	}
	if a := in.Analytics; a != nil {
		if a.AttributionHours == 0 {
			a.AttributionHours = DefaultAttributionHours
		}
		if a.AttributionHours < 1 || a.AttributionHours > 720 {
			ve.add("analytics.attributionHours", "must be between 1 and 720")
		}
	}
	if in.Delivery != nil {
		in.Delivery.normalize(ve)
	}
	return ve.orNil()
}

// KeyInput is the body of a key create request.
type KeyInput struct {
	Name          string   `json:"name"`
	Scopes        []string `json:"scopes"`
	ExpiresInDays int      `json:"expiresInDays"`
}

// Normalize validates a key input.
func (in *KeyInput) Normalize() error {
	ve := &ValidationError{}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		ve.add("name", "is required and at most 80 characters")
	}
	in.Scopes = cleanList(in.Scopes, strings.ToLower)
	if len(in.Scopes) == 0 {
		ve.add("scopes", "choose at least one of %s", strings.Join(Scopes, ", "))
	}
	for _, sc := range in.Scopes {
		if !slices.Contains(Scopes, sc) {
			ve.add("scopes", "%q is not a scope; use %s", sc, strings.Join(Scopes, ", "))
			break
		}
	}
	if in.ExpiresInDays < 0 || in.ExpiresInDays > 3650 {
		ve.add("expiresInDays", "must be between 0 (never) and 3650")
	}
	return ve.orNil()
}
