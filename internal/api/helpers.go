package api

import (
	"encoding/json"
	"net/http"
)

// envelope is the single response shape for every endpoint.
// It's a named type for map[string]any so it appears in handler signatures.
type envelope map[string]any

// writeJSON writes any JSON response with the given status.
func writeJSON(w http.ResponseWriter, status int, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		http.Error(w, "encoding failure", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(b)
}

// writeError writes the standard error envelope.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, envelope{
		"error": envelope{"message": msg},
	})
}

// notFound is the 404 helper — a correct answer, not a logged error.
func (app *application) notFound(w http.ResponseWriter, msg string) {
	writeError(w, http.StatusNotFound, msg)
}

// serverError logs the full error and returns a generic 500.
// This is the ONLY function in the codebase that logs a 500.
func (app *application) serverError(w http.ResponseWriter, err error) {
	app.logger.Printf("ERROR: %v", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

// badRequest is for unparseable requests.
func (app *application) badRequest(w http.ResponseWriter, msg string) {
	writeError(w, http.StatusBadRequest, msg)
}
