package totp

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"
)

func TestRFC6238Vectors(t *testing.T) {
	secret := base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))
	for unix, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		got, err := Code(secret, time.Unix(unix, 0))
		if err != nil || got != want {
			t.Errorf("at %d: got %q %v, want %q", unix, got, err, want)
		}
	}
}

func TestVerify(t *testing.T) {
	secret := NewSecret()
	if len(secret) != 32 {
		t.Fatalf("secret %q", secret)
	}
	now := time.Unix(1_800_000_000, 0)
	code, _ := Code(secret, now)
	if _, ok := Verify(secret, code, now); !ok {
		t.Fatal("the current code was refused")
	}
	// Typed with a space, in lowercase secret form, one window late or early.
	if _, ok := Verify(strings.ToLower(secret), code[:3]+" "+code[3:], now.Add(30*time.Second)); !ok {
		t.Error("the code of the window before was refused")
	}
	if step, ok := Verify(secret, code, now.Add(-30*time.Second)); !ok || step != Step(now) {
		t.Errorf("the code of the next window: %v %v", step, ok)
	}
	if _, ok := Verify(secret, code, now.Add(90*time.Second)); ok {
		t.Error("an old code was accepted")
	}
	for _, bad := range []string{"", "12345", "1234567", "abcdef"} {
		if _, ok := Verify(secret, bad, now); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, ok := Verify("not base32!", code, now); ok {
		t.Error("accepted a broken secret")
	}
}

func TestURI(t *testing.T) {
	u := URI("NotifyCenter", "sara", "JBSWY3DPEHPK3PXP")
	if !strings.HasPrefix(u, "otpauth://totp/NotifyCenter:sara?") || !strings.Contains(u, "secret=JBSWY3DPEHPK3PXP") || !strings.Contains(u, "issuer=NotifyCenter") {
		t.Errorf("got %q", u)
	}
}
