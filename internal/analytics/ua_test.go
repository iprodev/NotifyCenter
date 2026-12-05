package analytics

import (
	"fmt"
	"testing"
)

func TestParseAgent(t *testing.T) {
	for ua, want := range map[string]Agent{
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36":                                           {"desktop", "Chrome", "Windows", false},
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0":                             {"desktop", "Edge", "Windows", false},
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1":                   {"mobile", "Safari", "iOS", false},
		"Mozilla/5.0 (Linux; Android 14; SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/26.0 Chrome/122.0.0.0 Mobile Safari/537.36":                {"mobile", "Samsung Internet", "Android", false},
		"Mozilla/5.0 (Linux; Android 13; SM-X700) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36":                                            {"tablet", "Chrome", "Android", false},
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:133.0) Gecko/20100101 Firefox/133.0":                                                                      {"desktop", "Firefox", "macOS", false},
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15":                                     {"desktop", "Safari", "macOS", false},
		"Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148":                                                      {"tablet", "Safari", "iPadOS", false},
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 OPR/115.0.0.0":                                       {"desktop", "Opera", "Linux", false},
		"Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/131.0.0.0 Mobile Safari/537.36 Telegram-Android/11.5.3": {"mobile", "Telegram", "Android", false},
	} {
		if got := ParseAgent(ua); got != want {
			t.Errorf("%s\n got %+v\nwant %+v", ua, got, want)
		}
	}
	for _, ua := range []string{"", "Googlebot/2.1 (+http://www.google.com/bot.html)", "curl/8.5.0",
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/131.0.0.0 Safari/537.36", "python-requests/2.32"} {
		if !ParseAgent(ua).Bot {
			t.Errorf("%q should be a bot", ua)
		}
	}
}

func TestHLL(t *testing.T) {
	for _, n := range []int{0, 1, 10, 1000, 50000} {
		h := &HLL{}
		for i := range n {
			h.Add(hash64(fmt.Sprint("visitor-", i)))
			h.Add(hash64(fmt.Sprint("visitor-", i))) // duplicates do not count
		}
		got := h.Count()
		if diff := float64(got-n) / float64(max(n, 1)); diff > 0.05 || diff < -0.05 {
			t.Errorf("%d distinct values counted as %d", n, got)
		}
	}
	a, b := &HLL{}, &HLL{}
	for i := range 3000 {
		a.Add(hash64(fmt.Sprint(i)))
		b.Add(hash64(fmt.Sprint(i + 1500)))
	}
	a.Merge(b)
	if got := a.Count(); got < 4300 || got > 4700 {
		t.Errorf("merged 4500 distinct values counted as %d", got)
	}
	c, err := UnmarshalHLL(a.MarshalBinary())
	if err != nil || c.Count() != a.Count() {
		t.Fatalf("round trip: %v", err)
	}
}
