package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var b64 = base64.RawURLEncoding

// decodeB64 accepts base64url or standard base64, with or without padding,
// since browsers and libraries differ.
func decodeB64(s string) ([]byte, error) {
	s = strings.TrimRight(strings.TrimSpace(s), "=")
	s = strings.NewReplacer("+", "-", "/", "_").Replace(s)
	return b64.DecodeString(s)
}

// VAPID is the server key pair that identifies us to push services
// (RFC 8292).
type VAPID struct {
	key *ecdsa.PrivateKey
}

// GenerateVAPID creates a new key pair.
func GenerateVAPID() (*VAPID, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &VAPID{key: k}, nil
}

// ParseVAPID loads a key pair saved with [VAPID.PrivateKey].
func ParseVAPID(private string) (*VAPID, error) {
	raw, err := decodeB64(private)
	if err != nil {
		return nil, fmt.Errorf("vapid key: %w", err)
	}
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, fmt.Errorf("vapid key: %w", err)
	}
	return &VAPID{key: k}, nil
}

// PrivateKey returns the private key as base64url, for storage.
func (v *VAPID) PrivateKey() string {
	raw, err := v.key.Bytes()
	if err != nil {
		panic(err)
	}
	return b64.EncodeToString(raw)
}

// PublicKey returns the uncompressed public key as base64url: the
// applicationServerKey browsers subscribe with.
func (v *VAPID) PublicKey() string {
	raw, err := v.key.PublicKey.Bytes()
	if err != nil {
		panic(err)
	}
	return b64.EncodeToString(raw)
}

// Authorization returns the VAPID Authorization header for an endpoint.
func (v *VAPID) Authorization(endpoint, subject string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	header := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, _ := json.Marshal(map[string]any{
		"aud": u.Scheme + "://" + u.Host,
		"exp": now.Add(12 * time.Hour).Unix(),
		"sub": subject,
	})
	input := header + "." + b64.EncodeToString(claims)
	sig, err := signES256(v.key, []byte(input))
	if err != nil {
		return "", err
	}
	return "vapid t=" + input + "." + b64.EncodeToString(sig) + ", k=" + v.PublicKey(), nil
}

// signES256 returns a JWS ES256 signature: r and s as 32 bytes each.
func signES256(key *ecdsa.PrivateKey, data []byte) ([]byte, error) {
	sum := sha256.Sum256(data)
	der, err := ecdsa.SignASN1(rand.Reader, key, sum[:])
	if err != nil {
		return nil, err
	}
	var rs struct{ R, S *big.Int }
	if _, err := asn1.Unmarshal(der, &rs); err != nil {
		return nil, err
	}
	out := make([]byte, 64)
	rs.R.FillBytes(out[:32])
	rs.S.FillBytes(out[32:])
	return out, nil
}

// Subscription is a browser's PushSubscription, as its toJSON() gives it.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	// ExpirationTime is part of what Chrome and Firefox send (usually
	// null). It is accepted and not used: a subscription that ended is
	// found out when a push to it fails.
	ExpirationTime json.RawMessage `json:"expirationTime,omitempty"`
	Keys           struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// DefaultPushHosts are the push services browsers use.
var DefaultPushHosts = []string{
	"fcm.googleapis.com",        // Chrome, Edge, Opera, Samsung Internet
	"jmt17.google.com",          // Chrome Beta, Dev and Canary, and Chromium builds such as Brave and Vivaldi
	"push.services.mozilla.com", // Firefox
	"push.apple.com",            // Safari and iOS web apps
	"notify.windows.com",        // older Edge
}

// Validate checks that the subscription is complete and that its endpoint
// belongs to one of the allowed push services, so the server cannot be
// made to send requests anywhere else.
func (s Subscription) Validate(allowedHosts []string) error {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Host == "" || len(s.Endpoint) > 2048 {
		return errors.New("endpoint is not a URL")
	}
	host := strings.ToLower(u.Hostname())
	allowed := false
	for _, h := range allowedHosts {
		h = strings.ToLower(strings.TrimSpace(h))
		if h != "" && (host == h || strings.HasSuffix(host, "."+h)) {
			allowed = true
			break
		}
	}
	if !allowed {
		return fmt.Errorf("endpoint host %s is not a known push service", host)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (host == "127.0.0.1" || host == "localhost")) {
		return errors.New("endpoint must use https")
	}
	p, err := decodeB64(s.Keys.P256dh)
	if err != nil {
		return errors.New("keys.p256dh is not base64url")
	}
	if _, err := ecdh.P256().NewPublicKey(p); err != nil {
		return errors.New("keys.p256dh is not a P-256 public key")
	}
	a, err := decodeB64(s.Keys.Auth)
	if err != nil || len(a) != 16 {
		return errors.New("keys.auth must be 16 bytes of base64url")
	}
	return nil
}

