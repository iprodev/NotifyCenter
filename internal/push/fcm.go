package push

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ServiceAccount is a Google service account key, as downloaded from
// Firebase console → Project settings → Service accounts.
type ServiceAccount struct {
	Type         string `json:"type"`
	ProjectID    string `json:"project_id"`
	PrivateKeyID string `json:"private_key_id"`
	PrivateKey   string `json:"private_key"`
	ClientEmail  string `json:"client_email"`
	TokenURI     string `json:"token_uri"`

	key *rsa.PrivateKey
}

// ParseServiceAccount validates a service account JSON key.
func ParseServiceAccount(data []byte) (*ServiceAccount, error) {
	var sa ServiceAccount
	if err := json.Unmarshal(data, &sa); err != nil {
		return nil, errors.New("not a JSON service account key")
	}
	if sa.Type != "service_account" {
		return nil, errors.New(`"type" must be "service_account"; download the key from Firebase console → Project settings → Service accounts`)
	}
	if sa.ProjectID == "" || sa.ClientEmail == "" || sa.PrivateKey == "" {
		return nil, errors.New("the key is missing project_id, client_email or private_key")
	}
	if sa.TokenURI == "" {
		sa.TokenURI = "https://oauth2.googleapis.com/token"
	}
	if u, err := url.Parse(sa.TokenURI); err != nil || (u.Scheme != "https" && u.Hostname() != "127.0.0.1") {
		return nil, errors.New("token_uri must be an https URL")
	}
	block, _ := pem.Decode([]byte(sa.PrivateKey))
	if block == nil {
		return nil, errors.New("private_key is not PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		if k, err2 := x509.ParsePKCS1PrivateKey(block.Bytes); err2 == nil {
			parsed = k
		} else {
			return nil, fmt.Errorf("private_key: %w", err)
		}
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private_key is not an RSA key")
	}
	sa.key = key
	return &sa, nil
}

// cacheKey identifies the key itself, so replaced credentials never reuse
// a token issued for the old ones.
func (sa *ServiceAccount) cacheKey() string {
	sum := sha256.Sum256([]byte(sa.ClientEmail + "\x00" + sa.PrivateKey))
	return string(sum[:])
}

// FCMMessage is one message for one device.
type FCMMessage struct {
	Token    string
	Title    string
	Body     string
	ImageURL string
	Data     map[string]string
	Urgent   bool
	TTL      time.Duration
}

// FCM sends messages with the FCM HTTP v1 API.
type FCM struct {
	Client   *http.Client
	Endpoint string // default https://fcm.googleapis.com
	Now      func() time.Time

	mu     sync.Mutex
	tokens map[string]accessToken
}

type accessToken struct {
	value   string
	expires time.Time
}

func (f *FCM) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

