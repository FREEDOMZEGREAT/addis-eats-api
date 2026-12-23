package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRecoverPanicKeepsServerAvailableAndLogsActualStatus(t *testing.T) {
	var logs bytes.Buffer
	app := newTestApplication(t)
	app.logger = slog.New(slog.NewJSONHandler(&logs, nil))
	handler := chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/panic" {
			panic("test panic")
		}
		_, _ = w.Write([]byte("ok"))
	}), app.recoverPanic, app.requestID, app.logRequest)

	panicRequest := httptest.NewRequest(http.MethodGet, "/panic", nil)
	panicRequest.Header.Set("X-Request-Id", "bad id*123")
	panicResponse := httptest.NewRecorder()
	handler.ServeHTTP(panicResponse, panicRequest)
	if panicResponse.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d, want %d", panicResponse.Code, http.StatusInternalServerError)
	}
	if panicResponse.Header().Get("Connection") != "close" {
		t.Fatal("panic response must close the connection")
	}
	if got := panicResponse.Header().Get("X-Request-Id"); got != "badid123" {
		t.Fatalf("sanitized request ID = %q, want %q", got, "badid123")
	}
	var logEntries []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("decode structured log entry %q: %v", line, err)
		}
		logEntries = append(logEntries, entry)
	}
	if len(logEntries) != 2 {
		t.Fatalf("got %d structured log entries, want error and completion entries: %q", len(logEntries), logs.String())
	}
	if logEntries[0]["request_id"] != "badid123" || logEntries[1]["request_id"] != "badid123" {
		t.Fatalf("log entries do not share request ID: %#v", logEntries)
	}
	if logEntries[0]["msg"] != "server error" || logEntries[1]["msg"] != "request completed" {
		t.Fatalf("unexpected structured log messages: %#v", logEntries)
	}
	if logEntries[1]["status"] != float64(http.StatusInternalServerError) {
		t.Fatalf("logged status = %#v, want 500", logEntries[1]["status"])
	}

	okResponse := httptest.NewRecorder()
	handler.ServeHTTP(okResponse, httptest.NewRequest(http.MethodGet, "/ok", nil))
	if okResponse.Code != http.StatusOK || okResponse.Body.String() != "ok" {
		t.Fatalf("server did not continue after panic: (%d, %q)", okResponse.Code, okResponse.Body.String())
	}
}

func TestCorsPreflightAndSecurityHeaders(t *testing.T) {
	app := newTestApplication(t)
	app.config.origins = parseOrigins(" https://client.example, ,http://localhost:3000 ")
	called := false
	handler := chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}), app.recoverPanic, app.requestID, app.logRequest, app.secureHeaders, app.enableCORS)

	request := httptest.NewRequest(http.MethodOptions, "/api/v1/orders", nil)
	request.Header.Set("Origin", "https://client.example")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "content-type")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want %d", response.Code, http.StatusNoContent)
	}
	if called {
		t.Fatal("preflight should not reach the route handler")
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "https://client.example" {
		t.Fatalf("allow-origin = %q", got)
	}
	if !strings.Contains(response.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Fatal("preflight response does not allow POST")
	}
	if got := response.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", got)
	}
	if got := response.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
	if got := response.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q", got)
	}
	if !strings.Contains(response.Header().Get("Access-Control-Expose-Headers"), "Retry-After") {
		t.Fatal("CORS response does not expose rate limit headers")
	}
}

func TestCorsDoesNotAllowUnlistedOrigin(t *testing.T) {
	app := newTestApplication(t)
	app.config.origins = []string{"https://client.example"}
	handler := app.enableCORS(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/menu", nil)
	request.Header.Set("Origin", "https://unlisted.example")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("unlisted origin request status = %d, want %d", response.Code, http.StatusOK)
	}

	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("unlisted origin received allow-origin %q", got)
	}
	if !strings.Contains(response.Header().Get("Vary"), "Origin") {
		t.Fatal("CORS response must vary by Origin")
	}
}

func TestAuthenticatedRequestLogsUserIDButNotCredentials(t *testing.T) {
	var logs bytes.Buffer
	app := newTestApplication(t)
	app.logger = slog.New(slog.NewJSONHandler(&logs, nil))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/orders",
		strings.NewReader(`{"area":"Bole","phone":"0911223344","dish_ids":["d1"]}`))
	withTestAuth(t, app, request)
	handler := app.routes()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("order status = %d, want %d", response.Code, http.StatusCreated)
	}

	var logEntry map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var current map[string]any
		if err := json.Unmarshal([]byte(line), &current); err != nil {
			t.Fatalf("decode log line: %v", err)
		}
		if current["msg"] == "request completed" {
			logEntry = current
		}
	}
	if logEntry == nil || logEntry["user_id"] != "test-customer" || logEntry["role"] != "customer" {
		t.Fatalf("request completion log lacks authenticated user identity: %q", logs.String())
	}
	if strings.Contains(logs.String(), "test-password") || strings.Contains(logs.String(), "Bearer ") {
		t.Fatal("authentication credentials appeared in logs")
	}
}
