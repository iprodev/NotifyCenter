package notifycenter

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// Properties returns what is known about a user, such as a name or a
// plan, as it was given: a string, a float64 or a bool. With the admin
// token, give the app.
func (c *Client) Properties(ctx context.Context, user, app string) (map[string]any, error) {
	var out struct {
		Props map[string]any `json:"props"`
	}
	if err := c.do(ctx, http.MethodGet, userPath(user, "/properties", app), nil, &out, "", true); err != nil {
		return nil, err
	}
	return out.Props, nil
}

// SetProperties sets properties of a user, for {{placeholders}} in
// notifications and for segments. Values are text, numbers or booleans;
// nil removes one. The others stay. It returns them all, as Properties
// does.
func (c *Client) SetProperties(ctx context.Context, user, app string, props map[string]any) (map[string]any, error) {
	var out struct {
		Props map[string]any `json:"props"`
	}
	if err := c.do(ctx, http.MethodPut, userPath(user, "/properties", app), props, &out, "", true); err != nil {
		return nil, err
	}
	return out.Props, nil
}

// UserEmail is the address a user's notifications are emailed to.
type UserEmail struct {
	User string `json:"user"`
	// Email comes back with most of it hidden; empty when there is none.
	Email      string `json:"email"`
	Subscribed bool   `json:"subscribed"`
	// Reason says why nothing changed, such as "unsubscribed".
	Reason string `json:"reason,omitempty"`
}

// EmailOptions go with an address.
type EmailOptions struct {
	// Locale is the language of the emails.
	Locale string   `json:"locale,omitempty"`
	Tags   []string `json:"tags,omitempty"`
	// Resubscribe sets an address again that unsubscribed, because the
	// user asked for email again.
	Resubscribe bool `json:"resubscribe,omitempty"`
}

// Email returns the user's address.
func (c *Client) Email(ctx context.Context, user, app string) (*UserEmail, error) {
	var out UserEmail
	if err := c.do(ctx, http.MethodGet, userPath(user, "/email", app), nil, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetEmail sets the address pushed notifications are also emailed to. A
// user has one; a new one replaces it.
func (c *Client) SetEmail(ctx context.Context, user, app, email string, o EmailOptions) (*UserEmail, error) {
	body := struct {
		Email string `json:"email"`
		EmailOptions
	}{email, o}
	var out UserEmail
	if err := c.do(ctx, http.MethodPut, userPath(user, "/email", app), body, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteEmail removes the user's address and returns how many were removed.
func (c *Client) DeleteEmail(ctx context.Context, user, app string) (int, error) {
	return c.removed(ctx, userPath(user, "/email", app))
}

// DeleteAnalytics removes the user's page views, events and properties,
// for example when the account is deleted. Daily totals keep their numbers.
func (c *Client) DeleteAnalytics(ctx context.Context, user, app string) (int, error) {
	return c.removed(ctx, userPath(user, "/analytics", app))
}

func (c *Client) removed(ctx context.Context, path string) (int, error) {
	var out struct {
		Removed int `json:"removed"`
	}
	if err := c.do(ctx, http.MethodDelete, path, nil, &out, "", true); err != nil {
		return 0, err
	}
	return out.Removed, nil
}

// EventCount is how often an event was credited to a notification.
type EventCount struct {
	Name   string  `json:"name"`
	Count  int     `json:"count"`
	Amount float64 `json:"amount"`
}

// VariantResult is how one version of an A/B test did.
type VariantResult struct {
	// Variant is 0 for A, the notification's own content.
	Variant int    `json:"variant"`
	Name    string `json:"name"`
	Title   string `json:"title"`
	Stats   struct {
		Seen      int `json:"seen"`
		Read      int `json:"read"`
		Clicked   int `json:"clicked"`
		Dismissed int `json:"dismissed"`
	} `json:"stats"`
	// The rates are per user who saw this version.
	ClickRate      float64      `json:"clickRate"`
	Conversions    int          `json:"conversions"`
	Amount         float64      `json:"amount"`
	ConversionRate float64      `json:"conversionRate"`
	Events         []EventCount `json:"events"`
}

// VariantReport compares the versions of an A/B test.
type VariantReport struct {
	Items []VariantResult `json:"items"`
	// Leader is the version that does best, or nil while it is too early
	// to say or when they tie.
	Leader  *int `json:"leader"`
	MinSeen int  `json:"minSeen"`
}

// Variants returns how each version of an A/B test did.
func (c *Client) Variants(ctx context.Context, id string) (*VariantReport, error) {
	var out VariantReport
	if err := c.do(ctx, http.MethodGet, "/v1/notifications/"+url.PathEscape(id)+"/variants", nil, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}

// PickVariant ends an A/B test: that version (0 keeps A) becomes the
// notification for everyone.
func (c *Client) PickVariant(ctx context.Context, id string, variant int) (*Notification, error) {
	var out Notification
	path := "/v1/notifications/" + url.PathEscape(id) + "/variants/" + strconv.Itoa(variant) + "/pick"
	if err := c.do(ctx, http.MethodPost, path, nil, &out, "", true); err != nil {
		return nil, err
	}
	return &out, nil
}
