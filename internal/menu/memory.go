package menu

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"
	"sync"
)

type MemoryStore struct {
	mu     sync.RWMutex
	dishes []Dish
}

// NewMemoryStore initializes the 8 standard Addis Eats dishes.
func NewMemoryStore() DishReader {
	return &MemoryStore{
		dishes: []Dish{
			{ID: "d1", Name: "Doro Wat", PriceSantim: 2500, IsFasting: false},
			{ID: "d2", Name: "Tibs", PriceSantim: 2000, IsFasting: false},
			{ID: "d3", Name: "Shiro", PriceSantim: 800, IsFasting: true},
			{ID: "d4", Name: "Misir Wat", PriceSantim: 200, IsFasting: true},
			{ID: "d5", Name: "Kitfo", PriceSantim: 800, IsFasting: false},
			{ID: "d6", Name: "Fasolia", PriceSantim: 500, IsFasting: true},
			{ID: "d7", Name: "Beyaynetu", PriceSantim: 250, IsFasting: true},
			{ID: "d8", Name: "Gored Gored", PriceSantim: 1500, IsFasting: false},
		},
	}
}

func (s *MemoryStore) All() ([]Dish, error) {
	dishes, _, err := s.Page(Query{Sort: "name"}, 1, 100)
	return dishes, err
}

func (s *MemoryStore) ByID(id string) (Dish, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, d := range s.dishes {
		if d.ID == id {
			return d, nil
		}
	}
	return Dish{}, ErrNotFound
}
func (s *MemoryStore) Page(q Query, page, limit int) ([]Dish, int, error) {
	if page < 1 || limit < 1 {
		return nil, 0, fmt.Errorf("page and limit must be positive")
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	var filtered []Dish
	for _, d := range s.dishes {
		if q.Fasting != nil && d.IsFasting != *q.Fasting {
			continue
		}
		filtered = append(filtered, d)

	}
	total := len(filtered)

	sort.Slice(filtered, func(i, j int) bool {
		switch q.Sort {
		case "-name":
			return strings.Compare(filtered[i].Name, filtered[j].Name) > 0
		case "price":
			return filtered[i].PriceSantim < filtered[j].PriceSantim
		case "-price":
			return filtered[i].PriceSantim > filtered[j].PriceSantim
		case "name":
			fallthrough
		default:
			return strings.Compare(filtered[i].Name, filtered[j].Name) < 0
		}
	})

	// 3. Perform Bounded Slice Calculation (Offset Pagination) [12]
	offset := (page - 1) * limit
	if offset >= total {
		// Return empty non-nil slice so JSON encodes as `[]` instead of `null`
		return []Dish{}, total, nil
	}

	end := offset + limit
	if end > total {
		end = total
	}

	// Defensive copy: return a newly allocated slice to prevent caller mutations
	result := make([]Dish, end-offset)
	copy(result, filtered[offset:end])
	return result, total, nil
}

// ETag computes a cryptographic hash representing the state of the queried collection [4].
// TEACHING NOTE: HTTP ETags allow clients to issue conditional requests (If-None-Match).
// If the collection state hasn't changed, the server can answer 304 Not Modified without sending any body [4, 5].
func (s *MemoryStore) ETag(q Query) string {
	s.mu.RLock()
	limit := len(s.dishes) + 1
	s.mu.RUnlock()
	dishes, total, _ := s.Page(q, 1, limit)

	h := sha256.New()
	h.Write([]byte(fmt.Sprintf("%d-%d", total, len(dishes))))
	for _, d := range dishes {
		h.Write([]byte(fmt.Sprintf("%s:%d;", d.ID, d.PriceSantim)))
	}

	return fmt.Sprintf(`W/"%x"`, h.Sum(nil)[:8])
}
