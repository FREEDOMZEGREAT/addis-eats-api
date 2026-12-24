package main

import (
	"context"
	"fmt"
	"time"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/notify"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
)

func (app *application) notifyOrderConfirmation(current order.Order) {
	recipient, err := app.users.ByID(current.UserID)
	if err != nil {
		app.logger.Error("could not load order notification recipient", "order_id", current.ID)
		return
	}
	if recipient.Email == "" {
		app.logger.Info("order confirmation skipped: no email configured",
			"template", "order.confirmed",
			"recipient_id", recipient.ID,
		)
		return
	}
	if !recipient.WantsNotification("order.confirmed") {
		app.logger.Info("order confirmation skipped by preference",
			"template", "order.confirmed",
			"recipient_id", recipient.ID,
		)
		return
	}
	if app.dispatcher == nil {
		app.logger.Error("order notification dispatcher is unavailable", "order_id", current.ID)
		return
	}

	notification := notify.Notification{
		To:       notify.Recipient{ID: recipient.ID, Email: recipient.Email},
		Template: "order.confirmed",
		Data: map[string]any{
			"CustomerName": "Customer",
			"OrderID":      current.ID,
			"Restaurant":   "Addis Eats",
			"TotalETB":     fmt.Sprintf("%d.%02d", current.TotalSantim/100, current.TotalSantim%100),
			"Area":         current.Area,
			"Items":        current.Items,
		},
	}
	key := "order.confirmed:" + current.ID
	app.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := app.dispatcher.Send(ctx, key, notification); err != nil {
			app.logger.Warn("order confirmation delivery failed",
				"template", notification.Template,
				"recipient_id", notification.To.ID,
				"error_type", fmt.Sprintf("%T", err),
			)
		}
	})
}
