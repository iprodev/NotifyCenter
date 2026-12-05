package server

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// proxies decides whose word to take for the client's address. Only a peer
// in the trusted list may report it, so a client talking to the server
// directly cannot pick its own IP to dodge rate limits.
type proxies struct {
	nets   []netip.Prefix
	header string // "" walks X-Forwarded-For
}

func (p proxies) trusted(a netip.Addr) bool {
	a = a.Unmap()
	for _, n := range p.nets {
		if n.Contains(a) {
			return true
		}
	}
	return false
}

// peer is the address of the machine connected to us.
func peer(r *http.Request) (netip.Addr, string) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, host
	}
	a = a.Unmap().WithZone("")
	return a, a.String()
}

// viaProxy reports whether the request came through a trusted proxy.
func (p proxies) viaProxy(r *http.Request) bool {
	a, _ := peer(r)
	return len(p.nets) > 0 && a.IsValid() && p.trusted(a)
}

// clientIP returns the caller's address. Behind trusted proxies it reads
// X-Forwarded-For from the right, skipping the proxies' own addresses,
// so entries a client wrote itself are never used.
func (p proxies) clientIP(r *http.Request) string {
	a, s := peer(r)
	if !a.IsValid() || !p.viaProxy(r) {
		return s
	}
	if p.header != "" {
		if v, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(p.header))); err == nil {
			return v.Unmap().WithZone("").String()
		}
		return s
	}
	hops := r.Header.Values("X-Forwarded-For")
	if len(hops) == 0 {
		if v, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("X-Real-IP"))); err == nil {
			return v.Unmap().WithZone("").String()
		}
		return s
	}
	list := strings.Split(strings.Join(hops, ","), ",")
	for i := len(list) - 1; i >= 0; i-- {
		v, err := netip.ParseAddr(strings.TrimSpace(list[i]))
		if err != nil {
			break
		}
		a = v.Unmap().WithZone("")
		if !p.trusted(a) {
			return a.String()
		}
	}
	// Every hop is a trusted address: the client sits on the private
	// network itself. Use the farthest valid hop.
	return a.String()
}

// isHTTPS reports whether the client reached us over HTTPS.
func (p proxies) isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if !p.viaProxy(r) {
		return false
	}
	proto, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Proto"), ",")
	return strings.EqualFold(strings.TrimSpace(proto), "https")
}

// limitKey groups addresses for rate limits and lockouts. An IPv6 user
// usually controls a whole /64, so that is the unit.
func limitKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Is4() {
		return ip
	}
	p, _ := a.Prefix(64)
	return p.String()
}
