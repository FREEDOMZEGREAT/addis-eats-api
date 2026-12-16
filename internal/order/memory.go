package order

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

type Store interface {
	Create(o *Order) error
	All() ([]Order, error)
	ByID(id string) (Order, error)
	UpdateStatus(id string, newStatus Status) (Order, error)
}

type MemoryStore struct {
	mu     sync.RWMutex
	orders map[string]*Order
	seq    int
}

func NewMemoryStore() Store {
	return &MemoryStore{
		orders: make(map[string]*Order),
	}
}
func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("o-fallback-%d", time.Now().UnixNano())
	}
	return "o-" + hex.EncodeToString(b)
}

func (s *MemoryStore) Create(o *Order) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.seq++
	o.ID = newID()
	o.PlacedAt = time.Now()
	s.orders[o.ID] = o
	return nil
}

func (s *MemoryStore) ByID(id string) (Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	o, ok := s.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	return *o, nil
}

func (s *MemoryStore) All() ([]Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	orders := make([]Order, 0, len(s.orders))
	for _, o := range s.orders {
		orders = append(orders, *o)
	}
	return orders, nil
}

func (s *MemoryStore) UpdateStatus(id string, newStatus Status) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	o, ok := s.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}

	// Verify workflow transition rules
	if !o.Status.CanTransitionTo(newStatus) {
		return Order{}, fmt.Errorf("cannot transition from %s to %s: %w", o.Status, newStatus, ErrIllegalTransition)
	}

	o.Status = newStatus
	return *o, nil
}
