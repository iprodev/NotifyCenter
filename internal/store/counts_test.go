package store

import (
	"context"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/model"
)

// referenceCounts is how counts were computed before the counters: a scan
// of every notification. The counters must always agree with it.
func referenceCounts(t *testing.T, s *Store) map[string]model.AppCounts {
	t.Helper()
	rows, err := s.db.Query(`
SELECT app_id,
  SUM(CASE WHEN archived_at IS NULL AND draft = 0 AND starts_at <= ?1 AND (ends_at IS NULL OR ends_at > ?1) THEN 1 ELSE 0 END),
  SUM(CASE WHEN archived_at IS NULL AND draft = 0 AND starts_at > ?1 THEN 1 ELSE 0 END),
  SUM(CASE WHEN archived_at IS NULL AND draft = 1 THEN 1 ELSE 0 END),
  COUNT(*)
FROM notifications GROUP BY app_id`, ms(s.Now()))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]model.AppCounts{}
	for rows.Next() {
		var id string
		var c model.AppCounts
		if err := rows.Scan(&id, &c.Active, &c.Scheduled, &c.Draft, &c.Total); err != nil {
			t.Fatal(err)
		}
		out[id] = c
	}
	return out
}

func referenceDays(t *testing.T, s *Store, app string) map[string][4]int {
	t.Helper()
	out := map[string][4]int{}
	for i, col := range []string{"seen_at", "read_at", "clicked_at", "dismissed_at"} {
		rows, err := s.db.Query(`SELECT strftime('%Y-%m-%d', `+col+` / 1000, 'unixepoch'), COUNT(*) FROM user_states
			WHERE app_id = ? AND `+col+` IS NOT NULL GROUP BY 1`, app)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var day string
			var n int
			rows.Scan(&day, &n)
			v := out[day]
			v[i] = n
			out[day] = v
		}
		rows.Close()
	}
	return out
}

