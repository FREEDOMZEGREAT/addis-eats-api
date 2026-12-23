package main

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/validator"
)

type dishRequest struct {
	Name        string `json:"name"`
	PriceSantim int    `json:"price_santim"`
	IsFasting   bool   `json:"is_fasting"`
}

// createDish godoc
// @Summary Create a dish for the authenticated restaurant
// @Description Only users with the restaurant role may create dishes.
// @Tags dishes
// @Accept json
// @Produce json
// @Param dish body dishRequest true "Dish details"
// @Success 201 {object} DishResponse
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 403 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Failure 422 {object} ErrorResponse
// @Security BearerAuth
// @Router /api/v1/dishes [post]
func (app *application) createDish(w http.ResponseWriter, r *http.Request) {
	claims, ok := authenticatedUserFrom(r)
	if !ok {
		app.invalidToken(w, r)
		return
	}
	var input dishRequest
	if !decodeRequest(w, r, &input) {
		app.badRequest(w, r, "malformed JSON body")
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if fields := validateDish(input); len(fields) != 0 {
		app.failedValidation(w, r, fields)
		return
	}
	dish := menu.Dish{
		OwnerID:     claims.Subject,
		Name:        input.Name,
		PriceSantim: input.PriceSantim,
		IsFasting:   input.IsFasting,
	}
	if err := app.dishes.Create(&dish); err != nil {
		app.serverError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, envelope{"data": dish})
}

// updateDish godoc
// @Summary Update a dish owned by the authenticated restaurant
// @Description Only the owning restaurant may update a dish.
// @Tags dishes
// @Accept json
// @Produce json
// @Param id path string true "Dish ID"
// @Param dish body dishRequest true "Dish details"
// @Success 200 {object} DishResponse
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 403 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Failure 422 {object} ErrorResponse
// @Security BearerAuth
// @Router /api/v1/dishes/{id} [patch]
func (app *application) updateDish(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, r, "dish not found")
		return
	}
	claims, ok := authenticatedUserFrom(r)
	if !ok {
		app.invalidToken(w, r)
		return
	}
	existing, err := app.dishes.ByID(id)
	if err != nil {
		if errors.Is(err, menu.ErrNotFound) {
			app.notFound(w, r, "dish not found")
			return
		}
		app.handleError(w, r, err)
		return
	}
	if existing.OwnerID != claims.Subject {
		app.notFound(w, r, "dish not found")
		return
	}

	var input dishRequest
	if !decodeRequest(w, r, &input) {
		app.badRequest(w, r, "malformed JSON body")
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if fields := validateDish(input); len(fields) != 0 {
		app.failedValidation(w, r, fields)
		return
	}
	existing.Name = input.Name
	existing.PriceSantim = input.PriceSantim
	existing.IsFasting = input.IsFasting
	updated, err := app.dishes.Update(existing)
	if err != nil {
		if errors.Is(err, menu.ErrNotFound) {
			app.notFound(w, r, "dish not found")
			return
		}
		app.serverError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, envelope{"data": updated})
}

func validateDish(input dishRequest) map[string]string {
	v := validator.New()
	nameLength := utf8.RuneCountInString(input.Name)
	v.Check(nameLength > 0, "name", "must be provided")
	v.Check(nameLength <= 120, "name", "must not exceed 120 characters")
	v.Check(input.PriceSantim > 0, "price_santim", "must be a positive integer")
	return v.Errors
}

func decodeRequest(w http.ResponseWriter, r *http.Request, destination any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return false
	}
	return decoder.Decode(&struct{}{}) == io.EOF
}

// listDishes godoc
// @Summary List dishes
// @Description Returns a paginated dish list, optionally filtered by fasting status.
// @Tags dishes
// @Produce json
// @Param fasting query bool false "Filter fasting dishes"
// @Param page query int false "Page number" default(1)
// @Param page_size query int false "Page size (maximum 100)" default(20)
// @Param sort query string false "Sort field" Enums(name,-name,price,-price)
// @Success 200 {object} DishListResponse
// @Failure 400 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /api/v1/dishes [get]
// @Router /api/v1/menu [get]
func (app *application) listDishes(w http.ResponseWriter, r *http.Request) {

	qs := r.URL.Query()

	//validate and clamp page and page_size query parameters
	page, ok := readInt(qs, "page", 1)
	if !ok || page < 1 {
		app.badRequest(w, r, "page must be a positive integer")
		return
	}
	limit, ok := readInt(qs, "page_size", 20)
	if !ok || limit < 1 {
		app.badRequest(w, r, "page_size must be a positive integer")
		return
	}
	limit = min(limit, 100)

	fastingVal, fastingOk := readBool(qs, "fasting", false)
	if qs.Has("fasting") && !fastingOk {
		app.badRequest(w, r, "fasting must be true or false")
		return
	}

	sortVal, sortOk := readSort(qs, menu.SortFields, "name")
	if !sortOk {
		app.badRequest(w, r, "unknown sort: "+sortVal)
		return
	}

	q := menu.Query{Sort: sortVal}
	if qs.Has("fasting") {
		q.Fasting = &fastingVal
	}

	etag := app.dishes.ETag(q)
	w.Header().Set("cache-control", "public, max-age=30")
	w.Header().Set("etag", etag)

	if r.Header.Get("if-none-match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	dishes, total, err := app.dishes.Page(q, page, limit)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	pages := int(math.Ceil(float64(total) / float64(limit)))
	if pages == 0 {
		pages = 1
	}

	filtersMeta := map[string]any{}
	if q.Fasting != nil {
		filtersMeta["fasting"] = *q.Fasting
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": dishes,
		"meta": map[string]any{
			"page":    page,
			"limit":   limit,
			"total":   total,
			"pages":   pages,
			"sort":    sortVal,
			"filters": filtersMeta,
		},
	})
}

// showDish godoc
// @Summary Get a dish
// @Tags dishes
// @Produce json
// @Param id path string true "Dish ID"
// @Success 200 {object} DishResponse
// @Failure 404 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /api/v1/dishes/{id} [get]
// @Router /api/v1/menu/{id} [get]
func (app *application) showDish(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, r, "dish not found")
		return
	}

	dish, err := app.dishes.ByID(id)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, http.StatusOK, envelope{"data": dish})
}
