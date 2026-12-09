// Package notifycenter is a Go client for the management API of
// NotifyCenter, a self-hosted in-app and push notification service.
//
//	nc := notifycenter.New("https://notify.example.com", os.Getenv("NOTIFYCENTER_SECRET"))
//	n, err := nc.Publish(ctx, notifycenter.Notification{
//		Title:  "Your order shipped",
//		URL:    "https://shop.example/orders/42",
//		Push:   true,
//		Target: notifycenter.Target{Users: []string{"42"}},
//	}, notifycenter.IdempotencyKey("order-42-shipped"))
//
// The key is an app's secret key (sk_…), a scoped API key of the app, or
// the admin token, which works for every app.
package notifycenter

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Version of this client.
const Version = "1.10.0"

// Display types.
const (
	DisplayInbox  = "inbox"
	DisplayToast  = "toast"
	DisplayBanner = "banner"
	DisplayModal  = "modal"
)

// Levels.
const (
	LevelInfo    = "info"
	LevelSuccess = "success"
	LevelWarning = "warning"
	LevelError   = "error"
)

// Client talks to one NotifyCenter server. It is safe for concurrent use.
type Client struct {
	server    string
	key       string
	http      *http.Client
	retries   int
	userAgent string
}

// Option configures a Client.
type Option func(*Client)

// WithHTTPClient sets the HTTP client. The default has a 15 second timeout.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http = h } }

// WithRetries sets how often a request is retried after a network error,
// 429 or 502–504. Only requests that are safe to repeat are retried:
// reads, updates, deletes and publishing with an idempotency key. Default 2.
func WithRetries(n int) Option { return func(c *Client) { c.retries = max(0, n) } }

// WithUserAgent sets the User-Agent header.
func WithUserAgent(ua string) Option { return func(c *Client) { c.userAgent = ua } }

