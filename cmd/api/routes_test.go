package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
)

func TestVersionedHealthAndMenuRoutes(t *testing.T) {
	app := &application{
		logger: log.New(io.Discard, "", 0),
		dishes: menu.NewMemoryStore(),
		orders: order.NewMemoryStore(),
	}
	handler := app.routes()

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if health.Code != http.StatusOK || health.Body.String() != "ok" {
		t.Fatalf("health response = (%d, %q), want (%d, %q)", health.Code, health.Body.String(), http.StatusOK, "ok")
	}

	menuResponse := httptest.NewRecorder()
	handler.ServeHTTP(menuResponse, httptest.NewRequest(http.MethodGet, "/api/v1/menu", nil))
	if menuResponse.Code != http.StatusOK {
		t.Fatalf("menu status = %d, want %d", menuResponse.Code, http.StatusOK)
	}

	var body struct {
		Data []menu.Dish `json:"data"`
	}
	if err := json.Unmarshal(menuResponse.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode menu response: %v", err)
	}
	if len(body.Data) == 0 {
		t.Fatal("menu response contains no dishes")
	}
}
