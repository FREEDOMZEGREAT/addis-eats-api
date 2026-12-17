package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/auth"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
)

type loginRequest struct {
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type tokenPair struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	User         struct {
		ID   string    `json:"id"`
		Role user.Role `json:"role"`
	} `json:"user"`
}

// login godoc
// @Summary Authenticate with a phone number and password
// @Tags authentication
// @Accept json
// @Produce json
// @Param credentials body LoginRequestSchema true "Login credentials"
// @Success 200 {object} TokenPairResponse
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /api/v1/auth/login [post]
func (app *application) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var input loginRequest
	if !app.decodeAuthRequest(w, r, &input) {
		return
	}

	u, err := app.users.Authenticate(input.Phone, input.Password)
	if errors.Is(err, user.ErrInvalidCredentials) {
		app.invalidCredentials(w, r)
		return
	}
	if err != nil {
		app.serverError(w, r, err)
		return
	}
	pair, err := app.auth.NewPair(u)
	if err != nil {
		app.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{"data": tokenPairFor(u, pair)})
}

// refresh godoc
// @Summary Rotate an access and refresh token pair
// @Tags authentication
// @Accept json
// @Produce json
// @Param refresh body RefreshRequestSchema true "Current refresh token"
// @Success 200 {object} TokenPairResponse
// @Failure 400 {object} ErrorResponse
// @Failure 401 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /api/v1/auth/refresh [post]
func (app *application) refresh(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var input refreshRequest
	if !app.decodeAuthRequest(w, r, &input) {
		return
	}

	record, err := app.auth.ConsumeRefreshToken(input.RefreshToken)
	if err != nil {
		app.invalidCredentials(w, r)
		return
	}
	u, err := app.users.ByID(record.UserID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			app.invalidCredentials(w, r)
			return
		}
		app.serverError(w, r, err)
		return
	}
	pair, err := app.auth.NewPair(u)
	if err != nil {
		app.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{"data": tokenPairFor(u, pair)})
}

func (app *application) decodeAuthRequest(w http.ResponseWriter, r *http.Request, destination any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		app.badRequest(w, r, "malformed JSON body")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		app.badRequest(w, r, "malformed JSON body")
		return false
	}
	return true
}

func tokenPairFor(u user.User, pair auth.Pair) tokenPair {
	result := tokenPair{
		AccessToken:  pair.AccessToken,
		TokenType:    "Bearer",
		ExpiresIn:    pair.ExpiresIn,
		RefreshToken: pair.RefreshToken,
	}
	result.User.ID = u.ID
	result.User.Role = u.Role
	return result
}
