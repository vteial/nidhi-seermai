package ui

import (
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	defaultLoginMaxFailures = 5
	defaultLoginWindow      = 15 * time.Minute
	defaultLoginMaxKeys     = 1024
)

// loginLimiter tracks recent failed login attempts per client IP in memory.
type loginLimiter struct {
	mu          sync.Mutex
	maxFailures int
	window      time.Duration
	maxKeys     int
	now         func() time.Time
	entries     map[string][]time.Time
}

func newLoginLimiter(maxFailures int, window time.Duration, maxKeys int, now func() time.Time) *loginLimiter {
	if maxFailures <= 0 {
		maxFailures = defaultLoginMaxFailures
	}
	if window <= 0 {
		window = defaultLoginWindow
	}
	if maxKeys <= 0 {
		maxKeys = defaultLoginMaxKeys
	}
	if now == nil {
		now = time.Now
	}
	return &loginLimiter{
		maxFailures: maxFailures,
		window:      window,
		maxKeys:     maxKeys,
		now:         now,
		entries:     make(map[string][]time.Time),
	}
}

// clientIP extracts the direct peer IP address from r.RemoteAddr.
// Proxy headers (X-Forwarded-For, X-Real-IP, Forwarded) are intentionally ignored.
func clientIP(r *http.Request) string {
	if r == nil {
		return "unknown"
	}
	raw := strings.TrimSpace(r.RemoteAddr)
	if raw == "" {
		return "unknown"
	}
	host := raw
	if h, _, err := net.SplitHostPort(raw); err == nil {
		host = strings.TrimSpace(h)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().String()
	}
	if host == "" {
		return "unknown"
	}
	return host
}

// Allow reports whether ip may attempt a login, returning the approximate wait
// duration if the failure threshold within the window has been reached.
func (l *loginLimiter) Allow(ip string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	ts, ok := l.entries[ip]
	if !ok || len(ts) == 0 {
		return true, 0
	}

	now := l.now()
	kept := l.pruneSlice(ts, now)
	if len(kept) == 0 {
		delete(l.entries, ip)
		return true, 0
	}
	l.entries[ip] = kept

	if len(kept) >= l.maxFailures {
		wait := l.window - now.Sub(kept[0])
		if wait < time.Second {
			wait = time.Second
		}
		return false, wait
	}
	return true, 0
}

// RecordFailure records a failed login attempt for ip, evicting expired or
// oldest keys when the tracked IP map reaches maxKeys.
func (l *loginLimiter) RecordFailure(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	kept := l.pruneSlice(l.entries[ip], now)
	if len(kept) == 0 {
		delete(l.entries, ip)
	}

	if _, exists := l.entries[ip]; !exists && len(l.entries) >= l.maxKeys {
		l.evictExpiredLocked(now)
		if len(l.entries) >= l.maxKeys {
			l.evictOldestLocked()
		}
	}

	kept = append(kept, now)
	if len(kept) > l.maxFailures {
		kept = slices.Clone(kept[len(kept)-l.maxFailures:])
	}
	l.entries[ip] = kept
}

// Reset clears any recorded failed login attempts for ip.
func (l *loginLimiter) Reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.entries, ip)
}

func (l *loginLimiter) pruneSlice(ts []time.Time, now time.Time) []time.Time {
	if len(ts) == 0 {
		return nil
	}
	kept := ts[:0]
	for _, t := range ts {
		if t.After(now) || now.Sub(t) < l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}

func (l *loginLimiter) evictExpiredLocked(now time.Time) {
	for k, ts := range l.entries {
		kept := l.pruneSlice(ts, now)
		if len(kept) == 0 {
			delete(l.entries, k)
		} else {
			l.entries[k] = kept
		}
	}
}

func (l *loginLimiter) evictOldestLocked() {
	var oldestKey string
	var oldestTime time.Time
	first := true
	for k, ts := range l.entries {
		if len(ts) == 0 {
			delete(l.entries, k)
			return
		}
		last := ts[len(ts)-1]
		if first || last.Before(oldestTime) || (last.Equal(oldestTime) && k < oldestKey) {
			oldestKey = k
			oldestTime = last
			first = false
		}
	}
	if !first {
		delete(l.entries, oldestKey)
	}
}

func retryAfterSeconds(d time.Duration) int {
	if d <= time.Second {
		return 1
	}
	secs := int((d + time.Second - 1) / time.Second)
	if secs < 1 {
		return 1
	}
	return secs
}
