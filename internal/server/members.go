package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/model"
	"github.com/iprodev/notifycenter/internal/qr"
	"github.com/iprodev/notifycenter/internal/store"
	"github.com/iprodev/notifycenter/internal/totp"
)

// The owner is the account every server has: it signs in with the admin
// password, with this user name or without one.
const ownerUsername = "admin"

// metaOwner2FA is where the owner's two-step sign-in is stored.
const metaOwner2FA = "owner_2fa"

const recoveryCodes = 8

// account is someone who can sign in: the owner, or a member.
type account struct {
	member   *store.Member // nil for the owner
	password string        // hash
	secret   string        // the two-step secret; waiting to be confirmed until on
	on       bool
	recovery []string // hashes of the unused recovery codes
}

func (a account) id() string {
	if a.member != nil {
		return a.member.ID
	}
	return ""
}

func (a account) username() string {
	if a.member != nil {
		return a.member.Username
	}
	return ownerUsername
}

type ownerTwoFactor struct {
	Secret   string   `json:"secret"`
	On       bool     `json:"on"`
	Recovery []string `json:"recovery"`
}

func ownerAccount(ctx context.Context, st *store.Store) (account, error) {
	hash, err := st.GetMeta(ctx, metaPasswordKey)
	if err != nil {
		return account{}, err
	}
	raw, err := st.GetMeta(ctx, metaOwner2FA)
	if err != nil {
		return account{}, err
	}
	var tf ownerTwoFactor
	_ = json.Unmarshal([]byte(raw), &tf)
	return account{password: hash, secret: tf.Secret, on: tf.On, recovery: tf.Recovery}, nil
}

func memberAccount(m store.Member) account {
	return account{member: &m, password: m.Password, secret: m.TOTPSecret, on: m.TwoFactor, recovery: m.Recovery}
}

// saveTwoFactor stores the two-step settings of a.
func saveTwoFactor(ctx context.Context, st *store.Store, a account) error {
	if a.member == nil {
		raw, _ := json.Marshal(ownerTwoFactor{Secret: a.secret, On: a.on, Recovery: a.recovery})
		return st.SetMeta(ctx, metaOwner2FA, string(raw))
	}
	m := *a.member
	m.TOTPSecret, m.TwoFactor, m.Recovery = a.secret, a.on, a.recovery
	_, err := st.SaveMember(ctx, m)
	return err
}

// ResetTwoFactor turns the two-step sign-in off for the owner (an empty
// user name, or "admin") or a member. It is the way back in for someone
// who lost their phone and their recovery codes.
func ResetTwoFactor(ctx context.Context, st *store.Store, username string) error {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" || username == ownerUsername {
		return st.SetMeta(ctx, metaOwner2FA, "")
	}
	m, err := st.MemberByUsername(ctx, username)
	if err != nil {
		return err
	}
	return saveTwoFactor(ctx, st, account{member: &m})
}

// sessionAccount is the account of the signed-in panel user.
func (s *Server) sessionAccount(ctx context.Context, p principal) (account, error) {
	if p.member == "" {
		return ownerAccount(ctx, s.store)
	}
	m, err := s.store.GetMember(ctx, p.member)
	if err != nil {
		return account{}, err
	}
	return memberAccount(m), nil
}

// usedSteps remembers the last code window each account signed in with,
// so a code cannot be used twice.
type usedSteps struct {
	mu   sync.Mutex
	last map[string]int64
}

func (u *usedSteps) take(account string, step int64) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.last == nil {
		u.last = map[string]int64{}
	}
	if step <= u.last[account] {
		return false
	}
	u.last[account] = step
	return true
}

func cleanCode(code string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code)))
}

// checkCode accepts the current code of the authenticator app, once, or
// an unused recovery code, which is used up.
func (s *Server) checkCode(ctx context.Context, a *account, code string) bool {
	code = cleanCode(code)
	if code == "" || len(code) > 40 {
		return false
	}
	if step, ok := totp.Verify(a.secret, code, s.store.Now()); ok {
		return s.steps.take("in:"+a.id(), step)
	}
	h := ids.Hash(code)
	for i, r := range a.recovery {
		if ids.Equal(r, h) {
			a.recovery = append(append([]string{}, a.recovery[:i]...), a.recovery[i+1:]...)
			return saveTwoFactor(ctx, s.store, *a) == nil
		}
	}
	return false
}

