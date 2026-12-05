package push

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
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Webhook formats.
const (
	FormatDiscord = "discord"
	FormatSlack   = "slack"
	FormatJSON    = "json"
)

// WebhookFormats lists the formats a webhook can use.
var WebhookFormats = []string{FormatDiscord, FormatSlack, FormatJSON}

// WebhookConfig is what a webhook subscription keeps besides its URL.
type WebhookConfig struct {
	Format string `json:"format"`
	// Secret signs JSON webhooks (X-NotifyCenter-Signature).
	Secret string `json:"secret,omitempty"`
	// Targeted also sends notifications aimed at specific users.
	Targeted bool `json:"targeted,omitempty"`
}

// WebhookButton is a link shown under the message.
type WebhookButton struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// WebhookMessage is one notification as a webhook receives it.
type WebhookMessage struct {
	Event       string          `json:"event"` // "notification" or "ping"
	ID          string          `json:"id"`
	App         string          `json:"app"`
	AppName     string          `json:"appName"`
	Display     string          `json:"display,omitempty"`
	Level       string          `json:"level,omitempty"`
	Title       string          `json:"title"`
	Text        string          `json:"text"`
	HTML        string          `json:"html,omitempty"`
	Locale      string          `json:"locale,omitempty"`
	Dir         string          `json:"dir,omitempty"`
	URL         string          `json:"url,omitempty"`
	ImageURL    string          `json:"imageUrl,omitempty"`
	Buttons     []WebhookButton `json:"buttons,omitempty"`
	Data        json.RawMessage `json:"data,omitempty"`
	TargetUsers []string        `json:"targetUsers,omitempty"`
	StartsAt    *time.Time      `json:"startsAt,omitempty"`
	DeliveryID  string          `json:"delivery,omitempty"`
}

// Webhooks posts notifications to Discord, Slack or any HTTP endpoint.
type Webhooks struct {
	Client *http.Client
	Now    func() time.Time
}

// ValidateWebhookURL checks a webhook address.
func ValidateWebhookURL(raw string) error {
	if len(raw) > 2048 {
		return errors.New("the URL is too long")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return errors.New("use an http:// or https:// URL")
	}
	return nil
}

// GuessFormat picks the format from a Discord or Slack webhook URL.
func GuessFormat(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return FormatJSON
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case (host == "discord.com" || host == "discordapp.com" || strings.HasSuffix(host, ".discord.com")) && strings.HasPrefix(u.Path, "/api/webhooks/"):
		return FormatDiscord
	case host == "hooks.slack.com":
		return FormatSlack
	}
	return FormatJSON
}

// WebhookLabel is a short, secret-free name for a webhook URL.
func WebhookLabel(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "webhook"
	}
	return u.Host
}

// Sign returns the X-NotifyCenter-Signature value for a JSON webhook:
// "sha256=" + hex(HMAC-SHA256(secret, timestamp + "." + body)).
func Sign(secret string, timestamp int64, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(timestamp, 10)))
	m.Write([]byte("."))
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

var levelColors = map[string]int{"info": 0x0b68cb, "success": 0x18794e, "warning": 0xe5a000, "error": 0xcd2b31}

var levelEmoji = map[string]string{"success": "✅", "warning": "⚠️", "error": "🚨"}

// Send posts one message.
func (h *Webhooks) Send(ctx context.Context, address string, cfg WebhookConfig, m WebhookMessage) Outcome {
	var body []byte
	switch cfg.Format {
	case FormatDiscord:
		body = discordBody(m)
	case FormatSlack:
		body = slackBody(m)
	default:
		body, _ = json.Marshal(m)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return Outcome{Result: Gone, Err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "NotifyCenter-Webhook")
	if cfg.Format == FormatJSON || cfg.Format == "" {
		now := time.Now
		if h.Now != nil {
			now = h.Now
		}
		ts := now().Unix()
		req.Header.Set("X-NotifyCenter-Event", m.Event)
		req.Header.Set("X-NotifyCenter-Timestamp", strconv.FormatInt(ts, 10))
		if m.DeliveryID != "" {
			req.Header.Set("X-NotifyCenter-Delivery", m.DeliveryID)
		}
		if cfg.Secret != "" {
			req.Header.Set("X-NotifyCenter-Signature", Sign(cfg.Secret, ts, body))
		}
	}
	res, err := h.Client.Do(req)
	if err != nil {
		return Outcome{Result: Retry, Err: fmt.Errorf("webhook: %w", redactURL(err, address))}
	}
	defer res.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	o := Outcome{Status: res.StatusCode, RetryAfter: retryAfter(res.Header)}
	text := strings.TrimSpace(string(answer))
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		o.Result = Delivered
		return o
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusRequestTimeout || res.StatusCode >= 500:
		o.Result = Retry
		if cfg.Format == FormatDiscord && o.RetryAfter == 0 {
			var r struct {
				RetryAfter float64 `json:"retry_after"`
			}
			if json.Unmarshal(answer, &r) == nil && r.RetryAfter > 0 {
				o.RetryAfter = time.Duration(r.RetryAfter * float64(time.Second))
			}
		}
	case res.StatusCode == http.StatusGone || res.StatusCode == http.StatusNotFound,
		cfg.Format == FormatDiscord && res.StatusCode == http.StatusUnauthorized:
		// The webhook was deleted on the other side.
		o.Result = Gone
	default:
		o.Result = Rejected
	}
	o.Err = fmt.Errorf("webhook answered %d %s", res.StatusCode, Truncate(text, 200))
	return o
}