// Token returns an OAuth access token for the service account, cached
// until shortly before it expires.
func (f *FCM) Token(ctx context.Context, sa *ServiceAccount) (string, error) {
	cacheKey := sa.cacheKey()
	f.mu.Lock()
	if t, ok := f.tokens[cacheKey]; ok && f.now().Before(t.expires.Add(-5*time.Minute)) {
		f.mu.Unlock()
		return t.value, nil
	}
	f.mu.Unlock()

	now := f.now()
	header := map[string]string{"alg": "RS256", "typ": "JWT"}
	if sa.PrivateKeyID != "" {
		header["kid"] = sa.PrivateKeyID
	}
	h, _ := json.Marshal(header)
	c, _ := json.Marshal(map[string]any{
		"iss":   sa.ClientEmail,
		"scope": "https://www.googleapis.com/auth/firebase.messaging",
		"aud":   sa.TokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	})
	input := b64.EncodeToString(h) + "." + b64.EncodeToString(c)
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, sa.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	form := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {input + "." + b64.EncodeToString(sig)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sa.TokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := f.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(body, &tok)
	if res.StatusCode != http.StatusOK || tok.AccessToken == "" {
		msg := tok.Description
		if msg == "" {
			msg = tok.Error
		}
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return "", fmt.Errorf("Google refused the service account (HTTP %d): %s", res.StatusCode, msg)
	}
	if tok.ExpiresIn <= 0 {
		tok.ExpiresIn = 3600
	}
	f.mu.Lock()
	if f.tokens == nil {
		f.tokens = map[string]accessToken{}
	}
	f.tokens[cacheKey] = accessToken{value: tok.AccessToken, expires: now.Add(time.Duration(tok.ExpiresIn) * time.Second)}
	f.mu.Unlock()
	return tok.AccessToken, nil
}

func (f *FCM) forget(sa *ServiceAccount) {
	f.mu.Lock()
	delete(f.tokens, sa.cacheKey())
	f.mu.Unlock()
}

// Send delivers one message.
func (f *FCM) Send(ctx context.Context, sa *ServiceAccount, m FCMMessage) Outcome {
	o := f.send(ctx, sa, m)
	if o.Status == http.StatusUnauthorized {
		// The cached token may have been revoked; try once with a new one.
		f.forget(sa)
		o = f.send(ctx, sa, m)
	}
	return o
}

func (f *FCM) send(ctx context.Context, sa *ServiceAccount, m FCMMessage) Outcome {
	token, err := f.Token(ctx, sa)
	if err != nil {
		return Outcome{Result: ConfigError, Err: err}
	}
	ttl := int(m.TTL.Seconds())
	if ttl < 0 {
		ttl = 0
	}
	if ttl > 28*24*3600 {
		ttl = 28 * 24 * 3600
	}
	notification := map[string]any{"title": m.Title, "body": m.Body}
	if m.ImageURL != "" {
		notification["image"] = m.ImageURL
	}
	androidPriority, apnsPriority := "NORMAL", "5"
	if m.Urgent {
		androidPriority, apnsPriority = "HIGH", "10"
	}
	msg := map[string]any{
		"token":        m.Token,
		"notification": notification,
		"data":         m.Data,
		"android": map[string]any{
			"priority": androidPriority,
			"ttl":      strconv.Itoa(ttl) + "s",
		},
		"apns": map[string]any{
			"headers": map[string]string{
				"apns-priority":   apnsPriority,
				"apns-expiration": strconv.FormatInt(f.now().Add(time.Duration(ttl)*time.Second).Unix(), 10),
			},
			"payload": map[string]any{"aps": map[string]any{"sound": "default"}},
		},
	}
	body, err := json.Marshal(map[string]any{"message": msg})
	if err != nil {
		return Outcome{Result: Rejected, Err: err}
	}
	endpoint := f.Endpoint
	if endpoint == "" {
		endpoint = "https://fcm.googleapis.com"
	}
	u := strings.TrimRight(endpoint, "/") + "/v1/projects/" + url.PathEscape(sa.ProjectID) + "/messages:send"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return Outcome{Result: ConfigError, Err: err}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := f.Client.Do(req)
	if err != nil {
		return Outcome{Result: Retry, Err: err}
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	out := Outcome{Status: res.StatusCode}
	if res.StatusCode == http.StatusOK {
		out.Result = Delivered
		return out
	}
	var fe struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
			Details []struct {
				Type      string `json:"@type"`
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &fe)
	code := fe.Error.Status
	for _, d := range fe.Error.Details {
		if d.ErrorCode != "" {
			code = d.ErrorCode
		}
	}
	out.Err = fmt.Errorf("FCM %s: %s", code, fe.Error.Message)
	switch {
	case code == "UNREGISTERED" || code == "NOT_FOUND" || code == "SENDER_ID_MISMATCH":
		out.Result = Gone
	case code == "QUOTA_EXCEEDED" || code == "UNAVAILABLE" || code == "INTERNAL" ||
		res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		out.Result = Retry
		out.RetryAfter = retryAfter(res.Header)
	case code == "THIRD_PARTY_AUTH_ERROR" || code == "PERMISSION_DENIED" || code == "UNAUTHENTICATED" ||
		res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		out.Result = ConfigError
	default:
		out.Result = Rejected
	}
	return out
}
