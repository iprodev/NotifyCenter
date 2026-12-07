package server

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/model"
)

func TestQuietHoursAndDailyCap(t *testing.T) {
	e := newEnv(t) // 12:00 UTC, which is 13:00 in Stockholm
	a := e.app("shop")
	fake := newFakePushService(t)
	e.usePushHTTP(fake.srv.Client())
	e.subscribeBrowser(t, a, fake, "alice", "/alice")

	for _, bad := range []map[string]any{
		{"quietStart": "22:00"},
		{"quietStart": "25:00", "quietEnd": "08:00"},
		{"quietStart": "22:00", "quietEnd": "22:00"},
		{"timeZone": "Mars/Olympus"},
		{"maxPerDay": -1},
	} {
		if r := e.admin("PATCH", "/v1/apps/shop", map[string]any{"delivery": bad}); r.code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d %s", bad, r.code, r.body)
		}
	}
	app := e.admin("PATCH", "/v1/apps/shop", map[string]any{"delivery": map[string]any{"quietStart": "22:00", "quietEnd": "08:00", "timeZone": "Europe/Stockholm"}})
	if d := app.json(t)["delivery"].(map[string]any); app.code != http.StatusOK || d["quietStart"] != "22:00" || d["timeZone"] != "Europe/Stockholm" {
		t.Fatalf("settings: %d %s", app.code, app.body)
	}
	// Another change keeps them.
	if d := e.admin("PATCH", "/v1/apps/shop", map[string]any{"name": "Shop"}).json(t)["delivery"].(map[string]any); d["quietEnd"] != "08:00" {
		t.Fatalf("settings lost: %v", d)
	}
	push := func(title string, more map[string]any) string {
		body := map[string]any{"title": title, "push": true, "target": map[string]any{"users": []string{"alice"}}}
		for k, v := range more {
			body[k] = v
		}
		id := e.publish(a, body)["id"].(string)
		e.pushNow()
		return id
	}
	sent := func() int { return len(fake.take("/alice")) }
	status := func(id string) (string, string) {
		items := e.admin("GET", "/v1/notifications/"+id+"/deliveries", nil).json(t)["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("deliveries of %s: %v", id, items)
		}
		d := items[0].(map[string]any)
		return d["status"].(string), d["error"].(string)
	}

	// Daytime: sent at once.
	push("Day", nil)
	if sent() != 1 {
		t.Fatal("a daytime push should go out")
	}

	// 22:30 in Stockholm: it waits, unless it is urgent.
	e.clock.Add(9*time.Hour + 30*time.Minute)
	night := push("Night", nil)
	if sent() != 0 {
		t.Fatal("a push in the quiet hours should wait")
	}
	if st, note := status(night); st != "pending" || note == "" {
		t.Fatalf("held delivery: %s %q", st, note)
	}
	urgent := push("Urgent", map[string]any{"urgent": true})
	if sent() != 1 {
		t.Fatal("an urgent push ignores the quiet hours")
	}
	if n := e.admin("GET", "/v1/notifications/"+urgent, nil).json(t); n["urgent"] != true {
		t.Fatalf("urgent is kept: %v", n["urgent"])
	}
	// Still night at 07:59, morning at 08:00.
	e.clock.Add(9*time.Hour + 29*time.Minute)
	e.pushNow()
	if sent() != 0 {
		t.Fatal("07:59 is still quiet")
	}
	e.clock.Add(time.Minute)
	e.pushNow()
	if sent() != 1 {
		t.Fatal("the held push should go out when the quiet hours end")
	}
	if st, _ := status(night); st != "delivered" {
		t.Fatalf("after the quiet hours: %s", st)
	}

	// A cap of two a day: alice got three in the last 24 hours.
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"delivery": map[string]any{"maxPerDay": 2}})
	over := push("Too many", nil)
	if sent() != 0 {
		t.Fatal("the daily cap should stop this push")
	}
	if st, note := status(over); st != "failed" || note == "" {
		t.Fatalf("capped delivery: %s %q", st, note)
	}
	// It is still in the inbox, and urgent ones still arrive.
	if got := titles(e.inbox(a, "user=alice")); len(got) != 4 {
		t.Fatalf("inbox: %v", got)
	}
	push("Urgent again", map[string]any{"urgent": true})
	if sent() != 1 {
		t.Fatal("an urgent push ignores the cap")
	}
	// A day later there is room again.
	e.clock.Add(25 * time.Hour)
	push("Tomorrow", nil)
	if sent() != 1 {
		t.Fatal("the cap is per 24 hours")
	}
}

