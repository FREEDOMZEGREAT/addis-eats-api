package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/notify"
)

type notifierFunc func(context.Context, notify.Notification) error

func (f notifierFunc) Send(ctx context.Context, notification notify.Notification) error {
	return f(ctx, notification)
}

func TestOrderConfirmationFailureDoesNotFailOrBlockOrder(t *testing.T) {
	app := newTestApplication(t)
	started := make(chan struct{})
	release := make(chan struct{})
	notifier := notifierFunc(func(context.Context, notify.Notification) error {
		close(started)
		<-release
		return errors.New("provider unavailable")
	})
	dispatcher, err := notify.NewDispatcherWithPolicy(notifier, app.logger, 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	app.dispatcher = dispatcher

	request := httptest.NewRequest(http.MethodPost, "/api/v1/orders",
		strings.NewReader(`{"area":"Bole","phone":"0911223344","dish_ids":["d1"]}`))
	withTestAuth(t, app, request)
	response := httptest.NewRecorder()
	app.routes().ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		close(release)
		t.Fatalf("order status = %d, want 201: %s", response.Code, response.Body.String())
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("notification was not dispatched asynchronously")
	}
	close(release)
	app.backgroundWG.Wait()
}

func TestBackgroundPanicIsRecoveredAndServerRemainsUsable(t *testing.T) {
	app := newTestApplication(t)
	app.background(func() { panic("test panic") })
	app.backgroundWG.Wait()

	response := httptest.NewRecorder()
	app.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if response.Code != http.StatusOK || response.Body.String() != "ok" {
		t.Fatalf("health check after background panic = (%d, %q)", response.Code, response.Body.String())
	}
}

func TestNotificationLogsExcludeRecipientAddressAndBody(t *testing.T) {
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	notifier := notify.NewLogNotifier(logger)
	err := notifier.Send(context.Background(), notify.Notification{
		To:       notify.Recipient{ID: "u-123", Email: "private@example.test"},
		Template: "order.confirmed",
		Data:     map[string]any{"Address": "private delivery address"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, privateValue := range []string{"private@example.test", "private delivery address"} {
		if strings.Contains(logs.String(), privateValue) {
			t.Errorf("notification log contains private value %q: %s", privateValue, logs.String())
		}
	}
}