// New returns a client for server, e.g. "https://notify.example.com".
func New(server, key string, opts ...Option) *Client {
	c := &Client{
		server: strings.TrimRight(server, "/"),
		key:    key,
		// A redirect is not followed: it would send the key somewhere else
		// or turn a POST into a GET. The answer says where it pointed.
		http: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		retries:   2,
		userAgent: "notifycenter-go/" + Version,
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// UserHash returns the hash a browser or app sends with the user ID when
// the app requires signed users: hex(HMAC-SHA256(signingSecret, userID)).
func UserHash(signingSecret, userID string) string {
	m := hmac.New(sha256.New, []byte(signingSecret))
	m.Write([]byte(userID))
	return hex.EncodeToString(m.Sum(nil))
}

// Bool returns a pointer to v, for Dismissible and Inbox.
func Bool(v bool) *bool { return &v }

// Int returns a pointer to v, for Appearance.Duration and Appearance.Delay.
func Int(v int) *int { return &v }

// Time returns a pointer to t, for StartsAt and EndsAt.
func Time(t time.Time) *time.Time { return &t }

// Action is a button.
type Action struct {
	ID    string `json:"id,omitempty"`
	Label string `json:"label"`
	// URL is https://…, /path or an app deep link.
	URL string `json:"url,omitempty"`
}

// Appearance sets how a toast, banner or modal is shown. Unset fields use
// the app's defaults for the display type.
type Appearance struct {
	// Position: toasts top-start, top-center, top-end, bottom-start,
	// bottom-center or bottom-end; banners top or bottom; modals center,
	// top or bottom.
	Position string `json:"position,omitempty"`
	// Size: small, medium or large.
	Size string `json:"size,omitempty"`
	// Duration in seconds before it closes by itself; Int(0) keeps it open
	// until closed. A banner or modal with a duration is shown only once.
	Duration *int `json:"duration,omitempty"`
	// Delay in seconds before it appears.
	Delay *int `json:"delay,omitempty"`
}

// Translation replaces the text for one locale. Actions holds button labels
// in the order of Notification.Actions.
type Translation struct {
	Title   string   `json:"title,omitempty"`
	Body    string   `json:"body,omitempty"`
	Actions []string `json:"actions,omitempty"`
}

// Target narrows who receives a notification. Empty fields do not restrict.
type Target struct {
	Users     []string `json:"users,omitempty"`
	Platforms []string `json:"platforms,omitempty"`
	Locales   []string `json:"locales,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	// TagsMatch is "any" (the default: one of Tags is enough) or "all".
	TagsMatch  string `json:"tagsMatch,omitempty"`
	MinVersion string `json:"minVersion,omitempty"`
	MaxVersion string `json:"maxVersion,omitempty"`
	// Segment sends to the users of a saved segment (its ID), worked out
	// when the notification is created. Not with Users.
	Segment string `json:"segment,omitempty"`
	// SegmentUsers is how many users the segment had then. Read only.
	SegmentUsers int `json:"segmentUsers,omitempty"`
}

// Stats counts unique users per interaction, and push messages per device
// or chat.
type Stats struct {
	Seen       int `json:"seen"`
	Read       int `json:"read"`
	Clicked    int `json:"clicked"`
	Dismissed  int `json:"dismissed"`
	PushSent   int `json:"pushSent"`
	PushFailed int `json:"pushFailed"`
	PushOpened int `json:"pushOpened"`
}

// Notification is what you publish and what the API returns. The fields
// below Draft are set by the server.
type Notification struct {
	// App is needed only with the admin token.
	App          string                 `json:"app,omitempty"`
	Display      string                 `json:"display,omitempty"`
	Level        string                 `json:"level,omitempty"`
	Title        string                 `json:"title"`
	Body         string                 `json:"body,omitempty"`
	Format       string                 `json:"format,omitempty"` // "text" or "markdown"
	Translations map[string]Translation `json:"translations,omitempty"`
	ImageURL     string                 `json:"imageUrl,omitempty"`
	// URL opens when the notification itself is clicked.
	URL     string          `json:"url,omitempty"`
	Actions []Action        `json:"actions,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	// Priority orders notifications, 0–100.
	Priority    int   `json:"priority,omitempty"`
	Dismissible *bool `json:"dismissible,omitempty"`
	Inbox       *bool `json:"inbox,omitempty"`
	// Appearance overrides the app's display settings for this one.
	Appearance *Appearance `json:"appearance,omitempty"`
	// Push also sends it as a push notification (Web Push, FCM, Telegram)
	// when it starts.
	Push     bool       `json:"push,omitempty"`
	Target   Target     `json:"target"`
	StartsAt *time.Time `json:"startsAt,omitempty"`
	EndsAt   *time.Time `json:"endsAt,omitempty"`
	// TTL is a shortcut for EndsAt, in seconds after StartsAt.
	TTL   int  `json:"ttl,omitempty"`
	Draft bool `json:"draft,omitempty"`
	// Urgent makes the push ignore the app's quiet hours and daily cap.
	Urgent bool `json:"urgent,omitempty"`
	// Variants makes it an A/B test: up to three other versions next to
	// the notification's own content.
	Variants []Variant `json:"variants,omitempty"`

	ID     string `json:"id,omitempty"`
	Status string `json:"status,omitempty"`
	// Automation is the automation that sent it, if one did.
	Automation string     `json:"automation,omitempty"`
	PushedAt   *time.Time `json:"pushedAt,omitempty"`
	ArchivedAt *time.Time `json:"archivedAt,omitempty"`
	CreatedAt  *time.Time `json:"createdAt,omitempty"`
	UpdatedAt  *time.Time `json:"updatedAt,omitempty"`
	Stats      *Stats     `json:"stats,omitempty"`
}

// Variant is another version of a notification in an A/B test. Fields
// left empty stay as in the notification itself.
type Variant struct {
	Title        string                 `json:"title,omitempty"`
	Body         string                 `json:"body,omitempty"`
	URL          string                 `json:"url,omitempty"`
	ImageURL     string                 `json:"imageUrl,omitempty"`
	Translations map[string]Translation `json:"translations,omitempty"`
}

// input strips the fields the server sets.
func (n Notification) input() Notification {
	n.ID, n.Status, n.Automation, n.PushedAt, n.ArchivedAt, n.CreatedAt, n.UpdatedAt, n.Stats = "", "", "", nil, nil, nil, nil, nil
	n.Target.SegmentUsers = 0
	return n
}

// FieldError describes one invalid field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Error is an error answer of the API. Status is 0 for network errors.
type Error struct {
	Status  int
	Code    string
	Message string
	Fields  []FieldError
}

func (e *Error) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "notifycenter: %s", e.Message)
	if e.Status > 0 {
		fmt.Fprintf(&b, " (%d %s)", e.Status, e.Code)
	}
	for _, f := range e.Fields {
		fmt.Fprintf(&b, "; %s: %s", f.Field, f.Message)
	}
	return b.String()
}

// IsNotFound reports whether err is a 404 from the API.
func IsNotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

// PublishOption changes how Publish and Broadcast send a notification.
type PublishOption func(*publishOptions)

type publishOptions struct{ idempotencyKey string }

// IdempotencyKey makes publishing safe to retry: the same key returns the
// notification created the first time instead of a second one.
func IdempotencyKey(key string) PublishOption {
	return func(o *publishOptions) { o.idempotencyKey = key }
}

