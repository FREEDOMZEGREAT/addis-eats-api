package order

import (
	"errors"
	"fmt"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/delivery"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
)

var (
	ErrEmptyOrder = errors.New("order has no items")
	ErrNotFound   = errors.New("order not found")
)

// Order is the domain object. It has json tags because it crosses the wire.
type Order struct {
	ID          string      `json:"id"`
	Area        string      `json:"area"`
	Phone       string      `json:"phone"`
	Status      string      `json:"status"`
	Items       []menu.Dish `json:"items"`
	TotalSantim int         `json:"total_santim"`
}

// New constructs a new Order with status "placed".
// The caller supplies ID, Area, Phone, Items; the server computes TotalSantim separately.
func New(id, area, phone string, items []menu.Dish) Order {
	return Order{
		ID:     id,
		Area:   area,
		Phone:  phone,
		Status: "placed",
		Items:  items,
	}
}

func (o *Order) AddItem(d menu.Dish) {
	o.Items = append(o.Items, d)
}

func (o Order) SubtotalSantim() int {
	subtotal := 0
	for _, d := range o.Items {
		subtotal += d.PriceSantim
	}
	return subtotal
}

func (o Order) CalculateTotalSantim() (int, error) {
	if len(o.Items) == 0 {
		return 0, ErrEmptyOrder
	}

	subtotal := o.SubtotalSantim()
	serviceFee := int(float64(subtotal) * 5.0 / 100)

	const freeDeliveryThreshold = 50000
	deliveryFee := 0
	if subtotal < freeDeliveryThreshold {
		fee, err := delivery.FeeSantim(o.Area)
		if err != nil {
			return 0, fmt.Errorf("compute delivery fee: %w", err)
		}
		deliveryFee = fee
	}

	return subtotal + serviceFee + deliveryFee, nil
}
