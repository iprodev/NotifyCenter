package server

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/totp"
)

// signIn signs in to the panel and returns the session cookie, or the
// failed answer.
func (e *env) signIn(username, password, code string) (string, resp) {
	e.t.Helper()
	body := map[string]string{"password": password}
	if username != "" {
		body["username"] = username
	}
	if code != "" {
		body["code"] = code
	}
	r := e.do("POST", "/v1/auth/login", body, "X-Requested-With", "NotifyCenter")
	if r.code != http.StatusOK {
		return "", r
	}
	return strings.Split(r.header.Get("Set-Cookie"), ";")[0], r
}

// as sends a request as the holder of a panel session.
func (e *env) as(session, method, path string, body any) resp {
	e.t.Helper()
	return e.do(method, path, body, "Cookie", session, "X-Requested-With", "NotifyCenter")
}

func (e *env) ownerSession(t *testing.T) string {
	t.Helper()
	if err := SetAdminPassword(context.Background(), e.st, "owner-password"); err != nil {
		t.Fatal(err)
	}
	e.srv.loginLimit = newLimiter(100000, 100000) // these tests sign in often
	s, r := e.signIn("", "owner-password", "")
	if s == "" {
		t.Fatalf("owner sign-in: %d %s", r.code, r.body)
	}
	return s
}

func (e *env) member(t *testing.T, owner, username, role string) (id, session string) {
	t.Helper()
	r := e.as(owner, "POST", "/v1/members", map[string]string{"username": username, "name": strings.ToUpper(username), "role": role, "password": username + "-password"})
	if r.code != http.StatusCreated {
		t.Fatalf("create %s: %d %s", username, r.code, r.body)
	}
	s, lr := e.signIn(username, username+"-password", "")
	if s == "" {
		t.Fatalf("sign-in of %s: %d %s", username, lr.code, lr.body)
	}
	return r.json(t)["id"].(string), s
}

