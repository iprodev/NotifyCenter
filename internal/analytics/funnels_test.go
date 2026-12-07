package analytics

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/model"
)

func TestFunnel(t *testing.T) {
	ctx := context.Background()
	st, c, clk := newTest(t)
	visit := func(visitor, user, path string) {
		c.Add(Input{App: "shop", Kind: KindPageview, URL: "https://shop.example" + path, Visitor: visitor, User: user, Agent: chrome})
		clk.add(time.Minute)
	}
	do := func(visitor, user, event string) {
		c.Add(Input{App: "shop", Kind: KindEvent, Name: event, Visitor: visitor, User: user})
		clk.add(time.Minute)
	}
	// a goes all the way: home, pricing, signup, purchase.
	visit("u:a", "a", "/")
	visit("u:a", "a", "/pricing")
	do("u:a", "a", "signup")
	do("u:a", "a", "purchase")
	// b stops after pricing; c signs up without seeing the pricing page first.
	visit("u:b", "b", "/")
	visit("u:b", "b", "/pricing/team")
	visit("u:c", "c", "/")
	do("u:c", "c", "signup")
	visit("u:c", "c", "/pricing")
	// An anonymous visitor does the first two steps; one who starts at pricing never took step one.
	visit("anon1", "", "/")
	visit("anon1", "", "/pricing")
	visit("anon2", "", "/pricing")
	do("anon2", "", "signup")
	// d sees the pages in the wrong order, and another app's visitor does not count.
	visit("u:d", "d", "/pricing")
	visit("u:d", "d", "/")
	c.Add(Input{App: "blog", Kind: KindPageview, URL: "https://blog.example/", Visitor: "u:z", User: "z"})
	c.Flush(ctx)
	// The next day a's purchase is repeated and b finally signs up.
	clk.add(24 * time.Hour)
	do("u:a", "a", "purchase")
	do("u:b", "b", "signup")
	c.Flush(ctx)

	steps := func(raw ...model.FunnelStep) []model.FunnelStep {
		t.Helper()
		in := model.FunnelInput{Name: "x", Steps: raw}
		if err := in.Normalize(true); err != nil {
			t.Fatal(err)
		}
		return in.Steps
	}
	now := clk.now()
	run := func(from, to time.Time, raw ...model.FunnelStep) []int {
		t.Helper()
		res, err := st.Funnel(ctx, "shop", steps(raw...), from, to)
		if err != nil {
			t.Fatal(err)
		}
		return res.Visitors
	}
	home := model.FunnelStep{Type: "page", Path: "/"}
	pricing := model.FunnelStep{Type: "page", Path: "/pricing", Match: "prefix"}
	exact := model.FunnelStep{Type: "page", Path: "/pricing/"}
	signup := model.FunnelStep{Type: "event", Event: "signup"}
	purchase := model.FunnelStep{Type: "event", Event: "purchase"}
	week := now.AddDate(0, 0, -6)

	// Home: a, b, c, anon1, d. Then pricing: a, b, anon1, c (after signup, but after home too). Then signup after pricing: a, b.
	if got := run(week, now, home, pricing, signup, purchase); !slices.Equal(got, []int{5, 4, 2, 1}) {
		t.Errorf("full funnel: %v", got)
	}
	// Without subpages b drops out a step earlier.
	if got := run(week, now, home, exact, signup); !slices.Equal(got, []int{5, 3, 1}) {
		t.Errorf("exact page: %v", got)
	}
	// Only the first day: b has not signed up yet.
	if got := run(now.AddDate(0, 0, -1), now.AddDate(0, 0, -1), home, pricing, signup); !slices.Equal(got, []int{5, 4, 1}) {
		t.Errorf("first day: %v", got)
	}
	// Only today: nobody viewed the home page.
	if got := run(now, now, home, signup); !slices.Equal(got, []int{0, 0}) {
		t.Errorf("today: %v", got)
	}
	// The same step twice needs two hits: a purchased twice, nobody else did.
	if got := run(week, now, purchase, purchase); !slices.Equal(got, []int{1, 1}) {
		t.Errorf("repeated step: %v", got)
	}
	if got := run(week, now, signup, purchase); !slices.Equal(got, []int{4, 1}) {
		t.Errorf("events: %v", got)
	}
	// Validation.
	for _, bad := range [][]model.FunnelStep{
		{home},
		{home, {Type: "page", Path: "pricing"}},
		{home, {Type: "event", Event: ""}},
		{home, {Type: "click"}},
		{home, home, home, home, home, home, home},
	} {
		in := model.FunnelInput{Name: "x", Steps: bad}
		if err := in.Normalize(true); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if err := (&model.FunnelInput{Steps: []model.FunnelStep{home, signup}}).Normalize(false); err != nil {
		t.Errorf("a preview needs no name: %v", err)
	}
}

func TestRetention(t *testing.T) {
	ctx := context.Background()
	st, c, clk := newTest(t)
	seen := func(users ...string) {
		for _, u := range users {
			c.Add(Input{App: "shop", Kind: KindPageview, URL: "https://shop.example/", Visitor: "u:" + u, User: u, Agent: chrome})
		}
		c.Add(Input{App: "shop", Kind: KindPageview, URL: "https://shop.example/", Visitor: "anon", Agent: chrome}) // not a known user
		c.Flush(ctx)
	}
	// Three weeks ago a, b and c arrive; two weeks ago a and b return and d arrives; last week only a and d; this week a and e.
	seen("a", "b", "c")
	clk.add(7 * 24 * time.Hour)
	seen("a", "b", "d")
	clk.add(7 * 24 * time.Hour)
	seen("a", "d")
	clk.add(7 * 24 * time.Hour)
	seen("a", "e")

	got, err := st.Retention(ctx, "shop", 4)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		users    int
		returned []int
	}{{3, []int{3, 2, 1, 1}}, {1, []int{1, 1, 0}}, {0, []int{0, 0}}, {1, []int{1}}}
	if len(got) != 4 {
		t.Fatalf("cohorts: %+v", got)
	}
	for i, w := range want {
		if got[i].Users != w.users || !slices.Equal(got[i].Returned, w.returned) {
			t.Errorf("cohort %d (%s): %d users, returned %v; want %d, %v", i, got[i].Start, got[i].Users, got[i].Returned, w.users, w.returned)
		}
	}
	if got[3].Start != dayOf(clk.now().AddDate(0, 0, -6)) {
		t.Errorf("the last week starts %s", got[3].Start)
	}
	// Fewer weeks: older users are left out, not counted as new.
	short, _ := st.Retention(ctx, "shop", 2)
	if len(short) != 2 || short[0].Users != 0 || short[1].Users != 1 {
		t.Errorf("two weeks: %+v", short)
	}
	if other, _ := st.Retention(ctx, "blog", 4); other[0].Users != 0 {
		t.Errorf("another app: %+v", other)
	}
}
