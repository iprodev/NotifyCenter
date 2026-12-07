package backup

import (
	"net/http"
	"net/url"
	"testing"
	"time"
)

var (
	signTime = time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)
	minio    = S3{Endpoint: "https://minio.example.com", Region: "us-east-1", Bucket: "backups", Prefix: "site",
		AccessKey: "AKIAIOSFODNN7EXAMPLE", SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
	amazon = S3{Region: "eu-north-1", Bucket: "examplebucket", AccessKey: "AKIAIOSFODNN7EXAMPLE", SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
)

type signCase struct {
	name, method string
	cfg          S3
	key          string
	query        url.Values
	hash         string
	wantURL      string
	wantSig      string
}

// The expected signatures were made with botocore (the AWS SDK for Python)
// for the same requests.
var signCases = []signCase{
	{"put, own endpoint", "PUT", minio, "site/notifycenter-20261207-030000.tar.gz", nil, "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
		"https://minio.example.com/backups/site/notifycenter-20261207-030000.tar.gz", "a875cdabe757f5826c2014c1cd23255806198a016eb3ed870c42dd51c588392b"},
	{"put, amazon, a name that needs encoding", "PUT", amazon, "folder with space/فایل+1.tar.gz", nil, "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
		"https://examplebucket.s3.eu-north-1.amazonaws.com/folder%20with%20space/%D9%81%D8%A7%DB%8C%D9%84%2B1.tar.gz", "afd295600fb7b9299bca29075ac395e5b3ec27f1bac4d88c342cd6db841e2259"},
	{"list, own endpoint", "GET", minio, "", url.Values{"list-type": {"2"}, "prefix": {"site/notifycenter-"}}, emptyHash,
		"https://minio.example.com/backups?list-type=2&prefix=site%2Fnotifycenter-", "c4a0a264e52709c0482eba22daf3fe9b0939f891f0fe637043b6af0b97d48915"},
	{"list, amazon", "GET", amazon, "", url.Values{"list-type": {"2"}, "prefix": {"notifycenter-"}}, emptyHash,
		"https://examplebucket.s3.eu-north-1.amazonaws.com/?list-type=2&prefix=notifycenter-", "b36f99fe7759bf7565afd5dd95189352de48908b218cf7326834383d659ef5b4"},
	{"delete", "DELETE", minio, "site/old.tar.gz", nil, emptyHash, "https://minio.example.com/backups/site/old.tar.gz", "cb0f188e75f28b8db5fd0dc8d87be55dd98434bdd7d89a24af4d63cdd184cdfe"},
}

func TestSignatureMatchesAWS(t *testing.T) {
	for _, c := range signCases {
		u, err := c.cfg.address(c.key, c.query)
		if err != nil {
			t.Fatal(err)
		}
		if u.String() != c.wantURL {
			t.Errorf("%s: URL %s, want %s", c.name, u, c.wantURL)
		}
		req, _ := http.NewRequest(c.method, u.String(), nil)
		sign(req, c.cfg, c.hash, signTime)
		auth := req.Header.Get("Authorization")
		want := "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/20261207/" + c.cfg.Region + "/s3/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=" + c.wantSig
		if auth != want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, auth, want)
		}
		if req.Header.Get("X-Amz-Date") != "20261207T030000Z" || req.Header.Get("X-Amz-Content-Sha256") != c.hash {
			t.Errorf("%s: headers %v", c.name, req.Header)
		}
	}
}

func TestS3Normalize(t *testing.T) {
	c := S3{Endpoint: " https://minio.example.com/ ", Bucket: "backups", Prefix: "/site/", AccessKey: "a", SecretKey: "s"}
	if err := c.Normalize(); err != nil || c.Endpoint != "https://minio.example.com" || c.Prefix != "site" || c.Region != "us-east-1" {
		t.Fatalf("got %+v %v", c, err)
	}
	for _, bad := range []S3{
		{Bucket: "", AccessKey: "a", SecretKey: "s"},
		{Bucket: "my bucket", AccessKey: "a", SecretKey: "s"},
		{Bucket: "b", AccessKey: "a"},
		{Bucket: "b", AccessKey: "a", SecretKey: "s", Endpoint: "minio.example.com"},
		{Bucket: "b", AccessKey: "a", SecretKey: "s", Endpoint: "https://minio.example.com/path"},
		{Bucket: "b", AccessKey: "a", SecretKey: "s", Region: "eu north"},
	} {
		if err := bad.Normalize(); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}
