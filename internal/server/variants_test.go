package server

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/iprodev/notifycenter/internal/model"
)

func TestVariants(t *testing.T) {
	e := newEnv(t)
	a := e.app("shop")
	e.admin("PATCH", "/v1/apps/shop", map[string]any{"analytics": map[string]any{"enabled": true}})
	sk := []string{"Authorization", "Bearer " + a.sk}

	// Too many variants, and one that changes nothing, are refused.
	four := []any{map[string]any{"title": "b"}, map[string]any{"title": "c"}, map[string]any{"title": "d"}, map[string]any{"title": "e"}}
	if r := e.do("POST", "/v1/notifications", map[string]any{"app": "shop", "title": "x", "variants": four}, sk...); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("four variants: %d %s", r.code, r.body)
	}
	if r := e.do("POST", "/v1/notifications", map[string]any{"app": "shop", "title": "x", "variants": []any{map[string]any{}}}, sk...); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("empty variant: %d %s", r.code, r.body)
	}

	n := e.publish(a, map[string]any{"app": "shop", "title": "Sale", "body": "20% off", "url": "/a",
		"translations": map[string]any{"fa": map[string]any{"title": "حراج"}},
		"variants":     []any{map[string]any{"title": "Last chance", "url": "/b"}}})
	id := n["id"].(string)
	if vs := n["variants"].([]any); len(vs) != 1 || vs[0].(map[string]any)["title"] != "Last chance" {
		t.Fatalf("variants: %v", n["variants"])
	}

	// Users are split between the two, each always on the same side.
	side := map[string]string{}
	count := map[string]int{}
	for i := range 200 {
		u := fmt.Sprintf("u%d", i)
		items := e.inbox(a, "user="+u)["items"].([]any)
		it := items[0].(map[string]any)
		title := it["title"].(string)
		wantURL := map[string]string{"Sale": "/a", "Last chance": "/b"}[title]
		if wantURL == "" || it["url"] != wantURL || it["text"] != "20% off" {
			t.Fatalf("%s: %v", u, it)
		}
		side[u] = title
		count[title]++
		if again := titles(e.inbox(a, "user="+u)); again[0] != title {
			t.Fatalf("%s moved from %q to %q", u, title, again[0])
		}
		// Everyone sees it; every fourth user clicks.
		typ := "seen"
		if i%4 == 0 {
			typ = "click"
		}
		if r := e.do("POST", "/v1/inbox/events", map[string]any{"user": u, "events": []any{map[string]any{"id": id, "type": typ}}}, "X-App-Key", a.pk); r.code != http.StatusOK {
			t.Fatalf("event: %d %s", r.code, r.body)
		}
	}
	if count["Sale"] < 70 || count["Last chance"] < 70 {
		t.Fatalf("uneven split: %v", count)
	}
	// A translated language without a translation of the variant keeps the
	// notification's own translation, whatever the side.
	for _, u := range []string{"u0", "u1", "u2", "u3"} {
		if got := titles(e.inbox(a, "user="+u+"&locale=fa")); got[0] != "حراج" {
			t.Fatalf("fa for %s: %v", u, got)
		}
	}

	// Purchases of users who clicked count for their side.
	bought := map[string]int{}
	for i := 0; i < 200; i += 8 {
		u := fmt.Sprintf("u%d", i)
		if r := e.do("POST", "/v1/track", map[string]any{"user": u, "name": "purchase", "value": 10}, sk...); r.code != http.StatusAccepted || r.json(t)["notification"] != id {
			t.Fatalf("track: %d %s", r.code, r.body)
		}
		bought[side[u]]++
	}
	if err := e.srv.collector.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}

	res := e.do("GET", "/v1/notifications/"+id+"/variants", nil, sk...).json(t)
	items := res["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("results: %v", res)
	}
	for i, title := range []string{"Sale", "Last chance"} {
		it := items[i].(map[string]any)
		st := it["stats"].(map[string]any)
		if it["name"] != model.VariantName(i) || it["title"] != title || st["seen"] != float64(count[title]) || it["conversions"] != float64(bought[title]) {
			t.Fatalf("variant %d: %v (want seen %d, conversions %d)", i, it, count[title], bought[title])
		}
		if it["amount"] != float64(bought[title]*10) {
			t.Fatalf("variant %d amount: %v", i, it["amount"])
		}
	}
	if res["minSeen"] != float64(minVariantSeen) {
		t.Fatalf("minSeen: %v", res["minSeen"])
	}
	if l, ok := res["leader"].(float64); ok {
		best := items[int(l)].(map[string]any)["conversionRate"].(float64)
		for _, it := range items {
			if it.(map[string]any)["conversionRate"].(float64) > best {
				t.Fatalf("leader %v is not the best: %v", l, items)
			}
		}
	}
	// The whole notification still counts everything.
	total := e.do("GET", "/v1/notifications/"+id+"/conversions", nil, sk...).json(t)
	if total["conversions"] != float64(bought["Sale"]+bought["Last chance"]) {
		t.Fatalf("total conversions: %v", total)
	}

	// The preview shows either side.
	prev := func(q string) string {
		r := e.do("POST", "/v1/preview"+q, map[string]any{"app": "shop", "title": "Sale", "variants": []any{map[string]any{"title": "Last chance"}}}, sk...)
		if r.code != http.StatusOK {
			t.Fatalf("preview: %d %s", r.code, r.body)
		}
		return r.json(t)["title"].(string)
	}
	if prev("") != "Sale" || prev("?variant=1") != "Last chance" || prev("?variant=9") != "Sale" {
		t.Fatal("preview variants")
	}

	// A patch replaces the variants as a whole.
	r := e.do("PATCH", "/v1/notifications/"+id, map[string]any{"variants": []any{map[string]any{"title": "Last chance", "url": "/b"}, map[string]any{"body": "Ends tonight"}}}, sk...)
	if vs := r.json(t)["variants"].([]any); r.code != http.StatusOK || len(vs) != 2 || vs[1].(map[string]any)["body"] != "Ends tonight" || vs[1].(map[string]any)["title"] != nil {
		t.Fatalf("patch: %d %s", r.code, r.body)
	}
	e.do("PATCH", "/v1/notifications/"+id, map[string]any{"variants": []any{map[string]any{"title": "Last chance", "url": "/b"}}}, sk...)

	// Picking a side ends the test: everyone gets that content.
	if r := e.do("POST", "/v1/notifications/"+id+"/variants/5/pick", nil, sk...); r.code != http.StatusNotFound {
		t.Fatalf("pick a missing variant: %d", r.code)
	}
	picked := e.do("POST", "/v1/notifications/"+id+"/variants/1/pick", nil, sk...)
	if m := picked.json(t); picked.code != http.StatusOK || m["title"] != "Last chance" || m["url"] != "/b" || len(m["variants"].([]any)) != 0 {
		t.Fatalf("pick: %d %s", picked.code, picked.body)
	}
	for _, u := range []string{"u0", "u1", "u2", "u3", "u4", "u5"} {
		if got := titles(e.inbox(a, "user="+u)); got[0] != "Last chance" {
			t.Fatalf("after the pick %s sees %v", u, got)
		}
	}
	if r := e.do("POST", "/v1/notifications/"+id+"/variants/0/pick", nil, sk...); r.code != http.StatusNotFound {
		t.Fatalf("pick without a test: %d", r.code)
	}
}

func TestVariantSplit(t *testing.T) {
	// Two, three and four contents each get an even share of users.
	for variants := 1; variants <= model.MaxVariants; variants++ {
		n := model.Notification{ID: "01HZZZZZZZZZZZZZZZZZZZZZZZ", Variants: make([]model.Variant, variants)}
		got := make([]int, variants+1)
		const users = 20000
		for i := range users {
			got[n.VariantOf(fmt.Sprintf("user-%d", i))]++
		}
		want := users / (variants + 1)
		for v, c := range got {
			if c < want*9/10 || c > want*11/10 {
				t.Errorf("%d variants: variant %d got %d of %d users", variants, v, c, users)
			}
		}
	}
	if (&model.Notification{ID: "x", Variants: make([]model.Variant, 2)}).VariantOf("") != 0 {
		t.Error("no user means the notification's own content")
	}
}