func TestMembersAndRoles(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	owner := e.ownerSession(t)
	if u := e.as(owner, "GET", "/v1/auth/session", nil).json(t)["user"].(map[string]any); u["role"] != "owner" || u["username"] != "admin" || u["twoFactor"] != false {
		t.Fatalf("owner session: %v", u)
	}
	// The owner's user name works too.
	if s, r := e.signIn("Admin", "owner-password", ""); s == "" {
		t.Fatalf("sign-in as admin: %d %s", r.code, r.body)
	}

	for _, bad := range []map[string]string{
		{"username": "x", "role": "editor", "password": "long-enough"},
		{"username": "Has Space", "role": "editor", "password": "long-enough"},
		{"username": "admin", "role": "editor", "password": "long-enough"},
		{"username": "sara", "role": "boss", "password": "long-enough"},
		{"username": "sara", "role": "editor", "password": "short"},
	} {
		if r := e.as(owner, "POST", "/v1/members", bad); r.code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d %s", bad, r.code, r.body)
		}
	}
	saraID, sara := e.member(t, owner, "sara", "editor")
	_, omid := e.member(t, owner, "omid", "viewer")
	nikaID, nika := e.member(t, owner, "nika", "admin")
	if r := e.as(owner, "POST", "/v1/members", map[string]string{"username": "SARA", "role": "viewer", "password": "long-enough"}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("duplicate user name: %d", r.code)
	}
	list := e.as(owner, "GET", "/v1/members", nil)
	if items := list.json(t)["items"].([]any); len(items) != 3 || strings.Contains(string(list.body), "pbkdf2") {
		t.Fatalf("members: %s", list.body)
	}
	if u := e.as(sara, "GET", "/v1/auth/session", nil).json(t)["user"].(map[string]any); u["role"] != "editor" || u["username"] != "sara" || u["name"] != "SARA" || u["id"] != saraID {
		t.Fatalf("sara's session: %v", u)
	}

	type call struct {
		method, path string
		body         any
	}
	notif := map[string]any{"app": "shop", "title": "Hello"}
	looks := []call{
		{"GET", "/v1/apps", nil}, {"GET", "/v1/apps/shop", nil}, {"GET", "/v1/overview", nil},
		{"GET", "/v1/notifications?app=shop", nil}, {"GET", "/v1/segments?app=shop", nil}, {"GET", "/v1/analytics?app=shop", nil},
		{"POST", "/v1/preview", notif},
	}
	sends := []call{
		{"POST", "/v1/notifications", notif},
		{"POST", "/v1/notifications/broadcast", map[string]any{"apps": []string{"shop"}, "title": "To several"}},
		{"POST", "/v1/segments", map[string]any{"app": "shop", "name": "Active", "rules": map[string]any{"conditions": []map[string]any{{"type": "active", "days": 7}}}}},
	}
	settings := []call{
		{"PATCH", "/v1/apps/shop", map[string]any{"name": "Shop"}}, {"POST", "/v1/apps", map[string]any{"id": "blog", "name": "Blog"}},
		{"GET", "/v1/apps/shop/keys", nil}, {"POST", "/v1/apps/shop/rotate-secret", nil}, {"GET", "/v1/push/settings", nil},
		{"GET", "/v1/apps/shop/push", nil}, {"GET", "/v1/members", nil}, {"GET", "/v1/audit", nil},
		{"POST", "/v1/members", map[string]string{"username": "eve", "role": "admin", "password": "long-enough"}},
	}
	expect := func(who, session string, calls []call, ok bool, code string) {
		t.Helper()
		for _, c := range calls {
			r := e.as(session, c.method, c.path, c.body)
			if ok && r.code >= 300 {
				t.Errorf("%s %s %s: %d %s", who, c.method, c.path, r.code, r.body)
			}
			if !ok && (r.code != http.StatusForbidden || !strings.Contains(string(r.body), code)) {
				t.Errorf("%s %s %s: %d %s, want 403 %s", who, c.method, c.path, r.code, r.body, code)
			}
		}
	}
	// App keys stay out of the panel's routes.
	for _, path := range []string{"/v1/apps", "/v1/overview", "/v1/members", "/v1/audit"} {
		if r := e.do("GET", path, nil, "Authorization", "Bearer "+a.sk); r.code != http.StatusForbidden {
			t.Errorf("app key GET %s: %d", path, r.code)
		}
	}
	// An editor looks and sends, but does not touch settings.
	expect("editor", sara, looks, true, "")
	expect("editor", sara, sends, true, "")
	expect("editor", sara, settings, false, "forbidden")
	// A viewer only looks.
	expect("viewer", omid, looks, true, "")
	expect("viewer", omid, sends, false, "read_only")
	expect("viewer", omid, settings[:2], false, "")
	// An admin does everything.
	expect("admin", nika, looks, true, "")
	expect("admin", nika, settings[2:], true, "")

	// Only admins see an app's signing secret.
	if app := e.as(owner, "GET", "/v1/apps/shop", nil).json(t); app["signingSecret"] == "" {
		t.Fatal("the owner should see the signing secret")
	}
	for _, s := range []string{sara, omid} {
		if app := e.as(s, "GET", "/v1/apps/shop", nil).json(t); app["signingSecret"] != "" {
			t.Error("a member without the admin role sees the signing secret")
		}
		if apps := e.as(s, "GET", "/v1/apps", nil).json(t)["items"].([]any); apps[0].(map[string]any)["signingSecret"] != "" {
			t.Error("the app list shows the signing secret")
		}
	}

	// Nobody locks themselves out or promotes themselves.
	for _, body := range []map[string]any{{"role": "viewer"}, {"disabled": true}} {
		if r := e.as(nika, "PATCH", "/v1/members/"+nikaID, body); r.code != http.StatusUnprocessableEntity {
			t.Errorf("nika on herself %v: %d %s", body, r.code, r.body)
		}
	}
	if r := e.as(nika, "DELETE", "/v1/members/"+nikaID, nil); r.code != http.StatusConflict {
		t.Errorf("deleting yourself: %d", r.code)
	}

	// A member changes their own password; the old session ends.
	r := e.as(sara, "POST", "/v1/auth/password", map[string]string{"current": "sara-password", "new": "sara-new-password"})
	if r.code != http.StatusOK {
		t.Fatalf("password change: %d %s", r.code, r.body)
	}
	if e.as(sara, "GET", "/v1/apps", nil).code != http.StatusUnauthorized {
		t.Error("the old session still works")
	}
	sara = strings.Split(r.header.Get("Set-Cookie"), ";")[0]
	if e.as(sara, "GET", "/v1/apps", nil).code != http.StatusOK {
		t.Fatal("the new session does not work")
	}
	if s, _ := e.signIn("sara", "sara-password", ""); s != "" {
		t.Error("the old password still works")
	}

	// An admin changes the role, sets a new password and turns the account off.
	if m := e.as(nika, "PATCH", "/v1/members/"+saraID, map[string]any{"role": "viewer", "name": "Sara"}).json(t); m["role"] != "viewer" || m["name"] != "Sara" {
		t.Fatalf("role change: %v", m)
	}
	if r := e.as(sara, "POST", "/v1/notifications", notif); r.code != http.StatusForbidden {
		t.Errorf("after the role change: %d", r.code)
	}
	if r := e.as(nika, "PATCH", "/v1/members/"+saraID, map[string]any{"password": "set-by-admin"}); r.code != http.StatusOK {
		t.Fatalf("password reset: %d %s", r.code, r.body)
	}
	if e.as(sara, "GET", "/v1/apps", nil).code != http.StatusUnauthorized {
		t.Error("a password reset should end the member's sessions")
	}
	sara, _ = e.signIn("sara", "set-by-admin", "")
	if sara == "" {
		t.Fatal("sign-in with the new password failed")
	}
	if r := e.as(nika, "PATCH", "/v1/members/"+saraID, map[string]any{"disabled": true}); r.code != http.StatusOK || r.json(t)["disabled"] != true {
		t.Fatalf("turning off: %d %s", r.code, r.body)
	}
	if e.as(sara, "GET", "/v1/apps", nil).code != http.StatusUnauthorized {
		t.Error("a turned-off account still has a session")
	}
	if s, r := e.signIn("sara", "set-by-admin", ""); s != "" || r.code != http.StatusUnauthorized {
		t.Errorf("a turned-off account signed in: %d", r.code)
	}
	// Removing a member ends their session.
	if r := e.as(owner, "DELETE", "/v1/members/"+nikaID, nil); r.code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.code, r.body)
	}
	if e.as(nika, "GET", "/v1/apps", nil).code != http.StatusUnauthorized {
		t.Error("a removed member still has a session")
	}
	if r := e.as(owner, "DELETE", "/v1/members/"+nikaID, nil); r.code != http.StatusNotFound {
		t.Errorf("second delete: %d", r.code)
	}
}

