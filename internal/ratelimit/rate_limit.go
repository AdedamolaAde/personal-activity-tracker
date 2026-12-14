package ratelimit

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/AdedamolaAde/personal-activity-tracker/internal/apiresponse"
)

// window tracks request counts within a fixed time window.
type window struct {
	count int
	reset time.Time
}

// Limiter is a fixed-window rate limiter keyed by an arbitrary string.
type Limiter struct {
	mu      sync.Mutex
	windows map[string]*window
	max     int
	window  time.Duration
}

// NewLimiter creates a rate limiter that allows max requests per window.
func NewLimiter(max int, windowDuration time.Duration) *Limiter {
	return &Limiter{
		windows: make(map[string]*window),
		max:     max,
		window:  windowDuration,
	}
}

// Allow reports whether a request for the given key is permitted within the
// current window. If not allowed, retryAfter is the remaining time until the
// window resets.
func (l *Limiter) Allow(key string) (allowed bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()

	w, ok := l.windows[key]
	if !ok || now.After(w.reset) {
		w = &window{reset: now.Add(l.window)}
		l.windows[key] = w
	}

	if w.count >= l.max {
		return false, time.Until(w.reset)
	}

	w.count++
	return true, 0
}

// ClientIP extracts the client IP address from an HTTP request, preferring
// X-Forwarded-For when present and falling back to RemoteAddr.
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// X-Forwarded-For may contain a comma-separated list; the leftmost
		// entry is the originating client.
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host
}

// Middleware returns an HTTP middleware that rate limits requests using the
// given limiter. The key function extracts a rate-limit key from the request;
// a common choice is ClientIP(r) scoped to an endpoint. When the limit is
// exceeded, the middleware responds with 429 Too Many Requests.
func Middleware(limiter *Limiter, keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFn(r)
			allowed, retryAfter := limiter.Allow(key)
			if !allowed {
				w.Header().Set("Retry-After", formatRetryAfter(retryAfter))
				apiresponse.WriteError(
					w,
					r,
					http.StatusTooManyRequests,
					apiresponse.CodeRateLimited,
					"too many requests",
				)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func formatRetryAfter(d time.Duration) string {
	seconds := int(d.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	return itoa(seconds)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}

	var buf []byte
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}

	return string(buf)
}
