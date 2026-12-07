// Package backup writes the databases into one archive and keeps copies
// in a folder and, when asked, in S3-compatible storage.
package backup

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

// S3 is where copies of the backups go: Amazon S3, or anything that speaks
// its API (MinIO, Cloudflare R2, Backblaze B2, Wasabi and others).
type S3 struct {
	// Endpoint is the address of the service, like https://s3.example.com.
	// Empty means Amazon S3 in Region.
	Endpoint  string `json:"endpoint"`
	Region    string `json:"region"`
	Bucket    string `json:"bucket"`
	Prefix    string `json:"prefix"` // folder inside the bucket
	AccessKey string `json:"accessKey"`
	SecretKey string `json:"secretKey"`
}

// Enabled reports whether a bucket is set.
func (c S3) Enabled() bool { return c.Bucket != "" }

// Normalize trims and checks the settings.
func (c *S3) Normalize() error {
	c.Endpoint = strings.TrimRight(strings.TrimSpace(c.Endpoint), "/")
	c.Region, c.Bucket = strings.TrimSpace(c.Region), strings.TrimSpace(c.Bucket)
	c.Prefix = strings.Trim(strings.TrimSpace(c.Prefix), "/")
	c.AccessKey, c.SecretKey = strings.TrimSpace(c.AccessKey), strings.TrimSpace(c.SecretKey)
	if c.Bucket == "" {
		return errors.New("bucket: is required")
	}
	if len(c.Bucket) > 255 || strings.ContainsAny(c.Bucket, " /?#\\") {
		return errors.New("bucket: is not a bucket name")
	}
	if c.Endpoint != "" {
		u, err := url.Parse(c.Endpoint)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
			return errors.New("endpoint: use the address of the storage service, like https://s3.example.com")
		}
	}
	if c.Region == "" {
		c.Region = "us-east-1"
	}
	if strings.ContainsAny(c.Region, " /") || len(c.Region) > 64 {
		return errors.New("region: is not a region name")
	}
	if c.AccessKey == "" || c.SecretKey == "" {
		return errors.New("accessKey: the access key and the secret key are required")
	}
	if len(c.Prefix) > 300 || strings.ContainsAny(c.Prefix, "?#\\") {
		return errors.New("prefix: is not a folder name")
	}
	return nil
}

// Object is one file in a bucket.
type Object struct {
	Key      string
	Size     int64
	Modified time.Time
}

// Client talks to S3-compatible storage.
type Client struct {
	HTTP *http.Client
	Now  func() time.Time
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// uriEncode encodes as AWS wants it: everything but letters, digits and
// -_.~ as %XX, and / kept when it separates path segments.
func uriEncode(s string, keepSlash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch >= 'A' && ch <= 'Z', ch >= 'a' && ch <= 'z', ch >= '0' && ch <= '9', ch == '-', ch == '_', ch == '.', ch == '~':
			b.WriteByte(ch)
		case ch == '/' && keepSlash:
			b.WriteByte(ch)
		default:
			fmt.Fprintf(&b, "%%%02X", ch)
		}
	}
	return b.String()
}

// address returns the URL of key in the bucket ("" for the bucket itself):
// bucket.s3.region.amazonaws.com for Amazon, endpoint/bucket elsewhere.
func (cfg S3) address(key string, query url.Values) (*url.URL, error) {
	base, path := "https://"+cfg.Bucket+".s3."+cfg.Region+".amazonaws.com", "/"+uriEncode(key, true)
	if cfg.Endpoint != "" {
		base, path = cfg.Endpoint, "/"+uriEncode(cfg.Bucket, false)+"/"+uriEncode(key, true)
		if key == "" {
			path = "/" + uriEncode(cfg.Bucket, false)
		}
	}
	u, err := url.Parse(base)
	if err != nil {
		return nil, err
	}
	u.Path, _ = url.PathUnescape(path)
	u.RawPath = path
	// The query in the order and encoding the signature is made of.
	keys := make([]string, 0, len(query))
	for k := range query {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, uriEncode(k, false)+"="+uriEncode(query.Get(k), false))
	}
	u.RawQuery = strings.Join(parts, "&")
	return u, nil
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

const emptyHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// sign adds the AWS Signature Version 4 headers to req.
func sign(req *http.Request, cfg S3, payloadHash string, now time.Time) {
	amzDate := now.UTC().Format("20060102T150405Z")
	day := amzDate[:8]
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	host := req.URL.Host
	canonicalHeaders := "host:" + host + "\nx-amz-content-sha256:" + payloadHash + "\nx-amz-date:" + amzDate + "\n"
	const signedHeaders = "host;x-amz-content-sha256;x-amz-date"
	path := req.URL.EscapedPath()
	if path == "" {
		path = "/"
	}
	canonical := strings.Join([]string{req.Method, path, req.URL.RawQuery, canonicalHeaders, signedHeaders, payloadHash}, "\n")
	scope := day + "/" + cfg.Region + "/s3/aws4_request"
	sum := sha256.Sum256([]byte(canonical))
	toSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(sum[:])
	key := hmacSHA256(hmacSHA256(hmacSHA256(hmacSHA256([]byte("AWS4"+cfg.SecretKey), day), cfg.Region), "s3"), "aws4_request")
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+cfg.AccessKey+"/"+scope+
		", SignedHeaders="+signedHeaders+", Signature="+hex.EncodeToString(hmacSHA256(key, toSign)))
}

// s3Error is what the service answered instead of success.
func s3Error(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var e struct {
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
	}
	if xml.Unmarshal(body, &e) == nil && e.Code != "" {
		return fmt.Errorf("the storage answered %d %s: %s", resp.StatusCode, e.Code, e.Message)
	}
	return fmt.Errorf("the storage answered %d", resp.StatusCode)
}

func (c *Client) do(ctx context.Context, cfg S3, method, key string, query url.Values, body io.Reader, size int64, hash string) (*http.Response, error) {
	u, err := cfg.address(key, query)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = size
	}
	sign(req, cfg, hash, c.now())
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return nil, s3Error(resp)
	}
	return resp, nil
}

func (cfg S3) key(name string) string {
	if cfg.Prefix == "" {
		return name
	}
	return cfg.Prefix + "/" + name
}

// PutFile uploads the file at path as name, under the prefix.
func (c *Client) PutFile(ctx context.Context, cfg S3, name, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	resp, err := c.do(ctx, cfg, http.MethodPut, cfg.key(name), nil, f, size, hex.EncodeToString(h.Sum(nil)))
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// Put uploads a few bytes as name, under the prefix.
func (c *Client) Put(ctx context.Context, cfg S3, name string, data []byte) error {
	sum := sha256.Sum256(data)
	resp, err := c.do(ctx, cfg, http.MethodPut, cfg.key(name), nil, strings.NewReader(string(data)), int64(len(data)), hex.EncodeToString(sum[:]))
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// Delete removes name, under the prefix.
func (c *Client) Delete(ctx context.Context, cfg S3, name string) error {
	resp, err := c.do(ctx, cfg, http.MethodDelete, cfg.key(name), nil, nil, 0, emptyHash)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// List returns the files under the prefix whose names start with start,
// up to a thousand, with the prefix taken off their keys.
func (c *Client) List(ctx context.Context, cfg S3, start string) ([]Object, error) {
	resp, err := c.do(ctx, cfg, http.MethodGet, "", url.Values{"list-type": {"2"}, "prefix": {cfg.key(start)}}, nil, 0, emptyHash)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var res struct {
		Contents []struct {
			Key          string    `xml:"Key"`
			Size         int64     `xml:"Size"`
			LastModified time.Time `xml:"LastModified"`
		} `xml:"Contents"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&res); err != nil {
		return nil, fmt.Errorf("the storage's list is unreadable: %w", err)
	}
	out := make([]Object, 0, len(res.Contents))
	for _, o := range res.Contents {
		name := o.Key
		if cfg.Prefix != "" {
			name = strings.TrimPrefix(name, cfg.Prefix+"/")
		}
		out = append(out, Object{Key: name, Size: o.Size, Modified: o.LastModified})
	}
	return out, nil
}
