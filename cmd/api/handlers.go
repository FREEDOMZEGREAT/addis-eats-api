package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/validator"
)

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
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		app.badRequest(w, "malformed JSON body")
		return
	}

	input.Normalise()
	v := validator.New()
	input.Validate(v)
	if !v.Valid() {
		app.handleError(w, &validator.Error{Fields: v.Errors})
		return
	}

	items := make([]menu.Dish, 0, len(input.DishIDs))
	for _, id := range input.DishIDs {
		dish, err := app.dishes.ByID(id)
		if err != nil {
			if errors.Is(err, menu.ErrNotFound) {
				app.handleError(w, &validator.Error{Fields: map[string]string{
					"dish_ids": "contains unknown dish ID " + id,
				}})
				return
			}
			app.handleError(w, err)
			return
		}
		items = append(items, dish)
	}
	o, err := order.New(input.Area, input.Phone, items)
	if err != nil {
		app.handleError(w, err)
		return
	}
	if _, err := o.ComputeTotal(); err != nil {
		app.handleError(w, err)
		return
	}
	if err := app.orders.Create(&o); err != nil {
		app.handleError(w, err)
		return
	}

	// Set Location header prior to writing status code
	w.Header().Set("Location", "/api/v1/orders/"+o.ID)
	writeJSON(w, http.StatusCreated, envelope{"data": o})
}

func (app *application) showOrder(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, "order not found")
		return
	}
	o, err := app.orders.ByID(id)
	if err != nil {
		app.handleError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, envelope{"data": o})
}

func (app *application) listOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := app.orders.All()
	if err != nil {
		app.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{"data": orders})
}
