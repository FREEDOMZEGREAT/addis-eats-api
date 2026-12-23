package main

import (
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/auth"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
)

func canViewOrder(claims auth.Claims, current order.Order) bool {
	switch claims.Role {
	case user.RoleCustomer:
		return current.UserID == claims.Subject
	case user.RoleCourier:
		return current.CourierID != "" && current.CourierID == claims.Subject
	case user.RoleRestaurant:
		return orderContainsRestaurantDish(current, claims.Subject)
	default:
		return false
	}
}

func canModifyOrder(claims auth.Claims, current order.Order) bool {
	switch claims.Role {
	case user.RoleCustomer:
		return current.UserID == claims.Subject
	case user.RoleCourier:
		return current.CourierID != "" && current.CourierID == claims.Subject
	case user.RoleRestaurant:
		return orderContainsRestaurantDish(current, claims.Subject)
	default:
		return false
	}
}

func canSetOrderStatus(claims auth.Claims, current order.Order, next order.Status) bool {
	switch claims.Role {
	case user.RoleCustomer:
		return current.UserID == claims.Subject && next == order.Cancelled
	case user.RoleCourier:
		return current.CourierID == claims.Subject &&
			(next == order.OnTheWay || next == order.Delivered)
	case user.RoleRestaurant:
		return orderContainsRestaurantDish(current, claims.Subject) &&
			(next == order.Accepted || next == order.Rejected)
	default:
		return false
	}
}

func orderContainsRestaurantDish(current order.Order, restaurantID string) bool {
	for _, item := range current.Items {
		if item.OwnerID == restaurantID {
			return true
		}
	}
	return false
}
