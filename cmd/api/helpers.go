package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"runtime/debug"
	"slices"
	"strconv"
	"unicode"
)

var errInvalidID = errors.New("invalid id format")

type envelope map[string]any

func writeJSON(w http.ResponseWriter, status int, data any) {
	js, err := json.Marshal(data)
	if err != nil {
		http.Error(w, "failed to encode json", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(js)
}

func writeError(w http.ResponseWriter, status int, message, requestID string) {
	writeJSON(w, status, envelope{"error": map[string]string{
		"message":    message,
		"request_id": requestID,
	}})
}
func (app *application) serverError(w http.ResponseWriter, r *http.Request, err error) {
	loggerFrom(r).Error("server error",
		"err", err,
		"method", r.Method,
		"path", r.URL.Path,
		"trace", string(debug.Stack()),
	)
	writeError(w, http.StatusInternalServerError, "internal server error", requestIDFrom(r))
}
func (app *application) notFound(w http.ResponseWriter, r *http.Request, msg string) {
	writeError(w, http.StatusNotFound, msg, requestIDFrom(r))
}
func (app *application) badRequest(w http.ResponseWriter, r *http.Request, msg string) {
	writeError(w, http.StatusBadRequest, msg, requestIDFrom(r))
}

func (app *application) conflict(w http.ResponseWriter, r *http.Request, msg string) {
	writeError(w, http.StatusConflict, msg, requestIDFrom(r))
}

func (app *application) invalidCredentials(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeError(w, http.StatusUnauthorized, "invalid credentials", requestIDFrom(r))
}

func (app *application) invalidToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, http.StatusUnauthorized, "invalid or missing bearer token", requestIDFrom(r))
}

func (app *application) forbidden(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusForbidden, "forbidden", requestIDFrom(r))
}

func readID(r *http.Request) (string, error) {
	id := r.PathValue("id")
	if id == "" || len(id) > 64 {
		return "", errInvalidID
	}
	for _, r := range id {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return "", errInvalidID
		}
	}
	return id, nil
}
func readString(qs url.Values, key, defaultValue string) string {
	if v := qs.Get(key); v != "" {
		return v
	}
	return defaultValue
}

func readInt(qs url.Values, key string, defaultValue int) (int, bool) {
	v := qs.Get(key)
	if v == "" {
		return defaultValue, true
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return 0, false
	}
	return i, true
}
func readBool(qs url.Values, key string, defaultValue bool) (bool, bool) {
	v := qs.Get(key)
	if v == "" {
		return defaultValue, true
	}
	b, err := strconv.ParseBool(v)
	return b, err == nil
}
func readSort(qs url.Values, allowed []string, defaultValue string) (string, bool) {
	v := readString(qs, "sort", defaultValue)
	return v, slices.Contains(allowed, v)
}
