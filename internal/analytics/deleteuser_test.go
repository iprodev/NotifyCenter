package analytics

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Deleting a user's statistics leaves the daily totals as if the user had
// never come, except the sketch of unique visitors.
func TestDeleteUserSubtractsTotals(t *testing.T) {
	ctx := context.Background()
	play := func(withA bool) *Store {
		st, c, clk := newTest(t)
		add := func(in Input) {
			if in.Visitor == "u:a" && !withA {
				return
			}
			c.Add(in)
		}
		ev := func(visitor, user, name string, value float64, notification string) Input {
			return Input{App: "shop", Kind: KindEvent, Name: name, Visitor: visitor, User: user, Value: &value, Notification: notification}
		}
		page := func(visitor, user, url, ref string) Input {
			in := pv("shop", visitor, url, ref, iphone)
			in.User = user
			return in
		}
		for range 2 {
			// A: a visit from a campaign with three pages and a purchase
			// credited to a notification, then later a one-page visit.
			add(page("u:a", "a", "https://shop.example/?utm_source=news&utm_medium=email&utm_campaign=winter", ""))
			clk.add(time.Minute)
			add(page("u:a", "a", "https://shop.example/pricing", "https://shop.example/"))
			add(ev("u:a", "a", "purchase", 19.5, "n1"))
			add(page("u:b", "b", "https://shop.example/pricing", "https://www.google.com/"))
			clk.add(time.Minute)
			add(page("u:a", "a", "https://shop.example/thanks", "https://shop.example/pricing"))
			add(ev("u:b", "b", "purchase", 5, "n1"))
			add(pv("shop", "h:x", "https://shop.example/", "", chrome))
			clk.add(2 * time.Hour)
			add(page("u:a", "a", "https://shop.example/help", ""))
			add(ev("u:a", "a", "practice", 0, ""))
			add(page("u:b", "b", "https://shop.example/help", ""))
			add(page("u:b", "b", "https://shop.example/help/faq", "https://shop.example/help"))
			if err := c.Flush(ctx); err != nil {
				t.Fatal(err)
			}
			clk.add(24 * time.Hour)
		}
		return st
	}
	dump := func(st *Store) string {
		var b strings.Builder
		for _, q := range []string{
			`SELECT day, pageviews, sessions, bounces, events FROM daily ORDER BY day`,
			`SELECT dim, day, value, hits, sessions, ROUND(amount, 2) FROM daily_dim ORDER BY dim, day, value`,
			`SELECT notification, name, count, ROUND(amount, 2) FROM conversions ORDER BY notification, name`,
		} {
			rows, err := st.db.QueryContext(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			cols, _ := rows.Columns()
			for rows.Next() {
				vals := make([]any, len(cols))
				ptrs := make([]any, len(cols))
				for i := range vals {
					ptrs[i] = &vals[i]
				}
				if err := rows.Scan(ptrs...); err != nil {
					t.Fatal(err)
				}
				fmt.Fprintln(&b, vals...)
			}
			rows.Close()
			b.WriteString("--\n")
		}
		return b.String()
	}

	with, without := play(true), play(false)
	if dump(with) == dump(without) {
		t.Fatal("the user's hits should show in the totals first")
	}
	n, err := with.DeleteUser(ctx, "shop", "a")
	if err != nil || n != 12 {
		t.Fatalf("deleted %d hits: %v", n, err)
	}
	if got, want := dump(with), dump(without); got != want {
		t.Fatalf("totals after deleting the user:\n%s\nwant as without them:\n%s", got, want)
	}
	// The others' raw hits stay.
	var left int
	if err := with.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM hits WHERE app_id = 'shop'`).Scan(&left); err != nil || left != 10 {
		t.Fatalf("hits left: %d %v", left, err)
	}
}
