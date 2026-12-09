package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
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
	metaOpenKey         = "push_open_key"
	metaPublicURL       = "public_url"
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
	hooks       *push.Webhooks
	mail        *push.Mailer
	smtpEnv     push.SMTPConfig // from NC_SMTP_HOST and friends, when set
	tgLimit     *push.TelegramLimiter
	tgKick      chan struct{}
	openKey     []byte // signs the delivery tokens in open links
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
	p.http = push.NewHTTPClient(20 * time.Second)
	p.longPoll = push.NewHTTPClient(telegramPollTimeout + 25*time.Second)
	p.fcm = &push.FCM{Client: p.http}
	p.hooks = &push.Webhooks{Client: p.http}
	p.mail = &push.Mailer{Now: s.store.Now}
	if s.cfg.SMTPHost != "" {
		c, err := s.smtpFromEnv()
		if err != nil {
			return fmt.Errorf("NC_SMTP settings: %w", err)
		}
		p.smtpEnv = c
	}
	p.tgLimit = push.NewTelegramLimiter(time.Now)
	p.tgKick = make(chan struct{}, 1)
	p.hosts = append(slices.Clone(push.DefaultPushHosts), s.cfg.PushHosts...)
	p.saCache = map[string]cachedSA{}
	p.logSeen = map[string]time.Time{}

	key, err := s.store.GetMeta(ctx, metaOpenKey)
	if err != nil {
		return err
	}
	if p.openKey, _ = hex.DecodeString(key); len(p.openKey) < 32 {
		p.openKey = make([]byte, 32)
		rand.Read(p.openKey)
		if err := s.store.SetMeta(ctx, metaOpenKey, hex.EncodeToString(p.openKey)); err != nil {
			return err
		}
	}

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
// Delivery tokens and open links

// deliveryToken identifies one delivery in open links and reports. It is
// signed, so it cannot be guessed or changed.
func (s *Server) deliveryToken(id int64) string {
	if id <= 0 {
		return ""
	}
	n := strconv.FormatInt(id, 36)
	m := hmac.New(sha256.New, s.push.openKey)
	m.Write([]byte("delivery:" + n))
	return n + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:12])
}

func (s *Server) parseDeliveryToken(tok string) (int64, bool) {
	n, _, ok := strings.Cut(tok, ".")
	if !ok || len(tok) > 64 {
		return 0, false
	}
	id, err := strconv.ParseInt(n, 36, 64)
	if err != nil || id <= 0 || !hmac.Equal([]byte(s.deliveryToken(id)), []byte(tok)) {
		return 0, false
	}
	return id, true
}

// publicURL is the address people reach this server at, used in open
// links. It comes from NC_PUBLIC_URL, the push settings, or the address of
// the first admin sign-in.
func (s *Server) publicURL(ctx context.Context) string {
	if s.cfg.PublicURL != "" {
		return s.cfg.PublicURL
	}
	u, _ := s.store.GetMeta(ctx, metaPublicURL)
	return u
}

// publicAddress reports whether base is an https address that people
// outside this machine and its network can reach.
func publicAddress(base string) bool {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || !strings.Contains(host, ".") && !strings.Contains(host, ":") {
		return false
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return a.IsGlobalUnicast() && !a.IsPrivate()
	}
	return true
}

