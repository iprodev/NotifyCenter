package server

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/iprodev/notifycenter/internal/push"
	"github.com/iprodev/notifycenter/internal/store"
)

// restartTelegram stops the running bot, if any, and starts it again with
// the current token. The bot uses long polling, so it needs no public URL.
func (s *Server) restartTelegram(ctx context.Context) {
	s.push.tgMu.Lock()
	if s.push.tgCancel != nil {
		s.push.tgCancel()
		s.push.tgCancel = nil
	}
	s.push.tgUsername, s.push.tgError, s.push.tgRunning = "", "", false
	token := s.telegramToken(ctx)
	if token == "" || s.runCtx == nil {
		s.push.tgMu.Unlock()
		return
	}
	botCtx, cancel := context.WithCancel(s.runCtx)
	s.push.tgCancel = cancel
	s.push.tgRunning = true
	s.push.tgMu.Unlock()
	go s.runTelegram(botCtx, token)
}

func (s *Server) setTelegramState(username, errText string) {
	s.push.tgMu.Lock()
	defer s.push.tgMu.Unlock()
	if username != "" {
		s.push.tgUsername = username
	}
	s.push.tgError = errText
}

func (s *Server) telegramState() (username, errText string, running bool) {
	s.push.tgMu.Lock()
	defer s.push.tgMu.Unlock()
	return s.push.tgUsername, s.push.tgError, s.push.tgRunning
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (s *Server) runTelegram(ctx context.Context, token string) {
	bot := s.telegram(token, true)
	backoff := 5 * time.Second
	var username string
	for {
		name, err := bot.GetMe(ctx)
		if err == nil {
			username = name
			break
		}
		if ctx.Err() != nil {
			return
		}
		s.setTelegramState("", err.Error())
		s.warnOnce("telegram-getme", "telegram bot", "error", err)
		if errors.Is(err, push.ErrTelegramToken) {
			backoff = 10 * time.Minute
		}
		if !sleepCtx(ctx, backoff) {
			return
		}
		backoff = min(backoff*2, 10*time.Minute)
	}
	s.setTelegramState(username, "")
	s.log.Info("telegram bot connected", "bot", "@"+username)
	if err := bot.DeleteWebhook(ctx); err != nil && ctx.Err() == nil {
		s.warnOnce("telegram-webhook", "telegram deleteWebhook", "error", err)
	}
	_ = bot.SetCommands(ctx, map[string]string{
		"start": "Connect this chat", "list": "What this chat receives", "stop": "Stop notifications", "id": "Show this chat's ID",
	}, "")
	_ = bot.SetCommands(ctx, map[string]string{
		"start": "اتصال این چت", "list": "این چت چه دریافت می‌کند", "stop": "توقف اعلان‌ها", "id": "نمایش شناسه‌ی چت",
	}, "fa")

	// The offset is kept in the database: Telegram only forgets updates
	// once a later getUpdates asks past them, so without it a restart would
	// handle the last batch again (a used /start link would then say it
	// has expired).
	offsetKey := "telegram_offset:" + username
	var offset int64
	if v, _ := s.store.GetMeta(ctx, offsetKey); v != "" {
		offset, _ = strconv.ParseInt(v, 10, 64)
	}
	for {
		updates, err := bot.GetUpdates(ctx, offset, telegramPollTimeout)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			s.setTelegramState("", err.Error())
			s.warnOnce("telegram-updates", "telegram getUpdates", "error", err)
			if !sleepCtx(ctx, 5*time.Second) {
				return
			}
			continue
		}
		s.setTelegramState(username, "")
		for _, u := range updates {
			offset = u.UpdateID + 1
			s.handleTelegramUpdate(ctx, bot, u)
		}
		if len(updates) > 0 {
			if err := s.store.SetMeta(ctx, offsetKey, strconv.FormatInt(offset, 10)); err != nil && ctx.Err() == nil {
				s.log.Warn("save telegram offset", "error", err)
			}
		}
	}
}

type tgText struct {
	help, connected, expired, stopped, nothing, list, chatID string
}

