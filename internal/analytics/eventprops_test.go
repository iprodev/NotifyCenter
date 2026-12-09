package analytics

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/model"
)

func practice(user string, props map[string]any) Input {
	raw, _ := json.Marshal(props)
	return Input{App: "app", Kind: KindEvent, Name: "practice", Props: raw, Visitor: "u:" + user, User: user}
}

func str(s string) *string { return &s }

func TestEventBreakdown(t *testing.T) {
	ctx := context.Background()
	st, c, clk := newTest(t)
	// Day 1: a practises in Persian twice, b in Arabic.
	c.Add(practice("a", map[string]any{"lang": "fa", "collection": "b_colours", "level": 2, "cards": 10}))
	c.Add(practice("a", map[string]any{"lang": "fa", "collection": "a_numbers", "level": 2.0}))
	c.Add(practice("b", map[string]any{"lang": "ar", "collection": "b_colours", "level": "2"}))
	c.Add(Input{App: "app", Kind: KindEvent, Name: "practice", Visitor: "u:c", User: "c"}) // no props
	c.Add(Input{App: "app", Kind: KindEvent, Name: "purchase", Props: json.RawMessage(`{"lang":"fa"}`), Visitor: "u:a", User: "a", Value: ptr(9)})
	c.Add(Input{App: "other", Kind: KindEvent, Name: "practice", Props: json.RawMessage(`{"lang":"fa"}`), Visitor: "u:z", User: "z"})
	c.Flush(ctx)
	clk.add(24 * time.Hour)
	// Day 2: c in Persian, and an event of another name that starts the same.
	c.Add(practice("c", map[string]any{"lang": "fa", "collection": "b_colours", "installed": true}))
	c.Add(Input{App: "app", Kind: KindEvent, Name: "practice: b_colours", Visitor: "u:d", User: "d"})
	c.Flush(ctx)
	from, to := clk.t.AddDate(0, 0, -1), clk.t

	b, err := st.EventBreakdown(ctx, "app", model.EventFilter{Event: "practice"}, "lang", from, to, 0)
	if err != nil {
		t.Fatal(err)
	}
	if b.Total.Hits != 5 || b.Total.Visitors != 3 || !slices.Equal(b.Total.Daily, []int{4, 1}) || !slices.Equal(b.Days, []string{"2026-12-01", "2026-12-02"}) {
		t.Fatalf("total: %+v %v", b.Total, b.Days)
	}
	want := []PropRow{
		{Value: str("fa"), Hits: 3, Visitors: 2, Daily: []int{2, 1}},
		{Value: str("ar"), Hits: 1, Visitors: 1, Daily: []int{1, 0}},
		{Value: nil, Hits: 1, Visitors: 1, Daily: []int{1, 0}},
	}
	if len(b.Rows) != len(want) || b.More != 0 {
		t.Fatalf("rows: %+v", b.Rows)
	}
	for i, w := range want {
		g := b.Rows[i]
		if (g.Value == nil) != (w.Value == nil) || (g.Value != nil && *g.Value != *w.Value) || g.Hits != w.Hits || g.Visitors != w.Visitors || !slices.Equal(g.Daily, w.Daily) {
			t.Errorf("row %d: %+v, want %+v", i, g, w)
		}
	}

	// Numbers in any form count as one value; a filter by text matches them.
	b, _ = st.EventBreakdown(ctx, "app", model.EventFilter{Event: "practice", Props: map[string]any{"collection": "b_colours"}}, "level", from, to, 0)
	if b.Total.Hits != 3 || len(b.Rows) != 2 || *b.Rows[0].Value != "2" || b.Rows[0].Hits != 2 || b.Rows[1].Value != nil || b.Where["collection"] != "b_colours" {
		t.Fatalf("level of b_colours: %+v", b)
	}
	b, _ = st.EventBreakdown(ctx, "app", model.EventFilter{Event: "practice", Props: map[string]any{"level": "2", "lang": "fa"}}, "", from, to, 0)
	if b.Total.Hits != 2 || len(b.Rows) != 0 {
		t.Fatalf("level 2 in Persian: %+v", b)
	}
	b, _ = st.EventBreakdown(ctx, "app", model.EventFilter{Event: "practice", Props: map[string]any{"installed": true}}, "", from, to, 0)
	if b.Total.Hits != 1 {
		t.Fatalf("a boolean: %+v", b.Total)
	}
	// A limit leaves the rest out; a prefix takes in other names.
	b, _ = st.EventBreakdown(ctx, "app", model.EventFilter{Event: "practice"}, "lang", from, to, 1)
	if len(b.Rows) != 1 || b.More != 2 {
		t.Fatalf("limit: %+v", b)
	}
	b, _ = st.EventBreakdown(ctx, "app", model.EventFilter{Event: "practice", Match: "prefix"}, "", from, to, 0)
	if b.Total.Hits != 6 || b.Match != "prefix" {
		t.Fatalf("prefix: %+v", b.Total)
	}
	// Amounts.
	b, _ = st.EventBreakdown(ctx, "app", model.EventFilter{Event: "purchase"}, "lang", from, to, 0)
	if b.Total.Amount != 9 || b.Rows[0].Amount != 9 {
		t.Fatalf("amount: %+v", b)
	}

	keys, sampled, err := st.EventPropKeys(ctx, "app", "practice", from, to)
	if err != nil || sampled != 4 {
		t.Fatalf("keys: %v %d", err, sampled)
	}
	got := map[string]PropKey{}
	var order []string
	for _, k := range keys {
		got[k.Key] = k
		order = append(order, k.Key)
	}
	if !slices.Equal(order[:2], []string{"collection", "lang"}) || got["lang"].Events != 4 || got["lang"].Values != 2 || !slices.Equal(got["lang"].Top, []string{"fa", "ar"}) ||
		got["level"].Values != 1 || got["installed"].Top[0] != "true" || got["cards"].Events != 1 {
		t.Fatalf("keys: %+v", keys)
	}

	// Segments and the cancelling check use the same filters.
	seg := func(cond model.Condition) []string {
		t.Helper()
		in := model.SegmentInput{Name: "x", Rules: model.SegmentRules{Conditions: []model.Condition{cond}}}
		if err := in.Normalize(); err != nil {
			t.Fatal(err)
		}
		users, _, err := st.SegmentUsers(ctx, "app", in.Rules, 100)
		if err != nil {
			t.Fatal(err)
		}
		return users
	}
	for name, c := range map[string]struct{ got, want []string }{
		"practised in Persian":  {seg(model.Condition{Type: "did", Event: "practice", Props: map[string]any{"lang": "fa"}, Days: 7}), []string{"a", "c"}},
		"twice in Persian":      {seg(model.Condition{Type: "did", Event: "practice", Props: map[string]any{"lang": "fa"}, Min: 2, Days: 7}), []string{"a"}},
		"level 2 (any form)":    {seg(model.Condition{Type: "did", Event: "practice", Props: map[string]any{"level": 2.0}, Days: 7}), []string{"a", "b"}},
		"not in Persian":        {seg(model.Condition{Type: "didNot", Event: "practice", Props: map[string]any{"lang": "fa"}, Days: 7}), []string{"b", "d"}},
		"any practice (prefix)": {seg(model.Condition{Type: "did", Event: "practice", Match: "prefix", Days: 7}), []string{"a", "b", "c", "d"}},
		"prefix and props":      {seg(model.Condition{Type: "did", Event: "pract", Match: "prefix", Props: map[string]any{"collection": "b_colours"}, Days: 7}), []string{"a", "b", "c"}},
		"only the exact name":   {seg(model.Condition{Type: "did", Event: "practice", Days: 7}), []string{"a", "b", "c"}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s: got %v, want %v", name, c.got, c.want)
		}
	}
	since := clk.t.AddDate(0, 0, -3)
	for _, c := range []struct {
		user string
		f    model.EventFilter
		want bool
	}{
		{"a", model.EventFilter{Event: "practice", Props: map[string]any{"lang": "fa"}}, true},
		{"b", model.EventFilter{Event: "practice", Props: map[string]any{"lang": "fa"}}, false},
		{"d", model.EventFilter{Event: "practice"}, false},
		{"d", model.EventFilter{Event: "practice", Match: "prefix"}, true},
	} {
		if did, err := st.DidSince(ctx, "app", c.user, c.f, since); err != nil || did != c.want {
			t.Errorf("%s did %+v: %v %v", c.user, c.f, did, err)
		}
	}

	// Funnel steps with properties: practise in Persian, then buy.
	fr, err := st.Funnel(ctx, "app", []model.FunnelStep{
		{Type: model.StepEvent, Event: "practice", Props: map[string]any{"lang": "fa"}},
		{Type: model.StepEvent, Event: "purchase"},
	}, from, to)
	if err != nil || !slices.Equal(fr.Visitors, []int{2, 1}) {
		t.Fatalf("funnel: %+v %v", fr, err)
	}
	fr, _ = st.Funnel(ctx, "app", []model.FunnelStep{
		{Type: model.StepEvent, Event: "practice", Props: map[string]any{"lang": "ar"}},
		{Type: model.StepEvent, Event: "practice", Match: "prefix"},
	}, from, to)
	if !slices.Equal(fr.Visitors, []int{1, 0}) {
		t.Fatalf("funnel with a prefix: %+v", fr)
	}
}

