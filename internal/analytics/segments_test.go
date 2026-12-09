package analytics

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/model"
)

func TestSegments(t *testing.T) {
	ctx := context.Background()
	st, c, clk := newTest(t)
	visit := func(user, path string) {
		c.Add(Input{App: "shop", Kind: KindPageview, URL: "https://shop.example" + path, Visitor: "u:" + user, User: user, Agent: chrome})
	}
	do := func(user, event string) {
		c.Add(Input{App: "shop", Kind: KindEvent, Name: event, Visitor: "u:" + user, User: user})
	}
	// Ten days ago: a, b and c came; a bought.
	visit("a", "/")
	visit("b", "/pricing")
	visit("c", "/docs/start")
	do("a", "purchase")
	c.Flush(ctx)
	clk.add(8 * 24 * time.Hour)
	// Two days ago: b came back to pricing and d is new; d bought twice.
	visit("b", "/pricing")
	visit("d", "/pricing/team")
	do("d", "purchase")
	do("d", "purchase")
	c.Add(Input{App: "blog", Kind: KindPageview, URL: "https://blog.example/", Visitor: "u:z", User: "z"})
	c.Flush(ctx)
	clk.add(2 * 24 * time.Hour)

	seg := func(match string, conds ...model.Condition) []string {
		t.Helper()
		in := model.SegmentInput{Name: "x", Rules: model.SegmentRules{Match: match, Conditions: conds}}
		if err := in.Normalize(); err != nil {
			t.Fatal(err)
		}
		users, total, err := st.SegmentUsers(ctx, "shop", in.Rules, 100)
		if err != nil {
			t.Fatal(err)
		}
		if total != len(users) {
			t.Fatalf("total %d, listed %d", total, len(users))
		}
		return users
	}
	for name, c := range map[string]struct {
		got, want []string
	}{
		"inactive 7 days":           {seg("", model.Condition{Type: "inactive", Days: 7}), []string{"a", "c"}},
		"active 7 days":             {seg("", model.Condition{Type: "active", Days: 7}), []string{"b", "d"}},
		"new in 7 days":             {seg("", model.Condition{Type: "new", Days: 7}), []string{"d"}},
		"visited pricing":           {seg("", model.Condition{Type: "visited", Path: "/pricing", Days: 30}), []string{"b"}},
		"visited pricing/*":         {seg("", model.Condition{Type: "visited", Path: "/pricing", Match: "prefix", Days: 30}), []string{"b", "d"}},
		"pricing, no purchase":      {seg("all", model.Condition{Type: "visited", Path: "/pricing", Match: "prefix", Days: 30}, model.Condition{Type: "didNot", Event: "purchase", Days: 30}), []string{"b"}},
		"bought twice":              {seg("", model.Condition{Type: "did", Event: "purchase", Days: 30, Min: 2}), []string{"d"}},
		"bought or docs":            {seg("any", model.Condition{Type: "did", Event: "purchase", Days: 30}, model.Condition{Type: "visited", Path: "/docs", Match: "prefix", Days: 30}), []string{"a", "c", "d"}},
		"never visited pricing":     {seg("", model.Condition{Type: "notVisited", Path: "/pricing", Days: 30}), []string{"a", "c", "d"}},
		"bought only long ago (5d)": {seg("", model.Condition{Type: "did", Event: "purchase", Days: 5}), []string{"d"}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s: got %v, want %v", name, c.got, c.want)
		}
	}

	lapsed, err := st.LapsedUsers(ctx, "shop", clk.t.AddDate(0, 0, -14), clk.t.AddDate(0, 0, -7), 10)
	if err != nil || len(lapsed) != 2 || lapsed[0].User != "a" {
		t.Fatalf("lapsed: %v %v", lapsed, err)
	}
	if did, err := st.DidSince(ctx, "shop", "d", model.EventFilter{Event: "purchase"}, clk.t.AddDate(0, 0, -3)); err != nil || !did {
		t.Fatal("d bought within three days")
	}
	if did, _ := st.DidSince(ctx, "shop", "a", model.EventFilter{Event: "purchase"}, clk.t.AddDate(0, 0, -3)); did {
		t.Fatal("a bought ten days ago, not within three")
	}
}