func TestCountersMatchAScan(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	clock := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return clock }
	for _, id := range []string{"shop", "blog"} {
		if _, _, err := s.CreateApp(ctx, model.AppInput{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	rng := rand.New(rand.NewPCG(1, 2))
	var ids []string
	check := func(step string) {
		t.Helper()
		got, err := s.appCounts(ctx)
		if err != nil {
			t.Fatal(err)
		}
		want := referenceCounts(t, s)
		for _, app := range []string{"shop", "blog"} {
			if got[app] != want[app] {
				t.Fatalf("%s: %s counts %+v, scan says %+v", step, app, got[app], want[app])
			}
		}
	}
	for i := range 300 {
		app := []string{"shop", "blog"}[rng.IntN(2)]
		in := model.NotificationInput{App: app, Title: fmt.Sprint("n", i), Draft: rng.IntN(6) == 0}
		start := clock.Add(time.Duration(rng.IntN(48)-24) * time.Hour)
		in.StartsAt = &start
		if rng.IntN(3) == 0 {
			end := start.Add(time.Duration(1+rng.IntN(48)) * time.Hour)
			in.EndsAt = &end
		}
		if rng.IntN(3) == 0 {
			in.Target.Users = []string{fmt.Sprint("u", rng.IntN(20))}
		}
		if err := in.Normalize(start); err != nil {
			t.Fatal(err)
		}
		n, _, err := s.CreateNotification(ctx, in, "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, n.ID)
	}
	check("after creating")

	// Archive, restore, publish drafts, edit and delete at random.
	for range 200 {
		id := ids[rng.IntN(len(ids))]
		switch rng.IntN(4) {
		case 0:
			if _, err := s.SetArchived(ctx, id, true); err != nil && err != ErrNotFound {
				t.Fatal(err)
			}
		case 1:
			if _, err := s.SetArchived(ctx, id, false); err != nil && err != ErrNotFound {
				t.Fatal(err)
			}
		case 2:
			n, err := s.GetNotification(ctx, id)
			if err == ErrNotFound {
				continue
			} else if err != nil {
				t.Fatal(err)
			}
			in := n.ToInput()
			in.Draft = !in.Draft
			if err := in.Normalize(clock); err == nil {
				if _, err := s.UpdateNotification(ctx, id, in); err != nil {
					t.Fatal(err)
				}
			}
		case 3:
			if err := s.DeleteNotification(ctx, id); err != nil && err != ErrNotFound {
				t.Fatal(err)
			}
		}
	}
	check("after changes")

	// Time passes: notifications start and end.
	clock = clock.Add(30 * time.Hour)
	check("a day later")

	// Interactions on several days.
	for d := range 3 {
		for u := range 15 {
			id := ids[rng.IntN(len(ids))]
			types := []string{model.EventSeen, model.EventRead, model.EventClick, model.EventDismiss}
			evs := []Event{{ID: id, Type: types[rng.IntN(4)]}, {ID: ids[rng.IntN(len(ids))], Type: model.EventSeen}}
			if _, err := s.RecordEvents(ctx, "shop", fmt.Sprint("u", u), evs); err != nil {
				t.Fatal(err)
			}
		}
		clock = clock.Add(24 * time.Hour)
		_ = d
	}
	o, err := s.Overview(ctx, "shop", 14)
	if err != nil {
		t.Fatal(err)
	}
	want := referenceDays(t, s, "shop")
	for _, dc := range o.Days {
		w := want[dc.Day]
		if dc.Seen != w[0] || dc.Read != w[1] || dc.Clicked != w[2] || dc.Dismissed != w[3] {
			t.Fatalf("%s: counters %+v, scan %v", dc.Day, dc, w)
		}
	}
	var users int
	s.db.QueryRow(`SELECT COUNT(DISTINCT user_id) FROM user_states WHERE app_id = 'shop' AND seen_at >= ?`, ms(time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC))).Scan(&users)
	if o.Users != users || users == 0 {
		t.Fatalf("active users %d, scan %d", o.Users, users)
	}

	// The daily counts outlive the notifications; deleting an app removes its counters.
	if _, err := s.PurgeData(ctx, Retention{Ended: clock, Personal: clock}); err != nil {
		t.Fatal(err)
	}
	check("after the cleanup")
	if o2, _ := s.Overview(ctx, "shop", 14); o2.Period != o.Period {
		t.Fatalf("history changed after the cleanup: %+v -> %+v", o.Period, o2.Period)
	}
	if err := s.DeleteApp(ctx, "shop"); err != nil {
		t.Fatal(err)
	}
	var left int
	s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM app_counts WHERE app_id = 'shop') + (SELECT COUNT(*) FROM daily_stats WHERE app_id = 'shop') + (SELECT COUNT(*) FROM user_activity WHERE app_id = 'shop')`).Scan(&left)
	if left != 0 {
		t.Fatalf("%d counter rows left after deleting the app", left)
	}
	check("after deleting an app")

	// Old activity is cleaned up.
	clock = clock.AddDate(0, 0, 100)
	if _, err := s.PurgeData(ctx, Retention{}); err != nil {
		t.Fatal(err)
	}
	s.db.QueryRow(`SELECT COUNT(*) FROM user_activity`).Scan(&left)
	if left != 0 {
		t.Fatalf("%d activity rows older than 90 days kept", left)
	}
}

func TestDeliveryCountsMatchTheLog(t *testing.T) {
	ctx := context.Background()
	s, err := Open(filepath.Join(t.TempDir(), "d.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, _, err := s.CreateApp(ctx, model.AppInput{ID: "shop"}); err != nil {
		t.Fatal(err)
	}
	in := model.NotificationInput{App: "shop", Title: "Sale", Push: true}
	if err := in.Normalize(s.Now()); err != nil {
		t.Fatal(err)
	}
	n, _, err := s.CreateNotification(ctx, in, "")
	if err != nil {
		t.Fatal(err)
	}
	var subs []Subscription
	for i := range 40 {
		kind := []string{KindWebPush, KindFCM}[i%2]
		sub, err := s.UpsertSubscription(ctx, Subscription{App: "shop", Kind: kind, Address: fmt.Sprintf("addr-%d", i), User: fmt.Sprintf("u%d", i)})
		if err != nil {
			t.Fatal(err)
		}
		subs = append(subs, sub)
	}
	if err := s.EnqueuePush(ctx, n.ID, subs); err != nil {
		t.Fatal(err)
	}
	jobs, err := s.DueJobs(ctx, 100, false)
	if err != nil {
		t.Fatal(err)
	}
	for i, j := range jobs {
		switch i % 5 {
		case 0, 1:
			if err := s.JobDelivered(ctx, j); err != nil {
				t.Fatal(err)
			}
			if i%5 == 0 {
				if _, _, err := s.MarkOpened(ctx, j.ID); err != nil {
					t.Fatal(err)
				}
			}
		case 2:
			if err := s.JobGone(ctx, j, ""); err != nil {
				t.Fatal(err)
			}
		case 3:
			if err := s.DropJob(ctx, j, "gone"); err != nil {
				t.Fatal(err)
			}
		}
	}
	total, byKind, pruned, err := s.DeliveryReport(ctx, n.ID)
	if err != nil || pruned {
		t.Fatal(err, pruned)
	}
	rows, err := s.db.Query(`SELECT kind, COUNT(*), SUM(status = 'pending'), SUM(status = 'delivered'), SUM(status = 'failed'), SUM(opened_at IS NOT NULL)
		FROM push_deliveries WHERE notification_id = ? GROUP BY kind`, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	sum := 0
	for rows.Next() {
		var kind string
		var c DeliveryCounts
		rows.Scan(&kind, &c.Total, &c.Pending, &c.Delivered, &c.Failed, &c.Opened)
		if byKind[kind] != c {
			t.Fatalf("%s: counters %+v, log %+v", kind, byKind[kind], c)
		}
		sum += c.Total
	}
	rows.Close()
	if total.Total != 40 || sum != 40 || total.Opened == 0 || total.Pending == 0 || total.Failed == 0 {
		t.Fatalf("total %+v", total)
	}

	// Cleaning up the log keeps the counts and says so.
	s.Now = func() time.Time { return time.Now().AddDate(0, 0, 40) }
	if _, err := s.PurgeData(ctx, Retention{Deliveries: s.Now().AddDate(0, 0, -30)}); err != nil {
		t.Fatal(err)
	}
	after, _, pruned, err := s.DeliveryReport(ctx, n.ID)
	if err != nil || after != total {
		t.Fatalf("counts changed with the cleanup: %+v -> %+v %v", total, after, err)
	}
	if pruned {
		t.Fatal("pending deliveries are still in the log, so it is not pruned")
	}
}
