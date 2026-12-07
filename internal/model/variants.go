package model

import (
	"fmt"
	"hash/fnv"
	"net/url"
	"strings"
	"unicode/utf8"
)

// MaxVariants is how many alternative contents an A/B test may have next
// to the notification's own.
const MaxVariants = 3

// Variant is an alternative content of a notification for an A/B test.
// Empty fields keep the notification's own.
type Variant struct {
	Title    string `json:"title,omitempty"`
	Body     string `json:"body,omitempty"`
	URL      string `json:"url,omitempty"`
	ImageURL string `json:"imageUrl,omitempty"`
	// Translations of Title and Body. Without one for a language, users
	// of that language see the notification's own translation.
	Translations map[string]Translation `json:"translations,omitempty"`
}

// VariantName is the letter a variant is shown as: A is the notification's
// own content.
func VariantName(v int) string { return string(rune('A' + v)) }

// VariantHash is the number a user's place in the A/B test of a
// notification is derived from. It is stable for a notification and user.
func VariantHash(id, user string) uint32 {
	if user == "" {
		return 0
	}
	f := fnv.New32a()
	f.Write([]byte(id))
	f.Write([]byte{0})
	f.Write([]byte(user))
	h := f.Sum32()
	// Mix, so that the low bits split users evenly.
	h ^= h >> 16
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return h
}

// VariantOf returns which content user gets: 0 is the notification's own,
// v > 0 is Variants[v-1]. Without a user it is always 0.
func (n *Notification) VariantOf(user string) int {
	if len(n.Variants) == 0 {
		return 0
	}
	return int(VariantHash(n.ID, user) % uint32(len(n.Variants)+1))
}

// WithVariant returns n with the content of variant v, ready to be
// localized like any other notification.
func (n Notification) WithVariant(v int) Notification {
	if v <= 0 || v > len(n.Variants) {
		return n
	}
	vt := n.Variants[v-1]
	if vt.Title != "" {
		n.Title = vt.Title
	}
	if vt.Body != "" {
		n.Body = vt.Body
	}
	if vt.URL != "" {
		n.URL = vt.URL
	}
	if vt.ImageURL != "" {
		n.ImageURL = vt.ImageURL
	}
	if len(vt.Translations) > 0 {
		merged := make(map[string]Translation, len(n.Translations)+len(vt.Translations))
		for loc, tr := range n.Translations {
			merged[loc] = tr
		}
		for loc, tr := range vt.Translations {
			base := merged[loc]
			if tr.Title != "" {
				base.Title = tr.Title
			}
			if tr.Body != "" {
				base.Body = tr.Body
			}
			merged[loc] = base
		}
		n.Translations = merged
	}
	return n
}

func normalizeVariants(list []Variant, ve *ValidationError) []Variant {
	if len(list) > MaxVariants {
		ve.add("variants", "at most %d variants are allowed", MaxVariants)
		return list
	}
	out := make([]Variant, 0, len(list))
	for i, v := range list {
		field := fmt.Sprintf("variants[%d]", i)
		v.Title = strings.TrimSpace(v.Title)
		v.Body = strings.TrimSpace(strings.ReplaceAll(v.Body, "\r\n", "\n"))
		v.URL = strings.TrimSpace(v.URL)
		v.ImageURL = strings.TrimSpace(v.ImageURL)
		if utf8.RuneCountInString(v.Title) > MaxTitle {
			ve.add(field+".title", "must be at most %d characters", MaxTitle)
		}
		if utf8.RuneCountInString(v.Body) > MaxBody {
			ve.add(field+".body", "must be at most %d characters", MaxBody)
		}
		if v.URL != "" && !SafeLinkURL(v.URL) {
			ve.add(field+".url", "is not an allowed link")
		}
		if v.ImageURL != "" {
			if u, err := url.Parse(v.ImageURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(v.ImageURL) > MaxURL {
				ve.add(field+".imageUrl", "must be an http or https URL")
			}
		}
		if len(v.Translations) > MaxTranslations {
			ve.add(field+".translations", "at most %d translations are allowed", MaxTranslations)
		}
		clean := map[string]Translation{}
		for loc, tr := range v.Translations {
			key := NormalizeLocale(loc)
			if !ValidLocale(key) {
				ve.add(field+".translations."+loc, "is not a valid locale tag")
				continue
			}
			tr.Title = strings.TrimSpace(tr.Title)
			tr.Body = strings.TrimSpace(strings.ReplaceAll(tr.Body, "\r\n", "\n"))
			tr.Actions = nil
			if utf8.RuneCountInString(tr.Title) > MaxTitle || utf8.RuneCountInString(tr.Body) > MaxBody {
				ve.add(field+".translations."+loc, "is too long")
			}
			if tr.Title != "" || tr.Body != "" {
				clean[key] = tr
			}
		}
		v.Translations = nil
		if len(clean) > 0 {
			v.Translations = clean
		}
		if v.Title == "" && v.Body == "" && v.URL == "" && v.ImageURL == "" && v.Translations == nil {
			ve.add(field, "set a title, text, link or image that differs from the notification's")
		}
		out = append(out, v)
	}
	return out
}
