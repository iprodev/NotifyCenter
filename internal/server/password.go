package server

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/iprodev/notifycenter/internal/ids"
	"github.com/iprodev/notifycenter/internal/store"
)

// metaPasswordKey is where the admin password hash is stored.
const metaPasswordKey = "admin_password"

const pbkdf2Iterations = 600_000

// HashPassword returns a PBKDF2-SHA256 hash of password in the form
// "pbkdf2-sha256$<iterations>$<salt>$<hash>".
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, 32)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", pbkdf2Iterations, enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// CheckPassword reports whether password matches hash.
func CheckPassword(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 || iter > 10_000_000 {
		return false
	}
	enc := base64.RawStdEncoding
	salt, err1 := enc.DecodeString(parts[2])
	want, err2 := enc.DecodeString(parts[3])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iter, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

// SetAdminPassword stores a new admin password and ends every session.
func SetAdminPassword(ctx context.Context, st *store.Store, password string) error {
	if len(password) < 8 {
		return errors.New("the password must be at least 8 characters")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	if err := st.SetMeta(ctx, metaPasswordKey, hash); err != nil {
		return err
	}
	return st.DeleteSessions(ctx)
}

// EnsureAdminPassword makes sure an admin password exists. A configured
// password replaces the stored one when they differ. Without either, a
// random password is created and returned so it can be shown once.
func EnsureAdminPassword(ctx context.Context, st *store.Store, configured string) (generated string, err error) {
	current, err := st.GetMeta(ctx, metaPasswordKey)
	if err != nil {
		return "", err
	}
	if configured != "" {
		if current != "" && CheckPassword(current, configured) {
			return "", nil
		}
		return "", SetAdminPassword(ctx, st, configured)
	}
	if current != "" {
		return "", nil
	}
	generated = GeneratePassword()
	return generated, SetAdminPassword(ctx, st, generated)
}

// GeneratePassword returns a random password that is easy to type.
func GeneratePassword() string {
	t := ids.Token("", 20)
	return t[:5] + "-" + t[5:10] + "-" + t[10:15] + "-" + t[15:20]
}
