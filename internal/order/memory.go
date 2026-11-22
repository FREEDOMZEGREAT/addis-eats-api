package order

import (
	"fmt"
	"sync"
)

// MemoryStore is a thread-safe in-memory store for orders.
type MemoryStore struct {
	mu     sync.RWMutex
	orders map[string]Order
	seq    int   // for generating sequential IDs
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		orders: make(map[string]Order),
	}
}

// Create stores a new order and assigns it an ID.
// The order's ID is set before storage; the caller gets back the stored order.
func (s *MemoryStore) Create(o *Order) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.seq++
	o.ID = fmt.Sprintf("o-%04d", s.seq)
	s.orders[o.ID] = *o
	return nil
}

// ByID returns the order with the given ID, or ErrNotFound.
func (s *MemoryStore) ByID(id string) (Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	o, ok := s.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	return o, nil
}