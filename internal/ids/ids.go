// Package ids generates identifiers and secret tokens.
package ids

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"time"
)

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// New returns a 26 character ULID: 48 bits of milliseconds followed by 80
// random bits, in Crockford base32. IDs sort by creation time.
func New() string { return NewAt(time.Now()) }

// NewAt returns a ULID for the given time.
func NewAt(t time.Time) string {
	var b [16]byte
	binary.BigEndian.PutUint64(b[:8], uint64(t.UnixMilli())<<16)
	if _, err := rand.Read(b[6:]); err != nil {
		panic(err)
	}
	// 128 bits -> 26 base32 characters (the first carries 3 bits).
	var out [26]byte
	hi := binary.BigEndian.Uint64(b[:8])
	lo := binary.BigEndian.Uint64(b[8:])
	for i := 25; i >= 0; i-- {
		out[i] = crockford[lo&31]
		lo = lo>>5 | hi<<59
		hi >>= 5
	}
	return string(out[:])
}

// Token returns prefix followed by n random base62 characters.
func Token(prefix string, n int) string {
	buf := make([]byte, n)
	out := make([]byte, 0, len(prefix)+n)
	out = append(out, prefix...)
	for len(out) < len(prefix)+n {
		if _, err := rand.Read(buf); err != nil {
			panic(err)
		}
		for _, c := range buf {
			// 248 = 4*62, so values below it map uniformly.
			if c < 248 && len(out) < len(prefix)+n {
				out = append(out, base62[c%62])
			}
		}
	}
	return string(out)
}

// Hash returns the hex SHA-256 of a token, for storing secrets.
func Hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Equal compares two strings in constant time.
func Equal(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// UserSignature signs a user ID with an app's signing secret: the hex
// HMAC-SHA256 of the user ID. Your backend computes the same value and
// hands it to the client as userHash.
func UserSignature(secret, user string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(user))
	return hex.EncodeToString(mac.Sum(nil))
}
