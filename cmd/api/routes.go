package main

import "net/http"

func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/health", app.health)
	mux.HandleFunc("GET /api/v1/menu", app.listDishes)
	mux.HandleFunc("GET /api/v1/menu/{id}", app.showDish)
	mux.HandleFunc("POST /api/v1/orders", app.createOrder)
	mux.HandleFunc("GET /api/v1/orders/{id}", app.showOrder)
	mux.HandleFunc("GET /api/v1/orders", app.listOrders)
	return mux
}
