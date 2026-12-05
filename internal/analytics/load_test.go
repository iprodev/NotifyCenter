package analytics

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestLoad fills a month of traffic and times the report. Run it with
// NC_LOAD=1 (NC_LOAD_SCALE=n for n times the traffic).
func TestLoad(t *testing.T) {
	if os.Getenv("NC_LOAD") == "" {
		t.Skip("set NC_LOAD=1 to run the load test")
	}
	scale := 1
	if v, err := strconv.Atoi(os.Getenv("NC_LOAD_SCALE")); err == nil && v > 0 {
		scale = v
	}
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "analytics.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	clock := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	st.Now = func() time.Time { return clock }
	c := NewCollector(st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.Now = st.Now
	rng := rand.New(rand.NewPCG(1, 2))
	agents := []Agent{chrome, iphone, ParseAgent("Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:133.0) Gecko/20100101 Firefox/133.0")}
	refs := []string{"", "", "https://www.google.com/", "https://t.co/x", "https://news.example/"}

	perDay := 30000 * scale // page views a day
	start := time.Now()
	total := 0
	for day := range 30 {
		for i := range perDay {
			clock = time.Date(2026, 11, 1+day, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * 24 * time.Hour / time.Duration(perDay))
			v := rng.IntN(perDay / 3)
			in := Input{App: "shop", Kind: KindPageview, Visitor: fmt.Sprintf("h:%d:%d", day, v), Agent: agents[v%3], Country: "SE",
				URL: fmt.Sprintf("https://shop.example/product/%d", rng.IntN(5000)), Referrer: refs[v%5]}
			if v%10 == 0 {
				in.User = fmt.Sprint("user-", v)
				in.Visitor = "u:" + in.User
			}
			c.Add(in)
			if v%20 == 0 {
				val := 10.0
				c.Add(Input{App: "shop", Kind: KindEvent, Name: "purchase", Visitor: in.Visitor, User: in.User, Value: &val})
				total++
			}
			total++
			if i%2000 == 0 {
				if err := c.Flush(ctx); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := c.Flush(ctx); err != nil {
			t.Fatal(err)
		}
	}
	took := time.Since(start)
	t.Logf("data: %d hits in %v (%.0f a second)", total, took.Round(time.Millisecond), float64(total)/took.Seconds())

	check := func(name string, runs int, limit time.Duration, fn func() error) {
		t.Helper()
		start := time.Now()
		for range runs {
			if err := fn(); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		avg := time.Since(start) / time.Duration(runs)
		t.Logf("%-24s %10v", name, avg.Round(time.Microsecond))
		if avg > limit {
			t.Errorf("%s takes %v, more than %v", name, avg, limit)
		}
	}
	check("report, 7 days", 20, 200*time.Millisecond, func() error {
		r, err := st.Report(ctx, "shop", clock.AddDate(0, 0, -6), clock, 10)
		if err == nil && r.Totals.Pageviews != 7*perDay {
			return fmt.Errorf("%d page views, want %d", r.Totals.Pageviews, 7*perDay)
		}
		return err
	})
	check("report, 30 days", 10, 500*time.Millisecond, func() error {
		_, err := st.Report(ctx, "shop", clock.AddDate(0, 0, -29), clock, 10)
		return err
	})
	if fi, err := os.Stat(path); err == nil {
		t.Logf("database file: %.0f MB", float64(fi.Size())/1e6)
	}
}
