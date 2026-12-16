package main

import "net/http"

func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/health", app.health)
	mux.HandleFunc("GET /api/v1/dishes", app.listDishes)
	mux.HandleFunc("GET /api/v1/dishes/{id}", app.showDish)
	mux.HandleFunc("GET /api/v1/menu", app.listDishes)
	mux.HandleFunc("GET /api/v1/menu/{id}", app.showDish)

	mux.HandleFunc("POST /api/v1/orders", app.createOrder)
	mux.HandleFunc("GET /api/v1/orders", app.listOrders)
	mux.HandleFunc("GET /api/v1/orders/{id}", app.showOrder)
	mux.HandleFunc("PATCH /api/v1/orders/{id}", app.patchOrder)
	mux.HandleFunc("/", app.notFoundRoute)
	return mux
}
func (app *application) notFoundRoute(w http.ResponseWriter, r *http.Request) {
	app.notFound(w, "the requested resource was not found")
}
