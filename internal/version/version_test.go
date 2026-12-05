package version

import "testing"

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.2", "1.2.0", 0},
		{"v2.0", "1.9.9", 1},
		{"1.10.0", "1.9.0", 1},
		{"1.0.0-beta", "1.0.0", -1},
		{"1.0.0-alpha", "1.0.0-beta", -1},
		{"1.0.0-beta.2", "1.0.0-beta.10", -1},
		{"1.0.0-rc.1", "1.0.0-rc.1.1", -1},
		{"1.0.0+build5", "1.0.0", 0},
		{"bad", "1.0", -1},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
		if got := Compare(c.b, c.a); got != -c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.b, c.a, got, -c.want)
		}
	}
}

func TestInRange(t *testing.T) {
	cases := []struct {
		v, min, max string
		want        bool
	}{
		{"", "", "", true},
		{"", "1.0", "", false},
		{"1.5", "1.0", "2.0", true},
		{"2.0", "1.0", "2.0", true},
		{"2.0.1", "1.0", "2.0", false},
		{"0.9", "1.0", "", false},
		{"nope", "", "3", false},
	}
	for _, c := range cases {
		if got := InRange(c.v, c.min, c.max); got != c.want {
			t.Errorf("InRange(%q, %q, %q) = %v, want %v", c.v, c.min, c.max, got, c.want)
		}
	}
}
