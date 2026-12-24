package stream

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
)

const (
	TicketLifetime    = 30 * time.Second
	maxTickets        = 10_000
	maxTicketsPerUser = 10
)

var (
	ErrInvalidTicket  = errors.New("invalid or expired stream ticket")
	ErrTicketCapacity = errors.New("stream ticket capacity reached")
)

type Identity struct {
	UserID string
	Role   user.Role
}

type ticketRecord struct {
	identity Identity
	expires  time.Time
}

type TicketStore struct {
	mu      sync.Mutex
	tickets map[[32]byte]ticketRecord
	now     func() time.Time
}

func NewTicketStore() *TicketStore {
	return &TicketStore{
		tickets: make(map[[32]byte]ticketRecord),
		now:     time.Now,
	}
}

func (s *TicketStore) Issue(identity Identity) (string, error) {
	if identity.UserID == "" || !identity.Role.Valid() {
		return "", errors.New("stream ticket identity is incomplete")
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate stream ticket: %w", err)
	}
	ticket := "st_" + base64.RawURLEncoding.EncodeToString(random)
	hash := sha256.Sum256([]byte(ticket))
	now := s.now()

	s.mu.Lock()
	defer s.mu.Unlock()
	pendingForUser := 0
	for key, record := range s.tickets {
		if !record.expires.After(now) {
			delete(s.tickets, key)
			continue
		}
		if record.identity.UserID == identity.UserID {
			pendingForUser++
		}
	}
	if len(s.tickets) >= maxTickets || pendingForUser >= maxTicketsPerUser {
		return "", ErrTicketCapacity
	}
	s.tickets[hash] = ticketRecord{
		identity: identity,
		expires:  now.Add(TicketLifetime),
	}
	return ticket, nil
}

func (s *TicketStore) Consume(ticket string) (Identity, error) {
	if len(ticket) < 10 || len(ticket) > 128 || ticket[:3] != "st_" {
		return Identity{}, ErrInvalidTicket
	}
	hash := sha256.Sum256([]byte(ticket))
	now := s.now()

	s.mu.Lock()
	defer s.mu.Unlock()
	record, ok := s.tickets[hash]
	delete(s.tickets, hash)
	if !ok || !record.expires.After(now) {
		return Identity{}, ErrInvalidTicket
	}
	return record.identity, nil
}
