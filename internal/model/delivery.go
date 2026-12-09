package model

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MaxPerDayLimit is the largest daily cap an app can set.
const MaxPerDayLimit = 1000

// Who gets a pushed notification as email.
const (
	EmailFallback = "fallback" // users whose address is known and who have no device or chat for it
	EmailAlways   = "always"   // every user whose address is known
	EmailOff      = "off"      // nobody
)

// What the app owner's devices and chats get.
const (
	OwnerAll      = "all"      // every notification the app pushes, whoever it is for
	OwnerEveryone = "everyone" // only notifications that are not for particular users
	OwnerTests    = "tests"    // nothing but test messages
)

// OwnerModes lists the values of AppDelivery.OwnerDevices.
var OwnerModes = []string{OwnerAll, OwnerEveryone, OwnerTests}

// OwnerWants reports whether an owner device or chat that gets mode
// receives a pushed notification.
func OwnerWants(mode string, n Notification) bool {
	switch mode {
	case OwnerAll:
		return true
	case OwnerTests:
		return false
	}
	return len(n.Target.Users) == 0 && n.Target.Segment == ""
}

// AppDelivery limits when and how often an app's users are pushed.
type AppDelivery struct {
	// QuietStart and QuietEnd are a daily window, "22:00" to "08:00", in
	// TimeZone, in which pushes wait. Both empty means no quiet hours.
	QuietStart string `json:"quietStart"`
	QuietEnd   string `json:"quietEnd"`
	// TimeZone is an IANA name such as Europe/Stockholm; empty is UTC.
	TimeZone string `json:"timeZone"`
	// MaxPerDay caps, per user and 24 hours, the notifications pushed and
	// the automatic notifications sent. 0 means no cap.
	MaxPerDay int `json:"maxPerDay"`
	// Email is who gets pushed notifications as email: fallback (the
	// default), always or off.
	Email string `json:"email"`
	// OwnerDevices is what the owner's devices and chats get: all,
	// everyone or tests. New apps start with everyone; apps from before
	// the setting have all. Left empty in an update, it stays as it was.
	OwnerDevices string `json:"ownerDevices"`
}

var clockRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])$`)

func clockMinutes(s string) (int, bool) {
	m := clockRe.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	h, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	return h*60 + min, true
}

func (d *AppDelivery) normalize(ve *ValidationError) {
	d.QuietStart, d.QuietEnd, d.TimeZone = strings.TrimSpace(d.QuietStart), strings.TrimSpace(d.QuietEnd), strings.TrimSpace(d.TimeZone)
	if (d.QuietStart == "") != (d.QuietEnd == "") {
		ve.add("delivery.quietEnd", "set both the start and the end of the quiet hours, or neither")
	}
	if d.QuietStart != "" {
		if _, ok := clockMinutes(d.QuietStart); !ok {
			ve.add("delivery.quietStart", "must be a time like 22:00")
		}
	}
	if d.QuietEnd != "" {
		if _, ok := clockMinutes(d.QuietEnd); !ok {
			ve.add("delivery.quietEnd", "must be a time like 08:00")
		}
	}
	if d.QuietStart != "" && d.QuietStart == d.QuietEnd {
		ve.add("delivery.quietEnd", "must differ from the start")
	}
	if d.TimeZone != "" {
		if _, err := time.LoadLocation(d.TimeZone); err != nil || d.TimeZone == "Local" {
			ve.add("delivery.timeZone", "must be a time zone name like Europe/Stockholm")
		}
	}
	if d.MaxPerDay < 0 || d.MaxPerDay > MaxPerDayLimit {
		ve.add("delivery.maxPerDay", "must be between 0 and %d", MaxPerDayLimit)
	}
	if d.OwnerDevices = strings.ToLower(strings.TrimSpace(d.OwnerDevices)); d.OwnerDevices != "" && !slices.Contains(OwnerModes, d.OwnerDevices) {
		ve.add("delivery.ownerDevices", "must be all, everyone or tests")
	}
	switch d.Email = strings.ToLower(strings.TrimSpace(d.Email)); d.Email {
	case "":
		d.Email = EmailFallback
	case EmailFallback, EmailAlways, EmailOff:
	default:
		ve.add("delivery.email", "must be fallback, always or off")
	}
}

// QuietUntil returns when the quiet hours that contain t end, or the zero
// time when t is outside them.
func (d AppDelivery) QuietUntil(t time.Time) time.Time {
	start, ok1 := clockMinutes(d.QuietStart)
	end, ok2 := clockMinutes(d.QuietEnd)
	if !ok1 || !ok2 || start == end {
		return time.Time{}
	}
	loc := time.UTC
	if d.TimeZone != "" {
		if l, err := time.LoadLocation(d.TimeZone); err == nil {
			loc = l
		}
	}
	local := t.In(loc)
	now := local.Hour()*60 + local.Minute()
	y, m, day := local.Date()
	at := func(dayOffset int) time.Time { return time.Date(y, m, day+dayOffset, end/60, end%60, 0, 0, loc) }
	switch {
	case start < end && now >= start && now < end:
		return at(0)
	case start > end && now >= start: // over midnight, before it
		return at(1)
	case start > end && now < end: // over midnight, after it
		return at(0)
	}
	return time.Time{}
}
