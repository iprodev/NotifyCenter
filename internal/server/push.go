package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/inbox"
	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/push"
	"github.com/iprodev/notifycenter/internal/store"
)

// Settings stored in the meta table.
const (
	metaVAPID           = "vapid_private"
	metaWebPushContact  = "webpush_contact"
	metaTelegramToken   = "telegram_bot_token"
	defaultPushContact  = "https://github.com/iprodev/NotifyCenter"
	maxPushAttempts     = 6
	maxPushFailures     = 5
	pushWorkers         = 8
	telegramLinkTTL     = 15 * time.Minute
	telegramPollTimeout = 50 * time.Second
)

// pushState holds the push delivery machinery.
type pushState struct {
	http        *http.Client // Web Push, FCM, Telegram sends
	longPoll    *http.Client // Telegram getUpdates
	vapid       *push.VAPID
	fcm         *push.FCM
	hosts       []string
	telegramAPI string

	saMu    sync.Mutex
	saCache map[string]cachedSA

	tgMu       sync.Mutex
	tgCancel   context.CancelFunc
	tgUsername string
	tgError    string
	tgRunning  bool

	logMu   sync.Mutex
	logSeen map[string]time.Time
}

type cachedSA struct {
	raw string
	sa  *push.ServiceAccount
}

func (s *Server) initPush(ctx context.Context) error {
	p := &s.push
	p.http = &http.Client{Timeout: 20 * time.Second}
	p.longPoll = &http.Client{Timeout: telegramPollTimeout + 25*time.Second}
	p.fcm = &push.FCM{Client: p.http}
	p.hosts = append(slices.Clone(push.DefaultPushHosts), s.cfg.PushHosts...)
	p.saCache = map[string]cachedSA{}
	p.logSeen = map[string]time.Time{}

	stored, err := s.store.GetMeta(ctx, metaVAPID)
	if err != nil {
		return err
	}
	if stored != "" {
		if p.vapid, err = push.ParseVAPID(stored); err == nil {
			return nil
		}
		s.log.Warn("stored Web Push key is unreadable; creating a new one", "error", err)
	}
	if p.vapid, err = push.GenerateVAPID(); err != nil {
		return err
	}
	return s.store.SetMeta(ctx, metaVAPID, p.vapid.PrivateKey())
}

// warnOnce logs a message at most once an hour per key, so a broken
// setup does not flood the log.
func (s *Server) warnOnce(key, msg string, args ...any) {
	s.push.logMu.Lock()
	last, ok := s.push.logSeen[key]
	if ok && time.Since(last) < time.Hour {
		s.push.logMu.Unlock()
		return
	}
	s.push.logSeen[key] = time.Now()
	s.push.logMu.Unlock()
	s.log.Warn(msg, args...)
}

func (s *Server) webPushContact(ctx context.Context) string {
	if s.cfg.WebPushContact != "" {
		return s.cfg.WebPushContact
	}
	if c, _ := s.store.GetMeta(ctx, metaWebPushContact); c != "" {
		return c
	}
	return defaultPushContact
}

func (s *Server) telegramToken(ctx context.Context) string {
	if s.cfg.TelegramBotToken != "" {
		return s.cfg.TelegramBotToken
	}
	t, _ := s.store.GetMeta(ctx, metaTelegramToken)
	return t
}

func (s *Server) telegram(token string, longPoll bool) *push.Telegram {
	client := s.push.http
	if longPoll {
		client = s.push.longPoll
	}
	return &push.Telegram{Token: token, API: s.push.telegramAPI, Client: client}
}

// serviceAccount returns the parsed FCM credentials of an app, cached.
func (s *Server) serviceAccount(ctx context.Context, app string) (*push.ServiceAccount, error) {
	raw, err := s.store.FCMCredentials(ctx, app)
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, errors.New("FCM is not set up for this app: add a Firebase service account in the admin panel")
	}
	s.push.saMu.Lock()
	defer s.push.saMu.Unlock()
	if c, ok := s.push.saCache[app]; ok && c.raw == raw {
		return c.sa, nil
	}
	sa, err := push.ParseServiceAccount([]byte(raw))
	if err != nil {
		return nil, err
	}
	s.push.saCache[app] = cachedSA{raw: raw, sa: sa}
	return sa, nil
}

// ---------------------------------------------------------------------------
// Queueing

// runPush queues and delivers push messages until ctx ends.
func (s *Server) runPush(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.pushKick:
		case <-tick.C:
		}
		s.pushOnce(ctx)
	}
}

func (s *Server) pushOnce(ctx context.Context) {
	if err := s.enqueuePush(ctx); err != nil && ctx.Err() == nil {
		s.warnOnce("enqueue", "push queue", "error", err)
	}
	for range 20 {
		jobs, err := s.store.DueJobs(ctx, 64)
		if err != nil {
			if ctx.Err() == nil {
				s.warnOnce("due", "push queue", "error", err)
			}
			return
		}
		if len(jobs) == 0 {
			return
		}
		apps := &appCache{s: s, apps: map[string]model.App{}}
		sem := make(chan struct{}, pushWorkers)
		var wg sync.WaitGroup
		for _, job := range jobs {
			sem <- struct{}{}
			wg.Add(1)
			go func(job store.PushJob) {
				defer func() { <-sem; wg.Done() }()
				s.deliver(ctx, job, apps)
			}(job)
		}
		wg.Wait()
		if ctx.Err() != nil {
			return
		}
	}
}

