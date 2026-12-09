// Package server implements the HTTP API, the live streams, the admin
// panel and the background jobs.
package server

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/iprodev/notifycenter/internal/analytics"
	"github.com/iprodev/notifycenter/internal/config"
	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/store"
)

// Server is the NotifyCenter HTTP server.
type Server struct {
	cfg     config.Config
	store   *store.Store
	log     *slog.Logger
	hub     *hub
	assets  *assets
	version string

	clientLimit  *limiter
	manageLimit  *limiter
	loginLimit   *limiter
	deviceLimit  *limiter
	collectLimit *limiter
	guard        *loginGuard
	steps        usedSteps // two-step codes that were used
	backups      backupState
	px           proxies

	keyTouchMu sync.Mutex
	keyTouch   map[string]time.Time

	analytics     *analytics.Store
	collector     *analytics.Collector
	collectorDone chan struct{}
	auto          automationState

	pushKick chan struct{}
	push     pushState
	runCtx   context.Context
}

// New creates a server. web holds the admin panel under admin/ and the
// browser SDK under sdk/.
func New(cfg config.Config, st *store.Store, an *analytics.Store, log *slog.Logger, web fs.FS, version string) (*Server, error) {
	a, err := loadAssets(web)
	if err != nil {
		return nil, err
	}
	srv := &Server{
		cfg:           cfg,
		store:         st,
		log:           log,
		hub:           newHub(cfg.MaxStreams, orDefault(cfg.StreamsPerIP, 20)),
		assets:        a,
		version:       version,
		clientLimit:   perMinute(orDefault(cfg.ClientRequestsPerMin, 240), 120),
		manageLimit:   newLimiter(600, 120),
		loginLimit:    newLimiter(10, 5),
		deviceLimit:   perMinute(orDefault(cfg.RegistrationsPerMin, 20), 10),
		collectLimit:  newLimiter(1200, 600),
		guard:         newLoginGuard(),
		px:            proxies{nets: cfg.Proxies, header: cfg.ProxyHeader},
		keyTouch:      map[string]time.Time{},
		pushKick:      make(chan struct{}, 1),
		analytics:     an,
		collector:     analytics.NewCollector(an, log),
		collectorDone: make(chan struct{}),
		auto:          automationState{kick: make(chan struct{}, 1)},
	}
	if err := srv.initPush(context.Background()); err != nil {
		return nil, fmt.Errorf("set up push: %w", err)
	}
	return srv, nil
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.handleHealth)

	// Client API: public app key, CORS enabled.
	mux.Handle("GET /v1/inbox", s.client(s.handleInbox))
	mux.Handle("POST /v1/inbox/events", s.client(s.handleEvents))
	mux.Handle("POST /v1/inbox/read-all", s.client(s.handleReadAll))
	mux.Handle("GET /v1/stream", s.client(s.handleStream))
	mux.Handle("GET /v1/push/config", s.client(s.handlePushConfig))
	mux.Handle("POST /v1/push/subscriptions", s.client(s.handlePushSubscribe))
	mux.Handle("POST /v1/push/unsubscribe", s.client(s.handlePushUnsubscribe))
	mux.Handle("POST /v1/push/telegram/link", s.client(s.handleTelegramLink))
	mux.HandleFunc("GET /v1/email/unsubscribe/{token}", s.handleUnsubscribe)
	mux.HandleFunc("POST /v1/email/unsubscribe/{token}", s.handleUnsubscribe)
	mux.HandleFunc("GET /v1/push/open/{token}", s.handlePushOpen)
	mux.HandleFunc("POST /v1/push/opened", s.handlePushOpened)
	mux.HandleFunc("OPTIONS /v1/push/opened", handlePreflight)
	mux.Handle("POST /v1/collect", s.clientWith(s.collectLimit, s.handleCollect))
	mux.HandleFunc("OPTIONS /v1/collect", s.handlePreflight)
	mux.Handle("POST /v1/identify", s.client(s.handleIdentify))
	for _, p := range []string{"/v1/inbox", "/v1/inbox/events", "/v1/inbox/read-all", "/v1/stream", "/v1/identify",
		"/v1/push/config", "/v1/push/subscriptions", "/v1/push/unsubscribe", "/v1/push/telegram/link"} {
		mux.HandleFunc("OPTIONS "+p, s.handlePreflight)
	}

	// Management API: app secret key, scoped keys, admin token or admin session.
	mux.Handle("GET /v1/notifications", s.manage(model.ScopeManage, s.handleListNotifications))
	mux.Handle("POST /v1/notifications", s.manage(model.ScopePublish, s.handleCreateNotification))
	mux.Handle("POST /v1/notifications/broadcast", s.panel(s.handleBroadcast))
	mux.Handle("GET /v1/notifications/{id}", s.manage(model.ScopeManage, s.handleGetNotification))
	mux.Handle("PATCH /v1/notifications/{id}", s.manage(model.ScopeManage, s.handleUpdateNotification))
	mux.Handle("DELETE /v1/notifications/{id}", s.manage(model.ScopeManage, s.handleDeleteNotification))
	mux.Handle("POST /v1/notifications/{id}/archive", s.manage(model.ScopeManage, s.handleArchive(true)))
	mux.Handle("POST /v1/notifications/{id}/unarchive", s.manage(model.ScopeManage, s.handleArchive(false)))
	mux.Handle("POST /v1/preview", s.look(model.ScopePublish, s.handlePreview))
	mux.Handle("GET /v1/notifications/{id}/deliveries", s.manage(model.ScopeManage, s.handleDeliveries))

	// One user: their devices, and notifications to all of them.
	mux.Handle("GET /v1/users/{user}/devices", s.manage(model.ScopeManage, s.handleUserDevices))
	mux.Handle("DELETE /v1/users/{user}/devices", s.manage(model.ScopeManage, s.handleDeleteUserDevices))
	mux.Handle("POST /v1/users/{user}/notifications", s.manage(model.ScopePublish, s.handleNotifyUser))
	mux.Handle("DELETE /v1/users/{user}/analytics", s.manage(model.ScopeManage, s.handleDeleteUserAnalytics))
	mux.Handle("GET /v1/users/{user}/properties", s.manage(model.ScopeManage, s.handleUserProps))
	mux.Handle("PUT /v1/users/{user}/properties", s.manage(model.ScopePublish, s.handleSetUserProps))
	mux.Handle("GET /v1/users/{user}/email", s.manage(model.ScopeManage, s.handleUserEmail))
	mux.Handle("PUT /v1/users/{user}/email", s.manage(model.ScopePublish, s.handleSetUserEmail))
	mux.Handle("DELETE /v1/users/{user}/email", s.manage(model.ScopePublish, s.handleDeleteUserEmail))

	// Site statistics.
	mux.Handle("GET /v1/analytics", s.manage(model.ScopeManage, s.handleAnalytics))
	mux.Handle("GET /v1/analytics/retention", s.manage(model.ScopeManage, s.handleRetention))
	mux.Handle("GET /v1/analytics/events/{name}", s.manage(model.ScopeManage, s.handleEventBreakdown))
	mux.Handle("GET /v1/analytics/events/{name}/props", s.manage(model.ScopeManage, s.handleEventProps))
	mux.Handle("GET /v1/export", s.manage(model.ScopeManage, s.handleExport))
	mux.Handle("GET /v1/funnels", s.manage(model.ScopeManage, s.handleListFunnels))
	mux.Handle("POST /v1/funnels", s.manage(model.ScopeManage, s.handleCreateFunnel))
	mux.Handle("POST /v1/funnels/preview", s.look(model.ScopeManage, s.handlePreviewFunnel))
	mux.Handle("GET /v1/funnels/{id}", s.manage(model.ScopeManage, s.handleGetFunnel))
	mux.Handle("PATCH /v1/funnels/{id}", s.manage(model.ScopeManage, s.handleUpdateFunnel))
	mux.Handle("DELETE /v1/funnels/{id}", s.manage(model.ScopeManage, s.handleDeleteFunnel))
	mux.Handle("POST /v1/track", s.manage(model.ScopePublish, s.handleTrack))
	mux.Handle("GET /v1/notifications/{id}/conversions", s.manage(model.ScopeManage, s.handleConversions))
	mux.Handle("GET /v1/notifications/{id}/variants", s.manage(model.ScopeManage, s.handleVariants))
	mux.Handle("POST /v1/notifications/{id}/variants/{variant}/pick", s.manage(model.ScopeManage, s.handlePickVariant))

	// Segments and automations.
	mux.Handle("GET /v1/segments", s.manage(model.ScopeManage, s.handleListSegments))
	mux.Handle("POST /v1/segments", s.manage(model.ScopeManage, s.handleCreateSegment))
	mux.Handle("POST /v1/segments/preview", s.look(model.ScopeManage, s.handlePreviewSegment))
	mux.Handle("GET /v1/segments/{id}", s.manage(model.ScopeManage, s.handleGetSegment))
	mux.Handle("PATCH /v1/segments/{id}", s.manage(model.ScopeManage, s.handleUpdateSegment))
	mux.Handle("DELETE /v1/segments/{id}", s.manage(model.ScopeManage, s.handleDeleteSegment))
	mux.Handle("GET /v1/automations", s.manage(model.ScopeManage, s.handleListAutomations))
	mux.Handle("POST /v1/automations", s.manage(model.ScopeManage, s.handleCreateAutomation))
	mux.Handle("GET /v1/automations/{id}", s.manage(model.ScopeManage, s.handleGetAutomation))
	mux.Handle("PATCH /v1/automations/{id}", s.manage(model.ScopeManage, s.handleUpdateAutomation))
	mux.Handle("DELETE /v1/automations/{id}", s.manage(model.ScopeManage, s.handleDeleteAutomation))

	// Admin API: admin token or admin session only.
	mux.Handle("GET /v1/apps", s.panel(s.handleListApps))
	mux.Handle("POST /v1/apps", s.admin(s.handleCreateApp))
	mux.Handle("GET /v1/apps/{id}", s.panel(s.handleGetApp))
	mux.Handle("PATCH /v1/apps/{id}", s.admin(s.handleUpdateApp))
	mux.Handle("DELETE /v1/apps/{id}", s.admin(s.handleDeleteApp))
	mux.Handle("POST /v1/apps/{id}/rotate-secret", s.admin(s.handleRotateSecret))
	mux.Handle("POST /v1/apps/{id}/rotate-public-key", s.admin(s.handleRotatePublicKey))
	mux.Handle("POST /v1/apps/{id}/rotate-signing-secret", s.admin(s.handleRotateSigningSecret))
	mux.Handle("GET /v1/apps/{id}/keys", s.admin(s.handleListKeys))
	mux.Handle("POST /v1/apps/{id}/keys", s.admin(s.handleCreateKey))
	mux.Handle("DELETE /v1/apps/{id}/keys/{key}", s.admin(s.handleRevokeKey))
	mux.Handle("GET /v1/overview", s.panel(s.handleOverview))

	// Push administration.
	mux.Handle("GET /v1/push/settings", s.admin(s.handleGetPushSettings))
	mux.Handle("PATCH /v1/push/settings", s.admin(s.handleUpdatePushSettings))
	mux.Handle("GET /v1/apps/{id}/push", s.admin(s.handleAppPush))
	mux.Handle("PUT /v1/apps/{id}/push/fcm", s.admin(s.handleSetFCM))
	mux.Handle("DELETE /v1/apps/{id}/push/fcm", s.admin(s.handleDeleteFCM))
	mux.Handle("POST /v1/push/settings/email/test", s.admin(s.handleEmailTest))
	mux.Handle("PUT /v1/apps/{id}/push/smtp", s.admin(s.handleSetAppSMTP))
	mux.Handle("DELETE /v1/apps/{id}/push/smtp", s.admin(s.handleDeleteAppSMTP))
	mux.Handle("POST /v1/apps/{id}/push/smtp/test", s.admin(s.handleAppEmailTest))
	mux.Handle("POST /v1/apps/{id}/push/telegram", s.admin(s.handleOwnerTelegram))
	mux.Handle("POST /v1/apps/{id}/push/email", s.admin(s.handleOwnerEmail))
	mux.Handle("POST /v1/apps/{id}/push/owner", s.admin(s.handleOwnerWebPush))
	mux.Handle("POST /v1/apps/{id}/push/webhooks", s.admin(s.handleCreateWebhook))
	mux.Handle("PATCH /v1/apps/{id}/push/subscriptions/{sub}", s.admin(s.handleUpdateSubscription))
	mux.Handle("DELETE /v1/apps/{id}/push/subscriptions/{sub}", s.admin(s.handleDeleteSubscription))
	mux.Handle("POST /v1/apps/{id}/push/test", s.admin(s.handlePushTest))

	// Admin sign-in.
	mux.HandleFunc("POST /v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /v1/auth/session", s.handleSession)
	mux.Handle("POST /v1/auth/password", s.panel(s.handlePassword))
	mux.Handle("POST /v1/auth/2fa/setup", s.panel(s.handleTwoFactorSetup))
	mux.Handle("POST /v1/auth/2fa/enable", s.panel(s.handleTwoFactorEnable))
	mux.Handle("POST /v1/auth/2fa/disable", s.panel(s.handleTwoFactorDisable))

	// Panel members and the activity log.
	mux.Handle("GET /v1/members", s.admin(s.handleListMembers))
	mux.Handle("POST /v1/members", s.admin(s.handleCreateMember))
	mux.Handle("PATCH /v1/members/{id}", s.admin(s.handleUpdateMember))
	mux.Handle("DELETE /v1/members/{id}", s.admin(s.handleDeleteMember))
	mux.Handle("POST /v1/members/{id}/2fa/reset", s.admin(s.handleResetMemberTwoFactor))
	mux.Handle("GET /v1/audit", s.admin(s.handleAudit))

	// Backups.
	mux.Handle("GET /v1/backup", s.admin(s.handleGetBackup))
	mux.Handle("PATCH /v1/backup", s.admin(s.handleUpdateBackup))
	mux.Handle("POST /v1/backup/run", s.admin(s.handleRunBackup))
	mux.Handle("GET /v1/backup/files/{name}", s.admin(s.handleDownloadBackup))
	mux.Handle("DELETE /v1/backup/files/{name}", s.admin(s.handleDeleteBackup))

	mux.HandleFunc("/v1/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "There is no such API endpoint.")
	})

	// Documentation.
	mux.HandleFunc("GET /docs", s.handleDocs)
	mux.HandleFunc("GET /openapi.json", s.handleOpenAPI)
	mux.HandleFunc("GET /llms.txt", s.handleLLMs)
	mux.HandleFunc("GET /llms-full.txt", s.handleLLMsFull)

	// Static files.
	mux.HandleFunc("GET /sdk/{file}", s.handleSDK)
	mux.HandleFunc("GET /admin/{path...}", s.handleAdmin)
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusFound)
	})
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		if !s.assets.serve(w, r, "/admin/icon.svg", "public, max-age=86400") {
			http.NotFound(w, r)
		}
	})

	return s.middleware(mux)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Server", "NotifyCenter")
		sw := &statusWriter{ResponseWriter: w}
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Error("panic", "path", r.URL.Path, "error", rec)
				if sw.status == 0 {
					writeError(sw, http.StatusInternalServerError, "internal", "Something went wrong.")
				}
			}
			level := slog.LevelDebug
			if sw.status >= 500 {
				level = slog.LevelWarn
			}
			s.log.Log(r.Context(), level, "request",
				"method", r.Method, "path", r.URL.Path, "status", sw.status,
				"bytes", sw.bytes, "ms", time.Since(start).Milliseconds(),
				"ip", s.px.clientIP(r))
		}()
		next.ServeHTTP(sw, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "database unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.version, "streams": s.hub.count()})
}

