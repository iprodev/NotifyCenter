// Package smtptest is a small SMTP server for tests.
package smtptest

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Message is one email the server accepted.
type Message struct {
	From string
	To   string
	Data string
	TLS  bool // sent over an encrypted connection
	User string
}

// Server accepts mail on a local port and keeps it in memory.
type Server struct {
	Host string
	Port int

	// User and Pass, when set, are required before mail is accepted.
	User, Pass string
	// LoginOnly offers AUTH LOGIN instead of PLAIN.
	LoginOnly bool
	// Reject maps a recipient address to the answer it gets, like
	// "550 no such user".
	Reject map[string]string
	// DataAnswer replaces the answer to a message's content when set.
	DataAnswer string
	// DropAfter closes a connection after this many messages; 0 keeps it.
	DropAfter int

	ln    net.Listener
	tls   *tls.Config
	roots *x509.CertPool

	mu       sync.Mutex
	messages []Message
	conns    int
}

// Start runs a server; withTLS makes it offer STARTTLS with a certificate
// that Roots trusts.
func Start(withTLS bool) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, ln: ln, Reject: map[string]string{}}
	if withTLS {
		if err := s.makeCert(); err != nil {
			ln.Close()
			return nil, err
		}
	}
	go s.serve()
	return s, nil
}

func (s *Server) makeCert() error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "smtptest"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA: true, BasicConstraintsValid: true, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}
	s.roots = x509.NewCertPool()
	s.roots.AddCert(cert)
	s.tls = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	return nil
}

// Roots trusts the server's certificate.
func (s *Server) Roots() *x509.CertPool { return s.roots }

// Close stops the server.
func (s *Server) Close() { s.ln.Close() }

// Messages returns the accepted mail, oldest first.
func (s *Server) Messages() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Message(nil), s.messages...)
}

// Connections is how many connections were opened so far.
func (s *Server) Connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conns
}

// Reset forgets the accepted mail.
func (s *Server) Reset() {
	s.mu.Lock()
	s.messages = nil
	s.mu.Unlock()
}

func (s *Server) serve() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conns++
		s.mu.Unlock()
		go s.handle(c)
	}
}

func (s *Server) handle(c net.Conn) {
	defer func() { c.Close() }()
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	r := bufio.NewReader(c)
	say := func(line string) { _, _ = c.Write([]byte(line + "\r\n")) }
	say("220 smtptest ESMTP")
	var from, to, user string
	encrypted, authed, sent := false, false, 0
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		cmd := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			ext := []string{"smtptest"}
			if s.tls != nil && !encrypted {
				ext = append(ext, "STARTTLS")
			}
			if s.User != "" {
				if s.LoginOnly {
					ext = append(ext, "AUTH LOGIN")
				} else {
					ext = append(ext, "AUTH PLAIN LOGIN")
				}
			}
			for i, e := range ext {
				sep := "-"
				if i == len(ext)-1 {
					sep = " "
				}
				say("250" + sep + e)
			}
		case cmd == "STARTTLS":
			if s.tls == nil {
				say("502 not offered")
				continue
			}
			say("220 go ahead")
			tc := tls.Server(c, s.tls)
			if err := tc.Handshake(); err != nil {
				return
			}
			c, r, encrypted = tc, bufio.NewReader(tc), true
		case strings.HasPrefix(cmd, "AUTH PLAIN"):
			raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(line[len("AUTH PLAIN"):]))
			parts := strings.Split(string(raw), "\x00")
			if len(parts) == 3 && parts[1] == s.User && parts[2] == s.Pass {
				authed, user = true, parts[1]
				say("235 welcome")
			} else {
				say("535 5.7.8 wrong user name or password")
			}
		case cmd == "AUTH LOGIN":
			say("334 " + base64.StdEncoding.EncodeToString([]byte("Username:")))
			u, _ := r.ReadString('\n')
			say("334 " + base64.StdEncoding.EncodeToString([]byte("Password:")))
			p, _ := r.ReadString('\n')
			ub, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(u))
			pb, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(p))
			if string(ub) == s.User && string(pb) == s.Pass {
				authed, user = true, string(ub)
				say("235 welcome")
			} else {
				say("535 5.7.8 wrong user name or password")
			}
		case strings.HasPrefix(cmd, "MAIL FROM:"):
			if s.User != "" && !authed {
				say("530 5.7.0 sign in first")
				continue
			}
			from = address(line[len("MAIL FROM:"):])
			say("250 ok")
		case strings.HasPrefix(cmd, "RCPT TO:"):
			to = address(line[len("RCPT TO:"):])
			if answer, ok := s.Reject[to]; ok {
				say(answer)
				to = ""
				continue
			}
			say("250 ok")
		case cmd == "DATA":
			if from == "" || to == "" {
				say("503 need a sender and a recipient")
				continue
			}
			say("354 end with a dot")
			var data strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				data.WriteString(strings.TrimPrefix(l, "."))
			}
			if s.DataAnswer != "" {
				say(s.DataAnswer)
			} else {
				s.mu.Lock()
				s.messages = append(s.messages, Message{From: from, To: to, Data: data.String(), TLS: encrypted, User: user})
				s.mu.Unlock()
				say("250 queued as " + strconv.Itoa(sent))
			}
			sent++
			from, to = "", ""
			if s.DropAfter > 0 && sent >= s.DropAfter {
				return
			}
		case cmd == "RSET":
			from, to = "", ""
			say("250 ok")
		case cmd == "NOOP":
			say("250 ok")
		case cmd == "QUIT":
			say("221 bye")
			return
		default:
			say("500 unknown command")
		}
	}
}

func address(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '>'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimPrefix(s, "<")
}
