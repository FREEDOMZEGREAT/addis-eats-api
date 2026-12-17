package auth

import (
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
)

func TestAccessTokenRequiresExpectedClaimsAndSigningKey(t *testing.T) {
	service := newTestService(t, []byte("test-secret-with-at-least-32-bytes"))
	u := user.User{ID: "customer-1", Role: user.RoleCustomer}
	pair, err := service.NewPair(u)
	if err != nil {
		t.Fatal(err)
	}

	claims, err := service.VerifyAccessToken(pair.AccessToken)
	if err != nil {
		t.Fatalf("VerifyAccessToken() error = %v", err)
	}
	if claims.Subject != u.ID || claims.Role != u.Role ||
		claims.Issuer != Issuer || claims.Audience[0] != Audience {
		t.Fatalf("verified claims = %#v", claims)
	}
	if claims.ExpiresAt.Sub(claims.IssuedAt.Time) != AccessTokenLifetime {
		t.Fatalf("access token lifetime = %s", claims.ExpiresAt.Sub(claims.IssuedAt.Time))
	}

	wrongKeyService := newTestService(t, []byte("different-test-secret-with-32-bytes"))
	if _, err := wrongKeyService.VerifyAccessToken(pair.AccessToken); err != ErrInvalidToken {
		t.Fatalf("wrong-key verification error = %v, want ErrInvalidToken", err)
	}
}

func TestRefreshTokenRotationIsSingleUse(t *testing.T) {
	store := NewMemoryRefreshTokenStore()
	service, err := NewService([]byte("test-secret-with-at-least-32-bytes"), store)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := service.NewPair(user.User{ID: "customer-1", Role: user.RoleCustomer})
	if err != nil {
		t.Fatal(err)
	}
	for hash := range store.records {
		if hash == pair.RefreshToken || len(hash) != 64 {
			t.Fatalf("refresh store key is not a SHA-256 hash: %q", hash)
		}
	}

	record, err := service.ConsumeRefreshToken(pair.RefreshToken)
	if err != nil {
		t.Fatalf("ConsumeRefreshToken() error = %v", err)
	}
	if record.UserID != "customer-1" || time.Until(record.ExpiresAt) <= 0 {
		t.Fatalf("refresh record = %#v", record)
	}
	if _, err := service.ConsumeRefreshToken(pair.RefreshToken); err != ErrInvalidToken {
		t.Fatalf("reused refresh token error = %v, want ErrInvalidToken", err)
	}
}

func TestRefreshTokenCanOnlyBeConsumedOnceConcurrently(t *testing.T) {
	service := newTestService(t, []byte("test-secret-with-at-least-32-bytes"))
	pair, err := service.NewPair(user.User{ID: "customer-1", Role: user.RoleCustomer})
	if err != nil {
		t.Fatal(err)
	}

	const attempts = 16
	start := make(chan struct{})
	results := make(chan error, attempts)
	var workers sync.WaitGroup
	workers.Add(attempts)
	for range attempts {
		go func() {
			defer workers.Done()
			<-start
			_, err := service.ConsumeRefreshToken(pair.RefreshToken)
			results <- err
		}()
	}
	close(start)
	workers.Wait()
	close(results)

	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if err != ErrInvalidToken {
			t.Fatalf("concurrent refresh error = %v, want ErrInvalidToken", err)
		}
	}
	if successes != 1 {
		t.Fatalf("refresh token was consumed %d times concurrently, want once", successes)
	}
}

func TestExpiredRefreshTokenIsRejected(t *testing.T) {
	store := NewMemoryRefreshTokenStore()
	service, err := NewService([]byte("test-secret-with-at-least-32-bytes"), store)
	if err != nil {
		t.Fatal(err)
	}
	raw := "rt_expired"
	if err := store.Create(hashRefreshToken(raw), RefreshRecord{
		UserID:    "customer-1",
		ExpiresAt: time.Now().Add(-time.Second),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConsumeRefreshToken(raw); err != ErrInvalidToken {
		t.Fatalf("expired refresh token error = %v, want ErrInvalidToken", err)
	}
}

func TestAccessTokenRejectsWrongIssuerAudienceExpiry(t *testing.T) {
	secret := []byte("test-secret-with-at-least-32-bytes")
	service := newTestService(t, secret)
	now := time.Now().UTC()
	for name, registered := range map[string]jwt.RegisteredClaims{
		"wrong issuer": {
			Issuer:    "other-service",
			Subject:   "customer-1",
			Audience:  jwt.ClaimStrings{Audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		},
		"wrong audience": {
			Issuer:    Issuer,
			Subject:   "customer-1",
			Audience:  jwt.ClaimStrings{"other-clients"},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		},
		"expired": {
			Issuer:    Issuer,
			Subject:   "customer-1",
			Audience:  jwt.ClaimStrings{Audience},
			IssuedAt:  jwt.NewNumericDate(now.Add(-time.Hour)),
			ExpiresAt: jwt.NewNumericDate(now.Add(-time.Minute)),
		},
		"missing expiry": {
			Issuer:   Issuer,
			Subject:  "customer-1",
			Audience: jwt.ClaimStrings{Audience},
			IssuedAt: jwt.NewNumericDate(now),
		},
	} {
		t.Run(name, func(t *testing.T) {
			token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
				Role:             user.RoleCustomer,
				RegisteredClaims: registered,
			}).SignedString(secret)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := service.VerifyAccessToken(token); err != ErrInvalidToken {
				t.Fatalf("VerifyAccessToken() error = %v, want ErrInvalidToken", err)
			}
		})
	}
}

func TestAccessTokenRejectsUnapprovedAlgorithm(t *testing.T) {
	secret := []byte("test-secret-with-at-least-32-bytes")
	service := newTestService(t, secret)
	now := time.Now().UTC()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS384, Claims{
		Role: user.RoleCustomer,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    Issuer,
			Subject:   "customer-1",
			Audience:  jwt.ClaimStrings{Audience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		},
	}).SignedString(secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.VerifyAccessToken(token); err != ErrInvalidToken {
		t.Fatalf("VerifyAccessToken() error = %v, want ErrInvalidToken", err)
	}
}

func TestNewServiceRejectsShortSecret(t *testing.T) {
	if _, err := NewService([]byte("too-short"), NewMemoryRefreshTokenStore()); err == nil {
		t.Fatal("NewService() accepted a short JWT secret")
	}
}

func newTestService(t *testing.T, secret []byte) *Service {
	t.Helper()
	service, err := NewService(secret, NewMemoryRefreshTokenStore())
	if err != nil {
		t.Fatal(err)
	}
	return service
}
