// Package totp makes and checks time-based one-time codes (RFC 6238): six
// digits, a new one every 30 seconds, as authenticator apps expect.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	digits = 6
	period = 30 * time.Second
)

var enc = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret returns a random secret in base32, as authenticator apps take it.
func NewSecret() string {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return enc.EncodeToString(b)
}

func key(secret string) ([]byte, error) {
	s := strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimRight(secret, "=")))
	k, err := enc.DecodeString(s)
	if err != nil || len(k) == 0 {
		return nil, errors.New("totp: the secret is not base32")
	}
	return k, nil
}

func at(k []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	m := hmac.New(sha1.New, k)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", digits, v%1_000_000)
}

// Step is the number of the 30-second window that contains t.
func Step(t time.Time) int64 { return t.Unix() / int64(period/time.Second) }

// Code returns the code of secret at t.
func Code(secret string, t time.Time) (string, error) {
	k, err := key(secret)
	if err != nil {
		return "", err
	}
	return at(k, Step(t)), nil
}

// Verify reports whether code is right at t, allowing the window before and
// after for clocks that are a little off. It returns the window that
// matched, so a code can be refused a second time.
func Verify(secret, code string, t time.Time) (int64, bool) {
	k, err := key(secret)
	if err != nil {
		return 0, false
	}
	code = strings.NewReplacer(" ", "", "-", "").Replace(code)
	if len(code) != digits {
		return 0, false
	}
	now := Step(t)
	for _, step := range []int64{now, now - 1, now + 1} {
		if subtle.ConstantTimeCompare([]byte(at(k, step)), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// URI is the otpauth link an authenticator app reads, usually as a QR code.
func URI(issuer, account, secret string) string {
	q := url.Values{"secret": {secret}, "issuer": {issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	return "otpauth://totp/" + url.PathEscape(issuer+":"+account) + "?" + q.Encode()
}
