package model

import "testing"

func TestSafeLinkURL(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://shop.example/a": true,
		"/orders/7":              true,
		"#top":                   true,
		"?tab=2":                 true,
		"myapp://orders/7":       true,
		"//evil.example":         false,
		"/\\evil.example":        false,
		"javascript:alert(1)":    false,
		"https://":               false,
	} {
		if SafeLinkURL(u) != ok {
			t.Errorf("SafeLinkURL(%q) != %v", u, ok)
		}
	}
}
