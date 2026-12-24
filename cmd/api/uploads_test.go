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
	"sync"
	"testing"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/storage"
)

func TestUploadAndServeDishImage(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()
	imageBytes := testPNG(t, 3, 2)

	request := imageUploadRequest(t, "/api/v1/dishes/d1/image", "../../dish.png", imageBytes)
	withUserAuth(t, app, request, "seed-restaurant")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("upload status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}

	var uploaded struct {
		Data menu.Dish `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	if uploaded.Data.ImageURL == "" || strings.Contains(uploaded.Data.ImageURL, "../../") {
		t.Fatalf("unsafe or missing image URL: %q", uploaded.Data.ImageURL)
	}
	if strings.Contains(response.Body.String(), "image_key") || strings.Contains(response.Body.String(), "image_type") {
		t.Fatalf("private image storage fields leaked in response: %s", response.Body.String())
	}

	storedDish, err := app.dishes.ByID("d1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(storedDish.ImageKey, "dishes/") ||
		strings.Contains(storedDish.ImageKey, "dish.png") || storedDish.ImageType != "image/png" {
		t.Fatalf("dish image metadata = %#v", storedDish)
	}
	listResponse := httptest.NewRecorder()
	handler.ServeHTTP(listResponse, httptest.NewRequest(http.MethodGet, "/api/v1/dishes", nil))
	var listed struct {
		Data []menu.Dish `json:"data"`
	}
	if err := json.Unmarshal(listResponse.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	foundImageURL := false
	for _, dish := range listed.Data {
		if dish.ID == "d1" && dish.ImageURL == uploaded.Data.ImageURL {
			foundImageURL = true
		}
	}
	if !foundImageURL {
		t.Fatalf("dish collection omitted uploaded image URL: %s", listResponse.Body.String())
	}
	imageResponse := httptest.NewRecorder()
	handler.ServeHTTP(imageResponse, httptest.NewRequest(http.MethodGet, uploaded.Data.ImageURL, nil))
	if imageResponse.Code != http.StatusOK {
		t.Fatalf("GET image status = %d, want %d: %s", imageResponse.Code, http.StatusOK, imageResponse.Body.String())
	}
	if imageResponse.Header().Get("Content-Type") != "image/png" ||
		imageResponse.Header().Get("X-Content-Type-Options") != "nosniff" ||
		imageResponse.Header().Get("Cache-Control") != "public, max-age=86400, immutable" {
		t.Fatalf("image response headers = %#v", imageResponse.Header())
	}
	if !bytes.Equal(imageResponse.Body.Bytes(), imageBytes) {
		t.Fatal("served image differs from uploaded bytes")
	}
}

func TestUploadRejectsSpoofedTypeOversizedBodyAndForeignDish(t *testing.T) {
	tests := []struct {
		name       string
		userID     string
		maxBytes   int64
		filename   string
		content    []byte
		wantStatus int
	}{
		{name: "spoofed content type", userID: "seed-restaurant", maxBytes: defaultMaxUploadBytes, filename: "script.jpg", content: []byte("not an image"), wantStatus: http.StatusUnprocessableEntity},
		{name: "request too large", userID: "seed-restaurant", maxBytes: defaultMaxUploadBytes, filename: "large.png", content: bytes.Repeat([]byte("x"), 6<<20), wantStatus: http.StatusBadRequest},
		{name: "other restaurant dish", userID: "other-restaurant", maxBytes: defaultMaxUploadBytes, filename: "dish.png", content: testPNG(t, 1, 1), wantStatus: http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := newTestApplication(t)
			app.config.maxUploadBytes = test.maxBytes
			request := imageUploadRequest(t, "/api/v1/dishes/d1/image", test.filename, test.content)
			withUserAuth(t, app, request, test.userID)
			response := httptest.NewRecorder()
			app.routes().ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("upload status = %d, want %d: %s", response.Code, test.wantStatus, response.Body.String())
			}
			if test.wantStatus == http.StatusUnprocessableEntity &&
				!strings.Contains(response.Body.String(), `"image"`) {
				t.Fatalf("validation response does not identify image field: %s", response.Body.String())
			}
		})
	}
}

func TestDishImageUploadRequiresAuthentication(t *testing.T) {
	handler := newTestApplication(t).routes()
	request := imageUploadRequest(t, "/api/v1/dishes/d1/image", "dish.png", testPNG(t, 1, 1))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated upload status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestReplacingDishImageRemovesPreviousFile(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()
	upload := func(imageBytes []byte) menu.Dish {
		t.Helper()
		request := imageUploadRequest(t, "/api/v1/dishes/d1/image", "dish.png", imageBytes)
		withUserAuth(t, app, request, "seed-restaurant")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("upload status = %d: %s", response.Code, response.Body.String())
		}
		var body struct {
			Data menu.Dish `json:"data"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Data
	}

	first := upload(testPNG(t, 2, 2))
	firstDish, err := app.dishes.ByID("d1")
	if err != nil {
		t.Fatal(err)
	}
	second := upload(testPNG(t, 4, 3))
	if first.ImageURL == second.ImageURL {
		t.Fatal("replacement did not issue a new versioned image URL")
	}
	if _, err := app.files.Open(context.Background(), firstDish.ImageKey); !errors.Is(err, storage.ErrNotFound) {
		t.Fatal("previous image file remains after replacement")
	}
	current, err := app.dishes.ByID("d1")
	if err != nil {
		t.Fatal(err)
	}
	if current.ImageURL != second.ImageURL {
		t.Fatalf("dish image URL = %q, want %q", current.ImageURL, second.ImageURL)
	}
	oldURLResponse := httptest.NewRecorder()
	handler.ServeHTTP(oldURLResponse, httptest.NewRequest(http.MethodGet, first.ImageURL, nil))
	if oldURLResponse.Code != http.StatusNotFound {
		t.Fatalf("old image URL status = %d, want 404", oldURLResponse.Code)
	}
}

func TestUploadCleansUpFileWhenDishUpdateFails(t *testing.T) {
	app := newTestApplication(t)
	root := t.TempDir()
	files, err := storage.NewLocalStore(root)
	if err != nil {
		t.Fatal(err)
	}
	app.files = files
	app.dishes = dishSetImageFailureStore{DishStore: app.dishes}

	request := imageUploadRequest(t, "/api/v1/dishes/d1/image", "dish.png", testPNG(t, 2, 2))
	withUserAuth(t, app, request, "seed-restaurant")
	response := httptest.NewRecorder()
	app.routes().ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("upload status = %d, want %d: %s", response.Code, http.StatusInternalServerError, response.Body.String())
	}

	var storedFiles int
	err = filepath.WalkDir(root, func(_ string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			storedFiles++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if storedFiles != 0 {
		t.Fatalf("failed dish update left %d file(s) in storage", storedFiles)
	}
}

func TestConcurrentImageReplacementsLeaveOnlyCurrentImage(t *testing.T) {
	app := newTestApplication(t)
	root := t.TempDir()
	files, err := storage.NewLocalStore(root)
	if err != nil {
		t.Fatal(err)
	}
	app.files = files
	handler := app.routes()

	const concurrentUploads = 6
	var uploads sync.WaitGroup
	for range concurrentUploads {
		uploads.Add(1)
		go func() {
			defer uploads.Done()
			request := imageUploadRequest(t, "/api/v1/dishes/d1/image", "dish.png", testPNG(t, 2, 2))
			withUserAuth(t, app, request, "seed-restaurant")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusOK {
				t.Errorf("concurrent upload status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
			}
		}()
	}
	uploads.Wait()

	storedFiles := 0
	err = filepath.WalkDir(root, func(_ string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			storedFiles++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if storedFiles != 1 {
		t.Fatalf("concurrent replacements left %d files, want only the current image", storedFiles)
	}
}

func imageUploadRequest(t *testing.T, path, filename string, content []byte) *http.Request {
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
	request := httptest.NewRequest(http.MethodPost, path, &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

type dishSetImageFailureStore struct {
	menu.DishStore
}

func (dishSetImageFailureStore) SetImage(string, string, string, string, string) (menu.Dish, string, error) {
	return menu.Dish{}, "", errors.New("test dish update failure")
}

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return imageBytes.Bytes()
}
