package main

import (
	"context"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type rateLimitClient struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type clientRateLimiter struct {
	mu      sync.Mutex
	clients map[string]*rateLimitClient
	rate    rate.Limit
	burst   int
	limit   int
}

func newClientRateLimiter(requestsPerSecond rate.Limit, burst, limit int) *clientRateLimiter {
	return &clientRateLimiter{
		clients: make(map[string]*rateLimitClient),
		rate:    requestsPerSecond,
		burst:   burst,
		limit:   limit,
	}
}

func (l *clientRateLimiter) allow(key string) (bool, int, int) {
	now := time.Now()
	l.mu.Lock()
	client, ok := l.clients[key]
	if !ok {
		client = &rateLimitClient{limiter: rate.NewLimiter(l.rate, l.burst)}
		l.clients[key] = client
	}
	client.lastSeen = now
	allowed := client.limiter.AllowN(now, 1)
	remaining := max(0, int(math.Floor(client.limiter.TokensAt(now))))
	retryAfter := 0
	if !allowed {
		tokens := client.limiter.TokensAt(now)
		retryAfter = max(1, int(math.Ceil((1-tokens)/float64(l.rate))))
	}
	l.mu.Unlock()
	return allowed, remaining, retryAfter
}

func (l *clientRateLimiter) sweepIdle(now time.Time, idleFor time.Duration) int {
	l.mu.Lock()
	defer l.mu.Unlock()

	removed := 0
	for key, client := range l.clients {
		if now.Sub(client.lastSeen) >= idleFor {
			delete(l.clients, key)
			removed++
		}
	}
	return removed
}

func cleanupRateLimitClients(ctx context.Context, interval, idleFor time.Duration, limiters ...*clientRateLimiter) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			for _, limiter := range limiters {
				limiter.sweepIdle(now, idleFor)
			}
		}
	}
}

func (app *application) rateLimit(next http.Handler) http.Handler {
	return app.limitRequests(next, app.apiLimiter, app.rateLimitKey, "api")
}

func (app *application) loginRateLimit(next http.Handler) http.Handler {
	return app.limitRequests(next, app.loginLimiter, clientIPKey, "login")
}

type rateLimitKeyFunc func(*http.Request) string

func (app *application) limitRequests(
	next http.Handler,
	limiter *clientRateLimiter,
	keyFor rateLimitKeyFunc,
	scope string,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed, remaining, retryAfter := limiter.allow(keyFor(r))
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limiter.limit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			loggerFrom(r).Warn("rate limit exceeded", "scope", scope)
			writeError(w, http.StatusTooManyRequests, "rate limit exceeded", requestIDFrom(r))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (app *application) rateLimitKey(r *http.Request) string {
	authorizationHeaders := r.Header.Values("Authorization")
	if len(authorizationHeaders) == 1 {
		parts := strings.Fields(authorizationHeaders[0])
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			claims, err := app.auth.VerifyAccessToken(parts[1])
			if err == nil && claims.Subject != "" {
				return "user:" + claims.Subject
			}
		}
	}
	return clientIPKey(r)
}

func clientIPKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return "ip:" + host
}
