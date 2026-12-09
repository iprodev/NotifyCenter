package server

import (
	"math"
	"sync"
	"time"
)

// limiter is a token bucket per key.
type limiter struct {
	mu      sync.Mutex
	rate    float64 // tokens per second
	burst   float64
	buckets map[string]*bucket
	now     func() time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// perMinute is a limiter for n requests a minute per key, of which a
// burst of at least minBurst, or half the minute, may come at once.
func perMinute(n, minBurst int) *limiter {
	return newLimiter(n, max(minBurst, n/2))
}

// orDefault is v, or def when v is not set.
func orDefault(v, def int) int {
	if v < 1 {
		return def
	}
	return v
}

func newLimiter(perMinute, burst int) *limiter {
	return &limiter{
		rate:    float64(perMinute) / 60,
		burst:   float64(burst),
		buckets: map[string]*bucket{},
		now:     time.Now,
	}
}

// allow takes one token for key. When none is left it returns false and
// how long until one is available.
func (l *limiter) allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.buckets[key]
	if b == nil {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens = math.Min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rate)
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
	return false, wait
}

// sweep drops buckets that have refilled completely.
func (l *limiter) sweep() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	full := time.Duration(l.burst / l.rate * float64(time.Second))
	for k, b := range l.buckets {
		if now.Sub(b.last) > full {
			delete(l.buckets, k)
		}
	}
}

// loginGuard locks an IP out after repeated failed sign-ins.
type loginGuard struct {
	mu       sync.Mutex
	fails    map[string]*failures
	maxFails int
	window   time.Duration
	lockFor  time.Duration
	now      func() time.Time
}

type failures struct {
	count  int
	first  time.Time
	locked time.Time
}

func newLoginGuard() *loginGuard {
	return &loginGuard{
		fails:    map[string]*failures{},
		maxFails: 5,
		window:   15 * time.Minute,
		lockFor:  15 * time.Minute,
		now:      time.Now,
	}
}

// locked returns how long ip stays locked out, or zero.
func (g *loginGuard) locked(ip string) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	f := g.fails[ip]
	if f == nil {
		return 0
	}
	if left := f.locked.Sub(g.now()); left > 0 {
		return left
	}
	return 0
}

// fail records a failed attempt and reports whether ip is now locked.
func (g *loginGuard) fail(ip string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	f := g.fails[ip]
	if f == nil || now.Sub(f.first) > g.window {
		f = &failures{first: now}
		g.fails[ip] = f
	}
	f.count++
	if f.count >= g.maxFails {
		f.locked = now.Add(g.lockFor)
		f.count = 0
		f.first = now
		return true
	}
	return false
}

// succeed clears the failures of ip.
func (g *loginGuard) succeed(ip string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.fails, ip)
}

func (g *loginGuard) sweep() {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	for ip, f := range g.fails {
		if now.Sub(f.first) > g.window && now.After(f.locked) {
			delete(g.fails, ip)
		}
	}
}
