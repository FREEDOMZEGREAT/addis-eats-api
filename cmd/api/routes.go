package main

import (
	"net/http"

	_ "github.com/FREEDOMZEGREAT/addis-eats-api/docs"
	httpSwagger "github.com/swaggo/http-swagger"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
)

func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/health", app.health)
	mux.HandleFunc("GET /api/v1/dishes", app.listDishes)
	mux.HandleFunc("GET /api/v1/dishes/{id}", app.showDish)
	mux.HandleFunc("GET /api/v1/menu", app.listDishes)
	mux.HandleFunc("GET /api/v1/menu/{id}", app.showDish)

	mux.Handle("POST /api/v1/dishes", app.withRole(http.HandlerFunc(app.createDish), user.RoleRestaurant))
	mux.Handle("PATCH /api/v1/dishes/{id}", app.withRole(http.HandlerFunc(app.updateDish), user.RoleRestaurant))
	mux.HandleFunc("POST /api/v1/auth/login", app.login)
	mux.HandleFunc("POST /api/v1/auth/refresh", app.refresh)
	mux.Handle("POST /api/v1/stream/ticket", app.withAuth(http.HandlerFunc(app.issueStreamTicket)))
	mux.Handle("GET /api/v1/metrics", app.withAuth(http.HandlerFunc(app.streamMetrics)))
	mux.HandleFunc("GET /api/v1/orders/{id}/stream", app.orderStatusStream)
	mux.Handle("POST /api/v1/orders", app.withRole(http.HandlerFunc(app.createOrder), user.RoleCustomer))
	mux.Handle("GET /api/v1/orders", app.withAuth(http.HandlerFunc(app.listOrders)))
	mux.Handle("GET /api/v1/orders/{id}", app.withAuth(http.HandlerFunc(app.showOrder)))
	mux.Handle("PATCH /api/v1/orders/{id}", app.withRole(
		http.HandlerFunc(app.patchOrder),
		user.RoleCustomer, user.RoleCourier, user.RoleRestaurant,
	))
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

func (app *application) withAuth(handler http.Handler) http.Handler {
	return app.requireAuth(handler)
}

func (app *application) withRole(handler http.Handler, roles ...user.Role) http.Handler {
	return app.requireAuth(app.requireRole(roles...)(handler))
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
