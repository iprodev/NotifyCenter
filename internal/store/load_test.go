package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/iprodev/notifycenter/internal/model"
)

// TestLoad fills a database the way a busy app would and checks that the
// hot queries stay fast. It takes a while, so it only runs with NC_LOAD=1:
//
//	NC_LOAD=1 go test ./internal/store -run Load -v
//
// NC_LOAD_SCALE multiplies the amount of data (default 1).
func TestLoad(t *testing.T) {
	if os.Getenv("NC_LOAD") == "" {
		t.Skip("set NC_LOAD=1 to run the load test")
	}
	scale := 1
	if v, err := strconv.Atoi(os.Getenv("NC_LOAD_SCALE")); err == nil && v > 0 {
		scale = v
	}
	var (
		users      = 20000 * scale
		perUser    = 5     // personal notifications per user
		broadcasts = 60    // live notifications for everyone
		devices    = users // one push device per user
	)
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "load.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, _, err := s.CreateApp(ctx, model.AppInput{ID: "shop", Name: "Shop"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CreateApp(ctx, model.AppInput{ID: "blog", Name: "Blog"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	create := func(app, title string, users []string, push bool) string {
		in := model.NotificationInput{App: app, Title: title, Body: "Some text for the body", Target: model.Target{Users: users}, Push: push}
		if err := in.Normalize(now); err != nil {
			t.Fatal(err)
		}
		n, _, err := s.CreateNotification(ctx, in, "")
		if err != nil {
			t.Fatal(err)
		}
		return n.ID
	}
	user := func(i int) string { return "user-" + strconv.Itoa(i) }

	start := time.Now()
	var broadcastIDs []string
	for i := range broadcasts {
		broadcastIDs = append(broadcastIDs, create("shop", fmt.Sprintf("Broadcast %d", i), nil, false))
	}
	for i := range users * perUser {
		create("shop", "Your order shipped", []string{user(i % users)}, false)
	}
	for i := range 5000 {
		create("blog", "Other app", []string{user(i)}, false)
	}
	created := users*perUser + broadcasts + 5000
	t.Logf("data: %d notifications in %v (%.0f a second, one transaction each)", created, time.Since(start).Round(time.Millisecond),
		float64(created)/time.Since(start).Seconds())

	// Every user has seen and read some broadcasts.
	start = time.Now()
	for i := range users {
		evs := []Event{{ID: broadcastIDs[i%broadcasts], Type: model.EventSeen}, {ID: broadcastIDs[(i+1)%broadcasts], Type: model.EventRead}}
		if _, err := s.RecordEvents(ctx, "shop", user(i), evs); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("data: %d event batches in %v", users, time.Since(start).Round(time.Millisecond))

	// One push device per user and a broadcast pushed to all of them.
	start = time.Now()
	subs := make([]Subscription, 0, devices)
	for i := range devices {
		sub, err := s.UpsertSubscription(ctx, Subscription{App: "shop", Kind: KindFCM, Address: "token-" + strconv.Itoa(i), User: user(i), Platform: "android"})
		if err != nil {
			t.Fatal(err)
		}
		subs = append(subs, sub)
	}
	pushed := create("shop", "Big sale", nil, true)
	// Some notifications scheduled for later.
	later := now.Add(time.Hour)
	for i := range 20 {
		in := model.NotificationInput{App: "shop", Title: fmt.Sprintf("Scheduled %d", i), StartsAt: &later}
		if err := in.Normalize(now); err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.CreateNotification(ctx, in, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.EnqueuePush(ctx, pushed, subs); err != nil {
		t.Fatal(err)
	}
	t.Logf("data: %d devices and one push queued for all in %v", devices, time.Since(start).Round(time.Millisecond))

	// Each check: average time per call, and the most it may take. The
	// limits are about ten times what a laptop needs, for slow CI machines.
	check := func(name string, runs int, limit time.Duration, fn func(i int) error) {
		t.Helper()
		start := time.Now()
		for i := range runs {
			if err := fn(i); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		avg := time.Since(start) / time.Duration(runs)
		t.Logf("%-28s %10v", name, avg.Round(time.Microsecond))
		if avg > limit {
			t.Errorf("%s takes %v on average, more than %v", name, avg, limit)
		}
	}

	check("inbox of a user", 200, 10*time.Millisecond, func(i int) error {
		c, err := s.Candidates(ctx, "shop", user(i*97%users), true)
		if err == nil && len(c) != broadcasts+1+perUser {
			return fmt.Errorf("got %d notifications, want %d", len(c), broadcasts+1+perUser)
		}
		return err
	})
	check("inbox of an anonymous user", 200, 10*time.Millisecond, func(i int) error {
		_, err := s.Candidates(ctx, "shop", "anon-"+strconv.Itoa(i), false)
		return err
	})
	check("record read and click", 500, 5*time.Millisecond, func(i int) error {
		_, err := s.RecordEvents(ctx, "shop", user(i), []Event{{ID: broadcastIDs[i%broadcasts], Type: model.EventRead}, {ID: pushed, Type: model.EventClick}})
		return err
	})
	check("notifications to push", 100, 10*time.Millisecond, func(int) error {
		_, err := s.PendingPush(ctx, 50)
		return err
	})
	check("push queue", 100, 10*time.Millisecond, func(int) error {
		_, err := s.DueJobs(ctx, 64, false)
		return err
	})
	check("schedule changes", 100, 10*time.Millisecond, func(i int) error {
		// The watcher looks at the last few seconds; 20 notifications start then.
		tr, err := s.Transitions(ctx, later.Add(-5*time.Second), later)
		if err == nil && len(tr) != 20 {
			return fmt.Errorf("got %d changes, want 20", len(tr))
		}
		return err
	})
	check("devices of a user", 200, 5*time.Millisecond, func(i int) error {
		_, err := s.UserSubscriptions(ctx, "shop", user(i))
		return err
	})
	check("delivery report", 100, 10*time.Millisecond, func(int) error {
		total, _, _, err := s.DeliveryReport(ctx, pushed)
		if err == nil && total.Total != devices {
			return fmt.Errorf("report counts %d deliveries, want %d", total.Total, devices)
		}
		return err
	})
	check("delivery list page", 50, 20*time.Millisecond, func(int) error {
		_, _, err := s.ListDeliveries(ctx, pushed, DeliveryFilter{Limit: 30})
		return err
	})
	check("admin list page", 50, 50*time.Millisecond, func(int) error {
		_, _, err := s.ListNotifications(ctx, ListFilter{App: "shop", Limit: 30})
		return err
	})
	check("dashboard", 50, 50*time.Millisecond, func(int) error {
		o, err := s.Overview(ctx, "", 14)
		if err == nil && (o.Total != created+21 || o.Scheduled != 20 || o.Active != created+1 || o.Users != users) {
			return fmt.Errorf("dashboard says %+v", o)
		}
		return err
	})

	if fi, err := os.Stat(path); err == nil {
		t.Logf("database file: %.0f MB (plus the WAL)", float64(fi.Size())/1e6)
	}

	// Retention: nothing is old yet, so this measures the cost of looking.
	check("hourly cleanup", 5, 200*time.Millisecond, func(int) error {
		_, err := s.PurgeData(ctx, Retention{Ended: now.AddDate(0, 0, -90), Personal: now.AddDate(0, 0, -180), Deliveries: now.AddDate(0, 0, -30)})
		return err
	})
}