// demoCSP guards the SDK demo page, which shares the admin panel's origin.
const demoCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' https: data:; connect-src 'self'; worker-src 'self'; " +
	"frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'"

func (s *Server) handleSDK(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	if strings.HasSuffix(r.PathValue("file"), ".html") {
		w.Header().Set("Content-Security-Policy", demoCSP)
		w.Header().Set("X-Frame-Options", "DENY")
	}
	if !s.assets.serve(w, r, "/sdk/"+r.PathValue("file"), "public, max-age=300, stale-while-revalidate=86400") {
		http.NotFound(w, r)
	}
}

const adminCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' https: http: data:; font-src 'self'; connect-src 'self'; " +
	"frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'"

func (s *Server) handleAdmin(w http.ResponseWriter, r *http.Request) {
	p := r.PathValue("path")
	if p == "" || p == "index.html" {
		p = "index.html"
	}
	h := w.Header()
	h.Set("Content-Security-Policy", adminCSP)
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	cache := "no-cache"
	if !s.assets.serve(w, r, "/admin/"+p, cache) {
		http.NotFound(w, r)
	}
}

// Run starts the background jobs and blocks until ctx ends.
func (s *Server) Run(ctx context.Context) {
	s.push.tgMu.Lock()
	s.runCtx = ctx
	s.push.tgMu.Unlock()
	s.restartTelegram(ctx)
	go s.runPush(ctx)
	go s.runTelegramQueue(ctx)
	go func() {
		s.collector.Run(ctx)
		close(s.collectorDone)
	}()
	go s.runAutomations(ctx)
	go s.runBackups(ctx)

	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	sweep := time.NewTicker(time.Minute)
	defer sweep.Stop()
	purge := time.NewTicker(time.Hour)
	defer purge.Stop()

	last := s.store.Now()
	s.purge(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			now := s.store.Now()
			trans, err := s.store.Transitions(ctx, last, now)
			if err != nil {
				s.log.Warn("scheduler", "error", err)
				continue
			}
			last = now
			for _, t := range trans {
				s.hub.publish(t.App, "", streamEvent{Type: "changed", ID: t.ID})
			}
			if len(trans) > 0 {
				s.kickPush()
			}
		case <-sweep.C:
			s.clientLimit.sweep()
			s.manageLimit.sweep()
			s.loginLimit.sweep()
			s.deviceLimit.sweep()
			s.guard.sweep()
		case <-purge.C:
			s.purge(ctx)
		}
	}
}