func TestQuietUntil(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		d        model.AppDelivery
		now, end string
	}{
		{model.AppDelivery{}, "2026-03-01T03:00:00Z", ""},
		{model.AppDelivery{QuietStart: "22:00", QuietEnd: "08:00"}, "2026-03-01T21:59:00Z", ""},
		{model.AppDelivery{QuietStart: "22:00", QuietEnd: "08:00"}, "2026-03-01T22:00:00Z", "2026-03-02T08:00:00Z"},
		{model.AppDelivery{QuietStart: "22:00", QuietEnd: "08:00"}, "2026-03-02T07:59:00Z", "2026-03-02T08:00:00Z"},
		{model.AppDelivery{QuietStart: "22:00", QuietEnd: "08:00"}, "2026-03-02T08:00:00Z", ""},
		{model.AppDelivery{QuietStart: "13:00", QuietEnd: "15:00"}, "2026-03-01T14:00:00Z", "2026-03-01T15:00:00Z"},
		{model.AppDelivery{QuietStart: "13:00", QuietEnd: "15:00"}, "2026-03-01T15:00:00Z", ""},
		// Tehran is UTC+3:30: 19:00 UTC is 22:30 there, and 08:00 there is 04:30 UTC.
		{model.AppDelivery{QuietStart: "22:00", QuietEnd: "08:00", TimeZone: "Asia/Tehran"}, "2026-03-01T19:00:00Z", "2026-03-02T04:30:00Z"},
		// The night the clocks go forward in Stockholm still ends at 08:00 local time.
		{model.AppDelivery{QuietStart: "22:00", QuietEnd: "08:00", TimeZone: "Europe/Stockholm"}, "2026-03-28T22:00:00Z", "2026-03-29T06:00:00Z"},
	} {
		got := c.d.QuietUntil(at(c.now))
		if c.end == "" {
			if !got.IsZero() {
				t.Errorf("%+v at %s: quiet until %s, want not quiet", c.d, c.now, got)
			}
			continue
		}
		if !got.Equal(at(c.end)) {
			t.Errorf("%+v at %s: quiet until %s, want %s", c.d, c.now, got.UTC().Format(time.RFC3339), c.end)
		}
	}
}

func TestDailyCapForAutomations(t *testing.T) {
	e := newStatsEnv(t)
	ctx := context.Background()
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"delivery": map[string]any{"maxPerDay": 1}})
	for _, name := range []string{"Welcome", "Tips"} {
		r := e.admin("POST", "/v1/automations", map[string]any{"app": "shop", "name": name, "cooldownDays": 0,
			"trigger": map[string]any{"type": "event", "event": "signup"}, "notification": map[string]any{"title": name}})
		if r.code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", name, r.code, r.body)
		}
	}
	run := func() {
		e.flush()
		e.srv.automationsOnce(ctx)
		e.srv.automationsOnce(ctx)
	}
	// Both automations fire for one signup; the cap lets one through.
	e.hit("x", did("signup"))
	run()
	if got := inboxTitles(e, "x"); len(got) != 1 {
		t.Fatalf("one automatic notification a day: %v", got)
	}
	// The next day there is room for one more.
	e.clock.Add(25 * time.Hour)
	e.hit("x", did("signup"))
	run()
	if items := e.do("GET", "/v1/inbox?user=x", nil, "X-App-Key", e.a.pk).json(t)["items"].([]any); len(items) != 2 {
		t.Fatalf("the cap is per 24 hours: %d notifications", len(items))
	}
}
