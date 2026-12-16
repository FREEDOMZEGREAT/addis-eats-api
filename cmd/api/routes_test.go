package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
)

func TestVersionedHealthAndMenuRoutes(t *testing.T) {
	app := newTestApplication()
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

func TestCreateOrderValidationAndPhoneNormalisation(t *testing.T) {
	handler := newTestApplication().routes()

	request := httptest.NewRequest(http.MethodPost, "/api/v1/orders",
		strings.NewReader(`{"area":"Ayat","phone":"x","dish_ids":[]}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid order status = %d, want %d", response.Code, http.StatusUnprocessableEntity)
	}

	var invalidBody struct {
		Error struct {
			Fields map[string]string `json:"fields"`
		} `json:"error"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &invalidBody); err != nil {
		t.Fatalf("decode validation response: %v", err)
	}
	if len(invalidBody.Error.Fields) != 3 {
		t.Fatalf("validation fields = %#v, want 3 field errors", invalidBody.Error.Fields)
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v1/orders",
		strings.NewReader(`{"area":"Bole","phone":"+251 911 223344","dish_ids":["d1"]}`))
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("valid order status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body.String())
	}

	var created struct {
		Data order.Order `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created order: %v", err)
	}
	if created.Data.Phone != "0911223344" {
		t.Errorf("normalised phone = %q, want %q", created.Data.Phone, "0911223344")
	}
}

func TestCreateOrderMalformedJSONRemainsBadRequest(t *testing.T) {
	handler := newTestApplication().routes()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader("{")))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestUnknownDishReturnsValidationError(t *testing.T) {
	handler := newTestApplication().routes()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/orders",
		strings.NewReader(`{"area":"Bole","phone":"0911223344","dish_ids":["missing"]}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown dish status = %d, want %d", response.Code, http.StatusUnprocessableEntity)
	}
}

func TestIllegalOrderTransitionReturnsConflict(t *testing.T) {
	handler := newTestApplication().routes()
	createRequest := httptest.NewRequest(http.MethodPost, "/api/v1/orders",
		strings.NewReader(`{"area":"Bole","phone":"0911223344","dish_ids":["d1"]}`))
	createResponse := httptest.NewRecorder()
	handler.ServeHTTP(createResponse, createRequest)

	var created struct {
		Data order.Order `json:"data"`
	}
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created order: %v", err)
	}

	patchRequest := httptest.NewRequest(http.MethodPatch, "/api/v1/orders/"+created.Data.ID,
		strings.NewReader(`{"status":"cooking"}`))
	patchResponse := httptest.NewRecorder()
	handler.ServeHTTP(patchResponse, patchRequest)
	if patchResponse.Code != http.StatusConflict {
		t.Fatalf("illegal transition status = %d, want %d", patchResponse.Code, http.StatusConflict)
	}
}

func newTestApplication() *application {
	return &application{
		logger: log.New(io.Discard, "", 0),
		dishes: menu.NewMemoryStore(),
		orders: order.NewMemoryStore(),
	}
}