type appCache struct {
	s    *Server
	mu   sync.Mutex
	apps map[string]model.App
}

func (c *appCache) get(ctx context.Context, id string) (model.App, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if a, ok := c.apps[id]; ok {
		return a, nil
	}
	a, err := c.s.store.GetApp(ctx, id)
	if err == nil {
		c.apps[id] = a
	}
	return a, err
}

// enqueuePush queues every notification that should be pushed now for the
// subscriptions it targets.
func (s *Server) enqueuePush(ctx context.Context) error {
	idList, err := s.store.PendingPush(ctx, 20)
	if err != nil {
		return err
	}
	for _, id := range idList {
		n, err := s.store.GetNotification(ctx, id)
		if err != nil {
			return err
		}
		app, err := s.store.GetApp(ctx, n.App)
		if err != nil {
			return err
		}
		subs, err := s.store.AppSubscriptions(ctx, n.App)
		if err != nil {
			return err
		}
		var targets []string
		for _, sub := range subs {
			if pushTargets(app, n, sub) {
				targets = append(targets, sub.ID)
			}
		}
		if err := s.store.EnqueuePush(ctx, n.ID, targets); err != nil {
			return err
		}
		if len(targets) > 0 {
			s.log.Debug("push queued", "notification", n.ID, "subscriptions", len(targets))
		}
	}
	return nil
}

// pushTargets reports whether a subscription should receive a notification.
// Owner subscriptions receive everything the app pushes.
func pushTargets(app model.App, n model.Notification, sub store.Subscription) bool {
	if sub.Owner {
		return true
	}
	if len(n.Target.Users) > 0 {
		if sub.User == "" || !slices.Contains(n.Target.Users, sub.User) {
			return false
		}
		if app.RequireSignedUsers && strings.HasPrefix(sub.User, AnonymousPrefix) {
			return false
		}
	}
	return inbox.Matches(n.Target, model.ClientContext{
		User: sub.User, Platform: sub.Platform, Locale: sub.Locale, Version: sub.Version, Tags: sub.Tags,
	})
}

// ---------------------------------------------------------------------------
// Delivery

func (s *Server) deliver(ctx context.Context, job store.PushJob, apps *appCache) {
	n, err := s.store.GetNotification(ctx, job.NotificationID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !n.LiveAt(s.store.Now())) {
		_ = s.store.DropJob(ctx, job.ID)
		return
	}
	if err != nil {
		s.warnOnce("deliver", "push delivery", "error", err)
		return
	}
	sub, err := s.store.GetSubscription(ctx, job.SubscriptionID)
	if errors.Is(err, store.ErrNotFound) {
		_ = s.store.DropJob(ctx, job.ID)
		return
	}
	if err != nil {
		s.warnOnce("deliver", "push delivery", "error", err)
		return
	}
	app, err := apps.get(ctx, n.App)
	if err != nil {
		s.warnOnce("deliver", "push delivery", "error", err)
		return
	}
	o := s.sendPush(ctx, app, n, sub)
	s.record(ctx, job, sub, o)
}

func (s *Server) record(ctx context.Context, job store.PushJob, sub store.Subscription, o push.Outcome) {
	errText := ""
	if o.Err != nil {
		errText = o.Err.Error()
	}
	var err error
	switch o.Result {
	case push.Delivered:
		err = s.store.JobDelivered(ctx, job)
	case push.Gone:
		s.log.Info("push subscription is gone; removed", "subscription", sub.ID, "kind", sub.Kind, "reason", errText)
		err = s.store.JobGone(ctx, job)
	case push.Retry:
		if o.MigrateTo != "" {
			if err := s.store.MoveChat(ctx, sub.Address, o.MigrateTo); err != nil {
				s.warnOnce("migrate", "telegram chat migration", "error", err)
			}
			err = s.store.RetryJob(ctx, job, s.store.Now().Add(time.Second), "chat moved")
			break
		}
		if job.Attempts+1 >= maxPushAttempts {
			_, err = s.store.JobFailed(ctx, job, errText, true)
			break
		}
		wait := o.RetryAfter
		if wait <= 0 {
			wait = time.Duration(30<<job.Attempts) * time.Second
		}
		wait = min(wait, 30*time.Minute)
		err = s.store.RetryJob(ctx, job, s.store.Now().Add(wait), errText)
	case push.Rejected:
		var failures int
		failures, err = s.store.JobFailed(ctx, job, errText, true)
		if err == nil && failures >= maxPushFailures {
			s.log.Info("push subscription failed too often; removed", "subscription", sub.ID, "kind", sub.Kind, "error", errText)
			err = s.store.DeleteSubscription(ctx, sub.ID)
		}
	case push.ConfigError:
		s.warnOnce("config-"+sub.App+"-"+sub.Kind, "push setup problem", "app", sub.App, "kind", sub.Kind, "error", errText)
		_, err = s.store.JobFailed(ctx, job, errText, false)
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.warnOnce("record", "push bookkeeping", "error", err)
	}
}

