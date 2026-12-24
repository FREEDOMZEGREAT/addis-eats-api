package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/delivery"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/validator"
)

type createOrderRequest struct {
	Area    string   `json:"area"`
	Phone   string   `json:"phone"`
	DishIDs []string `json:"dish_ids"`
}

func (in *createOrderRequest) Normalise() {
	in.Area = strings.TrimSpace(in.Area)
	in.Phone = user.NormalizePhone(in.Phone)
}

func (in createOrderRequest) Validate(v *validator.Validator) {
	v.Check(in.Phone != "", "phone", "must be provided")
	v.Check(validator.Matches(in.Phone, validator.PhoneRx), "phone", "must be a valid TeleBirr number")
	v.Check(in.Area != "", "area", "must be provided")
	v.Check(validator.In(in.Area, delivery.ServedAreas()...), "area", "must be a served delivery area")
	v.Check(len(in.DishIDs) > 0, "dish_ids", "must not be empty")
	v.Check(len(in.DishIDs) <= 50, "dish_ids", "must not contain more than 50 items")
	v.Check(validator.Unique(in.DishIDs), "dish_ids", "must not contain duplicates")
}

type patchOrderRequest struct {
	Status *order.Status `json:"status"`
}

// patchOrder godoc
// @Summary Update an order status
// @Description Customers may cancel their own placed orders; restaurants may accept or reject orders containing their dishes; assigned couriers update delivery status.
// @Tags orders
// @Accept json
// @Produce json
// @Param id path string true "Order ID"
// @Param status body PatchOrderRequestSchema true "New order status"
// @Success 200 {object} OrderResponse
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 403 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 409 {object} ErrorResponse
// @Failure 422 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Security BearerAuth
// @Router /api/v1/orders/{id} [patch]
func (app *application) patchOrder(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, r, "order not found")
		return
	}
	claims, ok := authenticatedUserFrom(r)
	if !ok {
		app.invalidToken(w, r)
		return
	}
	existing, err := app.orders.ByID(id)
	if err != nil {
		if errors.Is(err, order.ErrNotFound) {
			app.notFound(w, r, "order not found")
			return
		}
		app.handleError(w, r, err)
		return
	}
	if !canViewOrder(claims, existing) || !canModifyOrder(claims, existing) {
		app.notFound(w, r, "order not found")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)
	var input patchOrderRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		app.badRequest(w, r, "malformed JSON payload")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		app.badRequest(w, r, "malformed JSON payload")
		return
	}
	v := validator.New()
	v.Check(input.Status != nil, "status", "must be provided")
	if !v.Valid() {
		app.handleError(w, r, &validator.Error{Fields: v.Errors})
		return
	}
	if !canSetOrderStatus(claims, existing, *input.Status) {
		app.forbidden(w, r)
		return
	}

	updatedOrder, err := app.orders.UpdateStatus(id, *input.Status)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	app.publishOrderStatus(r, updatedOrder)

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, envelope{"data": updatedOrder})
}
