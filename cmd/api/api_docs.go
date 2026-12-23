package main

import (
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
)

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	RequestID string            `json:"request_id,omitempty"`
}

type DishResponse struct {
	Data menu.Dish `json:"data"`
}

type DishListResponse struct {
	Data []menu.Dish  `json:"data"`
	Meta DishListMeta `json:"meta"`
}

type DishListMeta struct {
	Page    int            `json:"page"`
	Limit   int            `json:"limit"`
	Total   int            `json:"total"`
	Pages   int            `json:"pages"`
	Sort    string         `json:"sort"`
	Filters map[string]any `json:"filters"`
}

type OrderResponse struct {
	Data OrderSchema `json:"data"`
}

type OrderListResponse struct {
	Data []OrderSchema `json:"data"`
	Meta OrderListMeta `json:"meta"`
}

type OrderListMeta struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
	Pages int `json:"pages"`
}

type OrderSchema struct {
	ID          string      `json:"id"`
	UserID      string      `json:"user_id"`
	Area        string      `json:"area"`
	Phone       string      `json:"phone"`
	Items       []menu.Dish `json:"items"`
	Status      string      `json:"status" enums:"placed,accepted,cooking,on_the_way,delivered,rejected,cancelled"`
	TotalSantim int         `json:"total_santim"`
	PlacedAt    string      `json:"placed_at" format:"date-time"`
}

type PatchOrderRequestSchema struct {
	Status string `json:"status" enums:"placed,accepted,cooking,on_the_way,delivered,rejected,cancelled"`
}

type LoginRequestSchema struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

type RefreshRequestSchema struct {
	RefreshToken string `json:"refresh_token"`
}

type TokenPairResponse struct {
	Data TokenPairSchema `json:"data"`
}

type TokenPairSchema struct {
	AccessToken  string                  `json:"access_token"`
	TokenType    string                  `json:"token_type" enums:"Bearer"`
	ExpiresIn    int                     `json:"expires_in"`
	RefreshToken string                  `json:"refresh_token"`
	User         AuthenticatedUserSchema `json:"user"`
}

type AuthenticatedUserSchema struct {
	ID   string `json:"id"`
	Role string `json:"role" enums:"customer,courier,restaurant"`
}