func TestTwoStepSignIn(t *testing.T) {
	e := newEnv(t)
	owner := e.ownerSession(t)
	codeAt := func(secret string) string {
		c, err := totp.Code(secret, e.clock.Now())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	if r := e.as(owner, "POST", "/v1/auth/2fa/enable", map[string]string{"code": "123456"}); r.code != http.StatusConflict {
		t.Fatalf("enable before setup: %d", r.code)
	}
	setup := e.as(owner, "POST", "/v1/auth/2fa/setup", nil).json(t)
	secret, _ := setup["secret"].(string)
	if len(secret) != 32 || !strings.HasPrefix(setup["uri"].(string), "otpauth://totp/NotifyCenter:admin?") || !strings.HasPrefix(setup["qr"].(string), "<svg") {
		t.Fatalf("setup: %v", setup)
	}
	// Until a code is confirmed nothing changes for the sign-in.
	if s, r := e.signIn("", "owner-password", ""); s == "" {
		t.Fatalf("sign-in during setup: %d", r.code)
	}
	if r := e.as(owner, "POST", "/v1/auth/2fa/enable", map[string]string{"code": "000000"}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("wrong code: %d", r.code)
	}
	on := e.as(owner, "POST", "/v1/auth/2fa/enable", map[string]string{"code": codeAt(secret)})
	codes, _ := on.json(t)["recoveryCodes"].([]any)
	if on.code != http.StatusOK || len(codes) != 8 {
		t.Fatalf("enable: %d %s", on.code, on.body)
	}
	if u := e.as(owner, "GET", "/v1/auth/session", nil).json(t)["user"].(map[string]any); u["twoFactor"] != true {
		t.Fatalf("session after enabling: %v", u)
	}
	if r := e.as(owner, "POST", "/v1/auth/2fa/setup", nil); r.code != http.StatusConflict {
		t.Fatalf("setup while on: %d", r.code)
	}

	e.clock.Add(time.Minute)
	if _, r := e.signIn("", "owner-password", ""); r.code != http.StatusUnauthorized || !strings.Contains(string(r.body), "two_factor_required") {
		t.Fatalf("sign-in without a code: %d %s", r.code, r.body)
	}
	if _, r := e.signIn("", "owner-password", "000000"); r.code != http.StatusUnauthorized || !strings.Contains(string(r.body), "wrong_code") {
		t.Fatalf("sign-in with a wrong code: %d %s", r.code, r.body)
	}
	code := codeAt(secret)
	if s, r := e.signIn("", "owner-password", code[:3]+" "+code[3:]); s == "" {
		t.Fatalf("sign-in with the code: %d %s", r.code, r.body)
	}
	// A code works once.
	if s, _ := e.signIn("", "owner-password", code); s != "" {
		t.Fatal("the same code was accepted twice")
	}
	e.clock.Add(time.Minute)
	if s, r := e.signIn("", "owner-password", codeAt(secret)); s == "" {
		t.Fatalf("sign-in with the next code: %d %s", r.code, r.body)
	}
	// A recovery code works, once.
	e.srv.guard = newLoginGuard()
	rec := codes[0].(string)
	if s, r := e.signIn("", "owner-password", strings.ToUpper(rec)); s == "" {
		t.Fatalf("sign-in with a recovery code: %d %s", r.code, r.body)
	}
	if s, _ := e.signIn("", "owner-password", rec); s != "" {
		t.Fatal("a recovery code was accepted twice")
	}
	if s, r := e.signIn("", "owner-password", codes[1].(string)); s == "" {
		t.Fatalf("sign-in with another recovery code: %d", r.code)
	}

	// Turning it off needs the password.
	if r := e.as(owner, "POST", "/v1/auth/2fa/disable", map[string]string{"password": "nope"}); r.code != http.StatusUnauthorized {
		t.Fatalf("disable with a wrong password: %d", r.code)
	}
	if r := e.as(owner, "POST", "/v1/auth/2fa/disable", map[string]string{"password": "owner-password"}); r.code != http.StatusOK || r.json(t)["twoFactor"] != false {
		t.Fatalf("disable: %d %s", r.code, r.body)
	}
	if s, r := e.signIn("", "owner-password", ""); s == "" {
		t.Fatalf("sign-in after turning it off: %d", r.code)
	}

	// A member's two-step sign-in, and an admin taking it off for them.
	e.srv.guard = newLoginGuard()
	saraID, sara := e.member(t, owner, "sara", "editor")
	secret = e.as(sara, "POST", "/v1/auth/2fa/setup", nil).json(t)["secret"].(string)
	if r := e.as(sara, "POST", "/v1/auth/2fa/enable", map[string]string{"code": codeAt(secret)}); r.code != http.StatusOK {
		t.Fatalf("member enable: %d %s", r.code, r.body)
	}
	if m := e.as(owner, "GET", "/v1/members", nil).json(t)["items"].([]any)[0].(map[string]any); m["twoFactor"] != true {
		t.Fatalf("member list: %v", m)
	}
	if _, r := e.signIn("sara", "sara-password", ""); !strings.Contains(string(r.body), "two_factor_required") {
		t.Fatalf("member sign-in without a code: %s", r.body)
	}
	if r := e.as(sara, "POST", "/v1/members/"+saraID+"/2fa/reset", nil); r.code != http.StatusForbidden {
		t.Fatalf("an editor reset a two-step sign-in: %d", r.code)
	}
	if r := e.as(owner, "POST", "/v1/members/"+saraID+"/2fa/reset", nil); r.code != http.StatusOK || r.json(t)["twoFactor"] != false {
		t.Fatalf("reset: %d %s", r.code, r.body)
	}
	if s, r := e.signIn("sara", "sara-password", ""); s == "" {
		t.Fatalf("member sign-in after the reset: %d %s", r.code, r.body)
	}

	// From the command line: the way back in for an owner who lost the phone.
	secret = e.as(owner, "POST", "/v1/auth/2fa/setup", nil).json(t)["secret"].(string)
	e.as(owner, "POST", "/v1/auth/2fa/enable", map[string]string{"code": codeAt(secret)})
	if _, r := e.signIn("", "owner-password", ""); !strings.Contains(string(r.body), "two_factor_required") {
		t.Fatalf("owner sign-in without a code: %s", r.body)
	}
	if err := ResetTwoFactor(context.Background(), e.st, ""); err != nil {
		t.Fatal(err)
	}
	if s, r := e.signIn("", "owner-password", ""); s == "" {
		t.Fatalf("owner sign-in after the reset: %d", r.code)
	}
	if err := ResetTwoFactor(context.Background(), e.st, "nobody"); err == nil {
		t.Error("resetting an unknown member should fail")
	}
}

func TestActivityLog(t *testing.T) {
	e := newEnv(t)
	owner := e.ownerSession(t)
	_, sara := e.member(t, owner, "sara", "editor")

	if r := e.as(owner, "POST", "/v1/apps", map[string]any{"id": "shop", "name": "Shop"}); r.code != http.StatusCreated {
		t.Fatal(string(r.body))
	}
	sk := e.as(owner, "POST", "/v1/apps/shop/rotate-secret", nil).json(t)["secretKey"].(string)
	id := e.as(sara, "POST", "/v1/notifications", map[string]any{"app": "shop", "title": "تخفیف ویژه"}).json(t)["id"].(string)
	e.as(sara, "PATCH", "/v1/notifications/"+id, map[string]any{"title": "تخفیف بزرگ"})
	e.as(owner, "DELETE", "/v1/notifications/"+id, nil)
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"name": "Store"})
	// Not logged: looking, previews, failed requests, and what app keys do.
	e.as(sara, "GET", "/v1/notifications?app=shop", nil)
	e.as(sara, "POST", "/v1/preview", map[string]any{"app": "shop", "title": "x"})
	e.as(sara, "POST", "/v1/notifications", map[string]any{"app": "shop"})
	e.do("POST", "/v1/notifications", map[string]any{"title": "From the backend"}, "Authorization", "Bearer "+sk)

	if r := e.as(sara, "GET", "/v1/audit", nil); r.code != http.StatusForbidden {
		t.Fatalf("an editor read the log: %d", r.code)
	}
	log := e.as(owner, "GET", "/v1/audit", nil).json(t)
	var got []string
	for _, it := range log["items"].([]any) {
		m := it.(map[string]any)
		got = append(got, m["name"].(string)+" "+m["action"].(string))
	}
	want := []string{
		"admin token app.update", "admin notification.delete", "sara notification.update", "sara notification.create",
		"admin app.rotate_secret", "admin app.create", "sara auth.login", "admin member.create", "admin auth.login",
	}
	if !equal(got, want) {
		t.Fatalf("log:\n got %q\nwant %q", got, want)
	}
	first := log["items"].([]any)[3].(map[string]any) // sara's notification
	if first["app"] != "shop" || first["detail"] != "تخفیف ویژه" || first["target"] != id || first["ip"] != "192.0.2.1" || first["actor"] == "" {
		t.Errorf("entry: %v", first)
	}
	if m := log["items"].([]any)[7].(map[string]any); m["target"] != "sara" || m["detail"] != "editor" {
		t.Errorf("member entry: %v", m)
	}
	// By person, and page by page.
	byOwner := e.as(owner, "GET", "/v1/audit?actor=owner", nil).json(t)["items"].([]any)
	if len(byOwner) != 5 {
		t.Errorf("the owner's entries: %d", len(byOwner))
	}
	page := e.as(owner, "GET", "/v1/audit?limit=4", nil).json(t)
	if len(page["items"].([]any)) != 4 || page["nextCursor"] == "" {
		t.Fatalf("first page: %v", page)
	}
	rest := e.as(owner, "GET", "/v1/audit?limit=20&cursor="+page["nextCursor"].(string), nil).json(t)
	if len(rest["items"].([]any)) != 5 || rest["nextCursor"] != "" {
		t.Fatalf("second page: %d items, cursor %q", len(rest["items"].([]any)), rest["nextCursor"])
	}
	if byApp := e.as(owner, "GET", "/v1/audit?app=shop", nil).json(t)["items"].([]any); len(byApp) != 6 {
		t.Errorf("the app's entries: %d", len(byApp))
	}
	// Old entries go away.
	e.clock.Add(48 * time.Hour)
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"name": "Shop"})
	if n, err := e.st.PurgeAudit(context.Background(), e.clock.Now().Add(-24*time.Hour)); err != nil || n != 9 {
		t.Fatalf("purge: %d %v", n, err)
	}
	if left := e.admin("GET", "/v1/audit", nil).json(t)["items"].([]any); len(left) != 1 {
		t.Errorf("after the purge: %d entries", len(left))
	}
}
