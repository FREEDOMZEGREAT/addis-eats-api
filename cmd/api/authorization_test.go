package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
)

func TestRoleProtectedRoutesAndPublicMenu(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()

	menuResponse := httptest.NewRecorder()
	handler.ServeHTTP(menuResponse, httptest.NewRequest(http.MethodGet, "/api/v1/dishes", nil))
	if menuResponse.Code != http.StatusOK {
		t.Fatalf("public dishes status = %d, want %d", menuResponse.Code, http.StatusOK)
	}

	for _, identity := range []struct {
		id         string
		wantStatus int
	}{
		{id: "test-customer", wantStatus: http.StatusForbidden},
		{id: "test-courier", wantStatus: http.StatusForbidden},
		{id: "seed-restaurant", wantStatus: http.StatusCreated},
	} {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/dishes",
			strings.NewReader(`{"name":"Test Dish","price_santim":1200,"is_fasting":true}`))
		withUserAuth(t, app, request, identity.id)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != identity.wantStatus {
			t.Errorf("POST /dishes as %s status = %d, want %d: %s",
				identity.id, response.Code, identity.wantStatus, response.Body.String())
		}
	}

	for _, identity := range []struct {
		id         string
		wantStatus int
	}{
		{id: "test-courier", wantStatus: http.StatusForbidden},
		{id: "seed-restaurant", wantStatus: http.StatusForbidden},
		{id: "test-customer", wantStatus: http.StatusCreated},
	} {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/orders",
			strings.NewReader(`{"area":"Bole","phone":"0911223344","dish_ids":["d1"]}`))
		withUserAuth(t, app, request, identity.id)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != identity.wantStatus {
			t.Errorf("POST /orders as %s status = %d, want %d: %s",
				identity.id, response.Code, identity.wantStatus, response.Body.String())
		}
	}
}

func TestRequireRoleFailsClosedWithoutAuthenticatedClaims(t *testing.T) {
	app := newTestApplication(t)
	called := false
	handler := app.requireRole(user.RoleRestaurant)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		called = true
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/dishes", nil))
	if called || response.Code != http.StatusForbidden {
		t.Fatalf("missing claims: handler called=%t, status=%d; want false, 403", called, response.Code)
	}
}

func TestDishUpdateRequiresRestaurantOwnership(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()
	for _, test := range []struct {
		userID     string
		wantStatus int
	}{
		{userID: "test-customer", wantStatus: http.StatusForbidden},
		{userID: "other-restaurant", wantStatus: http.StatusNotFound},
		{userID: "seed-restaurant", wantStatus: http.StatusOK},
	} {
		request := httptest.NewRequest(http.MethodPatch, "/api/v1/dishes/d1",
			strings.NewReader(`{"name":"Updated Dish","price_santim":1500,"is_fasting":false}`))
		withUserAuth(t, app, request, test.userID)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != test.wantStatus {
			t.Errorf("PATCH /dishes/d1 as %s status = %d, want %d: %s",
				test.userID, response.Code, test.wantStatus, response.Body.String())
		}
	}

	var bodies [2]string
	for i, id := range []string{"d1", "missing-dish"} {
		request := httptest.NewRequest(http.MethodPatch, "/api/v1/dishes/"+id,
			strings.NewReader(`{"name":"Updated Dish","price_santim":1500,"is_fasting":false}`))
		request.Header.Set("X-Request-Id", "same-dish-request")
		withUserAuth(t, app, request, "other-restaurant")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusNotFound {
			t.Fatalf("PATCH /dishes/%s as other restaurant status = %d, want 404", id, response.Code)
		}
		bodies[i] = response.Body.String()
	}
	if bodies[0] != bodies[1] {
		t.Errorf("foreign dish refusal differs from missing dish:\n%s\n%s", bodies[0], bodies[1])
	}
}

