package main

import (
	"math"
	"net/http"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
)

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
