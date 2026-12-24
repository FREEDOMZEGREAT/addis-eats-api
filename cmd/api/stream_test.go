package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
)

func TestOrderStatusStreamRequiresTicketAndBroadcastsSavedStatus(t *testing.T) {
	app := newTestApplication(t)
	current := createStoredTestOrder(t, app, "test-customer", "test-courier", order.Placed, "d1")
	server := httptest.NewServer(app.routes())
	defer server.Close()
	app.config.origins = []string{server.URL}

	unauthenticatedRequest, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/stream/ticket", nil)
	if err != nil {
		t.Fatal(err)
	}
	unauthenticatedResponse, err := server.Client().Do(unauthenticatedRequest)
	if err != nil {
		t.Fatal(err)
	}
	unauthenticatedResponse.Body.Close()
	if unauthenticatedResponse.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated ticket status = %d, want 401", unauthenticatedResponse.StatusCode)
	}

	ticket := requestStreamTicket(t, server.Client(), server.URL, app, "test-customer")
	streamURL := "ws" + strings.TrimPrefix(server.URL, "http") +
		"/api/v1/orders/" + current.ID + "/stream?ticket=" + url.QueryEscape(ticket)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	_, response, err := websocket.Dial(ctx, streamURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"https://untrusted.example"}},
	})
	if err == nil || response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("untrusted Origin handshake = (%v, %v), want HTTP 403", response, err)
	}
	if response.Body != nil {
		response.Body.Close()
	}

	conn, response, err := websocket.Dial(ctx, streamURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{server.URL}},
	})
	if err != nil {
		if response != nil && response.Body != nil {
			response.Body.Close()
		}
		t.Fatalf("authorized WebSocket handshake failed: %v", err)
	}
	defer conn.CloseNow()

	var otherConnections []*websocket.Conn
	for _, userID := range []string{"test-courier", "seed-restaurant"} {
		otherTicket := requestStreamTicket(t, server.Client(), server.URL, app, userID)
		otherURL := "ws" + strings.TrimPrefix(server.URL, "http") +
			"/api/v1/orders/" + current.ID + "/stream?ticket=" + url.QueryEscape(otherTicket)
		otherConn, otherResponse, dialErr := websocket.Dial(ctx, otherURL, &websocket.DialOptions{
			HTTPHeader: http.Header{"Origin": []string{server.URL}},
		})
		if dialErr != nil {
			if otherResponse != nil && otherResponse.Body != nil {
				otherResponse.Body.Close()
			}
			t.Fatalf("authorized %s stream handshake failed: %v", userID, dialErr)
		}
		otherConnections = append(otherConnections, otherConn)
	}
	defer func() {
		for _, otherConn := range otherConnections {
			otherConn.CloseNow()
		}
	}()

	patchRequest, err := http.NewRequest(http.MethodPatch,
		server.URL+"/api/v1/orders/"+current.ID,
		strings.NewReader(`{"status":"accepted"}`))
	if err != nil {
		t.Fatal(err)
	}
	withUserAuth(t, app, patchRequest, "seed-restaurant")
	patchResponse, err := server.Client().Do(patchRequest)
	if err != nil {
		t.Fatal(err)
	}
	patchResponse.Body.Close()
	if patchResponse.StatusCode != http.StatusOK {
		t.Fatalf("PATCH status = %d, want 200", patchResponse.StatusCode)
	}

	connections := append([]*websocket.Conn{conn}, otherConnections...)
	for _, eventConn := range connections {
		_, message, err := eventConn.Read(ctx)
		if err != nil {
			t.Fatalf("read order status event: %v", err)
		}
		var event orderStatusEvent
		if err := json.Unmarshal(message, &event); err != nil {
			t.Fatalf("decode order status event: %v", err)
		}
		if event.Type != "order.status" || event.OrderID != current.ID ||
			event.Status != order.Accepted || event.UpdatedAt.IsZero() {
			t.Fatalf("unexpected order status event: %+v", event)
		}
	}

	metricsRequest, err := http.NewRequest(http.MethodGet, server.URL+"/api/v1/metrics", nil)
	if err != nil {
		t.Fatal(err)
	}
	withUserAuth(t, app, metricsRequest, "test-customer")
	metricsResponse, err := server.Client().Do(metricsRequest)
	if err != nil {
		t.Fatal(err)
	}
	var metricsBody struct {
		Data struct {
			OpenConnections int `json:"open_connections"`
		} `json:"data"`
	}
	if err := json.NewDecoder(metricsResponse.Body).Decode(&metricsBody); err != nil {
		metricsResponse.Body.Close()
		t.Fatal(err)
	}
	metricsResponse.Body.Close()
	if metricsBody.Data.OpenConnections != len(connections) {
		t.Fatalf("open_connections = %d, want %d", metricsBody.Data.OpenConnections, len(connections))
	}

	if err := conn.Close(websocket.StatusNormalClosure, "test complete"); err != nil {
		t.Fatal(err)
	}
	reusedConn, response, err := websocket.Dial(ctx, streamURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{server.URL}},
	})
	if reusedConn != nil {
		reusedConn.CloseNow()
	}
	if err == nil || response == nil || response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("reused ticket handshake = (%v, %v), want HTTP 401", response, err)
	}
	if response.Body != nil {
		response.Body.Close()
	}

	foreignTicket := requestStreamTicket(t, server.Client(), server.URL, app, "test-customer-2")
	foreignURL := "ws" + strings.TrimPrefix(server.URL, "http") +
		"/api/v1/orders/" + current.ID + "/stream?ticket=" + url.QueryEscape(foreignTicket)
	foreignConn, response, err := websocket.Dial(ctx, foreignURL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{server.URL}},
	})
	if foreignConn != nil {
		foreignConn.CloseNow()
	}
	if err == nil || response == nil || response.StatusCode != http.StatusNotFound {
		t.Fatalf("foreign user's stream handshake = (%v, %v), want HTTP 404", response, err)
	}
	if response.Body != nil {
		response.Body.Close()
	}
}

func requestStreamTicket(t *testing.T, client *http.Client, serverURL string, app *application, userID string) string {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, serverURL+"/api/v1/stream/ticket", nil)
	if err != nil {
		t.Fatal(err)
	}
	withUserAuth(t, app, request, userID)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("ticket status = %d, want 201", response.StatusCode)
	}
	var body struct {
		Data streamTicketResponse `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Data.Ticket == "" || body.Data.ExpiresIn != 30 {
		t.Fatalf("unexpected ticket response: %+v", body.Data)
	}
	return body.Data.Ticket
}
