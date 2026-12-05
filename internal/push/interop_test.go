package push

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"os"
	"testing"
)

// TestWriteInteropVector writes a ciphertext for an external decrypter
// when NC_ECE_OUT is set.
func TestWriteInteropVector(t *testing.T) {
	out := os.Getenv("NC_ECE_OUT")
	if out == "" {
		t.Skip("NC_ECE_OUT not set")
	}
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	rand.Read(auth)
	payload := []byte(`{"title":"سلام","body":"interop ✓"}`)
	ct, err := Encrypt(payload, b64.EncodeToString(ua.PublicKey().Bytes()), b64.EncodeToString(auth))
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(map[string]string{
		"uaPrivate":  b64.EncodeToString(ua.Bytes()),
		"uaPublic":   b64.EncodeToString(ua.PublicKey().Bytes()),
		"auth":       b64.EncodeToString(auth),
		"ciphertext": b64.EncodeToString(ct),
		"payload":    string(payload),
	})
	os.WriteFile(out, data, 0o600)
}
