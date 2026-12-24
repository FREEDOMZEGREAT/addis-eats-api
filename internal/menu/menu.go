package menu

import "errors"

// ErrNotFound is returned when a dish ID does not exist in the store.
var ErrNotFound = errors.New("dish not found")

// Dish represents a menu item with price stored strictly in integer santim.
type Dish struct {
	ID          string `json:"id"`
	OwnerID     string `json:"-"`
	Name        string `json:"name"`
	PriceSantim int    `json:"price_santim"`
	IsFasting   bool   `json:"is_fasting"`
	CostSantim  int    `json:"-"` // Excluded from JSON output
	ImageKey    string `json:"-"`
	ImageType   string `json:"-"`
	ImageURL    string `json:"image_url,omitempty"`
}
type Query struct {
	Sort    string
	Fasting *bool
	OwnerID string
}

var SortFields = []string{"name", "-name", "price", "-price"}

// DishReader defines the read contract for dishes.
type DishReader interface {
	All() ([]Dish, error)
	ByID(id string) (Dish, error)
	Page(q Query, page, limit int) ([]Dish, int, error)
	ETag(q Query) string
}

type DishStore interface {
	DishReader
	Create(dish *Dish) error
	Update(dish Dish) (Dish, error)
	SetImage(id, ownerID, key, contentType, imageURL string) (Dish, string, error)
}
