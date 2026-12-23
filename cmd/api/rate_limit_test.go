package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGlobalRateLimitReturns429AndDoesNotTrustForwardedIP(t *testing.T) {
	app := newTestApplication(t)
	app.apiLimiter = newClientRateLimiter(1, 1, 1)
	handler := app.routes()

	first := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	first.RemoteAddr = "192.0.2.10:1234"
	first.Header.Set("X-Forwarded-For", "198.51.100.1")
	firstResponse := httptest.NewRecorder()
	handler.ServeHTTP(firstResponse, first)
	if firstResponse.Code != http.StatusOK {
		t.Fatalf("first request status = %d, want %d", firstResponse.Code, http.StatusOK)
	}

	blocked := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	blocked.RemoteAddr = first.RemoteAddr
	blocked.Header.Set("X-Forwarded-For", "198.51.100.2")
	blockedResponse := httptest.NewRecorder()
	handler.ServeHTTP(blockedResponse, blocked)
	if blockedResponse.Code != http.StatusTooManyRequests {
		t.Fatalf("blocked request status = %d, want %d", blockedResponse.Code, http.StatusTooManyRequests)
	}
	if blockedResponse.Header().Get("Retry-After") == "" ||
		blockedResponse.Header().Get("X-RateLimit-Limit") != "1" ||
		blockedResponse.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("rate limit headers missing or incorrect: %#v", blockedResponse.Header())
	}
	if blockedResponse.Header().Get("X-Content-Type-Options") != "nosniff" ||
		blockedResponse.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("rate limited response is missing security headers: %#v", blockedResponse.Header())
	}
	if !strings.Contains(blockedResponse.Body.String(), "rate limit exceeded") {
		t.Fatalf("unexpected rate limit error body: %s", blockedResponse.Body.String())
	}

	otherClient := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	otherClient.RemoteAddr = "192.0.2.11:1234"
	otherResponse := httptest.NewRecorder()
	handler.ServeHTTP(otherResponse, otherClient)
	if otherResponse.Code != http.StatusOK {
		t.Fatalf("different client status = %d, want %d", otherResponse.Code, http.StatusOK)
	}
}

func TestRateLimitKeyUsesVerifiedUserAndFallsBackToConnectionIP(t *testing.T) {
	app := newTestApplication(t)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "192.0.2.10:1234"
	if got := app.rateLimitKey(request); got != "ip:192.0.2.10" {
		t.Fatalf("unauthenticated client key = %q, want connection IP", got)
	}

	withUserAuth(t, app, request, "test-customer")
	if got := app.rateLimitKey(request); got != "user:test-customer" {
		t.Fatalf("authenticated client key = %q, want verified user ID", got)
	}
}

func TestLoginRateLimitAllowsFiveAttemptsThenReturns429(t *testing.T) {
	app := newTestApplication(t)
	app.loginLimiter = newClientRateLimiter(5.0/60, 5, 5)
	handler := app.routes()

	for attempt := 1; attempt <= 5; attempt++ {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
			strings.NewReader(`{"phone":"0911999999","password":"wrong-password"}`))
		request.RemoteAddr = "192.0.2.20:1234"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("login attempt %d status = %d, want %d: %s", attempt, response.Code, http.StatusUnauthorized, response.Body.String())
		}
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"phone":"0911999999","password":"wrong-password"}`))
	request.RemoteAddr = "192.0.2.20:1234"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("sixth login attempt status = %d, want %d", response.Code, http.StatusTooManyRequests)
	}
	if response.Header().Get("Retry-After") == "" ||
		response.Header().Get("X-RateLimit-Limit") != "5" ||
		response.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("login rate limit headers missing or incorrect: %#v", response.Header())
	}
}

func TestRateLimitSweepEvictsOnlyIdleClients(t *testing.T) {
	limiter := newClientRateLimiter(1, 1, 1)
	limiter.allow("idle")
	limiter.allow("active")

	now := time.Now()
	limiter.mu.Lock()
	limiter.clients["idle"].lastSeen = now.Add(-2 * time.Minute)
	limiter.clients["active"].lastSeen = now.Add(-time.Minute)
	limiter.mu.Unlock()

	if removed := limiter.sweepIdle(now, 2*time.Minute); removed != 1 {
		t.Fatalf("sweep removed %d clients, want 1", removed)
	}
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	if _, ok := limiter.clients["idle"]; ok {
		t.Fatal("idle client was not evicted")
	}
	if _, ok := limiter.clients["active"]; !ok {
		t.Fatal("active client was evicted")
	}
}
