package push

import (
	"context"
	"strings"
	"sync"
	"time"
)

// Telegram's documented limits for bots: about 30 messages a second in
// total, one a second in a private chat and 20 a minute in a group or
// channel. The defaults stay a little below them.
const (
	TelegramRate         = 25
	TelegramPrivateGap   = time.Second
	TelegramGroupGap     = 3 * time.Second
	telegramChatMapLimit = 50000
)

// TelegramLimiter paces messages to Telegram: a token bucket for the whole
// bot, a minimum gap per chat, and a pause after Telegram answers 429.
type TelegramLimiter struct {
	Now        func() time.Time
	Rate       float64       // messages a second for the whole bot
	Burst      float64       // messages that may go at once
	PrivateGap time.Duration // between two messages to one private chat
	GroupGap   time.Duration // between two messages to one group or channel

	mu          sync.Mutex
	tokens      float64
	last        time.Time
	pausedUntil time.Time
	next        map[string]time.Time
}

// NewTelegramLimiter returns a limiter with Telegram's limits.
func NewTelegramLimiter(now func() time.Time) *TelegramLimiter {
	return &TelegramLimiter{Now: now, Rate: TelegramRate, Burst: TelegramRate, PrivateGap: TelegramPrivateGap, GroupGap: TelegramGroupGap}
}

// IsGroupChat reports whether a chat ID belongs to a group, supergroup or
// channel: those IDs are negative, and channels can be named @name.
func IsGroupChat(chat string) bool {
	return strings.HasPrefix(chat, "-") || strings.HasPrefix(chat, "@")
}

func (l *TelegramLimiter) refill(now time.Time) {
	if l.next == nil {
		l.next = map[string]time.Time{}
		l.tokens = l.Burst
		l.last = now
	}
	if d := now.Sub(l.last); d > 0 {
		l.tokens = min(l.Burst, l.tokens+d.Seconds()*l.Rate)
		l.last = now
	}
}

// Budget returns how many messages may go out now and, when none may,
// how long until the next one can.
func (l *TelegramLimiter) Budget() (int, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Now()
	l.refill(now)
	if now.Before(l.pausedUntil) {
		return 0, l.pausedUntil.Sub(now)
	}
	if l.tokens >= 1 {
		return int(l.tokens), 0
	}
	return 0, time.Duration((1 - l.tokens) / l.Rate * float64(time.Second))
}

// Reserve takes a slot for one message to chat. It returns the zero time
// when the message may go now, or the time when this chat can get the
// next one; nothing is taken then.
func (l *TelegramLimiter) Reserve(chat string) time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.Now()
	l.refill(now)
	at := l.pausedUntil
	if next := l.next[chat]; next.After(at) {
		at = next
	}
	if l.tokens < 1 {
		if t := now.Add(time.Duration((1 - l.tokens) / l.Rate * float64(time.Second))); t.After(at) {
			at = t
		}
	}
	if at.After(now) {
		return at
	}
	l.tokens--
	gap := l.PrivateGap
	if IsGroupChat(chat) {
		gap = l.GroupGap
	}
	if len(l.next) > telegramChatMapLimit {
		for c, t := range l.next {
			if !t.After(now) {
				delete(l.next, c)
			}
		}
	}
	l.next[chat] = now.Add(gap)
	return time.Time{}
}

// Wait blocks until a message to chat may go, and takes its slot. It is
// for messages that answer a person, such as bot replies.
func (l *TelegramLimiter) Wait(ctx context.Context, chat string) error {
	for {
		at := l.Reserve(chat)
		if at.IsZero() {
			return nil
		}
		t := time.NewTimer(at.Sub(l.Now()))
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
}

// Pause stops all messages for d, after Telegram answered 429.
func (l *TelegramLimiter) Pause(d time.Duration) {
	if d < time.Second {
		d = time.Second
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if until := l.Now().Add(d); until.After(l.pausedUntil) {
		l.pausedUntil = until
	}
}