// redactURL keeps webhook URLs, which hold their secret, out of errors.
func redactURL(err error, address string) error {
	msg := strings.ReplaceAll(err.Error(), address, WebhookLabel(address))
	if u, perr := url.Parse(address); perr == nil {
		msg = strings.ReplaceAll(msg, u.Path, "/…")
	}
	return errors.New(msg)
}

func webURL(u string) string {
	if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
		return u
	}
	return ""
}

func discordBody(m WebhookMessage) []byte {
	desc := m.Text
	var links []string
	for _, b := range m.Buttons {
		if webURL(b.URL) != "" {
			links = append(links, "["+strings.NewReplacer("[", "(", "]", ")").Replace(b.Label)+"]("+b.URL+")")
		}
	}
	if len(links) > 0 {
		if desc != "" {
			desc += "\n\n"
		}
		desc += strings.Join(links, " · ")
	}
	embed := map[string]any{
		"title":       Truncate(m.Title, 256),
		"description": Truncate(desc, 4000),
		"color":       levelColors[m.Level],
		"footer":      map[string]string{"text": Truncate(m.AppName, 2048)},
	}
	if u := webURL(m.URL); u != "" {
		embed["url"] = u
	}
	if u := webURL(m.ImageURL); u != "" {
		embed["image"] = map[string]string{"url": u}
	}
	if m.StartsAt != nil {
		embed["timestamp"] = m.StartsAt.UTC().Format(time.RFC3339)
	}
	out, _ := json.Marshal(map[string]any{
		"username":         Truncate(m.AppName, 80),
		"embeds":           []any{embed},
		"allowed_mentions": map[string]any{"parse": []string{}},
	})
	return out
}

// slackEscape escapes text for Slack's mrkdwn.
func slackEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func slackBody(m WebhookMessage) []byte {
	title := slackEscape(m.Title)
	if emoji := levelEmoji[m.Level]; emoji != "" {
		title = emoji + " " + title
	}
	text := "*" + title + "*"
	if m.Text != "" {
		text += "\n" + slackEscape(m.Text)
	}
	blocks := []any{map[string]any{"type": "section", "text": map[string]string{"type": "mrkdwn", "text": Truncate(text, 2900)}}}
	if u := webURL(m.ImageURL); u != "" {
		blocks = append(blocks, map[string]any{"type": "image", "image_url": u, "alt_text": Truncate(m.Title, 1900)})
	}
	var buttons []any
	if u := webURL(m.URL); u != "" {
		buttons = append(buttons, map[string]any{"type": "button", "text": map[string]string{"type": "plain_text", "text": "Open"}, "url": u, "style": "primary"})
	}
	for _, b := range m.Buttons {
		if u := webURL(b.URL); u != "" && len(buttons) < 5 {
			buttons = append(buttons, map[string]any{"type": "button", "text": map[string]string{"type": "plain_text", "text": Truncate(b.Label, 75)}, "url": u})
		}
	}
	if len(buttons) > 0 {
		blocks = append(blocks, map[string]any{"type": "actions", "elements": buttons})
	}
	blocks = append(blocks, map[string]any{"type": "context", "elements": []any{map[string]string{"type": "mrkdwn", "text": slackEscape(m.AppName)}}})
	out, _ := json.Marshal(map[string]any{"text": Truncate(m.Title+"\n"+m.Text, 3000), "blocks": blocks, "unfurl_links": false})
	return out
}
