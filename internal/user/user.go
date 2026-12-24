package user

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/validator"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrNotFound           = errors.New("user not found")
)

type Role string

const (
	RoleCustomer   Role = "customer"
	RoleCourier    Role = "courier"
	RoleRestaurant Role = "restaurant"
)

func (r Role) Valid() bool {
	return r == RoleCustomer || r == RoleCourier || r == RoleRestaurant
}

type Phone string

func (Phone) String() string {
	return "[REDACTED]"
}

func (Phone) LogValue() slog.Value {
	return slog.StringValue("[REDACTED]")
}

type User struct {
	ID                      string          `json:"id"`
	Phone                   Phone           `json:"-"`
	Role                    Role            `json:"role"`
	Email                   string          `json:"-"`
	NotificationPreferences map[string]bool `json:"-"`
	passwordHash            []byte
}

func (u User) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("id", u.ID),
		slog.String("role", string(u.Role)),
	)
}

func (u User) String() string {
	return fmt.Sprintf("User{ID:%q, Role:%q}", u.ID, u.Role)
}

func (u User) GoString() string {
	return u.String()
}

type Seed struct {
	ID                      string
	Phone                   string
	Role                    Role
	Password                string
	Email                   string
	NotificationPreferences map[string]bool
}

type Store interface {
	Authenticate(phone, password string) (User, error)
	ByID(id string) (User, error)
}

type MemoryStore struct {
	mu        sync.RWMutex
	byPhone   map[string]User
	byID      map[string]User
	dummyHash []byte
}

func NewMemoryStore(seeds []Seed) (*MemoryStore, error) {
	randomPassword := make([]byte, 32)
	if _, err := rand.Read(randomPassword); err != nil {
		return nil, fmt.Errorf("generate dummy password: %w", err)
	}
	dummyHash, err := bcrypt.GenerateFromPassword(randomPassword, bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash dummy password: %w", err)
	}

	store := &MemoryStore{
		byPhone:   make(map[string]User, len(seeds)),
		byID:      make(map[string]User, len(seeds)),
		dummyHash: dummyHash,
	}
	for _, seed := range seeds {
		phone := NormalizePhone(seed.Phone)
		if seed.ID == "" || !validator.Matches(phone, validator.PhoneRx) || !seed.Role.Valid() ||
			len(seed.Password) < 8 || len(seed.Password) > 72 {
			return nil, errors.New("invalid user seed")
		}
		if seed.Email != "" && !validEmail(seed.Email) {
			return nil, errors.New("invalid user seed email")
		}
		if _, exists := store.byPhone[phone]; exists {
			return nil, errors.New("duplicate seeded user phone")
		}
		if _, exists := store.byID[seed.ID]; exists {
			return nil, errors.New("duplicate seeded user ID")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(seed.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, fmt.Errorf("hash seeded user password: %w", err)
		}
		u := User{
			ID:                      seed.ID,
			Phone:                   Phone(phone),
			Role:                    seed.Role,
			Email:                   seed.Email,
			NotificationPreferences: clonePreferences(seed.NotificationPreferences),
			passwordHash:            hash,
		}
		store.byPhone[phone] = u
		store.byID[u.ID] = u
	}
	return store, nil
}

func (s *MemoryStore) Authenticate(phone, password string) (User, error) {
	normalizedPhone := NormalizePhone(phone)
	s.mu.RLock()
	u, found := s.byPhone[normalizedPhone]
	hash := s.dummyHash
	if found && len(password) <= 72 {
		hash = u.passwordHash
	} else {
		found = false
	}
	s.mu.RUnlock()

	passwordBytes := []byte(password)
	if len(passwordBytes) > 72 {
		passwordBytes = make([]byte, 72)
	}
	compareErr := bcrypt.CompareHashAndPassword(hash, passwordBytes)
	if !found || compareErr != nil {
		return User{}, ErrInvalidCredentials
	}
	return clone(u), nil
}

func (s *MemoryStore) ByID(id string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.byID[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return clone(u), nil
}

func NormalizePhone(phone string) string {
	phone = strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(phone))
	phone = strings.TrimPrefix(phone, "+251")
	phone = strings.TrimPrefix(phone, "251")
	if !strings.HasPrefix(phone, "0") && len(phone) == 9 {
		phone = "0" + phone
	}
	return phone
}

func clone(u User) User {
	u.passwordHash = append([]byte(nil), u.passwordHash...)
	u.NotificationPreferences = clonePreferences(u.NotificationPreferences)
	return u
}

func clonePreferences(preferences map[string]bool) map[string]bool {
	if preferences == nil {
		return nil
	}
	cloned := make(map[string]bool, len(preferences))
	for key, enabled := range preferences {
		cloned[key] = enabled
	}
	return cloned
}

func (u User) WantsNotification(template string) bool {
	if enabled, configured := u.NotificationPreferences[template]; configured {
		return enabled
	}
	return true
}

func validEmail(value string) bool {
	if strings.ContainsAny(value, "\r\n") {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value
}