// openLink returns a link that records the open of a delivery and then
// goes to the notification's link (action -1) or a button's link. It is
// empty when the server's public address is unknown or not usable for
// the channel.
func (s *Server) openLink(ctx context.Context, delivery int64, action int, httpsOnly bool) string {
	base := s.publicURL(ctx)
	if base == "" || delivery <= 0 {
		return ""
	}
	if httpsOnly && !publicAddress(base) {
		return ""
	}
	link := strings.TrimRight(base, "/") + "/v1/push/open/" + s.deliveryToken(delivery)
	if action >= 0 {
		link += "?a=" + strconv.Itoa(action)
	}
	return link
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
	select {
	case s.push.tgKick <- struct{}{}:
	default:
	}
	for range 20 {
		jobs, err := s.store.DueJobs(ctx, 64, false)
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
		var targets []store.Subscription
		for _, sub := range subs {
			if sub.Kind == store.KindWebhook {
				if !webhookWants(n, sub) {
					continue
				}
			} else if !n.Push {
				continue
			}
			if pushTargets(app, n, sub) {
				targets = append(targets, sub)
			}
		}
		targets = emailTargets(app.Delivery.Email, targets)
		if err := s.store.EnqueuePush(ctx, n.ID, targets); err != nil {
			return err
		}
		if len(targets) > 0 {
			s.log.Debug("push queued", "notification", n.ID, "subscriptions", len(targets))
		}
	}
	return nil
}

// webhookWants reports whether a webhook takes a notification: pushed
// ones, or every one that started after it was added when it takes all,
// and ones aimed at specific users only when it asked for them.
func webhookWants(n model.Notification, sub store.Subscription) bool {
	if !n.Push && !(sub.AllNotifications && !sub.CreatedAt.After(n.StartsAt)) {
		return false
	}
	if len(n.Target.Users) > 0 {
		var cfg push.WebhookConfig
		_ = json.Unmarshal([]byte(sub.Keys), &cfg)
		return cfg.Targeted
	}
	return true
}

