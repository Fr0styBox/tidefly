package middleware

import (
	"net"
	"net/http"
	"sync"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

// ── Request ID ────────────────────────────────────────────────────────────────

// RequestID injects a unique request ID into every request.
// Uses chi's built-in implementation.
func RequestID() func(http.Handler) http.Handler {
	return chimiddleware.RequestID
}

// ── Rate Limiter ──────────────────────────────────────────────────────────────

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
	rate    int
	window  time.Duration
}

type bucket struct {
	count   int
	resetAt time.Time
}

func newRateLimiter(rate int, window time.Duration) *rateLimiter {
	rl := &rateLimiter{
		buckets: make(map[string]*bucket),
		rate:    rate,
		window:  window,
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			rl.mu.Lock()
			now := time.Now()
			for ip, b := range rl.buckets {
				if now.After(b.resetAt) {
					delete(rl.buckets, ip)
				}
			}
			rl.mu.Unlock()
		}
	}()
	return rl
}

func (rl *rateLimiter) allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	b, ok := rl.buckets[ip]
	if !ok || now.After(b.resetAt) {
		rl.buckets[ip] = &bucket{count: 1, resetAt: now.Add(rl.window)}
		return true
	}
	if b.count >= rl.rate {
		return false
	}
	b.count++
	return true
}

// clientIP is the peer address; a proxy on a private address may name the client
// in X-Real-IP.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if real := r.Header.Get("X-Real-IP"); real != "" && ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		return real
	}
	return host
}

// RateLimit limits requests per client IP.
func RateLimit(rate int, window time.Duration) func(http.Handler) http.Handler {
	rl := newRateLimiter(rate, window)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !rl.allow(clientIP(r)) {
				http.Error(w, `{"message":"too many requests — please slow down"}`, http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimitSignIn allows 10 sign-ins or sign-ups per minute and IP.
func RateLimitSignIn() func(http.Handler) http.Handler {
	limit := RateLimit(10, time.Minute)
	return func(next http.Handler) http.Handler {
		limited := limit(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Only POST counts, so preflights do not use up the budget.
			signIn := r.URL.Path == "/api/v1/auth/login" || r.URL.Path == "/api/v1/auth/register"
			if signIn && r.Method == http.MethodPost {
				limited.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimitAPI is the standard API limiter — 300 req/min per IP.
func RateLimitAPI() func(http.Handler) http.Handler {
	return RateLimit(300, time.Minute)
}
