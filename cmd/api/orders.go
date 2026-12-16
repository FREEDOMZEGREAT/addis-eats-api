package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
)

type patchOrderRequest struct {
	Status *order.Status `json:"status"`
}

func (app *application) patchOrder(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, "order not found")
		return
	}

	var input patchOrderRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		app.badRequest(w, "malformed JSON payload")
		return
	}
	if input.Status == nil {
		app.badRequest(w, "status field is required for patch")
		return
	}

	updatedOrder, err := app.orders.UpdateStatus(id, *input.Status)
	switch {
	case errors.Is(err, order.ErrNotFound):
		app.notFound(w, "order not found")
	case errors.Is(err, order.ErrIllegalTransition):
		app.conflict(w, err.Error())
	case err != nil:
		app.serverError(w, err)
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, envelope{"data": updatedOrder})
	}
}
