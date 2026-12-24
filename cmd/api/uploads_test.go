package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/storage"
)

func TestUploadAndServeDishImage(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()
	imageBytes, err := os.ReadFile(filepath.Join("..", "..", "testdata", "sample-dish.png"))
	if err != nil {
		t.Fatal(err)
	}

	request := newImageUploadRequest(t, "../../dish.png", imageBytes)
	withUserAuth(t, app, request, "seed-restaurant")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("upload status = %d, want 200: %s", response.Code, response.Body.String())
	}

	var uploaded struct {
		Data menu.Dish `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	if uploaded.Data.ImageURL == "" || strings.Contains(uploaded.Data.ImageURL, "../../") {
		t.Fatalf("image URL is unsafe or missing: %q", uploaded.Data.ImageURL)
	}
	storedDish, err := app.dishes.ByID("d1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(storedDish.ImageKey, "dishes/") ||
		strings.Contains(storedDish.ImageKey, "dish.png") || storedDish.ImageType != "image/png" {
		t.Fatalf("stored image metadata = %#v", storedDish)
	}

	imageResponse := httptest.NewRecorder()
	handler.ServeHTTP(imageResponse, httptest.NewRequest(http.MethodGet, uploaded.Data.ImageURL, nil))
	if imageResponse.Code != http.StatusOK ||
		imageResponse.Header().Get("Content-Type") != "image/png" ||
		imageResponse.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("image response = %d, headers %#v", imageResponse.Code, imageResponse.Header())
	}
	if !bytes.Equal(imageResponse.Body.Bytes(), imageBytes) {
		t.Fatal("served image differs from uploaded bytes")
	}
}

func TestUploadRejectsSpoofedTypeOversizedBodyAndForeignDish(t *testing.T) {
	tests := []struct {
		name       string
		userID     string
		content    []byte
		maxBytes   int64
		wantStatus int
	}{
		{name: "spoofed type", userID: "seed-restaurant", content: []byte("not an image"), maxBytes: defaultMaxUploadBytes, wantStatus: http.StatusUnprocessableEntity},
		{name: "oversized request", userID: "seed-restaurant", content: bytes.Repeat([]byte("x"), 6<<20), maxBytes: defaultMaxUploadBytes, wantStatus: http.StatusBadRequest},
		{name: "foreign dish", userID: "other-restaurant", content: samplePNG(t, 1, 1), maxBytes: defaultMaxUploadBytes, wantStatus: http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := newTestApplication(t)
			app.config.maxUploadBytes = test.maxBytes
			request := newImageUploadRequest(t, "sample.png", test.content)
			withUserAuth(t, app, request, test.userID)
			response := httptest.NewRecorder()
			app.routes().ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d: %s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestReplacingDishImageRemovesPreviousFile(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()
	upload := func(imageBytes []byte) menu.Dish {
		t.Helper()
		request := newImageUploadRequest(t, "dish.png", imageBytes)
		withUserAuth(t, app, request, "seed-restaurant")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("upload status = %d: %s", response.Code, response.Body.String())
		}
		var result struct {
			Data menu.Dish `json:"data"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Data
	}
	first := upload(samplePNG(t, 2, 2))
	firstDish, err := app.dishes.ByID("d1")
	if err != nil {
		t.Fatal(err)
	}
	second := upload(samplePNG(t, 4, 3))
	if first.ImageURL == second.ImageURL {
		t.Fatal("image replacement reused old URL")
	}
	if _, err := app.files.Open(context.Background(), firstDish.ImageKey); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("old file open error = %v, want not found", err)
	}
	oldURL := httptest.NewRecorder()
	handler.ServeHTTP(oldURL, httptest.NewRequest(http.MethodGet, first.ImageURL, nil))
	if oldURL.Code != http.StatusNotFound {
		t.Fatalf("old image URL status = %d, want 404", oldURL.Code)
	}
}

func newImageUploadRequest(t *testing.T, filename string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{
		"name": "image", "filename": filename,
	}))
	header.Set("Content-Type", "image/jpeg")
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(part, bytes.NewReader(content)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/dishes/d1/image", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

func samplePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var content bytes.Buffer
	if err := png.Encode(&content, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return content.Bytes()
}
