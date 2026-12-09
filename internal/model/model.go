// Package model holds the domain types shared by the store, the HTTP API and
// the inbox resolver, together with input validation.
package model

import (
	"encoding/json"
	"time"
)

// Display types decide how a client presents a notification.
const (
	DisplayInbox  = "inbox"  // only listed in the inbox (bell)
	DisplayToast  = "toast"  // short popup, shown once
	DisplayBanner = "banner" // bar across the top until dismissed
	DisplayModal  = "modal"  // dialog until dismissed or acted on
)

// Displays lists every display type in a stable order.
var Displays = []string{DisplayInbox, DisplayToast, DisplayBanner, DisplayModal}

// Levels lists the severity levels in a stable order.
var Levels = []string{"info", "success", "warning", "error"}

// Formats lists the accepted body formats.
var Formats = []string{"text", "markdown"}

// Statuses a notification can be in. They are derived, never stored.
const (
	StatusDraft     = "draft"
	StatusScheduled = "scheduled"
	StatusActive    = "active"
	StatusExpired   = "expired"
	StatusArchived  = "archived"
)

// App is one of your applications. Clients read with its public key and
// servers publish with its secret key.
type App struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	PublicKey      string   `json:"publicKey"`
	SecretHint     string   `json:"secretHint"`
	AllowedOrigins []string `json:"allowedOrigins"`
	// RequireSignedUsers makes clients prove user IDs with UserSignature.
	RequireSignedUsers bool   `json:"requireSignedUsers"`
	SigningSecret      string `json:"signingSecret"`
	FCM                AppFCM `json:"fcm"`
	// SMTP is the app's own mail server, when it has one.
	SMTP AppSMTP `json:"smtp"`
	// Appearance holds default display settings per display type.
	Appearance AppAppearance `json:"appearance"`
	// Analytics holds the site statistics settings.
	Analytics AppAnalytics `json:"analytics"`
	// Delivery holds the quiet hours and the daily cap.
	Delivery  AppDelivery `json:"delivery"`
	CreatedAt time.Time   `json:"createdAt"`
	UpdatedAt time.Time   `json:"updatedAt"`
	Counts    AppCounts   `json:"counts"`
}

// AppFCM describes the Firebase project an app sends FCM pushes with.
type AppFCM struct {
	Configured  bool   `json:"configured"`
	ProjectID   string `json:"projectId,omitempty"`
	ClientEmail string `json:"clientEmail,omitempty"`
}

// AppSMTP describes the mail server an app sends its emails through. The
// password is never part of it.
type AppSMTP struct {
	Configured  bool   `json:"configured"`
	Host        string `json:"host,omitempty"`
	Port        int    `json:"port,omitempty"`
	Security    string `json:"security,omitempty"`
	Username    string `json:"username,omitempty"`
	HasPassword bool   `json:"hasPassword,omitempty"`
	From        string `json:"from,omitempty"`
	FromName    string `json:"fromName,omitempty"`
}

// Roles of the people who use the admin panel.
const (
	RoleOwner  = "owner"  // the built-in account: everything
	RoleAdmin  = "admin"  // everything, like the owner
	RoleEditor = "editor" // sends and manages notifications, segments and automations; sees statistics
	RoleViewer = "viewer" // looks, changes nothing
)

// MemberRoles are the roles a member can be given.
var MemberRoles = []string{RoleAdmin, RoleEditor, RoleViewer}

// Key scopes.
const (
	ScopePublish = "publish" // create and preview notifications
	ScopeManage  = "manage"  // list, read, change, archive and delete notifications
)

// Scopes lists every key scope.
var Scopes = []string{ScopePublish, ScopeManage}

// APIKey is a named, scoped key for one app's management API.
type APIKey struct {
	ID         string     `json:"id"`
	App        string     `json:"app"`
	Name       string     `json:"name"`
	Hint       string     `json:"hint"`
	Scopes     []string   `json:"scopes"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  *time.Time `json:"expiresAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
}

// Active reports whether the key can be used at time now.
func (k *APIKey) Active(now time.Time) bool {
	return k.RevokedAt == nil && (k.ExpiresAt == nil || k.ExpiresAt.After(now))
}

// AppCounts summarises the notifications of an app by status.
type AppCounts struct {
	Active    int `json:"active"`
	Scheduled int `json:"scheduled"`
	Draft     int `json:"draft"`
	Total     int `json:"total"`
}

// Action is a button on a notification.
type Action struct {
	ID    string `json:"id,omitempty"`
	Label string `json:"label"`
	URL   string `json:"url,omitempty"`
}

// Translation overrides the text of a notification for one locale.
// Actions holds button labels by index.
type Translation struct {
	Title   string   `json:"title,omitempty"`
	Body    string   `json:"body,omitempty"`
	Actions []string `json:"actions,omitempty"`
}