// Publish creates a notification.
func (c *Client) Publish(ctx context.Context, n Notification, opts ...PublishOption) (*Notification, error) {
	var o publishOptions
	for _, f := range opts {
		f(&o)
	}
	var out Notification
	err := c.do(ctx, http.MethodPost, "/v1/notifications", n.input(), &out, o.idempotencyKey, o.idempotencyKey != "")
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Send publishes a notification to some of your users.
func (c *Client) Send(ctx context.Context, users []string, title, body string, opts ...PublishOption) (*Notification, error) {
	return c.Publish(ctx, Notification{Title: title, Body: body, Target: Target{Users: users}}, opts...)
}

// Broadcast publishes the same notification to several apps, or to every
// app when apps is empty. It needs the admin token. It returns one
// notification per app.
func (c *Client) Broadcast(ctx context.Context, apps []string, n Notification, opts ...PublishOption) ([]Notification, error) {
	var o publishOptions
	for _, f := range opts {
		f(&o)
	}
	in := n.input()
	in.App = ""
	body := struct {
		Notification
		Apps    []string `json:"apps,omitempty"`
		AllApps bool     `json:"allApps,omitempty"`
	}{Notification: in, Apps: apps, AllApps: len(apps) == 0}
	var out struct {
		Notifications []Notification `json:"notifications"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/notifications/broadcast", body, &out, o.idempotencyKey, o.idempotencyKey != ""); err != nil {
		return nil, err
	}
	return out.Notifications, nil
}

// SendToUser publishes a notification to one user: their inbox and, as a
// push, every browser, phone and Telegram chat they registered. With the
// admin token, set n.App.
func (c *Client) SendToUser(ctx context.Context, user string, n Notification, opts ...PublishOption) (*Notification, error) {
	return c.sendToUser(ctx, user, n, true, opts)
}

// SendToUserNoPush is SendToUser without push: the notification only goes
// to the user's inbox.
func (c *Client) SendToUserNoPush(ctx context.Context, user string, n Notification, opts ...PublishOption) (*Notification, error) {
	return c.sendToUser(ctx, user, n, false, opts)
}

func (c *Client) sendToUser(ctx context.Context, user string, n Notification, pushIt bool, opts []PublishOption) (*Notification, error) {
	var o publishOptions
	for _, f := range opts {
		f(&o)
	}
	in := n.input()
	app := in.App
	in.App = ""
	body := struct {
		Notification
		Push bool `json:"push"`
	}{Notification: in, Push: pushIt}
	var out Notification
	if err := c.do(ctx, http.MethodPost, userPath(user, "/notifications", app), body, &out, o.idempotencyKey, o.idempotencyKey != ""); err != nil {
		return nil, err
	}
	return &out, nil
}

func userPath(user, suffix, app string) string {
	p := "/v1/users/" + url.PathEscape(user) + suffix
	if app != "" {
		p += "?app=" + url.QueryEscape(app)
	}
	return p
}

// Device is a browser, app install, Telegram chat or webhook that gets
// push messages.
type Device struct {
	ID            string     `json:"id"`
	App           string     `json:"app"`
	Kind          string     `json:"kind"` // webpush, fcm, telegram or webhook
	User          string     `json:"user"`
	Owner         bool       `json:"owner"`
	Platform      string     `json:"platform"`
	Locale        string     `json:"locale"`
	Version       string     `json:"version"`
	Tags          []string   `json:"tags"`
	Label         string     `json:"label"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	LastSuccessAt *time.Time `json:"lastSuccessAt"`
	Failures      int        `json:"failures"`
	LastError     string     `json:"lastError"`
}

// Devices lists the devices of one user. app is needed only with the admin
// token.
func (c *Client) Devices(ctx context.Context, user, app string) ([]Device, error) {
	var out struct {
		Items []Device `json:"items"`
	}
	if err := c.do(ctx, http.MethodGet, userPath(user, "/devices", app), nil, &out, "", true); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// DeleteDevices removes every device of a user, for example when the
// account is deleted, and returns how many were removed.
func (c *Client) DeleteDevices(ctx context.Context, user, app string) (int, error) {
	var out struct {
		Removed int `json:"removed"`
	}
	if err := c.do(ctx, http.MethodDelete, userPath(user, "/devices", app), nil, &out, "", true); err != nil {
		return 0, err
	}
	return out.Removed, nil
}

// Event is something a user did, for site statistics: a purchase, a
// signup. Value is an amount such as revenue.
type Event struct {
	Name  string         `json:"name"`
	Props map[string]any `json:"props,omitempty"`
	Value *float64       `json:"value,omitempty"`
}

// Float returns a pointer to v, for Event.Value.
func Float(v float64) *float64 { return &v }

// Tracked is the answer to Track.
type Tracked struct {
	// Accepted is 0 when statistics are off for the app.
	Accepted int `json:"accepted"`
	// Notification is the notification the events were credited to: the
	// one the user clicked last, within the app's attribution window.
	Notification string `json:"notification"`
}

// Track records events of a user from your server, such as a confirmed
// purchase. They show in the app's statistics and count as conversions of
// the notification the user clicked last. app is needed only with the
// admin token.
func (c *Client) Track(ctx context.Context, app, user string, events ...Event) (*Tracked, error) {
	body := map[string]any{"user": user, "events": events}
	if app != "" {
		body["app"] = app
	}
	var out Tracked
	if err := c.do(ctx, http.MethodPost, "/v1/track", body, &out, "", false); err != nil {
		return nil, err
	}
	return &out, nil
}

// Conversions counts what a notification brought in.
type Conversions struct {
	Enabled          bool    `json:"enabled"`
	AttributionHours int     `json:"attributionHours"`
	Clicked          int     `json:"clicked"`
	Conversions      int     `json:"conversions"`
	Amount           float64 `json:"amount"`
	Rate             float64 `json:"rate"`
	Events           []struct {
		Name   string  `json:"name"`
		Count  int     `json:"count"`
		Amount float64 `json:"amount"`
	} `json:"events"`
}

// Conversions returns the events credited to a notification.
func (c *Client) Conversions(ctx context.Context, id string) (*Conversions, error) {
	var out Conversions
	if err := c.do(ctx, http.MethodGet, "/v1/notifications/"+url.PathEscape(id)+"/conversions", nil, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeliveryCounts summarises push deliveries.
type DeliveryCounts struct {
	Total     int `json:"total"`
	Delivered int `json:"delivered"`
	Failed    int `json:"failed"`
	Pending   int `json:"pending"`
	Opened    int `json:"opened"`
}

// Delivery is one push message to one device, chat or webhook.
type Delivery struct {
	ID           int64      `json:"id"`
	Subscription string     `json:"subscription"`
	Kind         string     `json:"kind"`
	User         string     `json:"user"`
	Owner        bool       `json:"owner"`
	Label        string     `json:"label"`
	Platform     string     `json:"platform"`
	Status       string     `json:"status"` // pending, delivered or failed
	Attempts     int        `json:"attempts"`
	Error        string     `json:"error"`
	CreatedAt    time.Time  `json:"createdAt"`
	DeliveredAt  *time.Time `json:"deliveredAt"`
	OpenedAt     *time.Time `json:"openedAt"`
}

// DeliveryReport tells where a notification was pushed.
type DeliveryReport struct {
	Summary    DeliveryCounts            `json:"summary"`
	ByKind     map[string]DeliveryCounts `json:"byKind"`
	Items      []Delivery                `json:"items"`
	NextCursor string                    `json:"nextCursor"`
}

// DeliveryOptions filters Deliveries.
type DeliveryOptions struct {
	Status string // pending, delivered, failed or opened
	Kind   string
	User   string
	Limit  int
	Cursor string
}

// Deliveries returns the delivery report of a notification.
func (c *Client) Deliveries(ctx context.Context, id string, o DeliveryOptions) (*DeliveryReport, error) {
	q := url.Values{}
	for k, v := range map[string]string{"status": o.Status, "kind": o.Kind, "user": o.User, "cursor": o.Cursor} {
		if v != "" {
			q.Set(k, v)
		}
	}
	if o.Limit > 0 {
		q.Set("limit", strconv.Itoa(o.Limit))
	}
	path := "/v1/notifications/" + url.PathEscape(id) + "/deliveries"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var out DeliveryReport
	if err := c.do(ctx, http.MethodGet, path, nil, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get returns one notification with its stats.
func (c *Client) Get(ctx context.Context, id string) (*Notification, error) {
	var out Notification
	if err := c.do(ctx, http.MethodGet, "/v1/notifications/"+url.PathEscape(id), nil, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListOptions filters List.
type ListOptions struct {
	App    string // only with the admin token
	Status string // active, scheduled, expired, draft or archived
	Query  string // text search
	Limit  int    // 1–100, default 50
	Cursor string // NextCursor of the previous page
}

// Page is one page of List.
type Page struct {
	Items      []Notification `json:"items"`
	NextCursor string         `json:"nextCursor"`
}

// List returns notifications, newest first.
func (c *Client) List(ctx context.Context, o ListOptions) (*Page, error) {
	q := url.Values{}
	for k, v := range map[string]string{"app": o.App, "status": o.Status, "q": o.Query, "cursor": o.Cursor} {
		if v != "" {
			q.Set(k, v)
		}
	}
	if o.Limit > 0 {
		q.Set("limit", strconv.Itoa(o.Limit))
	}
	path := "/v1/notifications"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var out Page
	if err := c.do(ctx, http.MethodGet, path, nil, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// All calls fn for every notification that matches o, page by page, until
// fn returns false or an error occurs.
func (c *Client) All(ctx context.Context, o ListOptions, fn func(Notification) bool) error {
	for {
		page, err := c.List(ctx, o)
		if err != nil {
			return err
		}
		for _, n := range page.Items {
			if !fn(n) {
				return nil
			}
		}
		if page.NextCursor == "" {
			return nil
		}
		o.Cursor = page.NextCursor
	}
}

// Update changes some fields, e.g. map[string]any{"title": "New", "endsAt": nil}.
func (c *Client) Update(ctx context.Context, id string, changes map[string]any) (*Notification, error) {
	var out Notification
	if err := c.do(ctx, http.MethodPatch, "/v1/notifications/"+url.PathEscape(id), changes, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// Archive hides a notification from users and keeps its stats.
func (c *Client) Archive(ctx context.Context, id string) (*Notification, error) {
	var out Notification
	if err := c.do(ctx, http.MethodPost, "/v1/notifications/"+url.PathEscape(id)+"/archive", nil, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// Unarchive brings an archived notification back.
func (c *Client) Unarchive(ctx context.Context, id string) (*Notification, error) {
	var out Notification
	if err := c.do(ctx, http.MethodPost, "/v1/notifications/"+url.PathEscape(id)+"/unarchive", nil, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete removes a notification and its stats.
func (c *Client) Delete(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/v1/notifications/"+url.PathEscape(id), nil, nil, "", true)
}

// Do calls the API directly, for anything this client has no method for:
//
//	var apps struct{ Items []struct{ ID string } }
//	err := nc.Do(ctx, http.MethodGet, "/v1/apps", nil, &apps)
//
// in is sent as JSON when not nil, and the answer is decoded into out when
// not nil. Calls other than POST are tried again after a network error.
func (c *Client) Do(ctx context.Context, method, path string, in, out any) error {
	return c.do(ctx, method, path, in, out, "", method != http.MethodPost)
}

func (c *Client) do(ctx context.Context, method, path string, in, out any, idempotencyKey string, safe bool) error {
	var payload []byte
	if in != nil {
		var err error
		if payload, err = json.Marshal(in); err != nil {
			return err
		}
	}
	for attempt := 0; ; attempt++ {
		retry, err := c.once(ctx, method, path, payload, out, idempotencyKey)
		if err == nil || !retry || !safe || attempt >= c.retries {
			return err
		}
		wait := time.Duration(250<<attempt) * time.Millisecond
		var e *Error
		if errors.As(err, &e) && e.Status == http.StatusTooManyRequests {
			wait = max(wait, time.Second)
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(wait):
		}
	}
}

func (c *Client) once(ctx context.Context, method, path string, payload []byte, out any, idempotencyKey string) (retry bool, err error) {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.server+path, body)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	res, err := c.http.Do(req)
	if err != nil {
		var ne net.Error
		retry := ctx.Err() == nil && (errors.As(err, &ne) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF))
		return retry, &Error{Code: "network", Message: err.Error()}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return true, &Error{Status: res.StatusCode, Code: "network", Message: err.Error()}
	}
	if res.StatusCode >= 300 {
		var env struct {
			Error struct {
				Code    string       `json:"code"`
				Message string       `json:"message"`
				Fields  []FieldError `json:"fields"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &env)
		e := &Error{Status: res.StatusCode, Code: env.Error.Code, Message: env.Error.Message, Fields: env.Error.Fields}
		if loc := res.Header.Get("Location"); res.StatusCode < 400 && loc != "" {
			e.Code, e.Message = "redirect", "the server redirects to "+loc+"; use the address it redirects to"
		}
		if e.Message == "" {
			e.Message = http.StatusText(res.StatusCode)
		}
		retry := res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusBadGateway ||
			res.StatusCode == http.StatusServiceUnavailable || res.StatusCode == http.StatusGatewayTimeout
		return retry, e
	}
	if out == nil || len(raw) == 0 {
		return false, nil
	}
	if b, ok := out.(*[]byte); ok {
		*b = raw
		return false, nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return false, fmt.Errorf("notifycenter: unexpected answer: %w", err)
	}
	return false, nil
}
