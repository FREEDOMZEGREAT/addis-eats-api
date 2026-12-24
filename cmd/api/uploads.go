package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/storage"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/upload"
)

const multipartMemoryBytes int64 = 2 << 20

// uploadDishImage godoc
// @Summary Upload an image for a dish
// @Description Only the owning restaurant may upload a JPEG, PNG, or WebP dish image. Maximum request size is 5 MiB.
// @Tags dishes
// @Accept mpfd
// @Produce json
// @Param id path string true "Dish ID"
// @Param image formData file true "Dish image"
// @Success 200 {object} DishResponse
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 403 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 422 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Security BearerAuth
// @Router /api/v1/dishes/{id}/image [post]
func (app *application) uploadDishImage(w http.ResponseWriter, r *http.Request) {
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
	dish, err := app.dishes.ByID(id)
	if err != nil {
		if errors.Is(err, menu.ErrNotFound) {
			app.notFound(w, r, "dish not found")
			return
		}
		app.handleError(w, r, err)
		return
	}
	if dish.OwnerID != claims.Subject {
		app.notFound(w, r, "dish not found")
		return
	}

	maxBytes := app.config.maxUploadBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxUploadBytes
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	parseErr := r.ParseMultipartForm(multipartMemoryBytes)
	if r.MultipartForm != nil {
		defer func() {
			if err := r.MultipartForm.RemoveAll(); err != nil {
				loggerFrom(r).Warn("failed to remove multipart temporary files", "err", err)
			}
		}()
	}
	if parseErr != nil {
		app.badRequest(w, r, "invalid or oversized upload")
		return
	}
	if r.MultipartForm == nil || len(r.MultipartForm.File) != 1 ||
		len(r.MultipartForm.File["image"]) != 1 || len(r.MultipartForm.Value) != 0 {
		app.badRequest(w, r, "exactly one image file is required")
		return
	}
	file, fileHeader, err := r.FormFile("image")
	if err != nil {
		app.badRequest(w, r, "image field is required")
		return
	}
	defer func() {
		if err := file.Close(); err != nil {
			loggerFrom(r).Warn("failed to close uploaded image", "err", err)
		}
	}()

	imageInfo, err := upload.Validate(file)
	switch {
	case errors.Is(err, upload.ErrUnsupportedType):
		app.failedValidation(w, r, map[string]string{"image": "must be a JPEG, PNG, or WebP image"})
		return
	case errors.Is(err, upload.ErrInvalidImage):
		app.failedValidation(w, r, map[string]string{"image": "must be a valid JPEG, PNG, or WebP image"})
		return
	case errors.Is(err, upload.ErrImageTooLarge):
		app.failedValidation(w, r, map[string]string{"image": fmt.Sprintf("dimensions must not exceed %d by %d pixels", upload.MaxImageDimension, upload.MaxImageDimension)})
		return
	case err != nil:
		app.serverError(w, r, err)
		return
	}

	key, err := upload.NewKey(imageInfo)
	if err != nil {
		app.serverError(w, r, err)
		return
	}
	if err := app.files.Save(r.Context(), key, file); err != nil {
		app.serverError(w, r, err)
		return
	}

	updated, oldKey, err := app.dishes.SetImage(
		dish.ID,
		claims.Subject,
		key,
		imageInfo.ContentType,
		dishImageURL(dish.ID, key),
	)
	if err != nil {
		if cleanupErr := app.deleteDishImage(r, key); cleanupErr != nil {
			loggerFrom(r).Error("failed to clean up unreferenced dish image", "key", key, "err", cleanupErr)
		}
		app.handleError(w, r, err)
		return
	}
	if oldKey != "" {
		if err := app.deleteDishImage(r, oldKey); err != nil {
			loggerFrom(r).Warn("failed to remove replaced dish image", "key", oldKey, "err", err)
		}
	}

	loggerFrom(r).Info("dish image uploaded", "key", key, "bytes", fileHeader.Size)
	writeJSON(w, http.StatusOK, envelope{"data": updated})
}

// showDishImage godoc
// @Summary Get a dish image
// @Description Serves the current image for a dish. Images are validated raster formats only.
// @Tags dishes
// @Produce image/jpeg
// @Produce image/png
// @Produce image/webp
// @Param id path string true "Dish ID"
// @Param v query string false "Image version returned in image_url"
// @Success 200 {file} file
// @Failure 404 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /api/v1/dishes/{id}/image [get]
func (app *application) showDishImage(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, r, "dish image not found")
		return
	}
	dish, err := app.dishes.ByID(id)
	if err != nil {
		if errors.Is(err, menu.ErrNotFound) {
			app.notFound(w, r, "dish image not found")
			return
		}
		app.handleError(w, r, err)
		return
	}
	if dish.ImageKey == "" || dish.ImageType == "" {
		app.notFound(w, r, "dish image not found")
		return
	}
	if version := r.URL.Query().Get("v"); version != "" && version != dish.ImageKey {
		app.notFound(w, r, "dish image not found")
		return
	}

	file, err := app.files.Open(r.Context(), dish.ImageKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			app.notFound(w, r, "dish image not found")
			return
		}
		app.serverError(w, r, err)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", dish.ImageType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Query().Get("v") == dish.ImageKey {
		w.Header().Set("Cache-Control", "public, max-age=86400, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	if _, err := io.Copy(w, file); err != nil {
		loggerFrom(r).Warn("dish image response interrupted", "dish_id", dish.ID, "err", err)
	}
}

func dishImageURL(dishID, key string) string {
	return "/api/v1/dishes/" + url.PathEscape(dishID) + "/image?v=" + url.QueryEscape(key)
}

func (app *application) deleteDishImage(r *http.Request, key string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	return app.files.Delete(ctx, key)
}
