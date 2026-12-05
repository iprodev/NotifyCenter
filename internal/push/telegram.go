package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Telegram talks to the Telegram Bot API.
type Telegram struct {
	Token  string
	API    string // default https://api.telegram.org
	Client *http.Client
}

// TelegramChat is the chat part of a Telegram update.
type TelegramChat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// Name returns a readable name for the chat.
func (c TelegramChat) Name() string {
	switch {
	case c.Title != "":
		return c.Title
	case c.Username != "":
		return "@" + c.Username
	default:
		return strings.TrimSpace(c.FirstName + " " + c.LastName)
	}
}

// TelegramMessage is a message in an update.
type TelegramMessage struct {
	MessageID       int64        `json:"message_id"`
	Chat            TelegramChat `json:"chat"`
	Text            string       `json:"text"`
	MigrateToChatID int64        `json:"migrate_to_chat_id"`
	From            *struct {
		ID           int64  `json:"id"`
		LanguageCode string `json:"language_code"`
	} `json:"from"`
}

// TelegramUpdate is one update from getUpdates.
type TelegramUpdate struct {
	UpdateID     int64            `json:"update_id"`
	Message      *TelegramMessage `json:"message"`
	ChannelPost  *TelegramMessage `json:"channel_post"`
	MyChatMember *struct {
		Chat          TelegramChat `json:"chat"`
		NewChatMember struct {
			Status string `json:"status"`
		} `json:"new_chat_member"`
	} `json:"my_chat_member"`
}

// TelegramButton is an inline keyboard button that opens a URL.
type TelegramButton struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

type tgResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Parameters  struct {
		RetryAfter      int   `json:"retry_after"`
		MigrateToChatID int64 `json:"migrate_to_chat_id"`
	} `json:"parameters"`
}

// ErrTelegramToken means the bot token is wrong or revoked.
var ErrTelegramToken = errors.New("the Telegram bot token is not valid")

func (t *Telegram) call(ctx context.Context, method string, params any) (tgResponse, int, error) {
	api := t.API
	if api == "" {
		api = "https://api.telegram.org"
	}
	body, err := json.Marshal(params)
	if err != nil {
		return tgResponse{}, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(api, "/")+"/bot"+t.Token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return tgResponse{}, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := t.Client.Do(req)
	if err != nil {
		// The URL contains the token; never pass the raw error on.
		return tgResponse{}, 0, fmt.Errorf("telegram %s: network error", method)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	var r tgResponse
	if err := json.Unmarshal(raw, &r); err != nil {
		return r, res.StatusCode, fmt.Errorf("telegram %s: HTTP %d", method, res.StatusCode)
	}
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusNotFound {
		return r, res.StatusCode, ErrTelegramToken
	}
	if !r.OK {
		return r, res.StatusCode, fmt.Errorf("telegram %s: %s", method, r.Description)
	}
	return r, res.StatusCode, nil
}

// GetMe returns the bot's username.
func (t *Telegram) GetMe(ctx context.Context) (string, error) {
	r, _, err := t.call(ctx, "getMe", map[string]any{})
	if err != nil {
		return "", err
	}
	var me struct {
		Username string `json:"username"`
	}
	if err := json.Unmarshal(r.Result, &me); err != nil || me.Username == "" {
		return "", errors.New("telegram getMe: no username")
	}
	return me.Username, nil
}

// DeleteWebhook switches the bot to long polling.
func (t *Telegram) DeleteWebhook(ctx context.Context) error {
	_, _, err := t.call(ctx, "deleteWebhook", map[string]any{"drop_pending_updates": false})
	return err
}

// SetCommands sets the command menu shown in Telegram.
func (t *Telegram) SetCommands(ctx context.Context, commands map[string]string, language string) error {
	list := make([]map[string]string, 0, len(commands))
	for _, name := range []string{"start", "list", "stop", "id"} {
		if d, ok := commands[name]; ok {
			list = append(list, map[string]string{"command": name, "description": d})
		}
	}
	params := map[string]any{"commands": list}
	if language != "" {
		params["language_code"] = language
	}
	_, _, err := t.call(ctx, "setMyCommands", params)
	return err
}

// GetUpdates long-polls for updates after offset.
func (t *Telegram) GetUpdates(ctx context.Context, offset int64, timeout time.Duration) ([]TelegramUpdate, error) {
	r, _, err := t.call(ctx, "getUpdates", map[string]any{
		"offset":          offset,
		"timeout":         int(timeout.Seconds()),
		"allowed_updates": []string{"message", "channel_post", "my_chat_member"},
	})
	if err != nil {
		return nil, err
	}
	var updates []TelegramUpdate
	if err := json.Unmarshal(r.Result, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

// SendMessage sends an HTML-formatted message with optional link buttons.
func (t *Telegram) SendMessage(ctx context.Context, chatID, text string, buttons []TelegramButton) Outcome {
	params := map[string]any{
		"chat_id":              chatIDParam(chatID),
		"text":                 text,
		"parse_mode":           "HTML",
		"link_preview_options": map[string]bool{"is_disabled": true},
	}
	if len(buttons) > 0 {
		rows := make([][]TelegramButton, 0, len(buttons))
		for _, b := range buttons {
			rows = append(rows, []TelegramButton{b})
		}
		params["reply_markup"] = map[string]any{"inline_keyboard": rows}
	}
	r, status, err := t.call(ctx, "sendMessage", params)
	o := Outcome{Status: status, Err: err}
	switch {
	case err == nil:
		o.Result = Delivered
	case errors.Is(err, ErrTelegramToken):
		o.Result = ConfigError
	case status == 0:
		o.Result = Retry
	case status == http.StatusTooManyRequests:
		o.Result = Retry
		o.RetryAfter = time.Duration(r.Parameters.RetryAfter) * time.Second
	case r.Parameters.MigrateToChatID != 0:
		o.Result = Retry
		o.MigrateTo = strconv.FormatInt(r.Parameters.MigrateToChatID, 10)
	case status == http.StatusForbidden:
		// Blocked by the user, or removed from the group or channel.
		o.Result = Gone
	case status == http.StatusBadRequest && strings.Contains(strings.ToLower(r.Description), "chat not found"):
		o.Result = Gone
	case status >= 500:
		o.Result = Retry
	default:
		o.Result = Rejected
	}
	return o
}

// chatIDParam sends numeric IDs as numbers and @usernames as strings.
func chatIDParam(id string) any {
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return n
	}
	return id
}

// TelegramText formats a notification as Telegram HTML.
func TelegramText(level, title, body, appName string) string {
	icon := map[string]string{"info": "ℹ️", "success": "✅", "warning": "⚠️", "error": "⛔"}[level]
	var b strings.Builder
	if icon != "" {
		b.WriteString(icon + " ")
	}
	b.WriteString("<b>" + html.EscapeString(Truncate(title, 250)) + "</b>")
	if body = strings.TrimSpace(body); body != "" {
		b.WriteString("\n\n" + html.EscapeString(Truncate(body, 3200)))
	}
	if appName != "" {
		b.WriteString("\n\n<i>" + html.EscapeString(appName) + "</i>")
	}
	return b.String()
}
