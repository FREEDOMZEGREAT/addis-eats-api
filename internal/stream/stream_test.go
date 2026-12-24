package stream

import (
	"errors"
	"testing"
	"time"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
)

func TestTicketsExpireAndCanBeConsumedOnlyOnce(t *testing.T) {
	now := time.Now()
	store := NewTicketStore()
	store.now = func() time.Time { return now }
	identity := Identity{UserID: "customer-1", Role: user.RoleCustomer}

	ticket, err := store.Issue(identity)
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.Consume(ticket)
	if err != nil || got != identity {
		t.Fatalf("Consume() = (%+v, %v), want (%+v, nil)", got, err, identity)
	}
	if _, err := store.Consume(ticket); !errors.Is(err, ErrInvalidTicket) {
		t.Fatalf("reused ticket error = %v, want ErrInvalidTicket", err)
	}

	expired, err := store.Issue(identity)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(TicketLifetime)
	if _, err := store.Consume(expired); !errors.Is(err, ErrInvalidTicket) {
		t.Fatalf("expired ticket error = %v, want ErrInvalidTicket", err)
	}

	for i := 0; i < maxTicketsPerUser; i++ {
		if _, err := store.Issue(identity); err != nil {
			t.Fatalf("Issue() %d = %v", i, err)
		}
	}
	if _, err := store.Issue(identity); !errors.Is(err, ErrTicketCapacity) {
		t.Fatalf("ticket above pending limit error = %v, want ErrTicketCapacity", err)
	}
}

func TestHubScopesBroadcastsCapsConnectionsAndDropsSlowClients(t *testing.T) {
	hub := NewHub()
	customer, ok := hub.Register("customer-1", 2)
	if !ok {
		t.Fatal("first client was rejected")
	}
	secondTab, ok := hub.Register("customer-1", 2)
	if !ok {
		t.Fatal("second client was rejected")
	}
	if _, ok := hub.Register("customer-1", 2); ok {
		t.Fatal("client above per-user connection limit was accepted")
	}
	otherCustomer, ok := hub.Register("customer-2", 2)
	if !ok {
		t.Fatal("another user's client was rejected")
	}
	temporaryClient, ok := hub.Register("temporary-user", 1)
	if !ok || !hub.Remove(temporaryClient) {
		t.Fatal("registered client could not be removed")
	}
	if hub.Remove(temporaryClient) {
		t.Fatal("repeated removal was reported as a second removal")
	}

	hub.ToUser("customer-1", []byte("status"))
	for _, client := range []*Client{customer, secondTab} {
		select {
		case message := <-client.Send():
			if string(message) != "status" {
				t.Fatalf("message = %q, want status", message)
			}
		default:
			t.Fatal("target customer did not receive broadcast")
		}
	}
	if len(otherCustomer.Send()) != 0 {
		t.Fatal("broadcast reached a different user")
	}

	for i := 0; i < ClientSendBuffer; i++ {
		hub.ToUser("customer-2", []byte("queued"))
	}
	hub.ToUser("customer-2", []byte("overflow"))
	select {
	case <-otherCustomer.Done():
	default:
		t.Fatal("slow client was not disconnected")
	}
	metrics := hub.Metrics()
	if metrics.OpenConnections != 2 || metrics.DroppedClients != 1 {
		t.Fatalf("metrics = %+v, want two open connections and one drop", metrics)
	}
	if hub.Remove(otherCustomer) {
		t.Fatal("removed slow client was reported as still registered")
	}
}
