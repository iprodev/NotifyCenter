// Package push delivers notifications outside the app: Web Push to
// browsers, Firebase Cloud Messaging to Android and iOS apps, and Telegram
// messages through a bot. It only speaks the protocols; queueing, retries
// and bookkeeping live in the server.
package push

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Result is what happened to one delivery attempt.
type Result int

const (
	// Delivered means the push service accepted the message.
	Delivered Result = iota
	// Retry means a temporary failure; try again later.
	Retry
	// Gone means the subscription no longer exists and should be deleted.
	Gone
	// Rejected means this message failed for good; the subscription may
	// still work, but repeated rejections suggest it does not.
	Rejected
	// ConfigError means our own setup is wrong (credentials, bot token),
	// so the subscription is not to blame.
	ConfigError
)

func (r Result) String() string {
	switch r {
	case Delivered:
		return "delivered"
	case Retry:
		return "retry"
	case Gone:
		return "gone"
	case Rejected:
		return "rejected"
	case ConfigError:
		return "config_error"
	}
	return "unknown"
}

// Outcome describes one delivery attempt.
type Outcome struct {
	Result     Result
	Status     int           // HTTP status, 0 for network errors
	RetryAfter time.Duration // set by the push service, if it said so
	Err        error
	// MigrateTo is set when a Telegram group became a supergroup with a
	// new chat ID.
	MigrateTo string
}

func (o Outcome) String() string {
	if o.Err != nil {
		return fmt.Sprintf("%s (HTTP %d): %v", o.Result, o.Status, o.Err)
	}
	return fmt.Sprintf("%s (HTTP %d)", o.Result, o.Status)
}

// retryAfter parses a Retry-After header given in seconds.
func retryAfter(h http.Header) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// Truncate shortens s to at most n runes, ending with an ellipsis when cut.
func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n < 1 {
		return ""
	}
	return strings.TrimRight(string(r[:n-1]), " \n\t") + "…"
}
