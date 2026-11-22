package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/delivery"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
)

// createOrderRequest is the wire shape — NOT the domain type.
// It only carries what the client is allowed to send.
type createOrderRequest struct {
	Area    string   `json:"area"`
	Phone   string   `json:"phone"`
	DishIDs []string `json:"dish_ids"`
}

func (app *application) createOrder(w http.ResponseWriter, r *http.Request) {
	// 1. Cap the request body — no 10 MB bombs.
	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)

	// 2. Decode the request body into the wire type.
	var in createOrderRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		app.badRequest(w, "malformed JSON body")
		return
	}

	// 3. Minimal check: can't price nothing.
	if len(in.DishIDs) == 0 {
		app.badRequest(w, "dish_ids must not be empty")
		return
	}

	// 4. Resolve dish IDs into actual dishes — prices come from the STORE.
	items := make([]menu.Dish, 0, len(in.DishIDs))
	for _, id := range in.DishIDs {
		d, err := app.dishes.ByID(id)
		if errors.Is(err, menu.ErrNotFound) {
			app.badRequest(w, "unknown dish: "+id)
			return
		} else if err != nil {
			app.serverError(w, err)
			return
		}
		items = append(items, d)
	}

	// 5. Build the domain order via the constructor.
	o := order.New("", in.Area, in.Phone, items)

	// 6. Compute the total using domain rules.
	total, err := o.CalculateTotalSantim()
	if err != nil {
		if errors.Is(err, delivery.ErrUnservedArea) {
			app.badRequest(w, "delivery area not served")
			return
		}
		if errors.Is(err, order.ErrEmptyOrder) {
			app.badRequest(w, "order has no items")
			return
		}
		app.serverError(w, err)
		return
	}
	o.TotalSantim = total

	// 7. Persist — the store assigns the ID.
	if err := app.orders.Create(&o); err != nil {
		app.serverError(w, err)
		return
	}

	// 8. Respond 201 + Location + the created object.
	w.Header().Set("Location", "/orders/"+o.ID)
	writeJSON(w, http.StatusCreated, envelope{"data": o})
}
