package main

import (
	"errors"
	"math"
	"net/http"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
)

func (app *application) listDishes(w http.ResponseWriter, r *http.Request) {

	qs := r.URL.Query()

	//validate and clamp page and page_size query parameters
	page, ok := readInt(qs, "page", 1)
	if !ok || page < 1 {
		app.badRequest(w, "page must be a positive integer")
		return
	}
	limit, ok := readInt(qs, "page_size", 20)
	if !ok || limit < 1 {
		app.badRequest(w, "page_size must be a positive integer")
		return
	}
	limit = min(limit, 100)

	fastingVal, fastingOk := readBool(qs, "fasting", false)
	if qs.Has("fasting") && !fastingOk {
		app.badRequest(w, "fasting must be true or false")
		return
	}

	sortVal, sortOk := readSort(qs, menu.SortFields, "name")
	if !sortOk {
		app.badRequest(w, "unknown sort: "+sortVal)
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
		app.serverError(w, err)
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

func (app *application) showDish(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, "dish not found")
		return
	}

	dish, err := app.dishes.ByID(id)
	switch {
	case errors.Is(err, menu.ErrNotFound):
		app.notFound(w, "dish not found")
	case err != nil:
		app.serverError(w, err)
	default:
		w.Header().Set("Cache-Control", "public, max-age=60")
		writeJSON(w, http.StatusOK, envelope{"data": dish})
	}
}