// Target narrows who receives a notification. Empty fields do not restrict.
type Target struct {
	Users     []string `json:"users"`
	Platforms []string `json:"platforms"`
	Locales   []string `json:"locales"`
	Tags      []string `json:"tags"`
	// TagsMatch is how Tags match a client's tags: "any" (the default,
	// kept as "") is one of them, "all" is every one.
	TagsMatch  string `json:"tagsMatch,omitempty"`
	MinVersion string `json:"minVersion"`
	MaxVersion string `json:"maxVersion"`
	// Segment sends to the users of a saved segment, worked out when the
	// notification is created. It cannot be combined with Users.
	Segment string `json:"segment,omitempty"`
	// SegmentUsers is how many users the segment had then.
	SegmentUsers int `json:"segmentUsers,omitempty"`
}

// Notification is a stored notification as the management API returns it.
type Notification struct {
	ID           string                 `json:"id"`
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
	Dismissible  bool                   `json:"dismissible"`
	Inbox        bool                   `json:"inbox"`
	Appearance   Appearance             `json:"appearance"`
	// Variants are the other contents of an A/B test; empty without one.
	Variants []Variant `json:"variants"`
	Push     bool      `json:"push"`
	// Urgent pushes ignore the app's quiet hours and daily cap.
	Urgent   bool       `json:"urgent"`
	PushedAt *time.Time `json:"pushedAt"`
	// Automation is the automation that sent it, if any.
	Automation string     `json:"automation,omitempty"`
	Target     Target     `json:"target"`
	StartsAt   time.Time  `json:"startsAt"`
	EndsAt     *time.Time `json:"endsAt"`
	Draft      bool       `json:"draft"`
	ArchivedAt *time.Time `json:"archivedAt"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
	Status     string     `json:"status"`
	Stats      *Stats     `json:"stats,omitempty"`
}

// Stats counts unique users per interaction.
type Stats struct {
	Seen      int `json:"seen"`
	Read      int `json:"read"`
	Clicked   int `json:"clicked"`
	Dismissed int `json:"dismissed"`
	// Push messages delivered and failed, counted per device or chat.
	PushSent   int `json:"pushSent"`
	PushFailed int `json:"pushFailed"`
	// PushOpened counts push messages that were opened (clicked).
	PushOpened int `json:"pushOpened"`
}

// StatusAt derives the status of n at time now.
func (n *Notification) StatusAt(now time.Time) string {
	switch {
	case n.ArchivedAt != nil:
		return StatusArchived
	case n.Draft:
		return StatusDraft
	case n.StartsAt.After(now):
		return StatusScheduled
	case n.EndsAt != nil && !n.EndsAt.After(now):
		return StatusExpired
	default:
		return StatusActive
	}
}

// LiveAt reports whether clients should receive n at time now.
func (n *Notification) LiveAt(now time.Time) bool {
	return n.StatusAt(now) == StatusActive
}

// ToInput converts n back into an input, the starting point of a patch.
func (n *Notification) ToInput() NotificationInput {
	dismissible, inbox := n.Dismissible, n.Inbox
	starts := n.StartsAt
	in := NotificationInput{
		App:          n.App,
		Display:      n.Display,
		Level:        n.Level,
		Title:        n.Title,
		Body:         n.Body,
		Format:       n.Format,
		Translations: n.Translations,
		ImageURL:     n.ImageURL,
		URL:          n.URL,
		Actions:      n.Actions,
		Data:         n.Data,
		Priority:     n.Priority,
		Appearance:   n.Appearance,
		Variants:     n.Variants,
		Dismissible:  &dismissible,
		Inbox:        &inbox,
		Push:         n.Push,
		Urgent:       n.Urgent,
		Target:       n.Target,
		StartsAt:     &starts,
		Draft:        n.Draft,
	}
	if n.EndsAt != nil {
		e := *n.EndsAt
		in.EndsAt = &e
	}
	return in
}

// Event types a client reports about a notification.
const (
	EventSeen    = "seen"
	EventRead    = "read"
	EventClick   = "click"
	EventDismiss = "dismiss"
)

// UserState is what one user has done with one notification.
type UserState struct {
	Seen      bool `json:"seen"`
	Read      bool `json:"read"`
	Clicked   bool `json:"clicked"`
	Dismissed bool `json:"dismissed"`
}

// ClientContext describes the user and device asking for its inbox.
type ClientContext struct {
	User     string
	Platform string
	Locale   string
	Version  string
	Tags     []string
}

// DayCount is one bucket of a daily activity series.
type DayCount struct {
	Day       string `json:"day"` // YYYY-MM-DD, UTC
	Seen      int    `json:"seen"`
	Read      int    `json:"read"`
	Clicked   int    `json:"clicked"`
	Dismissed int    `json:"dismissed"`
}

// AppAnalytics holds an app's site statistics settings.
type AppAnalytics struct {
	// Enabled lets clients send page views and events.
	Enabled bool `json:"enabled"`
	// AttributionHours is how long after clicking a notification a user's
	// events count as conversions of it.
	AttributionHours int `json:"attributionHours"`
}

// DefaultAttributionHours is used when an app sets none.
const DefaultAttributionHours = 24
