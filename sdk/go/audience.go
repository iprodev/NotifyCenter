package notifycenter

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Condition is one rule of a segment. Type is active, inactive, new,
// visited, notVisited, did, didNot or prop.
type Condition struct {
	Type string `json:"type"`
	// Days is how far back to look; not used by prop.
	Days  int    `json:"days,omitempty"`
	Path  string `json:"path,omitempty"`
	Match string `json:"match,omitempty"` // "exact" (default) or "prefix"
	Event string `json:"event,omitempty"`
	// Min is how many times at least, for did.
	Min int `json:"min,omitempty"`
	// Key, Op and Value compare a user property: is, isNot, contains, gt,
	// lt, exists, notExists.
	Key   string `json:"key,omitempty"`
	Op    string `json:"op,omitempty"`
	Value string `json:"value,omitempty"`
}

// Rules say which users are in a segment. Match is "all" or "any".
type Rules struct {
	Match      string      `json:"match"`
	Conditions []Condition `json:"conditions"`
}

// Segment is a saved group of users, worked out from the statistics each
// time it is used. To send to one, put its ID in Target.Segment.
type Segment struct {
	ID    string `json:"id,omitempty"`
	App   string `json:"app,omitempty"`
	Name  string `json:"name"`
	Rules Rules  `json:"rules"`
	// Users is how many it has now, when asked for.
	Users     *int       `json:"users,omitempty"`
	CreatedAt *time.Time `json:"createdAt,omitempty"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
}

func withApp(path, app string) string {
	if app == "" {
		return path
	}
	return path + "?app=" + url.QueryEscape(app)
}

// Segments lists the app's segments, each with its number of users now.
// With the admin token, give the app.
func (c *Client) Segments(ctx context.Context, app string) ([]Segment, error) {
	q := url.Values{"count": {"1"}}
	if app != "" {
		q.Set("app", app)
	}
	var out struct {
		Items []Segment `json:"items"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/segments?"+q.Encode(), nil, &out, "", true); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// CreateSegment saves a segment. With the admin token, set s.App.
func (c *Client) CreateSegment(ctx context.Context, s Segment) (*Segment, error) {
	in := Segment{App: s.App, Name: s.Name, Rules: s.Rules}
	var out Segment
	if err := c.do(ctx, http.MethodPost, "/v1/segments", in, &out, "", false); err != nil {
		return nil, err
	}
	return &out, nil
}

// Segment returns a segment with its number of users and up to sample of
// their IDs (at most 1000).
func (c *Client) Segment(ctx context.Context, id string, sample int) (*Segment, []string, error) {
	var out struct {
		Segment Segment  `json:"segment"`
		Users   []string `json:"users"`
	}
	path := "/v1/segments/" + url.PathEscape(id) + "?users=" + strconv.Itoa(max(0, sample))
	if err := c.do(ctx, http.MethodGet, path, nil, &out, "", true); err != nil {
		return nil, nil, err
	}
	return &out.Segment, out.Users, nil
}

// UpdateSegment changes a segment's name, its rules, or both: "name" and
// "rules" in changes.
func (c *Client) UpdateSegment(ctx context.Context, id string, changes map[string]any) (*Segment, error) {
	var out Segment
	if err := c.do(ctx, http.MethodPatch, "/v1/segments/"+url.PathEscape(id), changes, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteSegment deletes a segment. Notifications already sent to it keep
// their users.
func (c *Client) DeleteSegment(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/v1/segments/"+url.PathEscape(id), nil, nil, "", true)
}

// Trigger starts an automation. Type is "event" (with Event), "pageview"
// (with Path and Match) or "inactive" (with Days).
type Trigger struct {
	Type  string `json:"type"`
	Event string `json:"event,omitempty"`
	Path  string `json:"path,omitempty"`
	Match string `json:"match,omitempty"`
	Days  int    `json:"days,omitempty"`
}

// Message is what an automation sends: the content of a notification.
type Message struct {
	Display      string                 `json:"display,omitempty"`
	Level        string                 `json:"level,omitempty"`
	Title        string                 `json:"title"`
	Body         string                 `json:"body,omitempty"`
	Format       string                 `json:"format,omitempty"`
	Translations map[string]Translation `json:"translations,omitempty"`
	ImageURL     string                 `json:"imageUrl,omitempty"`
	URL          string                 `json:"url,omitempty"`
	Actions      []Action               `json:"actions,omitempty"`
	Priority     int                    `json:"priority,omitempty"`
	Dismissible  *bool                  `json:"dismissible,omitempty"`
	Inbox        *bool                  `json:"inbox,omitempty"`
	Appearance   *Appearance            `json:"appearance,omitempty"`
	// Push also sends it to the user's devices.
	Push   bool `json:"push,omitempty"`
	Urgent bool `json:"urgent,omitempty"`
	// TTL ends each notification so many seconds after it is sent.
	TTL int `json:"ttl,omitempty"`
}

// Step is a follow-up of an automation, sent DelayMinutes after the
// message before it to the users who got that one.
type Step struct {
	DelayMinutes int     `json:"delayMinutes"`
	Notification Message `json:"notification"`
}

// Automation sends a notification to one user after something they did,
// or did not do.
type Automation struct {
	ID      string  `json:"id,omitempty"`
	App     string  `json:"app,omitempty"`
	Name    string  `json:"name"`
	Enabled *bool   `json:"enabled,omitempty"`
	Trigger Trigger `json:"trigger"`
	// DelayMinutes waits first, up to 30 days.
	DelayMinutes int `json:"delayMinutes"`
	// Unless is an event that cancels the send when the user does it
	// meanwhile.
	Unless string `json:"unless,omitempty"`
	// CooldownDays: a user gets it at most once in so many days. 7 when nil.
	CooldownDays *int    `json:"cooldownDays,omitempty"`
	Notification Message `json:"notification"`
	// Steps are follow-ups, up to 5.
	Steps []Step `json:"steps,omitempty"`

	// Set by the server.
	Sent       int        `json:"sent,omitempty"`
	Pending    int        `json:"pending,omitempty"`
	LastSentAt *time.Time `json:"lastSentAt,omitempty"`
	CreatedAt  *time.Time `json:"createdAt,omitempty"`
	UpdatedAt  *time.Time `json:"updatedAt,omitempty"`
}

// Automations lists the app's automations. With the admin token, give the app.
func (c *Client) Automations(ctx context.Context, app string) ([]Automation, error) {
	var out struct {
		Items []Automation `json:"items"`
	}
	if err := c.do(ctx, http.MethodGet, withApp("/v1/automations", app), nil, &out, "", true); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// CreateAutomation saves an automation. With the admin token, set a.App.
func (c *Client) CreateAutomation(ctx context.Context, a Automation) (*Automation, error) {
	a.ID, a.Sent, a.Pending, a.LastSentAt, a.CreatedAt, a.UpdatedAt = "", 0, 0, nil, nil, nil
	var out Automation
	if err := c.do(ctx, http.MethodPost, "/v1/automations", a, &out, "", false); err != nil {
		return nil, err
	}
	return &out, nil
}

// Automation returns one automation.
func (c *Client) Automation(ctx context.Context, id string) (*Automation, error) {
	var out Automation
	if err := c.do(ctx, http.MethodGet, "/v1/automations/"+url.PathEscape(id), nil, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateAutomation changes the fields in changes, such as "enabled",
// "delayMinutes" or "notification" (whose fields merge one by one).
func (c *Client) UpdateAutomation(ctx context.Context, id string, changes map[string]any) (*Automation, error) {
	var out Automation
	if err := c.do(ctx, http.MethodPatch, "/v1/automations/"+url.PathEscape(id), changes, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteAutomation deletes an automation and the sends that are waiting.
func (c *Client) DeleteAutomation(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/v1/automations/"+url.PathEscape(id), nil, nil, "", true)
}

// FunnelStep is a page viewed (Type "page", with Path and Match) or an
// event done (Type "event", with Event).
type FunnelStep struct {
	Type  string `json:"type"`
	Path  string `json:"path,omitempty"`
	Match string `json:"match,omitempty"`
	Event string `json:"event,omitempty"`
}

// Funnel counts how many visitors take two to six steps in order.
type Funnel struct {
	ID        string       `json:"id,omitempty"`
	App       string       `json:"app,omitempty"`
	Name      string       `json:"name"`
	Steps     []FunnelStep `json:"steps"`
	CreatedAt *time.Time   `json:"createdAt,omitempty"`
	UpdatedAt *time.Time   `json:"updatedAt,omitempty"`
}

// FunnelReport is a funnel with its numbers for a period.
type FunnelReport struct {
	Funnel
	Result struct {
		From string `json:"from"`
		To   string `json:"to"`
		// Visitors[i] took steps 1 to i+1, each after the one before.
		Visitors []int `json:"visitors"`
	} `json:"result"`
	// KeptDays is how long the page views and events it reads are kept.
	KeptDays int `json:"keptDays"`
}

// Funnels lists the app's funnels. With the admin token, give the app.
func (c *Client) Funnels(ctx context.Context, app string) ([]Funnel, error) {
	var out struct {
		Items []Funnel `json:"items"`
	}
	if err := c.do(ctx, http.MethodGet, withApp("/v1/funnels", app), nil, &out, "", true); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// CreateFunnel saves a funnel. With the admin token, set f.App.
func (c *Client) CreateFunnel(ctx context.Context, f Funnel) (*Funnel, error) {
	in := Funnel{App: f.App, Name: f.Name, Steps: f.Steps}
	var out Funnel
	if err := c.do(ctx, http.MethodPost, "/v1/funnels", in, &out, "", false); err != nil {
		return nil, err
	}
	return &out, nil
}

// FunnelReport returns a funnel with its numbers for the last days days
// (30 when 0).
func (c *Client) FunnelReport(ctx context.Context, id string, days int) (*FunnelReport, error) {
	path := "/v1/funnels/" + url.PathEscape(id)
	if days > 0 {
		path += "?days=" + strconv.Itoa(days)
	}
	var out FunnelReport
	if err := c.do(ctx, http.MethodGet, path, nil, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateFunnel changes a funnel's name and steps.
func (c *Client) UpdateFunnel(ctx context.Context, id string, f Funnel) (*Funnel, error) {
	in := Funnel{Name: f.Name, Steps: f.Steps}
	var out Funnel
	if err := c.do(ctx, http.MethodPatch, "/v1/funnels/"+url.PathEscape(id), in, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteFunnel deletes a funnel.
func (c *Client) DeleteFunnel(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/v1/funnels/"+url.PathEscape(id), nil, nil, "", true)
}

// Cohort is the users first seen in the seven days from Start.
type Cohort struct {
	Start string `json:"start"` // YYYY-MM-DD
	Users int    `json:"users"`
	// Returned[0] is that week (everyone), Returned[1] how many of them
	// were seen in the week after, and so on.
	Returned []int `json:"returned"`
}

// Retention returns weekly cohorts for the last weeks weeks (1 to 26; 8
// when 0). With the admin token, give the app.
func (c *Client) Retention(ctx context.Context, app string, weeks int) ([]Cohort, error) {
	q := url.Values{}
	if app != "" {
		q.Set("app", app)
	}
	if weeks > 0 {
		q.Set("weeks", strconv.Itoa(weeks))
	}
	var out struct {
		Weeks []Cohort `json:"weeks"`
	}
	path := "/v1/analytics/retention"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	if err := c.do(ctx, http.MethodGet, path, nil, &out, "", true); err != nil {
		return nil, err
	}
	return out.Weeks, nil
}

// ExportCSV downloads statistics as a CSV file that Excel and Google
// Sheets open. what is "days", "notifications", or a list of the report:
// page, entry, source, medium, campaign, device, browser, os, country,
// event, conversion. days is the period ending today (30 when 0).
func (c *Client) ExportCSV(ctx context.Context, app, what string, days int) ([]byte, error) {
	q := url.Values{"what": {what}}
	if app != "" {
		q.Set("app", app)
	}
	if days > 0 {
		q.Set("days", strconv.Itoa(days))
	}
	var out []byte
	if err := c.do(ctx, http.MethodGet, "/v1/export?"+q.Encode(), nil, &out, "", true); err != nil {
		return nil, err
	}
	return out, nil
}