// dummyHash makes a sign-in with an unknown user name take as long as one
// with a wrong password.
var dummyHash = sync.OnceValue(func() string {
	h, _ := HashPassword("no such user")
	return h
})

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.px.clientIP(r)
	key := limitKey(ip)
	if left := s.guard.locked(key); left > 0 {
		retryAfter(w, left)
		writeError(w, http.StatusTooManyRequests, "locked", "Too many failed attempts. Try again later.")
		return
	}
	if ok, wait := s.loginLimit.allow(key); !ok {
		retryAfter(w, wait)
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many attempts. Slow down.")
		return
	}
	if r.Header.Get("X-Requested-With") != "NotifyCenter" {
		writeError(w, http.StatusForbidden, "csrf", "Missing the X-Requested-With: NotifyCenter header.")
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	ctx := r.Context()
	username := strings.ToLower(strings.TrimSpace(req.Username))
	var acc account
	known := false
	if username == "" || username == ownerUsername {
		a, err := ownerAccount(ctx, s.store)
		if err != nil {
			s.internal(w, err)
			return
		}
		acc, known = a, a.password != ""
	} else if len(username) <= 64 {
		m, err := s.store.MemberByUsername(ctx, username)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			s.internal(w, err)
			return
		}
		if err == nil && !m.Disabled {
			acc, known = memberAccount(m), true
		}
	}
	fail := func(code, msg string) {
		locked := s.guard.fail(key)
		s.log.Warn("failed panel sign-in", "ip", ip, "user", username, "locked", locked)
		time.Sleep(300 * time.Millisecond)
		writeError(w, http.StatusUnauthorized, code, msg)
	}
	hash := acc.password
	if !known {
		hash = dummyHash()
	}
	if right := req.Password != "" && len(req.Password) <= 256 && CheckPassword(hash, req.Password); !right || !known {
		fail("wrong_password", "The user name or password is wrong.")
		return
	}
	if acc.on {
		if strings.TrimSpace(req.Code) == "" {
			writeError(w, http.StatusUnauthorized, "two_factor_required", "Enter the code from your authenticator app.")
			return
		}
		if !s.checkCode(ctx, &acc, req.Code) {
			fail("wrong_code", "The code is wrong or was already used.")
			return
		}
	}
	s.guard.succeed(key)
	token, expires, err := s.store.CreateSession(ctx, s.cfg.SessionTTL, r.UserAgent(), acc.id())
	if err != nil {
		s.internal(w, err)
		return
	}
	s.setSessionCookie(w, r, token, expires)
	who := principal{session: true, role: model.RoleOwner, name: ownerUsername}
	if acc.member != nil {
		who = principal{session: true, role: acc.member.Role, member: acc.member.ID, name: acc.member.Username}
		_ = s.store.TouchMemberLogin(ctx, acc.member.ID)
	}
	s.log.Info("panel sign-in", "ip", ip, "user", who.name)
	s.logActivity(ctx, who, "auth.login", "", "", "", ip)
	// Learn the public address for open links from the first sign-in that
	// uses one. Local and private addresses are skipped: links built from
	// them would not work for anyone else.
	if s.cfg.PublicURL == "" {
		if base := s.baseURL(r); publicAddress(base) {
			if u, _ := s.store.GetMeta(ctx, metaPublicURL); u == "" {
				_ = s.store.SetMeta(ctx, metaPublicURL, base)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "expiresAt": expires.UTC(), "user": s.userInfo(who, acc.on)})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = s.store.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: s.px.isHTTPS(r), SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": false})
}