func TestOrdersAreScopedAndObjectRefusalsMatchNotFound(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()
	customerOneOrder := createStoredTestOrder(t, app, "test-customer", "", order.Placed, "d1")
	customerTwoOrder := createStoredTestOrder(t, app, "test-customer-2", "test-courier", order.Cooking, "d2")
	otherRestaurantDish := menu.Dish{
		OwnerID:     "other-restaurant",
		Name:        "Other Restaurant Dish",
		PriceSantim: 500,
	}
	if err := app.dishes.Create(&otherRestaurantDish); err != nil {
		t.Fatal(err)
	}
	otherRestaurantOrder := createStoredTestOrder(t, app, "test-customer-2", "", order.Placed, otherRestaurantDish.ID)

	for _, test := range []struct {
		userID string
		total  int
	}{
		{userID: "test-customer", total: 1},
		{userID: "test-courier", total: 1},
		{userID: "seed-restaurant", total: 2},
		{userID: "other-restaurant", total: 1},
	} {
		path := "/api/v1/orders"
		if test.userID == "test-customer" {
			path += "?user_id=test-customer-2"
		}
		request := httptest.NewRequest(http.MethodGet, path, nil)
		withUserAuth(t, app, request, test.userID)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("GET /orders as %s status = %d: %s", test.userID, response.Code, response.Body.String())
		}
		var body struct {
			Data []order.Order `json:"data"`
			Meta struct {
				Total int `json:"total"`
			} `json:"meta"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Meta.Total != test.total || len(body.Data) != test.total {
			t.Errorf("GET /orders as %s returned %d rows, total %d; want %d",
				test.userID, len(body.Data), body.Meta.Total, test.total)
		}
		for _, current := range body.Data {
			switch test.userID {
			case "test-customer":
				if current.UserID != test.userID {
					t.Errorf("customer received another user's order %s", current.ID)
				}
			case "test-courier":
				if current.CourierID != test.userID {
					t.Errorf("courier received an unassigned order %s", current.ID)
				}
			case "seed-restaurant", "other-restaurant":
				allowedOrder := current.ID == otherRestaurantOrder.ID
				if test.userID == "seed-restaurant" {
					allowedOrder = current.ID == customerOneOrder.ID || current.ID == customerTwoOrder.ID
				}
				if !allowedOrder {
					t.Errorf("restaurant %s received an unrelated order %s", test.userID, current.ID)
				}
			}
		}
	}

	compareObjectNotFound := func(path string) {
		t.Helper()
		var bodies [2]string
		for i, resourcePath := range []string{path, "/api/v1/orders/missing-order"} {
			request := httptest.NewRequest(http.MethodGet, resourcePath, nil)
			request.Header.Set("X-Request-Id", "same-test-request")
			withUserAuth(t, app, request, "test-customer-2")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusNotFound {
				t.Fatalf("GET %s as test-customer-2 status = %d, want 404", resourcePath, response.Code)
			}
			bodies[i] = response.Body.String()
		}
		if bodies[0] != bodies[1] {
			t.Errorf("cross-owner refusal differs from missing object:\n%s\n%s", bodies[0], bodies[1])
		}
	}
	compareObjectNotFound("/api/v1/orders/" + customerOneOrder.ID)
	compareObjectNotFound("/api/v1/orders/missing-order")

	for _, test := range []struct {
		userID string
		id     string
	}{
		{userID: "test-customer", id: customerTwoOrder.ID},
		{userID: "test-courier", id: customerOneOrder.ID},
		{userID: "seed-restaurant", id: otherRestaurantOrder.ID},
	} {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/orders/"+test.id, nil)
		withUserAuth(t, app, request, test.userID)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusNotFound {
			t.Errorf("GET order %s as %s status = %d, want 404", test.id, test.userID, response.Code)
		}
	}
}

func TestOrderStatusUpdatesEnforceRoleOwnershipAndPendingCancellation(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()
	customerOrder := createStoredTestOrder(t, app, "test-customer", "", order.Placed, "d1")
	restaurantOrder := createStoredTestOrder(t, app, "test-customer-2", "", order.Placed, "d1")
	restaurantRejectOrder := createStoredTestOrder(t, app, "test-customer-2", "", order.Placed, "d2")
	courierOrder := createStoredTestOrder(t, app, "test-customer-2", "test-courier", order.Cooking, "d1")

	for _, test := range []struct {
		userID     string
		orderID    string
		status     string
		wantStatus int
	}{
		{userID: "test-customer", orderID: customerOrder.ID, status: "cancelled", wantStatus: http.StatusOK},
		{userID: "seed-restaurant", orderID: restaurantOrder.ID, status: "accepted", wantStatus: http.StatusOK},
		{userID: "test-courier", orderID: courierOrder.ID, status: "on_the_way", wantStatus: http.StatusOK},
		{userID: "seed-restaurant", orderID: restaurantRejectOrder.ID, status: "rejected", wantStatus: http.StatusOK},
		{userID: "test-customer", orderID: restaurantOrder.ID, status: "cancelled", wantStatus: http.StatusNotFound},
		{userID: "test-courier", orderID: customerOrder.ID, status: "delivered", wantStatus: http.StatusNotFound},
		{userID: "test-customer-2", orderID: restaurantOrder.ID, status: "accepted", wantStatus: http.StatusForbidden},
	} {
		request := httptest.NewRequest(http.MethodPatch, "/api/v1/orders/"+test.orderID,
			strings.NewReader(`{"status":"`+test.status+`"}`))
		withUserAuth(t, app, request, test.userID)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != test.wantStatus {
			t.Errorf("PATCH order %s as %s to %s status = %d, want %d: %s",
				test.orderID, test.userID, test.status, response.Code, test.wantStatus, response.Body.String())
		}
	}

	deliveredOrder := createStoredTestOrder(t, app, "test-customer", "", order.Delivered, "d1")
	request := httptest.NewRequest(http.MethodPatch, "/api/v1/orders/"+deliveredOrder.ID,
		strings.NewReader(`{"status":"cancelled"}`))
	withTestAuth(t, app, request)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("cancelling delivered order status = %d, want 409", response.Code)
	}
}

func createStoredTestOrder(t *testing.T, app *application, customerID, courierID string, status order.Status, dishIDs ...string) order.Order {
	t.Helper()
	items := make([]menu.Dish, 0, len(dishIDs))
	for _, id := range dishIDs {
		dish, err := app.dishes.ByID(id)
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, dish)
	}
	current, err := order.New("Bole", "0911223344", items)
	if err != nil {
		t.Fatal(err)
	}
	current.UserID = customerID
	current.CourierID = courierID
	current.Status = status
	if err := app.orders.Create(&current); err != nil {
		t.Fatal(err)
	}
	return current
}
