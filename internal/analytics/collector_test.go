package analytics

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"
)

type testClock struct{ t time.Time }

func (c *testClock) now() time.Time      { return c.t }
func (c *testClock) add(d time.Duration) { c.t = c.t.Add(d) }
func newTest(t *testing.T) (*Store, *Collector, *testClock) {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "analytics.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	clk := &testClock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	st.Now = clk.now
	c := NewCollector(st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.Now = clk.now
	return st, c, clk
}

var chrome = ParseAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
var iphone = ParseAgent("Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1")

func pv(app, visitor, url, ref string, a Agent) Input {
	return Input{App: app, Kind: KindPageview, URL: url, Referrer: ref, Visitor: visitor, Agent: a, Country: "SE"}
}

func TestCollectAndReport(t *testing.T) {
	ctx := context.Background()
	st, c, clk := newTest(t)

	// Visitor A: from Google, three pages.
	c.Add(pv("shop", "h:a", "https://shop.example/?utm_campaign=winter", "https://www.google.com/search?q=x", chrome))
	clk.add(time.Minute)
	c.Add(pv("shop", "h:a", "https://shop.example/products/", "https://shop.example/", chrome))
	clk.add(time.Minute)
	c.Add(pv("shop", "h:a", "https://shop.example/pricing?x=1#top", "https://shop.example/products", chrome))
	// Visitor B: direct, one page (a bounce), then buys.
	c.Add(pv("shop", "u:42", "https://shop.example/pricing", "", iphone))
	v := 19.5
	c.Add(Input{App: "shop", Kind: KindEvent, Name: "purchase", Visitor: "u:42", User: "42", Value: &v, Props: json.RawMessage(`{"plan":"pro"}`)})
	// Another app is kept apart.
	c.Add(pv("blog", "h:z", "https://blog.example/", "", chrome))
	if err := c.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if n := c.Current("shop"); n != 2 {
		t.Fatalf("current visitors: %d", n)
	}

	// Visitor A comes back after an hour: a new visit, the same visitor.
	clk.add(time.Hour)
	c.Add(pv("shop", "h:a", "https://shop.example/", "", chrome))
	if err := c.Flush(ctx); err != nil {
		t.Fatal(err)
	}

	day := clk.t
	r, err := st.Report(ctx, "shop", day, day, 10)
	if err != nil {
		t.Fatal(err)
	}
	tt := r.Totals
	if tt.Visitors != 2 || tt.Pageviews != 5 || tt.Sessions != 3 || tt.Events != 1 {
		t.Fatalf("totals: %+v", tt)
	}
	// Visits: A1 (3 pages), B (1 page), A2 (1 page) -> two of three bounced.
	if tt.BounceRate != 0.67 || tt.PagesPerSession != 1.67 {
		t.Fatalf("bounce and depth: %+v", tt)
	}
	list := func(dim string) map[string]Row {
		out := map[string]Row{}
		for _, row := range r.Lists[dim] {
			out[row.Value] = row
		}
		return out
	}
	if p := list("page"); p["/pricing"].Hits != 2 || p["/products"].Hits != 1 || p["/"].Hits != 2 {
		t.Fatalf("pages: %+v", r.Lists["page"])
	}
	if s := list("source"); s["google.com"].Sessions != 1 || s[""].Sessions != 2 || s["google.com"].Hits != 3 {
		t.Fatalf("sources: %+v", r.Lists["source"])
	}
	if cp := list("campaign"); cp["winter"].Sessions != 1 {
		t.Fatalf("campaigns: %+v", r.Lists["campaign"])
	}
	if d := list("device"); d["desktop"].Sessions != 2 || d["mobile"].Sessions != 1 {
		t.Fatalf("devices: %+v", r.Lists["device"])
	}
	if e := list("event"); e["purchase"].Hits != 1 || e["purchase"].Amount != 19.5 {
		t.Fatalf("events: %+v", r.Lists["event"])
	}
	if en := list("entry"); en["/"].Sessions != 2 || en["/pricing"].Sessions != 1 {
		t.Fatalf("entry pages: %+v", r.Lists["entry"])
	}
	if r.Users.Active != 1 || r.Users.New != 1 || r.Users.Total != 1 {
		t.Fatalf("known users: %+v", r.Users)
	}
	if len(r.Days) != 1 || r.Days[0].Visitors != 2 {
		t.Fatalf("days: %+v", r.Days)
	}
	if b, _ := st.Report(ctx, "blog", day, day, 10); b.Totals.Pageviews != 1 {
		t.Fatalf("blog: %+v", b.Totals)
	}

	// A week later: the previous period is compared, and old hits go.
	clk.add(7 * 24 * time.Hour)
	c.Add(pv("shop", "h:new", "https://shop.example/", "", chrome))
	c.Flush(ctx)
	r, _ = st.Report(ctx, "shop", clk.t.Add(-6*24*time.Hour), clk.t, 10)
	if r.Totals.Pageviews != 1 || r.Previous.Pageviews != 5 || len(r.Days) != 7 {
		t.Fatalf("week: %+v %+v %d", r.Totals, r.Previous, len(r.Days))
	}
	res, err := st.Purge(ctx, clk.t.Add(-24*time.Hour))
	if err != nil || res.Hits != 7 { // six of the shop, one of the blog
		t.Fatalf("purge: %+v %v", res, err)
	}
	r, _ = st.Report(ctx, "shop", day, day, 10)
	if r.Totals.Pageviews != 5 || r.Totals.Visitors != 2 {
		t.Fatalf("daily counters must outlive the hits: %+v", r.Totals)
	}
}

func TestAnonymousVisitorHash(t *testing.T) {
	ctx := context.Background()
	_, c, clk := newTest(t)
	a1, _ := c.AnonymousVisitor(ctx, "shop", "203.0.113.5", "UA")
	a2, _ := c.AnonymousVisitor(ctx, "shop", "203.0.113.5", "UA")
	b, _ := c.AnonymousVisitor(ctx, "shop", "203.0.113.6", "UA")
	other, _ := c.AnonymousVisitor(ctx, "blog", "203.0.113.5", "UA")
	if a1 != a2 || a1 == b || a1 == other || len(a1) != 22 {
		t.Fatalf("hashes: %s %s %s %s", a1, a2, b, other)
	}
	clk.add(24 * time.Hour)
	next, _ := c.AnonymousVisitor(ctx, "shop", "203.0.113.5", "UA")
	if next == a1 {
		t.Fatal("the hash must change every day")
	}
}

func TestParsePage(t *testing.T) {
	for _, c := range []struct{ url, ref, path, source, medium, campaign string }{
		{"https://a.example/x/?utm_source=Newsletter&utm_medium=email&utm_campaign=Dec", "", "/x", "newsletter", "email", "Dec"},
		{"https://a.example/", "https://www.a.example/old", "/", "", "", ""},
		{"https://a.example/p", "https://t.co/abc", "/p", "t.co", "referral", ""},
		{"https://a.example/%D8%B3%D9%84%D8%A7%D9%85", "", "/سلام", "", "", ""},
		{"https://a.example/?ref=producthunt", "", "/", "producthunt", "", ""},
		{"not a url %%", "", "/", "", "", ""},
	} {
		path, src := parsePage(c.url, c.ref)
		if path != c.path || src.source != c.source || src.medium != c.medium || src.campaign != c.campaign {
			t.Errorf("%s from %s: %s %+v", c.url, c.ref, path, src)
		}
	}
}
