package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/auth"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
)

type contextKey string

const requestIDKey contextKey = "requestID"
const loggerKey contextKey = "logger"
const authenticatedUserKey contextKey = "authenticatedUser"

func authenticatedUserFrom(r *http.Request) (auth.Claims, bool) {
	claims, ok := r.Context().Value(authenticatedUserKey).(auth.Claims)
	return claims, ok
}

func requestIDFrom(r *http.Request) string {
	id, ok := r.Context().Value(requestIDKey).(string)
	if !ok {
		return "unknown"
	}
	return id
}

func loggerFrom(r *http.Request) *slog.Logger {
	logger, ok := r.Context().Value(loggerKey).(*slog.Logger)
	if !ok || logger == nil {
		return slog.Default()
	}
	return logger
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	written     int
	userID      string
	role        string
	hijacked    bool
}

func (sw *statusWriter) WriteHeader(code int) {
	if sw.wroteHeader {
		return
	}
	sw.wroteHeader = true
	sw.status = code
	sw.ResponseWriter.WriteHeader(code)
}

func (sw *statusWriter) Write(b []byte) (int, error) {
	if !sw.wroteHeader {
		sw.WriteHeader(http.StatusOK)
	}
	n, err := sw.ResponseWriter.Write(b)
	sw.written += n
	return n, err
}

func (sw *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := sw.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("response writer does not support connection hijacking")
	}
	conn, rw, err := hijacker.Hijack()
	if err == nil {
		sw.hijacked = true
	}
	return conn, rw, err
}

func (sw *statusWriter) Unwrap() http.ResponseWriter {
	return sw.ResponseWriter
}

func (app *application) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		defer func() {
			if recovered := recover(); recovered != nil {
				if sw.hijacked {
					app.logger.With("request_id", sw.Header().Get("X-Request-Id")).
						Error("panic in hijacked connection", "err", fmt.Sprint(recovered))
					return
				}
				sw.Header().Set("Connection", "close")
				requestID := sw.Header().Get("X-Request-Id")
				ctx := context.WithValue(r.Context(), requestIDKey, requestID)
				logger := app.logger.With("request_id", requestID)
				if sw.userID != "" {
					logger = logger.With("user_id", sw.userID, "role", sw.role)
				}
				ctx = context.WithValue(ctx, loggerKey, logger)
				recoveredRequest := r.WithContext(ctx)
				app.serverError(sw, recoveredRequest, fmt.Errorf("panic: %v", recovered))
				app.logRequestLine(recoveredRequest, sw, time.Since(start))
			}
		}()
		next.ServeHTTP(sw, r)
	})
}

func (app *application) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := sanitizeRequestID(r.Header.Get("X-Request-Id"))
		if id == "" {
			var err error
			id, err = newRequestID()
			if err != nil {
				app.serverError(w, r, err)
				return
			}
		}

		w.Header().Set("X-Request-Id", id)
		ctx := context.WithValue(r.Context(), requestIDKey, id)
		ctx = context.WithValue(ctx, loggerKey, app.logger.With("request_id", id))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (app *application) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Authorization")
		authorizationHeaders := r.Header.Values("Authorization")
		if len(authorizationHeaders) != 1 {
			app.invalidToken(w, r)
			return
		}
		parts := strings.Fields(authorizationHeaders[0])
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			app.invalidToken(w, r)
			return
		}

		claims, err := app.auth.VerifyAccessToken(parts[1])
		if err != nil {
			app.invalidToken(w, r)
			return
		}
		if sw, ok := w.(*statusWriter); ok {
			sw.userID = claims.Subject
			sw.role = string(claims.Role)
		}
		ctx := context.WithValue(r.Context(), authenticatedUserKey, claims)
		ctx = context.WithValue(ctx, loggerKey, loggerFrom(r).With(
			"user_id", claims.Subject,
			"role", claims.Role,
		))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (app *application) requireRole(roles ...user.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := authenticatedUserFrom(r)
			if !ok || !slices.Contains(roles, claims.Role) {
				loggerFrom(r).Warn("authorization denied", "role", claims.Role)
				app.forbidden(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (app *application) logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw, ok := w.(*statusWriter)
		if !ok {
			sw = &statusWriter{ResponseWriter: w, status: http.StatusOK}
		}
		next.ServeHTTP(sw, r)
		app.logRequestLine(r, sw, time.Since(start))
	})
}

func (app *application) logRequestLine(r *http.Request, sw *statusWriter, duration time.Duration) {
	if r.URL.Path == "/api/v1/health" {
		return
	}
	logger := loggerFrom(r)
	if sw.userID != "" {
		logger = logger.With("user_id", sw.userID, "role", sw.role)
	}
	logger.Info("request completed",
		"method", r.Method,
		"path", r.URL.Path,
		"status", sw.status,
		"duration_ms", duration.Milliseconds(),
		"bytes", sw.written,
	)
}

func (app *application) secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (app *application) enableCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		if origin != "" && slices.Contains(app.config.origins, origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-Id")

			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-Id")
				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func sanitizeRequestID(id string) string {
	var b strings.Builder
	for i := 0; i < len(id) && b.Len() < 64; i++ {
		c := id[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func newRequestID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("generate request ID: %w", err)
	}
	return hex.EncodeToString(id[:]), nil
}

func parseOrigins(value string) []string {
	var origins []string
	for _, origin := range strings.Split(value, ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}