func (s *Server) userInfo(p principal, twoFactor bool) map[string]any {
	id := p.member
	if id == "" {
		id = model.RoleOwner
	}
	return map[string]any{"id": id, "username": p.name, "role": p.role, "twoFactor": twoFactor}
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"authenticated": false, "version": s.version, "passwordManaged": s.cfg.AdminPassword != ""}
	if _, err := r.Cookie(sessionCookie); err == nil && r.Header.Get("Authorization") == "" {
		p, ok, err := s.authenticate(r)
		if err != nil {
			s.internal(w, err)
			return
		}
		if ok && p.session {
			acc, err := s.sessionAccount(r.Context(), p)
			if err != nil {
				s.internal(w, err)
				return
			}
			out["authenticated"] = true
			info := s.userInfo(p, acc.on)
			if acc.member != nil {
				info["name"] = acc.member.Name
			}
			out["user"] = info
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handlePassword changes the password of whoever is signed in.
func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	if !p.session {
		writeError(w, http.StatusForbidden, "forbidden", "Change the password from the admin panel.")
		return
	}
	if p.member == "" && s.cfg.AdminPassword != "" {
		writeError(w, http.StatusConflict, "password_managed", "The password is set by NC_ADMIN_PASSWORD. Change it there and restart.")
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	ctx := r.Context()
	acc, err := s.sessionAccount(ctx, p)
	if err != nil {
		s.internal(w, err)
		return
	}
	if !CheckPassword(acc.password, req.Current) {
		writeError(w, http.StatusUnauthorized, "wrong_password", "The current password is wrong.")
		return
	}
	if len(req.New) < 8 || len(req.New) > 256 {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "new", Message: "must be 8 to 256 characters"}}})
		return
	}
	if acc.member == nil {
		err = SetAdminPassword(ctx, s.store, req.New)
	} else {
		m := *acc.member
		if m.Password, err = HashPassword(req.New); err == nil {
			if _, err = s.store.SaveMember(ctx, m); err == nil {
				err = s.store.DeleteMemberSessions(ctx, m.ID)
			}
		}
	}
	if err != nil {
		s.internal(w, err)
		return
	}
	token, expires, err := s.store.CreateSession(ctx, s.cfg.SessionTTL, r.UserAgent(), acc.id())
	if err != nil {
		s.internal(w, err)
		return
	}
	s.setSessionCookie(w, r, token, expires)
	s.log.Info("panel password changed", "user", p.name)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------
// Two-step sign-in, for the account that is signed in

