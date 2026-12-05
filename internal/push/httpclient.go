package push

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// NewHTTPClient returns the client for outgoing push traffic: Web Push,
// Firebase, Telegram and webhooks. It refuses to connect to link-local,
// multicast and unspecified addresses, where cloud metadata services live
// (169.254.169.254). The check runs when connecting, after DNS, so a
// hostname that resolves there is refused too. Private and loopback
// addresses stay allowed for webhook receivers on your own network.
func NewHTTPClient(timeout time.Duration) *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second, Control: refuseSpecial}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = d.DialContext
	return &http.Client{Timeout: timeout, Transport: t}
}

func refuseSpecial(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	a = a.Unmap()
	if a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsUnspecified() {
		return fmt.Errorf("connecting to %s is not allowed", a)
	}
	return nil
}