// purge deletes old data as configured and refreshes the query planner's
// statistics. It runs at start and every hour.
func (s *Server) purge(ctx context.Context) {
	now := s.store.Now()
	ago := func(days int) time.Time {
		if days <= 0 {
			return time.Time{}
		}
		return now.AddDate(0, 0, -days)
	}
	res, err := s.store.PurgeData(ctx, store.Retention{
		Ended: ago(s.cfg.RetentionDays), Personal: ago(s.cfg.PersonalDays), Deliveries: ago(s.cfg.DeliveryDays),
	})
	if err != nil {
		s.log.Warn("purge", "error", err)
	}
	if res.Notifications > 0 || res.Deliveries > 0 {
		s.log.Info("purged old data", "notifications", res.Notifications, "deliveries", res.Deliveries)
	}
	if err := s.store.Optimize(ctx); err != nil && ctx.Err() == nil {
		s.log.Warn("optimize", "error", err)
	}
	ares, err := s.analytics.Purge(ctx, ago(s.cfg.AnalyticsDays))
	if err != nil && ctx.Err() == nil {
		s.log.Warn("analytics purge", "error", err)
	}
	if ares.Hits > 0 {
		s.log.Info("purged old page views and events", "hits", ares.Hits)
	}
	if _, err := s.store.PurgeAudit(ctx, ago(s.cfg.AuditDays)); err != nil && ctx.Err() == nil {
		s.log.Warn("activity log purge", "error", err)
	}
}

// Shutdown ends every live stream so the HTTP server can stop.
func (s *Server) Shutdown() { s.hub.close() }

// Drain waits until the page views still in memory are written, after the
// context given to Run has ended.
func (s *Server) Drain(timeout time.Duration) {
	select {
	case <-s.collectorDone:
	case <-time.After(timeout):
		s.log.Warn("analytics: gave up waiting for the last write")
	}
}

func retryAfter(w http.ResponseWriter, d time.Duration) {
	secs := int(d.Seconds() + 0.999)
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
}

func splitList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := parts[:0]
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// kickPush wakes the push worker without waiting.
func (s *Server) kickPush() {
	select {
	case s.pushKick <- struct{}{}:
	default:
	}
}
