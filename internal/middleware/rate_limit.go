package middleware

import (
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/filipio/athletics-backend/pkg/httpio"
)

// RateLimiter allows a fixed number of requests per client IP within a time window.
// State is in memory, so limits are per server instance.
type RateLimiter struct {
	limit  int
	window time.Duration

	mu      sync.Mutex
	clients map[string]*rateWindow
}

type rateWindow struct {
	start time.Time
	count int
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{limit: limit, window: window, clients: map[string]*rateWindow{}}
}

func (l *RateLimiter) Limit(next httpio.HandlerWithError) httpio.HandlerWithError {
	return func(w http.ResponseWriter, r *http.Request) error {
		if !l.allow(clientIP(r), time.Now()) {
			return httpio.TooManyRequestsError{}
		}
		return next(w, r)
	}
}

func (l *RateLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	// drop stale entries so the map doesn't grow forever
	if len(l.clients) > 10_000 {
		for k, v := range l.clients {
			if now.Sub(v.start) > l.window {
				delete(l.clients, k)
			}
		}
	}

	client, ok := l.clients[key]
	if !ok || now.Sub(client.start) > l.window {
		l.clients[key] = &rateWindow{start: now, count: 1}
		return true
	}

	client.count++
	return client.count <= l.limit
}

// clientIP uses X-Forwarded-For only when TRUST_PROXY=true (app runs behind a reverse proxy)
func clientIP(r *http.Request) string {
	if os.Getenv("TRUST_PROXY") == "true" {
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			first, _, _ := strings.Cut(forwarded, ",")
			return strings.TrimSpace(first)
		}
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
