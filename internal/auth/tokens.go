package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
)

const (
	Issuer               = "addis-eats-api"
	Audience             = "addis-eats-clients"
	AccessTokenLifetime  = 15 * time.Minute
	RefreshTokenLifetime = 7 * 24 * time.Hour
)

var ErrInvalidToken = errors.New("invalid token")

type Claims struct {
	Role user.Role `json:"role"`
	jwt.RegisteredClaims
}

type Pair struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
}

type RefreshRecord struct {
	UserID    string
	ExpiresAt time.Time
}

type RefreshTokenStore interface {
	Create(hash string, record RefreshRecord) error
	Consume(hash string, now time.Time) (RefreshRecord, error)
}

type Service struct {
	secret []byte
	store  RefreshTokenStore
}

func NewService(secret []byte, store RefreshTokenStore) (*Service, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT secret must be at least 32 bytes")
	}
	if store == nil {
		return nil, errors.New("refresh token store is required")
	}
	return &Service{secret: append([]byte(nil), secret...), store: store}, nil
}

func (s *Service) NewPair(u user.User) (Pair, error) {
	if u.ID == "" || !u.Role.Valid() {
		return Pair{}, errors.New("user identity is incomplete")
	}

	now := time.Now().UTC()
	claims := Claims{
		Role: u.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    Issuer,
			Subject:   u.ID,
			Audience:  jwt.ClaimStrings{Audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenLifetime)),
		},
	}
	accessToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return Pair{}, fmt.Errorf("sign access token: %w", err)
	}

	refreshToken, err := newRefreshToken()
	if err != nil {
		return Pair{}, fmt.Errorf("generate refresh token: %w", err)
	}
	if err := s.store.Create(hashRefreshToken(refreshToken), RefreshRecord{
		UserID:    u.ID,
		ExpiresAt: now.Add(RefreshTokenLifetime),
	}); err != nil {
		return Pair{}, fmt.Errorf("store refresh token: %w", err)
	}

	return Pair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int(AccessTokenLifetime.Seconds()),
	}, nil
}

func (s *Service) VerifyAccessToken(raw string) (Claims, error) {
	if raw == "" || len(raw) > 4096 {
		return Claims{}, ErrInvalidToken
	}
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, ErrInvalidToken
		}
		return s.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(Issuer),
		jwt.WithAudience(Audience),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30*time.Second),
	)
	if err != nil || token == nil || !token.Valid || claims.Subject == "" || !claims.Role.Valid() {
		return Claims{}, ErrInvalidToken
	}
	return *claims, nil
}

func (s *Service) ConsumeRefreshToken(raw string) (RefreshRecord, error) {
	if !strings.HasPrefix(raw, "rt_") || len(raw) > 128 {
		return RefreshRecord{}, ErrInvalidToken
	}
	record, err := s.store.Consume(hashRefreshToken(raw), time.Now())
	if err != nil {
		return RefreshRecord{}, ErrInvalidToken
	}
	return record, nil
}

func newRefreshToken() (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return "rt_" + base64.RawURLEncoding.EncodeToString(random), nil
}

func hashRefreshToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
