package qr

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func rows(c *Code) string {
	var out []string
	for _, r := range c.Dark {
		var b strings.Builder
		for _, d := range r {
			if d {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		out = append(out, b.String())
	}
	return strings.Join(out, "/")
}

// The expected codes were made with another QR library (python-qrcode) at
// the same version, level M and mask, and compared module by module.
func TestEncodeMatchesReference(t *testing.T) {
	for _, tc := range []struct {
		text          string
		version, mask int
		sum           string
	}{
		{"hello", 1, 0, "6fe97a21d94f523cd7af352f4f238786"},
		{"https://notify.example.com/admin/", 3, 7, "be852e581dda03b74190646b0dc6f709"},
		{"otpauth://totp/NotifyCenter:admin?secret=JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP&issuer=NotifyCenter", 6, 4, "d1c3b798e883bd77fe35d2473729dc89"},
		{strings.Repeat("x", 123), 8, 2, "4770515ae5a7c06314afa800c9c5197a"},
		{strings.Repeat("NotifyCenter ", 16), 10, 4, "cfd47bec08a365d9d5aba5718db9ff17"},
	} {
		c, err := Encode(tc.text)
		if err != nil {
			t.Fatalf("%q: %v", tc.text, err)
		}
		sum := sha256.Sum256([]byte(rows(c)))
		if c.Version != tc.version || c.Mask != tc.mask || c.Size != 17+4*tc.version || hex.EncodeToString(sum[:16]) != tc.sum {
			t.Errorf("%.30q: version %d mask %d sum %s", tc.text, c.Version, c.Mask, hex.EncodeToString(sum[:16]))
		}
	}
}

func TestEncodeLimits(t *testing.T) {
	if c, err := Encode(strings.Repeat("a", 213)); err != nil || c.Version != 10 {
		t.Errorf("213 bytes: %v", err)
	}
	if _, err := Encode(strings.Repeat("a", 214)); err != ErrTooLong {
		t.Errorf("214 bytes: %v", err)
	}
	if c, err := Encode(""); err != nil || c.Version != 1 {
		t.Errorf("empty text: %v", err)
	}
}

func TestSVG(t *testing.T) {
	c, _ := Encode("hello")
	svg := c.SVG(4)
	if !strings.HasPrefix(svg, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29" width="116" height="116"`) || !strings.HasSuffix(svg, "</svg>") {
		t.Errorf("got %.120s", svg)
	}
	// The top left finder starts with a run of seven dark modules.
	if !strings.Contains(svg, "M4 4h7v1h-7z") {
		t.Error("the finder pattern is not where it should be")
	}
}
