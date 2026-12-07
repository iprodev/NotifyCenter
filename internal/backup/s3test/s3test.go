// Package s3test is a small S3-compatible server for tests.
package s3test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"time"
)

// Server keeps the objects of one bucket in memory. Requests must be
// signed with AccessKey and carry the right hash of their body.
type Server struct {
	URL       string
	Bucket    string
	AccessKey string

	srv      *httptest.Server
	mu       sync.Mutex
	readOnly bool
	objects  map[string][]byte
}

// SetReadOnly makes writes fail, like a key without the right to write.
func (s *Server) SetReadOnly(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.readOnly = on
}

// Start runs a server with one bucket.
func Start(bucket, accessKey string) *Server {
	s := &Server{Bucket: bucket, AccessKey: accessKey, objects: map[string][]byte{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.handle))
	s.URL = s.srv.URL
	return s
}

// Close stops the server.
func (s *Server) Close() { s.srv.Close() }

// Keys returns the keys of the stored objects, sorted.
func (s *Server) Keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.objects))
	for k := range s.objects {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Get returns a stored object.
func (s *Server) Get(key string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.objects[key]
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>`+code+`</Code><Message>`+msg+`</Message></Error>`)
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential="+s.AccessKey+"/") || !strings.Contains(auth, "SignedHeaders=host;x-amz-content-sha256;x-amz-date") || r.Header.Get("X-Amz-Date") == "" {
		fail(w, http.StatusForbidden, "InvalidAccessKeyId", "The access key is not known.")
		return
	}
	body, _ := io.ReadAll(r.Body)
	sum := sha256.Sum256(body)
	if r.Header.Get("X-Amz-Content-Sha256") != hex.EncodeToString(sum[:]) {
		fail(w, http.StatusBadRequest, "XAmzContentSHA256Mismatch", "The hash does not match the body.")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	bucket, key, _ := strings.Cut(path, "/")
	if bucket != s.Bucket {
		fail(w, http.StatusNotFound, "NoSuchBucket", "The bucket does not exist.")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case r.Method == http.MethodGet && key == "" && r.URL.Query().Get("list-type") == "2":
		type content struct {
			Key          string
			Size         int
			LastModified string
		}
		var res struct {
			XMLName  xml.Name `xml:"ListBucketResult"`
			Contents []content
		}
		prefix := r.URL.Query().Get("prefix")
		for k, v := range s.objects {
			if strings.HasPrefix(k, prefix) {
				res.Contents = append(res.Contents, content{k, len(v), time.Now().UTC().Format(time.RFC3339)})
			}
		}
		sort.Slice(res.Contents, func(i, j int) bool { return res.Contents[i].Key < res.Contents[j].Key })
		w.Header().Set("Content-Type", "application/xml")
		_ = xml.NewEncoder(w).Encode(res)
	case r.Method == http.MethodPut && key != "":
		if s.readOnly {
			fail(w, http.StatusForbidden, "AccessDenied", "This key may not write.")
			return
		}
		s.objects[key] = body
	case r.Method == http.MethodDelete && key != "":
		if s.readOnly {
			fail(w, http.StatusForbidden, "AccessDenied", "This key may not delete.")
			return
		}
		delete(s.objects, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		fail(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "Not supported here.")
	}
}
