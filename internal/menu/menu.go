package menu

import "errors"

// Sentinel errors for the menu package.
var (
	// ErrNotFound is returned when a dish cannot be found by ID.
	ErrNotFound = errors.New("dish not found")
)

// Dish represents a single item on the menu.
// The JSON tags define the wire format — this is the shape the API speaks.
type Dish struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	PriceSantim int    `json:"price_santim"`
	IsFasting   bool   `json:"is_fasting"`
}

// seedDishes returns the initial set of dishes used by the memory store.
// Unexported: only code inside this package should use it.
func seedDishes() []Dish {
	return []Dish{
		{ID: "d1", Name: "Doro Wat", PriceSantim: 2500, IsFasting: false},
		{ID: "d2", Name: "Tibs", PriceSantim: 2000, IsFasting: false},
		{ID: "d3", Name: "Shiro", PriceSantim: 800, IsFasting: true},
		{ID: "d4", Name: "Misir Wat", PriceSantim: 200, IsFasting: true},
		{ID: "d5", Name: "Kitfo", PriceSantim: 800, IsFasting: false},
		{ID: "d6", Name: "Fasolia", PriceSantim: 500, IsFasting: true},
		{ID: "d7", Name: "Beyaynetu", PriceSantim: 250, IsFasting: true},
		{ID: "d8", Name: "Gored Gored", PriceSantim: 1500, IsFasting: false},
	}
}