var tgTexts = map[string]tgText{
	"en": {
		help:      "👋 This bot delivers notifications from NotifyCenter apps.\n\nTo connect, open the Telegram link in your app. Commands: /list, /stop, /id.",
		connected: "✅ This chat now receives notifications from <b>%s</b>.\nSend /stop to stop them.",
		expired:   "⚠️ This link has expired or was already used. Get a new one from the app.",
		stopped:   "🔕 Done. This chat no longer receives notifications.",
		nothing:   "This chat receives no notifications.",
		list:      "This chat receives notifications from: %s",
		chatID:    "This chat's ID: <code>%s</code>",
	},
	"fa": {
		help:      "👋 این ربات اعلان‌های اپ‌های NotifyCenter را می‌رساند.\n\nبرای اتصال، لینک تلگرام را از داخل اپ باز کنید. دستورها: /list، /stop، /id.",
		connected: "✅ این چت از این پس اعلان‌های <b>%s</b> را دریافت می‌کند.\nبرای توقف /stop را بفرستید.",
		expired:   "⚠️ این لینک منقضی شده یا قبلاً استفاده شده است. از داخل اپ یک لینک تازه بگیرید.",
		stopped:   "🔕 انجام شد. این چت دیگر اعلانی دریافت نمی‌کند.",
		nothing:   "این چت هیچ اعلانی دریافت نمی‌کند.",
		list:      "این چت اعلان‌های این اپ‌ها را دریافت می‌کند: %s",
		chatID:    "شناسه‌ی این چت: <code>%s</code>",
	},
}

func (s *Server) handleTelegramUpdate(ctx context.Context, bot *push.Telegram, u push.TelegramUpdate) {
	if m := u.MyChatMember; m != nil {
		if st := m.NewChatMember.Status; st == "kicked" || st == "left" {
			chat := strconv.FormatInt(m.Chat.ID, 10)
			if n, err := s.store.DeleteChatSubscriptions(ctx, chat, false); err == nil && n > 0 {
				s.log.Info("telegram bot removed from chat; subscriptions deleted", "chat", chat, "count", n)
			}
		}
		return
	}
	msg := u.Message
	if msg == nil {
		msg = u.ChannelPost
	}
	if msg == nil {
		return
	}
	chat := strconv.FormatInt(msg.Chat.ID, 10)
	if msg.MigrateToChatID != 0 {
		_ = s.store.MoveChat(ctx, chat, strconv.FormatInt(msg.MigrateToChatID, 10))
		return
	}
	text := strings.TrimSpace(msg.Text)
	if !strings.HasPrefix(text, "/") {
		return
	}
	cmd, arg, _ := strings.Cut(text, " ")
	cmd = strings.ToLower(strings.SplitN(cmd, "@", 2)[0])
	arg = strings.TrimSpace(arg)
	lang := "en"
	if msg.From != nil && strings.HasPrefix(msg.From.LanguageCode, "fa") {
		lang = "fa"
	}
	t := tgTexts[lang]
	reply := func(text string) {
		if s.push.tgLimit.Wait(ctx, chat) != nil {
			return
		}
		if o := bot.SendMessage(ctx, chat, text, nil); o.Result != push.Delivered {
			s.warnOnce("telegram-reply", "telegram reply", "chat", chat, "error", o.String())
		}
	}

	switch cmd {
	case "/start":
		if arg == "" {
			reply(t.help)
			return
		}
		app, user, locale, err := s.store.ConsumeTelegramLink(ctx, arg)
		if err != nil {
			reply(t.expired)
			return
		}
		if strings.HasPrefix(locale, "fa") {
			t = tgTexts["fa"]
		} else if locale != "" {
			t = tgTexts["en"]
		}
		_, err = s.store.UpsertSubscription(ctx, store.Subscription{
			App: app, Kind: store.KindTelegram, Address: chat, User: user, Locale: locale, Label: msg.Chat.Name(),
		})
		if err != nil {
			s.warnOnce("telegram-link", "telegram link", "error", err)
			return
		}
		s.log.Info("telegram chat linked", "app", app, "chat", chat)
		reply(fmt.Sprintf(t.connected, html.EscapeString(s.store.AppName(ctx, app))))
	case "/stop":
		n, err := s.store.DeleteChatSubscriptions(ctx, chat, false)
		if err != nil {
			return
		}
		if n == 0 {
			reply(t.nothing)
		} else {
			reply(t.stopped)
		}
	case "/list":
		subs, err := s.store.ChatSubscriptions(ctx, chat)
		if err != nil {
			return
		}
		if len(subs) == 0 {
			reply(t.nothing)
			return
		}
		names := make([]string, len(subs))
		for i, sub := range subs {
			names[i] = "<b>" + html.EscapeString(s.store.AppName(ctx, sub.App)) + "</b>"
		}
		sep := ", "
		if lang == "fa" {
			sep = "، "
		}
		reply(fmt.Sprintf(t.list, strings.Join(names, sep)))
	case "/id":
		reply(fmt.Sprintf(t.chatID, chat))
	}
}