// handleTwoFactorSetup makes a new secret and shows it as a QR code. The
// two-step sign-in starts once a code made from it is confirmed.
func (s *Server) handleTwoFactorSetup(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	if !p.session {
		writeError(w, http.StatusForbidden, "forbidden", "Set up the two-step sign-in from the admin panel.")
		return
	}
	acc, err := s.sessionAccount(r.Context(), p)
	if err != nil {
		s.internal(w, err)
		return
	}
	if acc.on {
		writeError(w, http.StatusConflict, "already_on", "The two-step sign-in is already on. Turn it off first to set it up again.")
		return
	}
	acc.secret, acc.recovery = totp.NewSecret(), nil
	if err := saveTwoFactor(r.Context(), s.store, acc); err != nil {
		s.internal(w, err)
		return
	}
	uri := totp.URI("NotifyCenter", acc.username(), acc.secret)
	out := map[string]any{"secret": acc.secret, "uri": uri}
	if code, err := qr.Encode(uri); err == nil {
		out["qr"] = code.SVG(5)
	}
	s.skipAudit(r)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTwoFactorEnable(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	if !p.session {
		writeError(w, http.StatusForbidden, "forbidden", "Set up the two-step sign-in from the admin panel.")
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	ctx := r.Context()
	acc, err := s.sessionAccount(ctx, p)
	if err != nil {
		s.internal(w, err)
		return
	}
	if acc.on {
		writeError(w, http.StatusConflict, "already_on", "The two-step sign-in is already on.")
		return
	}
	if acc.secret == "" {
		writeError(w, http.StatusConflict, "not_set_up", "Start the setup first.")
		return
	}
	if _, ok := totp.Verify(acc.secret, cleanCode(req.Code), s.store.Now()); !ok {
		writeValidation(w, &model.ValidationError{Fields: []model.FieldError{{Field: "code", Message: "is not the code the app shows now"}}})
		return
	}
	codes := make([]string, recoveryCodes)
	acc.recovery = make([]string, recoveryCodes)
	for i := range codes {
		t := strings.ToLower(ids.Token("", 10))
		codes[i] = t[:5] + "-" + t[5:]
		acc.recovery[i] = ids.Hash(cleanCode(codes[i]))
	}
	acc.on = true
	if err := saveTwoFactor(ctx, s.store, acc); err != nil {
		s.internal(w, err)
		return
	}
	s.log.Info("two-step sign-in turned on", "user", p.name)
	writeJSON(w, http.StatusOK, map[string]any{"twoFactor": true, "recoveryCodes": codes})
}

func (s *Server) handleTwoFactorDisable(w http.ResponseWriter, r *http.Request) {
	p := principalFrom(r.Context())
	if !p.session {
		writeError(w, http.StatusForbidden, "forbidden", "Change the two-step sign-in from the admin panel.")
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	ctx := r.Context()
	acc, err := s.sessionAccount(ctx, p)
	if err != nil {
		s.internal(w, err)
		return
	}
	if !CheckPassword(acc.password, req.Password) {
		writeError(w, http.StatusUnauthorized, "wrong_password", "The password is wrong.")
		return
	}
	acc.secret, acc.on, acc.recovery = "", false, nil
	if err := saveTwoFactor(ctx, s.store, acc); err != nil {
		s.internal(w, err)
		return
	}
	s.log.Info("two-step sign-in turned off", "user", p.name)
	writeJSON(w, http.StatusOK, map[string]any{"twoFactor": false})
}

// ---------------------------------------------------------------------------
// Members

var usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)

func validRole(role string) bool {
	for _, r := range model.MemberRoles {
		if r == role {
			return true
		}
	}
	return false
}

func (s *Server) handleListMembers(w http.ResponseWriter, r *http.Request) {
	members, err := s.store.ListMembers(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	owner, err := ownerAccount(r.Context(), s.store)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": members,
		"owner": map[string]any{"id": model.RoleOwner, "username": ownerUsername, "role": model.RoleOwner, "twoFactor": owner.on},
	})
}

func (s *Server) handleCreateMember(w http.ResponseWriter, r *http.Request) {
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Username string `json:"username"`
		Name     string `json:"name"`
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	ve := &model.ValidationError{}
	add := func(field, msg string) { ve.Fields = append(ve.Fields, model.FieldError{Field: field, Message: msg}) }
	username := strings.ToLower(strings.TrimSpace(req.Username))
	switch {
	case !usernameRe.MatchString(username):
		add("username", "use 2 to 32 lowercase letters, digits, dots, dashes or underscores")
	case username == ownerUsername || username == model.RoleOwner:
		add("username", "is the owner's")
	}
	if !validRole(req.Role) {
		add("role", "must be admin, editor or viewer")
	}
	if len(req.Password) < 8 || len(req.Password) > 256 {
		add("password", "must be 8 to 256 characters")
	}
	if len(ve.Fields) > 0 {
		writeValidation(w, ve)
		return
	}
	hash, err := HashPassword(req.Password)
	if err != nil {
		s.internal(w, err)
		return
	}
	m, err := s.store.CreateMember(r.Context(), store.Member{Username: username, Name: trimTo(req.Name, 80), Role: req.Role, Password: hash})
	if errors.Is(err, store.ErrTaken) {
		add("username", "is taken")
		writeValidation(w, ve)
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	s.noteTarget(r, m.Username, m.Role)
	s.log.Info("panel member added", "user", m.Username, "role", m.Role)
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) loadMember(w http.ResponseWriter, r *http.Request) (store.Member, bool) {
	m, err := s.store.GetMember(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "No member has this ID.")
		return m, false
	} else if err != nil {
		s.internal(w, err)
		return m, false
	}
	return m, true
}

func (s *Server) handleUpdateMember(w http.ResponseWriter, r *http.Request) {
	m, ok := s.loadMember(w, r)
	if !ok {
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	var req struct {
		Name     *string `json:"name"`
		Role     *string `json:"role"`
		Password *string `json:"password"`
		Disabled *bool   `json:"disabled"`
	}
	if err := decodeStrict(body, &req); err != nil {
		badJSON(w, err)
		return
	}
	p := principalFrom(r.Context())
	self := p.member == m.ID
	ve := &model.ValidationError{}
	add := func(field, msg string) { ve.Fields = append(ve.Fields, model.FieldError{Field: field, Message: msg}) }
	endSessions := false
	var changed []string
	if req.Name != nil {
		m.Name = trimTo(*req.Name, 80)
	}
	if req.Role != nil && *req.Role != m.Role {
		switch {
		case !validRole(*req.Role):
			add("role", "must be admin, editor or viewer")
		case self:
			add("role", "you cannot change your own role")
		default:
			m.Role = *req.Role
			changed = append(changed, "role "+m.Role)
		}
	}
	if req.Disabled != nil && *req.Disabled != m.Disabled {
		if self {
			add("disabled", "you cannot turn off your own account")
		} else {
			m.Disabled, endSessions = *req.Disabled, endSessions || *req.Disabled
			changed = append(changed, map[bool]string{true: "turned off", false: "turned on"}[m.Disabled])
		}
	}
	if req.Password != nil {
		if len(*req.Password) < 8 || len(*req.Password) > 256 {
			add("password", "must be 8 to 256 characters")
		} else {
			hash, err := HashPassword(*req.Password)
			if err != nil {
				s.internal(w, err)
				return
			}
			m.Password, endSessions = hash, endSessions || !self
			changed = append(changed, "new password")
		}
	}
	if len(ve.Fields) > 0 {
		writeValidation(w, ve)
		return
	}
	m, err := s.store.SaveMember(r.Context(), m)
	if err != nil {
		s.internal(w, err)
		return
	}
	if endSessions {
		if err := s.store.DeleteMemberSessions(r.Context(), m.ID); err != nil {
			s.internal(w, err)
			return
		}
	}
	s.noteTarget(r, m.Username, strings.Join(changed, ", "))
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleDeleteMember(w http.ResponseWriter, r *http.Request) {
	m, ok := s.loadMember(w, r)
	if !ok {
		return
	}
	if principalFrom(r.Context()).member == m.ID {
		writeError(w, http.StatusConflict, "self", "You cannot remove your own account.")
		return
	}
	if err := s.store.DeleteMember(r.Context(), m.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.internal(w, err)
		return
	}
	s.noteTarget(r, m.Username, "")
	s.log.Info("panel member removed", "user", m.Username)
	w.WriteHeader(http.StatusNoContent)
}

// handleResetMemberTwoFactor turns a member's two-step sign-in off, for
// one who lost their phone.
func (s *Server) handleResetMemberTwoFactor(w http.ResponseWriter, r *http.Request) {
	m, ok := s.loadMember(w, r)
	if !ok {
		return
	}
	if err := saveTwoFactor(r.Context(), s.store, account{member: &m}); err != nil {
		s.internal(w, err)
		return
	}
	s.noteTarget(r, m.Username, "")
	m.TwoFactor = false
	writeJSON(w, http.StatusOK, m)
}

// ---------------------------------------------------------------------------
// Activity log

type auditKey struct{}

// auditNote is what a handler adds to the log entry of its request.
type auditNote struct {
	app, target, detail string
	skip                bool
}

func noteOf(r *http.Request) *auditNote {
	n, _ := r.Context().Value(auditKey{}).(*auditNote)
	return n
}

// note says which app a request was about and adds a few words, such as
// a notification's title.
func (s *Server) note(r *http.Request, app, detail string) {
	if n := noteOf(r); n != nil {
		n.app, n.detail = app, detail
	}
}

// noteTarget names what a request changed when its path does not.
func (s *Server) noteTarget(r *http.Request, target, detail string) {
	if n := noteOf(r); n != nil {
		n.target, n.detail = target, detail
	}
}

// skipAudit keeps a request out of the log.
func (s *Server) skipAudit(r *http.Request) {
	if n := noteOf(r); n != nil {
		n.skip = true
	}
}

// auditActions names what each changing route does. Routes mapped to ""
// are not logged; routes that are missing are logged by their pattern.
var auditActions = map[string]string{
	"POST /v1/notifications":                              "notification.create",
	"POST /v1/notifications/broadcast":                    "notification.broadcast",
	"PATCH /v1/notifications/{id}":                        "notification.update",
	"DELETE /v1/notifications/{id}":                       "notification.delete",
	"POST /v1/notifications/{id}/archive":                 "notification.archive",
	"POST /v1/notifications/{id}/unarchive":               "notification.unarchive",
	"POST /v1/notifications/{id}/variants/{variant}/pick": "notification.pick",
	"POST /v1/users/{user}/notifications":                 "notification.create",
	"DELETE /v1/users/{user}/devices":                     "user.devices.delete",
	"DELETE /v1/users/{user}/analytics":                   "user.analytics.delete",
	"PUT /v1/users/{user}/properties":                     "user.props",
	"PUT /v1/users/{user}/email":                          "user.email",
	"DELETE /v1/users/{user}/email":                       "user.email.delete",
	"POST /v1/track":                                      "",
	"POST /v1/segments":                                   "segment.create",
	"PATCH /v1/segments/{id}":                             "segment.update",
	"DELETE /v1/segments/{id}":                            "segment.delete",
	"POST /v1/automations":                                "automation.create",
	"PATCH /v1/automations/{id}":                          "automation.update",
	"DELETE /v1/automations/{id}":                         "automation.delete",
	"POST /v1/funnels":                                    "funnel.create",
	"PATCH /v1/funnels/{id}":                              "funnel.update",
	"DELETE /v1/funnels/{id}":                             "funnel.delete",
	"POST /v1/apps":                                       "app.create",
	"PATCH /v1/apps/{id}":                                 "app.update",
	"DELETE /v1/apps/{id}":                                "app.delete",
	"POST /v1/apps/{id}/rotate-secret":                    "app.rotate_secret",
	"POST /v1/apps/{id}/rotate-public-key":                "app.rotate_public",
	"POST /v1/apps/{id}/rotate-signing-secret":            "app.rotate_signing",
	"POST /v1/apps/{id}/keys":                             "key.create",
	"DELETE /v1/apps/{id}/keys/{key}":                     "key.revoke",
	"PATCH /v1/push/settings":                             "settings.update",
	"POST /v1/push/settings/email/test":                   "",
	"PUT /v1/apps/{id}/push/smtp":                         "push.smtp.set",
	"DELETE /v1/apps/{id}/push/smtp":                      "push.smtp.delete",
	"POST /v1/apps/{id}/push/smtp/test":                   "",
	"PUT /v1/apps/{id}/push/fcm":                          "push.fcm.set",
	"DELETE /v1/apps/{id}/push/fcm":                       "push.fcm.delete",
	"POST /v1/apps/{id}/push/telegram":                    "push.owner.add",
	"POST /v1/apps/{id}/push/owner":                       "push.owner.add",
	"POST /v1/apps/{id}/push/email":                       "push.owner.add",
	"POST /v1/apps/{id}/push/webhooks":                    "push.webhook.add",
	"DELETE /v1/apps/{id}/push/subscriptions/{sub}":       "push.subscription.delete",
	"POST /v1/apps/{id}/push/test":                        "",
	"POST /v1/members":                                    "member.create",
	"PATCH /v1/members/{id}":                              "member.update",
	"DELETE /v1/members/{id}":                             "member.delete",
	"POST /v1/members/{id}/2fa/reset":                     "member.2fa_reset",
	"PATCH /v1/backup":                                    "backup.settings",
	"POST /v1/backup/run":                                 "backup.run",
	"DELETE /v1/backup/files/{name}":                      "backup.delete",
	"POST /v1/auth/password":                              "auth.password",
	"POST /v1/auth/2fa/setup":                             "",
	"POST /v1/auth/2fa/enable":                            "auth.2fa_on",
	"POST /v1/auth/2fa/disable":                           "auth.2fa_off",
}

// audit writes the log entry of a request that changed something.
func (s *Server) audit(r *http.Request, p principal, n *auditNote) {
	if n.skip {
		return
	}
	action, known := auditActions[r.Pattern]
	if !known {
		action = r.Pattern
	}
	if action == "" {
		return
	}
	app, target := n.app, n.target
	inApp := strings.Contains(r.Pattern, " /v1/apps/{id}")
	if app == "" {
		if inApp {
			app = r.PathValue("id")
		} else {
			app = r.URL.Query().Get("app")
		}
	}
	if target == "" {
		var parts []string
		for _, name := range []string{"id", "user", "key", "sub", "variant"} {
			if v := r.PathValue(name); v != "" && !(name == "id" && inApp) {
				parts = append(parts, v)
			}
		}
		target = strings.Join(parts, " ")
	}
	s.logActivity(r.Context(), p, action, app, target, n.detail, s.px.clientIP(r))
}

func (s *Server) logActivity(ctx context.Context, p principal, action, app, target, detail, ip string) {
	// The request may be over by the time this runs; the log must not depend on it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err := s.store.AddAudit(ctx, store.AuditEntry{Actor: p.actor(), Name: p.name, Action: action, App: app, Target: target, Detail: detail, IP: ip})
	if err != nil {
		s.log.Warn("activity log", "error", err)
	}
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	cursor, _ := strconv.ParseInt(q.Get("cursor"), 10, 64)
	items, next, err := s.store.ListAudit(r.Context(), store.AuditFilter{Actor: q.Get("actor"), App: q.Get("app"), Limit: limit, Cursor: cursor})
	if err != nil {
		s.internal(w, err)
		return
	}
	nextCursor := ""
	if next > 0 {
		nextCursor = strconv.FormatInt(next, 10)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "nextCursor": nextCursor, "keptDays": s.cfg.AuditDays})
}
