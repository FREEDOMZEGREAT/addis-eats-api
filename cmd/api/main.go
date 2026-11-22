package main

import (
	"log"
	"net/http"
	"os"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/api"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
)

func main() {
	logger := log.New(os.Stdout, "", log.LstdFlags)
	menuStore := menu.NewMemoryStore()
	orderStore := order.NewMemoryStore()

	app := api.New(logger, menuStore, orderStore)

	logger.Println("Starting Addis Eats API on :8080...")
	if err := http.ListenAndServe(":8080", app.Routes()); err != nil {
		logger.Fatal(err)
	}
}
