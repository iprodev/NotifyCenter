package server

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestAutomationFollowUps(t *testing.T) {
	e := newStatsEnv(t)
	ctx := context.Background()
	run := func() {
		e.flush()
		for range 3 {
			e.srv.automationsOnce(ctx)
		}
	}
	step := func(delay int, title string) map[string]any {
		return map[string]any{"delayMinutes": delay, "notification": map[string]any{"title": title}}
	}
	base := func(steps ...any) map[string]any {
		return map[string]any{"app": "shop", "name": "Onboarding", "cooldownDays": 30, "unless": "purchase",
			"trigger": map[string]any{"type": "event", "event": "signup"}, "notification": map[string]any{"title": "Welcome"}, "steps": steps}
	}
	// A follow-up needs a delay and a title, and there are at most five.
	for _, bad := range []map[string]any{
		base(step(0, "Tip")),
		base(step(60, "")),
		base(step(1, "1"), step(1, "2"), step(1, "3"), step(1, "4"), step(1, "5"), step(1, "6")),
	} {
		if r := e.admin("POST", "/v1/automations", bad); r.code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d %s", bad["steps"], r.code, r.body)
		}
	}
	r := e.admin("POST", "/v1/automations", base(step(24*60, "Tip of the day"), step(48*60, "Last call")))
	if r.code != http.StatusCreated {
		t.Fatalf("create: %d %s", r.code, r.body)
	}
	a := r.json(t)
	id := a["id"].(string)
	if steps := a["steps"].([]any); len(steps) != 2 || steps[1].(map[string]any)["notification"].(map[string]any)["title"] != "Last call" {
		t.Fatalf("steps: %v", a["steps"])
	}
	get := func() map[string]any { return e.admin("GET", "/v1/automations/"+id, nil).json(t) }

	// Both are welcomed, and wait for the first follow-up.
	e.hit("x", did("signup"))
	e.hit("y", did("signup"))
	run()
	if !inboxTitles(e, "x")["Welcome"] || !inboxTitles(e, "y")["Welcome"] {
		t.Fatal("both should be welcomed")
	}
	if got := get(); got["pending"] != float64(2) || got["sent"] != float64(2) {
		t.Fatalf("after the first step: pending %v, sent %v", got["pending"], got["sent"])
	}
	// Not yet after 23 hours. Signing up again does not restart it.
	e.clock.Add(23 * time.Hour)
	e.hit("x", did("signup"))
	run()
	if len(inboxTitles(e, "x")) != 1 {
		t.Fatalf("too early: %v", inboxTitles(e, "x"))
	}
	// y buys: the sequence stops for y. x gets the tip a day after the welcome.
	e.hit("y", did("purchase"))
	e.clock.Add(2 * time.Hour)
	run()
	if !inboxTitles(e, "x")["Tip of the day"] {
		t.Fatalf("x should get the first follow-up: %v", inboxTitles(e, "x"))
	}
	if len(inboxTitles(e, "y")) != 1 {
		t.Fatalf("y bought and should get nothing more: %v", inboxTitles(e, "y"))
	}
	if got := get(); got["pending"] != float64(1) || got["sent"] != float64(3) {
		t.Fatalf("after the second step: pending %v, sent %v", got["pending"], got["sent"])
	}
	// The second follow-up comes two days after the first.
	e.clock.Add(47 * time.Hour)
	run()
	if inboxTitles(e, "x")["Last call"] {
		t.Fatal("the last step is too early")
	}
	e.clock.Add(2 * time.Hour)
	run()
	if !inboxTitles(e, "x")["Last call"] {
		t.Fatalf("x should get the last follow-up: %v", inboxTitles(e, "x"))
	}
	if got := get(); got["pending"] != float64(0) || got["sent"] != float64(4) {
		t.Fatalf("at the end: pending %v, sent %v", got["pending"], got["sent"])
	}

	// A patch replaces the follow-ups as a whole; other fields stay.
	upd := e.admin("PATCH", "/v1/automations/"+id, map[string]any{"steps": []any{step(60, "Only one")}})
	if steps := upd.json(t)["steps"].([]any); upd.code != http.StatusOK || len(steps) != 1 || upd.json(t)["unless"] != "purchase" {
		t.Fatalf("patch: %d %s", upd.code, upd.body)
	}
	// A user in the middle of a sequence whose step was removed gets nothing more.
	e.clock.Add(31 * 24 * time.Hour)
	e.hit("z", did("signup"))
	run()
	e.admin("PATCH", "/v1/automations/"+id, map[string]any{"steps": []any{}})
	e.clock.Add(2 * time.Hour)
	run()
	if got := inboxTitles(e, "z"); len(got) != 1 || !got["Welcome"] {
		t.Fatalf("z: %v", got)
	}
	if got := get(); got["pending"] != float64(0) {
		t.Fatalf("no one should be waiting: %v", got["pending"])
	}
}
