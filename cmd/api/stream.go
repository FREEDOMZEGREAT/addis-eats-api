package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/golang-jwt/jwt/v5"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/auth"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/stream"
)

const (
	maxStreamConnectionsPerUser = 5
	streamMessageLimit          = 32 * 1024
	streamWriteTimeout          = 5 * time.Second
	streamHeartbeatInterval     = 30 * time.Second
	streamHeartbeatTimeout      = 10 * time.Second
	streamConnectionLifetime    = 30 * time.Minute
)

type streamTicketResponse struct {
	Ticket    string `json:"ticket"`
	ExpiresIn int    `json:"expires_in"`
}

type orderStatusEvent struct {
	Type      string       `json:"type"`
	OrderID   string       `json:"order_id"`
	Status    order.Status `json:"status"`
	UpdatedAt time.Time    `json:"updated_at"`
}

func (app *application) issueStreamTicket(w http.ResponseWriter, r *http.Request) {
	claims, ok := authenticatedUserFrom(r)
	if !ok {
		app.invalidToken(w, r)
		return
	}
	ticket, err := app.tickets.Issue(stream.Identity{UserID: claims.Subject, Role: claims.Role})
	if err != nil {
		if errors.Is(err, stream.ErrTicketCapacity) {
			w.Header().Set("Retry-After", fmt.Sprint(int(stream.TicketLifetime.Seconds())))
			writeError(w, http.StatusTooManyRequests, "stream ticket capacity reached", requestIDFrom(r))
			return
		}
		app.serverError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, envelope{"data": streamTicketResponse{
		Ticket:    ticket,
		ExpiresIn: int(stream.TicketLifetime.Seconds()),
	}})
}

func (app *application) orderStatusStream(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, r, "order not found")
		return
	}
	originPatterns, allowed, err := app.websocketOriginPatterns(r)
	if err != nil {
		app.serverError(w, r, err)
		return
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "origin is not allowed", requestIDFrom(r))
		return
	}
	ticketValues := r.URL.Query()["ticket"]
	if len(ticketValues) != 1 {
		app.invalidStreamTicket(w, r)
		return
	}
	identity, err := app.tickets.Consume(ticketValues[0])
	if err != nil {
		app.invalidStreamTicket(w, r)
		return
	}
	current, err := app.orders.ByID(id)
	if err != nil {
		if errors.Is(err, order.ErrNotFound) {
			app.notFound(w, r, "order not found")
			return
		}
		app.handleError(w, r, err)
		return
	}
	claims := streamIdentityClaims(identity)
	if !canViewOrder(claims, current) {
		app.notFound(w, r, "order not found")
		return
	}

	client, registered := app.hub.Register(identity.UserID, maxStreamConnectionsPerUser)
	if !registered {
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusTooManyRequests, "connection limit reached", requestIDFrom(r))
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: originPatterns,
	})
	if err != nil {
		app.hub.Remove(client)
		loggerFrom(r).Warn("websocket handshake rejected", "err", err)
		return
	}
	conn.SetReadLimit(streamMessageLimit)

	socketCtx, cancel := context.WithTimeout(r.Context(), streamConnectionLifetime)
	defer cancel()
	writerDone := make(chan struct{})
	go app.writeOrderStream(socketCtx, conn, client, writerDone)
	defer func() {
		app.hub.Remove(client)
		conn.CloseNow()
		<-writerDone
	}()

	loggerFrom(r).Info("websocket connected", "user_id", identity.UserID, "order_id", id)
	reason := "peer disconnected"
	for {
		_, _, err := conn.Read(socketCtx)
		if err != nil {
			if socketCtx.Err() != nil {
				reason = "connection lifetime ended"
			} else {
				select {
				case <-client.Done():
					reason = "client removed by hub"
				default:
				}
			}
			break
		}
	}
	loggerFrom(r).Info("websocket disconnected",
		"user_id", identity.UserID,
		"order_id", id,
		"reason", reason,
	)
}

func (app *application) writeOrderStream(
	ctx context.Context,
	conn *websocket.Conn,
	client *stream.Client,
	done chan<- struct{},
) {
	defer close(done)
	defer conn.CloseNow()
	ticker := time.NewTicker(streamHeartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case message := <-client.Send():
			writeCtx, cancel := context.WithTimeout(ctx, streamWriteTimeout)
			err := conn.Write(writeCtx, websocket.MessageText, message)
			cancel()
			if err != nil {
				return
			}
		case <-ticker.C:
			pingCtx, cancel := context.WithTimeout(ctx, streamHeartbeatTimeout)
			err := conn.Ping(pingCtx)
			cancel()
			if err != nil {
				return
			}
		case <-client.Done():
			return
		case <-ctx.Done():
			_ = conn.Close(websocket.StatusGoingAway, "connection expired")
			return
		}
	}
}

func (app *application) websocketOriginPatterns(r *http.Request) ([]string, bool, error) {
	patterns := make([]string, 0, len(app.config.origins))
	for _, origin := range app.config.origins {
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
			parsed.Host == "" || parsed.User != nil || parsed.Path != "" ||
			parsed.RawQuery != "" || parsed.Fragment != "" {
			return nil, false, fmt.Errorf("invalid CORS origin configuration %q", origin)
		}
		patterns = append(patterns, parsed.Host)
	}

	origin := r.Header.Get("Origin")
	if origin == "" {
		return patterns, true, nil
	}
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Host == "" || parsed.User != nil || parsed.Path != "" ||
		parsed.RawQuery != "" || parsed.Fragment != "" {
		return patterns, false, nil
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	sameOrigin := strings.EqualFold(parsed.Scheme, scheme) && strings.EqualFold(parsed.Host, r.Host)
	return patterns, sameOrigin || slices.Contains(app.config.origins, origin), nil
}

func (app *application) invalidStreamTicket(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeError(w, http.StatusUnauthorized, "invalid or expired stream ticket", requestIDFrom(r))
}

func (app *application) streamMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, envelope{"data": app.hub.Metrics()})
}

func streamIdentityClaims(identity stream.Identity) auth.Claims {
	return auth.Claims{
		Role: identity.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: identity.UserID,
		},
	}
}

func (app *application) publishOrderStatus(r *http.Request, current order.Order) {
	message, err := json.Marshal(orderStatusEvent{
		Type:      "order.status",
		OrderID:   current.ID,
		Status:    current.Status,
		UpdatedAt: time.Now().UTC(),
	})
	if err != nil {
		loggerFrom(r).Error("failed to encode order status event", "order_id", current.ID, "err", err)
		return
	}
	recipients := map[string]struct{}{current.UserID: {}}
	if current.CourierID != "" {
		recipients[current.CourierID] = struct{}{}
	}
	for _, item := range current.Items {
		if item.OwnerID != "" {
			recipients[item.OwnerID] = struct{}{}
		}
	}
	for userID := range recipients {
		app.hub.ToUser(userID, message)
	}
}