func ptr(f float64) *float64 { return &f }

// Property kinds: numbers and booleans come back as they were given, and
// gt and lt compare numbers only.
func TestTypedProps(t *testing.T) {
	ctx := context.Background()
	st, _, _ := newTest(t)
	set := func(user string, raw map[string]any) map[string]any {
		t.Helper()
		s, rm, err := model.NormalizeProps(raw)
		if err != nil {
			t.Fatal(err)
		}
		got, err := st.SetProps(ctx, "app", user, s, rm)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := set("a", map[string]any{"installed": true, "age": 31.0, "zip": "01234", "score": 2.5})
	if got["installed"] != true || got["age"] != 31.0 || got["zip"] != "01234" || got["score"] != 2.5 {
		t.Fatalf("typed: %#v", got)
	}
	text, _ := st.Props(ctx, "app", "a")
	if text["installed"] != "true" || text["age"] != "31" || text["score"] != "2.5" {
		t.Fatalf("text: %v", text)
	}
	set("b", map[string]any{"age": "40", "installed": false})
	set("c", map[string]any{"age": "unknown"})
	set("d", map[string]any{"age": true})
	// A property stored before kinds were kept is text.
	if _, err := st.db.ExecContext(ctx, `INSERT INTO props(app_id, user_id, key, value, updated_at) VALUES('app', 'e', 'age', '19', 0)`); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.TypedProps(ctx, "app", "e"); p["age"] != "19" {
		t.Fatalf("old: %#v", p)
	}
	seg := func(op, value string) []string {
		t.Helper()
		in := model.SegmentInput{Name: "x", Rules: model.SegmentRules{Conditions: []model.Condition{{Type: "prop", Key: "age", Op: op, Value: value}}}}
		if err := in.Normalize(); err != nil {
			t.Fatal(err)
		}
		users, _, err := st.SegmentUsers(ctx, "app", in.Rules, 100)
		if err != nil {
			t.Fatal(err)
		}
		return users
	}
	if got := seg("gt", "30"); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("age > 30: %v", got)
	}
	if got := seg("lt", "35"); !slices.Equal(got, []string{"a", "e"}) {
		t.Errorf("age < 35 (text that is not a number and booleans never match): %v", got)
	}
	if got := seg("is", "true"); !slices.Equal(got, []string{"d"}) {
		t.Errorf("age is true: %v", got)
	}
}
