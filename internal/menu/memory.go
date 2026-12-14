package menu

import (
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
	return s.Filter(Query{Sort: "name"})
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
func (s *MemoryStore) Filter(q Query) ([]Dish, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var filtered []Dish
	for _, d := range s.dishes {
		if q.Fasting != nil && d.IsFasting != *q.Fasting {
			continue
		}
		filtered = append(filtered, d)
	}
	if filtered == nil {
		filtered = make([]Dish, 0)
	}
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
	return filtered, nil
}
