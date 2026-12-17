package main

import (
	"errors"
	"net/http"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/delivery"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/validator"
)

// failedValidation formats field-level validation failures into a 422 JSON envelope [3].
func (app *application) failedValidation(w http.ResponseWriter, r *http.Request, fields map[string]string) {
	writeJSON(w, http.StatusUnprocessableEntity, envelope{
		"error": map[string]any{
			"message":    "the request was not valid",
			"fields":     fields,
			"request_id": requestIDFrom(r),
		},
	})
}

// handleError acts as the single exit door for handler errors.
// It maps internal domain errors to appropriate HTTP status codes [10, 11].
func (app *application) handleError(w http.ResponseWriter, r *http.Request, err error) {
	var vErr *validator.Error
	switch {
	case errors.As(err, &vErr):
		// 422 Unprocessable Entity for validation failures [10]
		app.failedValidation(w, r, vErr.Fields)
	case errors.Is(err, menu.ErrNotFound), errors.Is(err, order.ErrNotFound):
		// 404 Not Found for missing resources [10]
		app.notFound(w, r, "resource not found")
	case errors.Is(err, order.ErrIllegalTransition):
		// 409 Conflict for invalid state machine steps [10]
		app.conflict(w, r, "that transition is not allowed")
	case errors.Is(err, order.ErrEmptyOrder):
		app.failedValidation(w, r, map[string]string{"dish_ids": "must not be empty"})
	case errors.Is(err, delivery.ErrUnservedArea):
		app.failedValidation(w, r, map[string]string{"area": "must be a served delivery area"})
	default:
		// 500 Internal Server Error for unmapped server bugs (logged in full) [10, 22]
		app.serverError(w, r, err)
	}
}
