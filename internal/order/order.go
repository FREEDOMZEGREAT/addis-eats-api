package order

import (
	"errors"
	"time"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/delivery"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/validator"
)

var (
	ErrEmptyOrder        = errors.New("order must contain at least one item")
	ErrNotFound          = errors.New("order not found")
	ErrIllegalTransition = errors.New("illegal status transition")
)

type Order struct {
	ID          string      `json:"id"`
	UserID      string      `json:"user_id"`
	CourierID   string      `json:"courier_id,omitempty"`
	Area        string      `json:"area"`
	Phone       string      `json:"phone"`
	Items       []menu.Dish `json:"items"`
	Status      Status      `json:"status"`
	TotalSantim int         `json:"total_santim"`
	PlacedAt    time.Time   `json:"placed_at"`
}

type Filter struct {
	Status       string
	UserID       string
	CourierID    string
	RestaurantID string
}

func New(area, phone string, items []menu.Dish) (Order, error) {
	if len(items) == 0 {
		return Order{}, &validator.Error{Fields: map[string]string{
			"dish_ids": "must not be empty",
		}}
	}

	return Order{
		Area:   area,
		Phone:  phone,
		Items:  items,
		Status: Placed,
	}, nil
}

// ComputeTotal calculates pricing rules and populates the TotalSantim struct field.
func (o *Order) ComputeTotal() (int, error) {
	if len(o.Items) == 0 {
		return 0, ErrEmptyOrder
	}

	subtotal := 0
	for _, item := range o.Items {
		subtotal += item.PriceSantim
	}

	serviceFee := int(float64(subtotal) * 0.05)

	deliveryFee := 0
	if subtotal < 50000 { // Free delivery for orders >= 50,000 santim (500 ETB)
		fee, err := delivery.FeeSantim(o.Area)
		if err != nil {
			return 0, err
		}
		deliveryFee = fee
	}

	o.TotalSantim = subtotal + serviceFee + deliveryFee
	return o.TotalSantim, nil
}

func (o *Order) AddItem(d menu.Dish) {
	o.Items = append(o.Items, d)
}

func (o Order) SubtotalSantim() int {
	subtotal := 0
	for _, item := range o.Items {
		subtotal += item.PriceSantim
	}
	return subtotal
}

func (o Order) CalculateTotalSantim() (int, error) {
	if len(o.Items) == 0 {
		return 0, ErrEmptyOrder
	}

	subtotal := o.SubtotalSantim()

	serviceFee := int(float64(subtotal) * 0.05)

	deliveryFee := 0
	if subtotal < 50000 { // Free delivery for orders >= 50,000 santim (500 ETB)
		fee, err := delivery.FeeSantim(o.Area)
		if err != nil {
			return 0, err
		}
		deliveryFee = fee
	}

	o.TotalSantim = subtotal + serviceFee + deliveryFee
	return o.TotalSantim, nil
}
