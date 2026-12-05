package analytics

import "strings"

// Agent is what a User-Agent header says about the visitor's device.
type Agent struct {
	Device  string // desktop, mobile or tablet
	Browser string
	OS      string
	Bot     bool
}

var botWords = []string{
	"bot", "crawl", "spider", "slurp", "headless", "lighthouse", "pagespeed", "preview", "facebookexternalhit",
	"curl/", "wget/", "python-requests", "python-urllib", "go-http-client", "okhttp", "java/", "axios/", "node-fetch",
	"httpclient", "scrapy", "phantomjs", "selenium", "puppeteer", "playwright", "uptime", "monitor", "feedfetcher",
}

// ParseAgent reads a User-Agent header. It knows the common browsers and
// systems; anything else is "Other". Bots, scripts and empty agents are
// marked as bots and not counted.
func ParseAgent(ua string) Agent {
	l := strings.ToLower(ua)
	if strings.TrimSpace(l) == "" {
		return Agent{Bot: true}
	}
	for _, w := range botWords {
		if strings.Contains(l, w) {
			return Agent{Bot: true}
		}
	}
	a := Agent{Device: "desktop", Browser: "Other", OS: "Other"}

	switch {
	case strings.Contains(l, "windows phone"):
		a.OS = "Windows Phone"
	case strings.Contains(l, "windows"):
		a.OS = "Windows"
	case strings.Contains(l, "iphone"), strings.Contains(l, "ipod"):
		a.OS = "iOS"
	case strings.Contains(l, "ipad"):
		a.OS = "iPadOS"
	case strings.Contains(l, "android"):
		a.OS = "Android"
	case strings.Contains(l, "cros"):
		a.OS = "ChromeOS"
	case strings.Contains(l, "mac os x"), strings.Contains(l, "macintosh"):
		a.OS = "macOS"
	case strings.Contains(l, "linux"), strings.Contains(l, "x11"):
		a.OS = "Linux"
	}

	switch {
	case strings.Contains(l, "ipad"), strings.Contains(l, "tablet"),
		a.OS == "Android" && !strings.Contains(l, "mobile"):
		a.Device = "tablet"
	case strings.Contains(l, "mobi"), strings.Contains(l, "iphone"), strings.Contains(l, "ipod"), a.OS == "Windows Phone":
		a.Device = "mobile"
	}
	// iPads ask for desktop pages and look like a Mac; touch support is
	// not in the header, so they count as desktop. Nothing to do there.

	switch {
	case strings.Contains(l, "edg/"), strings.Contains(l, "edga/"), strings.Contains(l, "edgios/"):
		a.Browser = "Edge"
	case strings.Contains(l, "opr/"), strings.Contains(l, "opera"), strings.Contains(l, "opt/"):
		a.Browser = "Opera"
	case strings.Contains(l, "samsungbrowser/"):
		a.Browser = "Samsung Internet"
	case strings.Contains(l, "yabrowser/"):
		a.Browser = "Yandex"
	case strings.Contains(l, "ucbrowser/"):
		a.Browser = "UC Browser"
	case strings.Contains(l, "vivaldi/"):
		a.Browser = "Vivaldi"
	case strings.Contains(l, "brave"):
		a.Browser = "Brave"
	case strings.Contains(l, "firefox/"), strings.Contains(l, "fxios/"):
		a.Browser = "Firefox"
	case strings.Contains(l, "crios/"), strings.Contains(l, "chrome/"), strings.Contains(l, "chromium/"):
		a.Browser = "Chrome"
	case strings.Contains(l, "safari/") || (strings.Contains(l, "applewebkit/") && (a.OS == "iOS" || a.OS == "iPadOS")):
		a.Browser = "Safari"
	}
	// Apps that embed a web view.
	switch {
	case strings.Contains(l, "telegram"):
		a.Browser = "Telegram"
	case strings.Contains(l, "instagram"):
		a.Browser = "Instagram"
	case strings.Contains(l, "fban") || strings.Contains(l, "fbav"):
		a.Browser = "Facebook"
	}
	return a
}
