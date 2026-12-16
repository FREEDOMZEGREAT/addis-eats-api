package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
)

type application struct {
	logger *log.Logger
	config config
	dishes menu.DishReader
	orders order.Store
}

type config struct {
	origins []string
}

func main() {
	logger := log.New(os.Stdout, "", log.LstdFlags)

	app := &application{
		logger: logger,
		config: config{
			origins: parseOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")),
		},
		dishes: menu.NewMemoryStore(),
		orders: order.NewMemoryStore(),
	}

	srv := &http.Server{
		Addr:         ":8080",
		Handler:      app.routes(),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  time.Minute,
	}

	logger.Printf("starting server on %s", srv.Addr)
	logger.Fatal(srv.ListenAndServe())

}