// Encrypt encrypts payload for a subscription with the aes128gcm content
// coding (RFC 8188, RFC 8291).
func Encrypt(payload []byte, p256dh, auth string) ([]byte, error) {
	uaPub, err := decodeB64(p256dh)
	if err != nil {
		return nil, err
	}
	secret, err := decodeB64(auth)
	if err != nil {
		return nil, err
	}
	as, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return encrypt(payload, uaPub, secret, as, salt)
}

func encrypt(payload, uaPublic, authSecret []byte, as *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	ua, err := ecdh.P256().NewPublicKey(uaPublic)
	if err != nil {
		return nil, fmt.Errorf("p256dh: %w", err)
	}
	shared, err := as.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPublic := as.PublicKey().Bytes()

	// RFC 8291 section 3.4: combine the shared secret with the auth secret.
	prkKey, err := hkdf.Extract(sha256.New, shared, authSecret)
	if err != nil {
		return nil, err
	}
	keyInfo := "WebPush: info\x00" + string(uaPublic) + string(asPublic)
	ikm, err := hkdf.Expand(sha256.New, prkKey, keyInfo, 32)
	if err != nil {
		return nil, err
	}
	// RFC 8188 section 2.2: content encryption key and nonce.
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// One record: the payload followed by the last-record delimiter 0x02.
	plain := append(append([]byte{}, payload...), 0x02)
	sealed := gcm.Seal(nil, nonce, plain, nil)

	var out bytes.Buffer
	out.Write(salt)
	var rs [4]byte
	binary.BigEndian.PutUint32(rs[:], 4096)
	out.Write(rs[:])
	out.WriteByte(byte(len(asPublic)))
	out.Write(asPublic)
	out.Write(sealed)
	return out.Bytes(), nil
}

// MaxPayload is the largest plaintext that fits one Web Push message.
const MaxPayload = 3800

// WebPusher sends Web Push messages.
type WebPusher struct {
	Client  *http.Client
	VAPID   *VAPID
	Subject string // mailto: or https: contact for push services
	Now     func() time.Time
}

// Send encrypts and posts one message. ttl is how long the push service
// may keep it; urgent messages are delivered even to sleeping devices.
func (p *WebPusher) Send(ctx context.Context, sub Subscription, payload []byte, ttl time.Duration, urgent bool) Outcome {
	if len(payload) > MaxPayload {
		return Outcome{Result: Rejected, Err: fmt.Errorf("payload is %d bytes, over %d", len(payload), MaxPayload)}
	}
	body, err := Encrypt(payload, sub.Keys.P256dh, sub.Keys.Auth)
	if err != nil {
		return Outcome{Result: Gone, Err: fmt.Errorf("encrypt: %w", err)}
	}
	now := time.Now
	if p.Now != nil {
		now = p.Now
	}
	auth, err := p.VAPID.Authorization(sub.Endpoint, p.Subject, now())
	if err != nil {
		return Outcome{Result: ConfigError, Err: err}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return Outcome{Result: Gone, Err: err}
	}
	secs := int(ttl.Seconds())
	if secs < 0 {
		secs = 0
	}
	if secs > 28*24*3600 {
		secs = 28 * 24 * 3600
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(secs))
	if urgent {
		req.Header.Set("Urgency", "high")
	} else {
		req.Header.Set("Urgency", "normal")
	}
	res, err := p.Client.Do(req)
	if err != nil {
		return Outcome{Result: Retry, Err: err}
	}
	defer res.Body.Close()
	detail, _ := io.ReadAll(io.LimitReader(res.Body, 512))
	o := Outcome{Status: res.StatusCode}
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		o.Result = Delivered
		return o
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		o.Result = Gone
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		o.Result = Retry
		o.RetryAfter = retryAfter(res.Header)
	default:
		o.Result = Rejected
	}
	o.Err = fmt.Errorf("push service answered %d: %s", res.StatusCode, strings.TrimSpace(string(detail)))
	return o
}