// pushTargets reports whether a subscription should receive a notification.
// The owner's devices and chats receive what they or their app say:
// everything the app pushes, only notifications for everyone, or nothing
// but tests. Webhooks chose already (webhookWants).
func pushTargets(app model.App, n model.Notification, sub store.Subscription) bool {
	if sub.Kind == store.KindWebhook {
		return true
	}
	if sub.Owner {
		return model.OwnerWants(ownerReceives(app, sub), n)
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

// ownerReceives is what an owner subscription gets: its own choice, or
// its app's.
func ownerReceives(app model.App, sub store.Subscription) string {
	if sub.Receives != "" {
		return sub.Receives
	}
	return app.Delivery.OwnerDevices
}

// ---------------------------------------------------------------------------
// Delivery

// loadJob loads what a delivery needs. It ends deliveries that can no
// longer be sent and reports false for them, and on errors.
func (s *Server) loadJob(ctx context.Context, job store.PushJob, apps *appCache) (model.Notification, store.Subscription, model.App, bool) {
	var sub store.Subscription
	var app model.App
	n, err := s.store.GetNotification(ctx, job.NotificationID)
	if errors.Is(err, store.ErrNotFound) {
		return n, sub, app, false // deleted together with its deliveries
	}
	if err == nil && !n.LiveAt(s.store.Now()) {
		_ = s.store.DropJob(ctx, job, "the notification ended before it could be sent")
		return n, sub, app, false
	}
	if err != nil {
		s.warnOnce("deliver", "push delivery", "error", err)
		return n, sub, app, false
	}
	sub, err = s.store.GetSubscription(ctx, job.SubscriptionID)
	if errors.Is(err, store.ErrNotFound) {
		_ = s.store.DropJob(ctx, job, "the device, chat or webhook was removed")
		return n, sub, app, false
	}
	if err != nil {
		s.warnOnce("deliver", "push delivery", "error", err)
		return n, sub, app, false
	}
	app, err = apps.get(ctx, n.App)
	if err != nil {
		s.warnOnce("deliver", "push delivery", "error", err)
		return n, sub, app, false
	}
	return n, sub, app, true
}

// holdBack applies the app's quiet hours and daily cap to a delivery that
// is about to be sent, and reports whether it must not go out now. Urgent
// notifications, the owner's own devices and webhooks are never held.
func (s *Server) holdBack(ctx context.Context, job store.PushJob, n model.Notification, sub store.Subscription, app model.App) bool {
	if n.Urgent || sub.Owner || sub.Kind == store.KindWebhook {
		return false
	}
	now := s.store.Now()
	if until := app.Delivery.QuietUntil(now); !until.IsZero() {
		if err := s.store.HoldJob(ctx, job, until, "waiting for the quiet hours to end"); err != nil {
			s.warnOnce("hold", "push delivery", "error", err)
		}
		return true
	}
	if max := app.Delivery.MaxPerDay; max > 0 && sub.User != "" {
		got, err := s.store.PushedToUser(ctx, app.ID, sub.User, n.ID, now.Add(-24*time.Hour))
		if err != nil {
			s.warnOnce("cap", "push delivery", "error", err)
			return false
		}
		if got >= max {
			_ = s.store.DropJob(ctx, job, "the user's daily limit of push notifications was reached")
			return true
		}
	}
	return false
}

func (s *Server) deliver(ctx context.Context, job store.PushJob, apps *appCache) {
	n, sub, app, ok := s.loadJob(ctx, job, apps)
	if !ok || s.holdBack(ctx, job, n, sub, app) {
		return
	}
	o := s.sendPush(ctx, app, n, sub, job.ID)
	s.record(ctx, job, sub, o)
}

// ---------------------------------------------------------------------------
// Telegram queue

// runTelegram sends queued Telegram messages within Telegram's limits.
func (s *Server) runTelegramQueue(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		sent, wait := s.telegramOnce(ctx)
		var after <-chan time.Time
		switch {
		case wait > 0:
			after = time.After(wait)
		case sent > 0:
			continue
		default:
			after = tick.C
		}
		select {
		case <-ctx.Done():
			return
		case <-s.push.tgKick:
		case <-after:
		}
	}
}

// telegramOnce sends the Telegram messages that are due and allowed now.
// Messages to a chat that got one a moment ago wait for their turn. It
// returns how many it sent, or how long to wait for the next slot.
func (s *Server) telegramOnce(ctx context.Context) (int, time.Duration) {
	lim := s.push.tgLimit
	budget, wait := lim.Budget()
	if budget == 0 {
		return 0, wait
	}
	jobs, err := s.store.DueJobs(ctx, min(budget, 50), true)
	if err != nil {
		if ctx.Err() == nil {
			s.warnOnce("due-telegram", "telegram queue", "error", err)
		}
		return 0, 5 * time.Second
	}
	apps := &appCache{s: s, apps: map[string]model.App{}}
	sem := make(chan struct{}, pushWorkers)
	var wg sync.WaitGroup
	sent := 0
	for _, job := range jobs {
		n, sub, app, ok := s.loadJob(ctx, job, apps)
		if !ok || s.holdBack(ctx, job, n, sub, app) {
			continue
		}
		if at := lim.Reserve(sub.Address); !at.IsZero() {
			_ = s.store.DeferJob(ctx, job, s.store.Now().Add(time.Until(at)))
			continue
		}
		sent++
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			s.record(ctx, job, sub, s.sendPush(ctx, app, n, sub, job.ID))
		}()
	}
	wg.Wait()
	return sent, 0
}

