// Package version compares app version numbers such as "2.10.1",
// "v1.4" or "3.0.0-beta.2". Build metadata after "+" is ignored.
package version

import (
	"strconv"
	"strings"
)

type parsed struct {
	nums []int
	pre  []string
}

func parse(s string) (parsed, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	var p parsed
	core := s
	if i := strings.IndexByte(s, '-'); i >= 0 {
		core = s[:i]
		pre := s[i+1:]
		if pre == "" {
			return p, false
		}
		p.pre = strings.Split(pre, ".")
		for _, id := range p.pre {
			if id == "" {
				return p, false
			}
		}
	}
	if core == "" || len(core) > 64 {
		return p, false
	}
	for _, part := range strings.Split(core, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return p, false
		}
		p.nums = append(p.nums, n)
	}
	if len(p.nums) > 6 {
		return p, false
	}
	return p, true
}

// Valid reports whether s is a version number this package understands.
func Valid(s string) bool {
	_, ok := parse(s)
	return ok
}

// Compare returns -1, 0 or 1 when a is lower than, equal to or higher than b.
// Missing parts count as zero, so "1.2" equals "1.2.0". A pre-release is lower
// than its release. Invalid versions sort before valid ones.
func Compare(a, b string) int {
	pa, okA := parse(a)
	pb, okB := parse(b)
	switch {
	case !okA && !okB:
		return 0
	case !okA:
		return -1
	case !okB:
		return 1
	}
	n := max(len(pa.nums), len(pb.nums))
	for i := range n {
		var x, y int
		if i < len(pa.nums) {
			x = pa.nums[i]
		}
		if i < len(pb.nums) {
			y = pb.nums[i]
		}
		if x != y {
			return cmp(x, y)
		}
	}
	switch {
	case len(pa.pre) == 0 && len(pb.pre) == 0:
		return 0
	case len(pa.pre) == 0:
		return 1
	case len(pb.pre) == 0:
		return -1
	}
	for i := 0; i < len(pa.pre) && i < len(pb.pre); i++ {
		x, y := pa.pre[i], pb.pre[i]
		xn, errX := strconv.Atoi(x)
		yn, errY := strconv.Atoi(y)
		switch {
		case errX == nil && errY == nil:
			if xn != yn {
				return cmp(xn, yn)
			}
		case errX == nil:
			return -1
		case errY == nil:
			return 1
		default:
			if c := strings.Compare(x, y); c != 0 {
				return c
			}
		}
	}
	return cmp(len(pa.pre), len(pb.pre))
}

func cmp(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// InRange reports whether v lies within [min, max]. Empty bounds are open.
// An empty or invalid v is outside any bounded range.
func InRange(v, minV, maxV string) bool {
	if minV == "" && maxV == "" {
		return true
	}
	if !Valid(v) {
		return false
	}
	if minV != "" && Compare(v, minV) < 0 {
		return false
	}
	if maxV != "" && Compare(v, maxV) > 0 {
		return false
	}
	return true
}
