package api

import (
	"log"
	"net/http"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
)

// DishReader is the interface for reading dishes.
type DishReader interface {
	All() ([]menu.Dish, error)
	ByID(id string) (menu.Dish, error)
}

// OrderStore is the interface for storing orders.
type OrderStore interface {
	Create(o *order.Order) error
	ByID(id string) (order.Order, error)
}

// application holds shared dependencies.
type application struct {
	logger *log.Logger
	dishes DishReader
	orders OrderStore
}

func New(logger *log.Logger, dishes DishReader, orders OrderStore) *application {
	return &application{
		logger: logger,
		dishes: dishes,
		orders: orders,
	}
}

// Routes exposes the application's HTTP routes.
func (app *application) Routes() http.Handler {
	return app.routes()
}
