package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/auth"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/storage"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
)

func TestVersionedHealthAndMenuRoutes(t *testing.T) {
	app := newTestApplication(t)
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

func TestSwaggerUIAndDocumentAreServed(t *testing.T) {
	handler := newTestApplication(t).routes()
	uiResponse := httptest.NewRecorder()
	handler.ServeHTTP(uiResponse, httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil))
	if uiResponse.Code != http.StatusOK {
		t.Fatalf("GET /swagger/index.html status = %d, want %d", uiResponse.Code, http.StatusOK)
	}

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("GET /swagger/doc.json status = %d, want %d", response.Code, http.StatusOK)
	}
	var document struct {
		Paths map[string]map[string]struct {
			Security   []map[string][]string `json:"security"`
			Consumes   []string              `json:"consumes"`
			Parameters []struct {
				Name string `json:"name"`
				In   string `json:"in"`
			} `json:"parameters"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &document); err != nil {
		t.Fatalf("decode Swagger document: %v", err)
	}
	if len(document.Paths) < 6 {
		t.Fatalf("Swagger document has %d paths, want all documented API paths", len(document.Paths))
	}
	if _, ok := document.Paths["/api/v1/auth/login"]; !ok {
		t.Fatal("Swagger document does not include the login endpoint")
	}
	if _, ok := document.Paths["/api/v1/auth/refresh"]; !ok {
		t.Fatal("Swagger document does not include the refresh endpoint")
	}
	for _, route := range [][2]string{
		{"/api/v1/dishes", "post"},
		{"/api/v1/dishes/{id}", "patch"},
		{"/api/v1/orders", "post"},
		{"/api/v1/orders", "get"},
		{"/api/v1/orders/{id}", "get"},
		{"/api/v1/orders/{id}", "patch"},
	} {
		operation, ok := document.Paths[route[0]][route[1]]
		if !ok || len(operation.Security) != 1 {
			t.Errorf("Swagger %s %s operation is missing bearer authentication", route[1], route[0])
			continue
		}
		if _, ok := operation.Security[0]["BearerAuth"]; !ok {
			t.Errorf("Swagger %s %s operation does not use BearerAuth", route[1], route[0])
		}
	}
	if _, ok := document.Paths["/api/v1/dishes"]["get"]; !ok {
		t.Fatal("Swagger document does not include public dish listing")
	}
	if len(document.Paths["/api/v1/dishes"]["get"].Security) != 0 {
		t.Fatal("public dish listing unexpectedly requires authentication")
	}
	imagePath := document.Paths["/api/v1/dishes/{id}/image"]
	uploadOperation, ok := imagePath["post"]
	if !ok || len(uploadOperation.Security) != 1 {
		t.Fatal("dish image upload is missing bearer authentication in Swagger")
	}
	hasMultipart := false
	for _, contentType := range uploadOperation.Consumes {
		if contentType == "multipart/form-data" {
			hasMultipart = true
		}
	}
	hasImageField := false
	for _, parameter := range uploadOperation.Parameters {
		if parameter.Name == "image" && parameter.In == "formData" {
			hasImageField = true
		}
	}
	if !hasMultipart || !hasImageField {
		t.Fatalf("dish image upload Swagger contract is incomplete: %#v", uploadOperation)
	}
	if _, ok := imagePath["get"]; !ok {
		t.Fatal("dish image serving route is missing from Swagger")
	}
}

func TestCreateOrderValidationAndPhoneNormalisation(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()

	request := httptest.NewRequest(http.MethodPost, "/api/v1/orders",
		strings.NewReader(`{"area":"Ayat","phone":"x","dish_ids":[]}`))
	withTestAuth(t, app, request)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid order status = %d, want %d", response.Code, http.StatusUnprocessableEntity)
	}

	var invalidBody struct {
		Error struct {
			Fields    map[string]string `json:"fields"`
			RequestID string            `json:"request_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &invalidBody); err != nil {
		t.Fatalf("decode validation response: %v", err)
	}
	if len(invalidBody.Error.Fields) != 3 {
		t.Fatalf("validation fields = %#v, want 3 field errors", invalidBody.Error.Fields)
	}
	if invalidBody.Error.RequestID == "" || invalidBody.Error.RequestID != response.Header().Get("X-Request-Id") {
		t.Fatalf("validation request ID = %q, header = %q", invalidBody.Error.RequestID, response.Header().Get("X-Request-Id"))
	}

	request = httptest.NewRequest(http.MethodPost, "/api/v1/orders",
		strings.NewReader(`{"area":"Bole","phone":"+251 911 223344","dish_ids":["d1"]}`))
	withTestAuth(t, app, request)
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
	if created.Data.UserID != "test-customer" {
		t.Errorf("order user ID = %q, want %q", created.Data.UserID, "test-customer")
	}
}

func TestCreateOrderMalformedJSONRemainsBadRequest(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader("{"))
	withTestAuth(t, app, request)
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("malformed JSON status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestUnknownDishReturnsValidationError(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/orders",
		strings.NewReader(`{"area":"Bole","phone":"0911223344","dish_ids":["missing"]}`))
	withTestAuth(t, app, request)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown dish status = %d, want %d", response.Code, http.StatusUnprocessableEntity)
	}
}

func TestIllegalOrderTransitionReturnsConflict(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()
	createRequest := httptest.NewRequest(http.MethodPost, "/api/v1/orders",
		strings.NewReader(`{"area":"Bole","phone":"0911223344","dish_ids":["d1"]}`))
	withTestAuth(t, app, createRequest)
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
	withTestAuth(t, app, patchRequest)
	patchResponse := httptest.NewRecorder()
	handler.ServeHTTP(patchResponse, patchRequest)
	if patchResponse.Code != http.StatusForbidden {
		t.Fatalf("customer setting status directly status = %d, want %d", patchResponse.Code, http.StatusForbidden)
	}
}

func newTestApplication(t *testing.T) *application {
	t.Helper()
	users, err := user.NewMemoryStore([]user.Seed{{
		ID:       "test-customer",
		Phone:    "0911223344",
		Role:     user.RoleCustomer,
		Password: "test-password",
	}, {
		ID:       "test-customer-2",
		Phone:    "0911333444",
		Role:     user.RoleCustomer,
		Password: "test-password-2",
	}, {
		ID:       "test-courier",
		Phone:    "0911444555",
		Role:     user.RoleCourier,
		Password: "test-password-3",
	}, {
		ID:       "seed-restaurant",
		Phone:    "0911555666",
		Role:     user.RoleRestaurant,
		Password: "test-password-4",
	}, {
		ID:       "other-restaurant",
		Phone:    "0911666777",
		Role:     user.RoleRestaurant,
		Password: "test-password-5",
	}})
	if err != nil {
		t.Fatal(err)
	}
	authService, err := auth.NewService(
		[]byte("test-secret-with-at-least-32-bytes"),
		auth.NewMemoryRefreshTokenStore(),
	)
	if err != nil {
		t.Fatal(err)
	}
	files, err := storage.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &application{
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		dishes: menu.NewMemoryStore(),
		orders: order.NewMemoryStore(),
		users:  users,
		auth:   authService,
		files:  files,
		config: config{maxUploadBytes: defaultMaxUploadBytes},
	}
}

func withTestAuth(t *testing.T, app *application, request *http.Request) {
	withUserAuth(t, app, request, "test-customer")
}

func withUserAuth(t *testing.T, app *application, request *http.Request, userID string) {
	t.Helper()
	u, err := app.users.ByID(userID)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := app.auth.NewPair(u)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+pair.AccessToken)
}
