package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/validator"
)

// health godoc
// @Summary Health check
// @Description Returns plain-text "ok" when the API is available.
// @Tags health
// @Produce plain
// @Success 200 {string} string "ok"
// @Router /api/v1/health [get]
func (app *application) health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

// createOrder godoc
// @Summary Create an order
// @Description Places an order using menu dish IDs. Phone numbers are normalized before validation.
// @Description Available to customers only.
// @Tags orders
// @Accept json
// @Produce json
// @Param order body createOrderRequest true "Order details"
// @Success 201 {object} OrderResponse
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 403 {object} ErrorResponse
// @Failure 422 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Security BearerAuth
// @Router /api/v1/orders [post]
func (app *application) createOrder(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)
	var input createOrderRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		app.badRequest(w, r, "malformed JSON body")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		app.badRequest(w, r, "malformed JSON body")
		return
	}
	claims, ok := authenticatedUserFrom(r)
	if !ok {
		app.invalidToken(w, r)
		return
	}

	input.Normalise()
	v := validator.New()
	input.Validate(v)
	if !v.Valid() {
		app.handleError(w, r, &validator.Error{Fields: v.Errors})
		return
	}

	items := make([]menu.Dish, 0, len(input.DishIDs))
	for _, id := range input.DishIDs {
		dish, err := app.dishes.ByID(id)
		if err != nil {
			if errors.Is(err, menu.ErrNotFound) {
				app.handleError(w, r, &validator.Error{Fields: map[string]string{
					"dish_ids": "contains unknown dish ID " + id,
				}})
				return
			}
			app.handleError(w, r, err)
			return
		}
		items = append(items, dish)
	}
	o, err := order.New(input.Area, input.Phone, items)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	o.UserID = claims.Subject
	if _, err := o.ComputeTotal(); err != nil {
		app.handleError(w, r, err)
		return
	}
	if err := app.orders.Create(&o); err != nil {
		app.handleError(w, r, err)
		return
	}

	// Set Location header prior to writing status code
	w.Header().Set("Location", "/api/v1/orders/"+o.ID)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, envelope{"data": o})
	app.notifyOrderConfirmation(o)
}

// showOrder godoc
// @Summary Get an order
// @Description Customers can access their own orders, couriers their assigned orders, and restaurants orders containing their dishes.
// @Tags orders
// @Produce json
// @Param id path string true "Order ID"
// @Success 200 {object} OrderResponse
// @Failure 401 {object} ErrorResponse
// @Failure 403 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Security BearerAuth
// @Router /api/v1/orders/{id} [get]
func (app *application) showOrder(w http.ResponseWriter, r *http.Request) {
	claims, ok := authenticatedUserFrom(r)
	if !ok {
		app.invalidToken(w, r)
		return
	}
	id, err := readID(r)
	if err != nil {
		app.notFound(w, r, "order not found")
		return
	}
	o, err := app.orders.ByID(id)
	if err != nil {
		if errors.Is(err, order.ErrNotFound) {
			app.notFound(w, r, "order not found")
			return
		}
		app.handleError(w, r, err)
		return
	}
	if !canViewOrder(claims, o) {
		app.notFound(w, r, "order not found")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, envelope{"data": o})
}

// listOrders godoc
// @Summary List orders
// @Description Returns orders scoped to the authenticated user's role and identity.
// @Description Customers see own orders, couriers see assigned orders, and restaurants see orders containing their dishes.
// @Tags orders
// @Produce json
// @Success 200 {object} OrderListResponse
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 403 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Security BearerAuth
// @Router /api/v1/orders [get]
func (app *application) listOrders(w http.ResponseWriter, r *http.Request) {
	claims, ok := authenticatedUserFrom(r)
	if !ok {
		app.invalidToken(w, r)
		return
	}
	query := r.URL.Query()
	page, valid := readInt(query, "page", 1)
	if !valid || page < 1 {
		app.badRequest(w, r, "page must be a positive integer")
		return
	}
	limit, valid := readInt(query, "page_size", 20)
	if !valid || limit < 1 {
		app.badRequest(w, r, "page_size must be a positive integer")
		return
	}
	limit = min(limit, 100)
	filter := order.Filter{Status: query.Get("status")}
	switch claims.Role {
	case user.RoleCustomer:
		filter.UserID = claims.Subject
	case user.RoleCourier:
		filter.CourierID = claims.Subject
	case user.RoleRestaurant:
		filter.RestaurantID = claims.Subject
	default:
		app.forbidden(w, r)
		return
	}
	if filter.Status != "" {
		if _, err := order.ParseStatus(filter.Status); err != nil {
			app.badRequest(w, r, "status is invalid")
			return
		}
	}
	orders, total, err := app.orders.Page(filter, page, limit)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, envelope{
		"data": orders,
		"meta": map[string]int{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": max(1, (total+limit-1)/limit),
		},
	})
}
