package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/delivery"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
)

type createOrderRequest struct {
	Area    string   `json:"area"`
	Phone   string   `json:"phone"`
	DishIDs []string `json:"dish_ids"`
}

func (app *application) health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
func (app *application) createOrder(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)
	var input createOrderRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		app.badRequest(w, "malformed JSON body")
		return
	}
	if len(input.DishIDs) == 0 {
		app.badRequest(w, "dish_ids must not be empty")
		return
	}
	items := make([]menu.Dish, 0, len(input.DishIDs))
	for _, id := range input.DishIDs {
		dish, err := app.dishes.ByID(id)
		if errors.Is(err, menu.ErrNotFound) {
			app.badRequest(w, "unknown dish: "+id)
			return
		}
		if err != nil {
			app.serverError(w, err)
			return
		}
		items = append(items, dish)
	}
	o := order.New(input.Area, input.Phone, items)
	_, err := o.ComputeTotal()
	if err != nil {
		if errors.Is(err, delivery.ErrUnservedArea) {
			app.badRequest(w, "delivery area not served")
			return
		}
		app.badRequest(w, err.Error())
		return
	}
	if err := app.orders.Create(&o); err != nil {
		app.serverError(w, err)
		return
	}

	// Set Location header prior to writing status code
	w.Header().Set("Location", "/orders/"+o.ID)
	writeJSON(w, http.StatusCreated, envelope{"data": o})
}

func (app *application) showOrder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	o, err := app.orders.ByID(id)
	switch {
	case errors.Is(err, order.ErrNotFound):
		app.notFound(w, "order not found")
	case err != nil:
		app.serverError(w, err)
	default:
		writeJSON(w, http.StatusOK, envelope{"data": o})
	}
}

func (app *application) listOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := app.orders.All()
	if err != nil {
		app.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{"data": orders})
}