// sendPush delivers one notification to one subscription.
func (s *Server) sendPush(ctx context.Context, app model.App, n model.Notification, sub store.Subscription) push.Outcome {
	item := inbox.ToItem(n, model.UserState{}, sub.Locale)
	ttl := 28 * 24 * time.Hour
	if n.EndsAt != nil {
		ttl = max(n.EndsAt.Sub(s.store.Now()), time.Minute)
	}
	urgent := n.Level == "warning" || n.Level == "error" || n.Display == model.DisplayModal

	switch sub.Kind {
	case store.KindWebPush:
		var ws push.Subscription
		ws.Endpoint = sub.Address
		if err := json.Unmarshal([]byte(sub.Keys), &ws.Keys); err != nil {
			return push.Outcome{Result: push.Gone, Err: errors.New("stored keys are unreadable")}
		}
		p := &push.WebPusher{Client: s.push.http, VAPID: s.push.vapid, Subject: s.webPushContact(ctx), Now: s.store.Now}
		return p.Send(ctx, ws, webPushPayload(app, n, item, sub), ttl, urgent)

	case store.KindFCM:
		sa, err := s.serviceAccount(ctx, app.ID)
		if err != nil {
			return push.Outcome{Result: push.ConfigError, Err: err}
		}
		data := map[string]string{
			"nc_id":      n.ID,
			"nc_app":     app.ID,
			"nc_level":   n.Level,
			"nc_display": n.Display,
			"nc_url":     item.URL,
			"nc_data":    string(n.Data),
		}
		return s.push.fcm.Send(ctx, sa, push.FCMMessage{
			Token: sub.Address, Title: push.Truncate(item.Title, 200), Body: push.Truncate(item.Text, 1000),
			ImageURL: item.ImageURL, Data: data, Urgent: urgent, TTL: ttl,
		})

	case store.KindTelegram:
		token := s.telegramToken(ctx)
		if token == "" {
			return push.Outcome{Result: push.ConfigError, Err: errors.New("no Telegram bot is set up")}
		}
		var buttons []push.TelegramButton
		if isWebURL(item.URL) {
			buttons = append(buttons, push.TelegramButton{Text: openLabel(sub.Locale), URL: item.URL})
		}
		for _, a := range item.Actions {
			if isWebURL(a.URL) && a.URL != item.URL {
				buttons = append(buttons, push.TelegramButton{Text: push.Truncate(a.Label, 60), URL: a.URL})
			}
		}
		text := push.TelegramText(n.Level, item.Title, item.Text, app.Name)
		return s.telegram(token, false).SendMessage(ctx, sub.Address, text, buttons)
	}
	return push.Outcome{Result: push.Gone, Err: errors.New("unknown subscription kind")}
}

func isWebURL(u string) bool {
	return strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")
}

func openLabel(locale string) string {
	switch strings.SplitN(locale, "-", 2)[0] {
	case "fa":
		return "باز کردن"
	case "ckb":
		return "کردنەوە"
	case "ar":
		return "فتح"
	case "sv":
		return "Öppna"
	case "de":
		return "Öffnen"
	case "tr":
		return "Aç"
	}
	return "Open"
}

// webPushPayload builds the JSON a service worker receives. It includes
// what the worker needs to report clicks for the user.
func webPushPayload(app model.App, n model.Notification, item inbox.Item, sub store.Subscription) []byte {
	p := map[string]any{
		"nc":      1,
		"id":      n.ID,
		"app":     app.ID,
		"appName": app.Name,
		"title":   push.Truncate(item.Title, 200),
		"body":    push.Truncate(item.Text, 1000),
		"level":   n.Level,
		"display": n.Display,
		"dir":     item.Dir,
		"lang":    item.Locale,
	}
	if item.URL != "" {
		p["url"] = item.URL
	}
	if item.ImageURL != "" {
		p["image"] = item.ImageURL
	}
	if len(n.Data) > 2 {
		p["data"] = n.Data
	}
	// Browsers show at most two buttons on a notification.
	var actions []map[string]string
	for _, a := range item.Actions {
		if len(actions) == 2 {
			break
		}
		actions = append(actions, map[string]string{"id": a.ID, "label": push.Truncate(a.Label, 40), "url": a.URL})
	}
	if len(actions) > 0 {
		p["actions"] = actions
	}
	if sub.Owner {
		p["owner"] = true
	}
	if !sub.Owner && sub.User != "" {
		track := map[string]string{"key": app.PublicKey, "user": sub.User}
		if app.RequireSignedUsers && !strings.HasPrefix(sub.User, AnonymousPrefix) {
			track["hash"] = ids.UserSignature(app.SigningSecret, sub.User)
		}
		p["track"] = track
	}
	out, _ := json.Marshal(p)
	if len(out) > push.MaxPayload {
		delete(p, "data")
		p["body"] = push.Truncate(item.Text, 300)
		out, _ = json.Marshal(p)
	}
	return out
}
