package server

import (
	"errors"
	"sync"
)

// streamEvent is one message for live clients.
type streamEvent struct {
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`
}

// subscriber is one open live stream.
type subscriber struct {
	app  string
	user string
	ip   string
	ch   chan streamEvent
}

// hub fans events out to live streams, per app.
type hub struct {
	mu     sync.Mutex
	subs   map[string]map[*subscriber]struct{}
	perIP  map[string]int
	total  int
	max    int
	maxIP  int
	closed bool
}

var (
	errTooManyStreams = errors.New("too many live streams")
	errHubClosed      = errors.New("server is shutting down")
)

func newHub(max, maxPerIP int) *hub {
	return &hub{
		subs:  map[string]map[*subscriber]struct{}{},
		perIP: map[string]int{},
		max:   max,
		maxIP: maxPerIP,
	}
}

func (h *hub) subscribe(app, user, ip string) (*subscriber, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, errHubClosed
	}
	if h.total >= h.max || h.perIP[ip] >= h.maxIP {
		return nil, errTooManyStreams
	}
	s := &subscriber{app: app, user: user, ip: ip, ch: make(chan streamEvent, 16)}
	if h.subs[app] == nil {
		h.subs[app] = map[*subscriber]struct{}{}
	}
	h.subs[app][s] = struct{}{}
	h.perIP[ip]++
	h.total++
	return s, nil
}

func (h *hub) unsubscribe(s *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.subs[s.app]
	if _, ok := set[s]; !ok {
		return
	}
	delete(set, s)
	if len(set) == 0 {
		delete(h.subs, s.app)
	}
	if h.perIP[s.ip]--; h.perIP[s.ip] <= 0 {
		delete(h.perIP, s.ip)
	}
	h.total--
	if !h.closed {
		close(s.ch)
	}
}

// publish sends ev to every stream of app, or only to the streams of user
// when user is not empty. Slow streams miss events rather than block; the
// client catches up on its next fetch.
func (h *hub) publish(app, user string, ev streamEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	for s := range h.subs[app] {
		if user != "" && s.user != user {
			continue
		}
		select {
		case s.ch <- ev:
		default:
		}
	}
}

// count returns the number of open streams.
func (h *hub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.total
}

// close ends every stream, for shutdown.
func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for _, set := range h.subs {
		for s := range set {
			close(s.ch)
		}
	}
}