func (s *Server) record(ctx context.Context, job store.PushJob, sub store.Subscription, o push.Outcome) {
	errText := ""
	if o.Err != nil {
		errText = o.Err.Error()
	}
	var err error
	// Telegram's flood limit: pause the whole bot and try again later,
	// without using up an attempt.
	if sub.Kind == store.KindTelegram && o.Result == push.Retry && o.Status == http.StatusTooManyRequests {
		wait := max(o.RetryAfter, time.Second)
		s.push.tgLimit.Pause(wait)
		s.warnOnce("telegram-flood", "telegram rate limit hit; pausing", "seconds", wait.Seconds())
		if err := s.store.DeferJob(ctx, job, s.store.Now().Add(wait)); err != nil {
			s.warnOnce("record", "push bookkeeping", "error", err)
		}
		return
	}
	switch o.Result {
	case push.Delivered:
		err = s.store.JobDelivered(ctx, job)
	case push.Gone:
		s.log.Info("push subscription is gone; removed", "subscription", sub.ID, "kind", sub.Kind, "reason", errText)
		err = s.store.JobGone(ctx, job, errText)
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

// sendPush delivers one notification to one subscription. delivery is the
// ID of the delivery, used in open links; 0 for tests.
func (s *Server) sendPush(ctx context.Context, app model.App, n model.Notification, sub store.Subscription, delivery int64) push.Outcome {
	if !sub.Owner {
		// The user's side of an A/B test, the same as in their inbox.
		n = n.WithVariant(n.VariantOf(sub.User))
	}
	user := sub.User
	if sub.Owner {
		user = ""
	}
	n = s.personalized(ctx, n, user)
	item := inbox.ToItem(n, model.UserState{}, sub.Locale, nil)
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
		return p.Send(ctx, ws, webPushPayload(app, n, item, sub, s.deliveryToken(delivery)), ttl, urgent)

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
		if tok := s.deliveryToken(delivery); tok != "" {
			data["nc_delivery"] = tok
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
		// Links go through this server when it has a public HTTPS address,
		// so opens are counted.
		link := func(u string, action int) string {
			if l := s.openLink(ctx, delivery, action, true); l != "" {
				return l
			}
			return u
		}
		var buttons []push.TelegramButton
		if isWebURL(item.URL) {
			buttons = append(buttons, push.TelegramButton{Text: openLabel(sub.Locale), URL: link(item.URL, -1)})
		}
		for i, a := range item.Actions {
			if isWebURL(a.URL) && a.URL != item.URL {
				buttons = append(buttons, push.TelegramButton{Text: push.Truncate(a.Label, 60), URL: link(a.URL, i)})
			}
		}
		text := push.TelegramText(n.Level, item.Title, item.Text, app.Name)
		if delivery == 0 {
			// Not from the queue, which reserves its slots itself.
			if err := s.push.tgLimit.Wait(ctx, sub.Address); err != nil {
				return push.Outcome{Result: push.Retry, Err: err}
			}
		}
		return s.telegram(token, false).SendMessage(ctx, sub.Address, text, buttons)

	case store.KindWebhook:
		var cfg push.WebhookConfig
		if err := json.Unmarshal([]byte(sub.Keys), &cfg); err != nil {
			return push.Outcome{Result: push.Gone, Err: errors.New("stored webhook settings are unreadable")}
		}
		return s.push.hooks.Send(ctx, sub.Address, cfg, s.webhookMessage(ctx, app, n, item, delivery))

	case store.KindEmail:
		return s.sendEmail(ctx, app, n, item, sub, delivery)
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

// webhookMessage builds what a webhook receives. Links go through this
// server when its address is known, so opens are counted.
func (s *Server) webhookMessage(ctx context.Context, app model.App, n model.Notification, item inbox.Item, delivery int64) push.WebhookMessage {
	link := func(u string, action int) string {
		if isWebURL(u) {
			if l := s.openLink(ctx, delivery, action, false); l != "" {
				return l
			}
		}
		return u
	}
	m := push.WebhookMessage{
		Event: "notification", ID: n.ID, App: app.ID, AppName: app.Name, Display: n.Display, Level: n.Level,
		Title: item.Title, Text: item.Text, HTML: item.HTML, Locale: item.Locale, Dir: item.Dir,
		URL: link(item.URL, -1), ImageURL: item.ImageURL, TargetUsers: n.Target.Users, StartsAt: &n.StartsAt,
		DeliveryID: s.deliveryToken(delivery),
	}
	if len(n.Data) > 2 {
		m.Data = n.Data
	}
	for i, a := range item.Actions {
		m.Buttons = append(m.Buttons, push.WebhookButton{Label: a.Label, URL: link(a.URL, i)})
	}
	return m
}

// webPushPayload builds the JSON a service worker receives. It includes
// what the worker needs to report clicks for the user, and the delivery
// token to report the open.
func webPushPayload(app model.App, n model.Notification, item inbox.Item, sub store.Subscription, token string) []byte {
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
	if token != "" {
		p["delivery"] = token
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
