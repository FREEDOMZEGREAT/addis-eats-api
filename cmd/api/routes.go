package main

import (
	"net/http"

	_ "github.com/FREEDOMZEGREAT/addis-eats-api/docs"
	httpSwagger "github.com/swaggo/http-swagger"
)

func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/health", app.health)
	mux.HandleFunc("GET /api/v1/dishes", app.listDishes)
	mux.HandleFunc("GET /api/v1/dishes/{id}", app.showDish)
	mux.HandleFunc("GET /api/v1/menu", app.listDishes)
	mux.HandleFunc("GET /api/v1/menu/{id}", app.showDish)

	mux.HandleFunc("POST /api/v1/auth/login", app.login)
	mux.HandleFunc("POST /api/v1/auth/refresh", app.refresh)
	mux.Handle("POST /api/v1/orders", app.requireAuth(http.HandlerFunc(app.createOrder)))
	mux.HandleFunc("GET /api/v1/orders", app.listOrders)
	mux.HandleFunc("GET /api/v1/orders/{id}", app.showOrder)
	mux.Handle("PATCH /api/v1/orders/{id}", app.requireAuth(http.HandlerFunc(app.patchOrder)))
	mux.HandleFunc("/", app.notFoundRoute)

	mux.Handle("GET /swagger/", httpSwagger.WrapHandler)

	// Execution order: recovery, request ID, logging, security headers, CORS, router.
	return chain(mux,
		app.recoverPanic,
		app.requestID,
		app.logRequest,
		app.secureHeaders,
		app.enableCORS,
	)
}

type middleware func(http.Handler) http.Handler

func chain(h http.Handler, middleware ...middleware) http.Handler {
	for i := len(middleware) - 1; i >= 0; i-- {
		h = middleware[i](h)
	}
	return h
}

func (app *application) notFoundRoute(w http.ResponseWriter, r *http.Request) {
	app.notFound(w, r, "the requested resource was not found")
}
