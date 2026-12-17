package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoginReturnsNonCacheableTokenPairAndRefreshRotates(t *testing.T) {
	app := newTestApplication(t)
	handler := app.routes()

	loginResponse := httptest.NewRecorder()
	loginRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"phone":"+251 911 223344","password":"test-password"}`))
	handler.ServeHTTP(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d: %s", loginResponse.Code, http.StatusOK, loginResponse.Body.String())
	}
	if loginResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("login Cache-Control = %q, want no-store", loginResponse.Header().Get("Cache-Control"))
	}

	var loginBody struct {
		Data struct {
			AccessToken  string `json:"access_token"`
			TokenType    string `json:"token_type"`
			ExpiresIn    int    `json:"expires_in"`
			RefreshToken string `json:"refresh_token"`
			User         struct {
				ID   string `json:"id"`
				Role string `json:"role"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(loginResponse.Body.Bytes(), &loginBody); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if loginBody.Data.AccessToken == "" || loginBody.Data.RefreshToken == "" ||
		loginBody.Data.TokenType != "Bearer" || loginBody.Data.ExpiresIn != 900 ||
		loginBody.Data.User.ID != "test-customer" || loginBody.Data.User.Role != "customer" {
		t.Fatalf("unexpected login response: %#v", loginBody.Data)
	}
	if strings.Contains(loginResponse.Body.String(), "0911223344") ||
		strings.Contains(loginResponse.Body.String(), "test-password") {
		t.Fatal("login response exposed a phone number or password")
	}

	refreshResponse := httptest.NewRecorder()
	refreshRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh",
		strings.NewReader(`{"refresh_token":"`+loginBody.Data.RefreshToken+`"}`))
	handler.ServeHTTP(refreshResponse, refreshRequest)
	if refreshResponse.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, want %d: %s", refreshResponse.Code, http.StatusOK, refreshResponse.Body.String())
	}
	if refreshResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("refresh Cache-Control = %q, want no-store", refreshResponse.Header().Get("Cache-Control"))
	}
	var refreshBody struct {
		Data struct {
			RefreshToken string `json:"refresh_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(refreshResponse.Body.Bytes(), &refreshBody); err != nil {
		t.Fatalf("decode refresh response: %v", err)
	}
	if refreshBody.Data.RefreshToken == "" || refreshBody.Data.RefreshToken == loginBody.Data.RefreshToken {
		t.Fatal("refresh did not rotate the refresh token")
	}

	reuseResponse := httptest.NewRecorder()
	reuseRequest := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh",
		strings.NewReader(`{"refresh_token":"`+loginBody.Data.RefreshToken+`"}`))
	handler.ServeHTTP(reuseResponse, reuseRequest)
	if reuseResponse.Code != http.StatusUnauthorized {
		t.Fatalf("reused refresh token status = %d, want %d", reuseResponse.Code, http.StatusUnauthorized)
	}
}

func TestLoginDoesNotRevealWhetherPhoneExists(t *testing.T) {
	handler := newTestApplication(t).routes()
	responses := make([]*httptest.ResponseRecorder, 0, 2)
	for _, body := range []string{
		`{"phone":"0911223344","password":"wrong-password"}`,
		`{"phone":"0911999999","password":"wrong-password"}`,
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body)))
		responses = append(responses, response)
	}

	var messages [2]string
	for i, response := range responses {
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("login attempt %d status = %d, want %d", i, response.Code, http.StatusUnauthorized)
		}
		var body struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode failed-login response: %v", err)
		}
		messages[i] = body.Error.Message
	}
	if messages[0] != messages[1] {
		t.Fatalf("wrong-password message %q differs from unknown-phone message %q", messages[0], messages[1])
	}
}

func TestOrderWriteRoutesRejectMissingOrInvalidBearerTokens(t *testing.T) {
	handler := newTestApplication(t).routes()
	requests := []*http.Request{
		httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader("{}")),
		httptest.NewRequest(http.MethodPatch, "/api/v1/orders/order-1", strings.NewReader(`{"status":"accepted"}`)),
	}
	requests = append(requests,
		httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader("{}")),
		httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader("{}")),
		httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader("{}")),
	)
	requests[2].Header.Set("Authorization", "Bearer invalid.token.value")
	requests[3].Header.Set("Authorization", "Basic invalid")
	requests[4].Header.Add("Authorization", "Bearer invalid.token.value")
	requests[4].Header.Add("Authorization", "Bearer invalid.token.value")

	for i, request := range requests {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("request %d status = %d, want %d", i, response.Code, http.StatusUnauthorized)
		}
		if response.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Errorf("request %d missing Bearer challenge", i)
		}
		if !strings.Contains(strings.Join(response.Header().Values("Vary"), ","), "Authorization") {
			t.Errorf("request %d response does not vary by Authorization", i)
		}
		var body struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode unauthorized response: %v", err)
		}
		if body.Error.Message != "invalid or missing bearer token" {
			t.Errorf("request %d error message = %q", i, body.Error.Message)
		}
	}
}
