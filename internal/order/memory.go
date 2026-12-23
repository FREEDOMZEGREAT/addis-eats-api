package order

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
)

type Store interface {
	Create(o *Order) error
	All() ([]Order, error)
	ByID(id string) (Order, error)
	UpdateStatus(id string, newStatus Status) (Order, error)
	Page(filter Filter, page, limit int) ([]Order, int, error)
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
func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate order ID: %w", err)
	}
	return "o-" + hex.EncodeToString(b), nil
}

func (s *MemoryStore) Create(o *Order) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, err := newID()
	if err != nil {
		return err
	}
	s.seq++
	o.ID = id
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
	return cloneOrder(*o), nil
}

func (s *MemoryStore) All() ([]Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	orders := make([]Order, 0, len(s.orders))
	for _, o := range s.orders {
		orders = append(orders, cloneOrder(*o))
	}
	return orders, nil
}

func (s *MemoryStore) Page(filter Filter, page, limit int) ([]Order, int, error) {
	if page < 1 || limit < 1 {
		return nil, 0, fmt.Errorf("page and limit must be positive")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	filtered := make([]Order, 0, len(s.orders))
	for _, current := range s.orders {
		if filter.Status != "" && current.Status.String() != filter.Status {
			continue
		}
		if filter.UserID != "" && current.UserID != filter.UserID {
			continue
		}
		if filter.CourierID != "" && current.CourierID != filter.CourierID {
			continue
		}
		if filter.RestaurantID != "" && !containsRestaurantDish(*current, filter.RestaurantID) {
			continue
		}
		filtered = append(filtered, cloneOrder(*current))
	}

	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].PlacedAt.Equal(filtered[j].PlacedAt) {
			return filtered[i].ID < filtered[j].ID
		}
		return filtered[i].PlacedAt.After(filtered[j].PlacedAt)
	})
	total := len(filtered)
	if page-1 > total/limit {
		return []Order{}, total, nil
	}
	offset := (page - 1) * limit
	if offset >= total {
		return []Order{}, total, nil
	}
	end := min(offset+limit, total)
	return filtered[offset:end], total, nil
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
	return cloneOrder(*o), nil
}

func containsRestaurantDish(current Order, restaurantID string) bool {
	for _, item := range current.Items {
		if item.OwnerID == restaurantID {
			return true
		}
	}
	return false
}

func cloneOrder(current Order) Order {
	current.Items = append([]menu.Dish(nil), current.Items...)
	return current
}
