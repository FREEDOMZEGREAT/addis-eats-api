package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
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

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, envelope{"error": map[string]string{"message": message}})
}
func (app *application) serverError(w http.ResponseWriter, err error) {
	app.logger.Println("SERVER ERROR:", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}
func (app *application) notFound(w http.ResponseWriter, msg string) {
	writeError(w, http.StatusNotFound, msg)
}
func (app *application) badRequest(w http.ResponseWriter, msg string) {
	writeError(w, http.StatusBadRequest, msg)
}

func (app *application) conflict(w http.ResponseWriter, msg string) {
	writeError(w, http.StatusConflict, msg)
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
