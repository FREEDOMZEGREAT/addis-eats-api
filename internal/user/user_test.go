package user

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestAuthenticateNormalizesPhoneAndHidesSensitiveFields(t *testing.T) {
	store, err := NewMemoryStore([]Seed{{
		ID:       "customer-1",
		Phone:    "0911223344",
		Role:     RoleCustomer,
		Password: "test-password",
	}})
	if err != nil {
		t.Fatal(err)
	}

	got, err := store.Authenticate("+251 911 223344", "test-password")
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if got.ID != "customer-1" || got.Role != RoleCustomer {
		t.Fatalf("Authenticate() = %#v", got)
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"id":"customer-1","role":"customer"}` {
		t.Fatalf("serialized user contains unexpected fields: %s", encoded)
	}

	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("user", "user", got)
	formatted := fmt.Sprintf("%v %#v", got, got)
	if strings.Contains(logs.String(), "0911223344") ||
		strings.Contains(logs.String(), string(got.passwordHash)) ||
		strings.Contains(formatted, "0911223344") ||
		strings.Contains(formatted, string(got.passwordHash)) {
		t.Fatalf("structured user log exposed private fields: %s", logs.String())
	}
}

func TestUnknownPhoneAndWrongPasswordShareAuthenticationError(t *testing.T) {
	store, err := NewMemoryStore([]Seed{{
		ID:       "customer-1",
		Phone:    "0911223344",
		Role:     RoleCustomer,
		Password: "test-password",
	}})
	if err != nil {
		t.Fatal(err)
	}
	_, wrongPasswordErr := store.Authenticate("0911223344", "wrong-password")
	_, unknownPhoneErr := store.Authenticate("0911999999", "wrong-password")
	if !errors.Is(wrongPasswordErr, ErrInvalidCredentials) ||
		!errors.Is(unknownPhoneErr, ErrInvalidCredentials) ||
		wrongPasswordErr != unknownPhoneErr {
		t.Fatalf("wrong-password error = %v, unknown-phone error = %v", wrongPasswordErr, unknownPhoneErr)
	}
}

func TestEmailAndNotificationPreferencesAreOptionalAndPrivate(t *testing.T) {
	store, err := NewMemoryStore([]Seed{{
		ID:                      "customer-1",
		Phone:                   "0911223344",
		Role:                    RoleCustomer,
		Password:                "test-password",
		Email:                   "customer@example.test",
		NotificationPreferences: map[string]bool{"order.confirmed": false},
	}})
	if err != nil {
		t.Fatal(err)
	}
	customer, err := store.ByID("customer-1")
	if err != nil {
		t.Fatal(err)
	}
	if customer.WantsNotification("order.confirmed") || !customer.WantsNotification("order.delivered") {
		t.Fatal("notification preference override or default is incorrect")
	}
	customer.NotificationPreferences["order.confirmed"] = true
	stored, err := store.ByID("customer-1")
	if err != nil {
		t.Fatal(err)
	}
	if stored.WantsNotification("order.confirmed") {
		t.Fatal("caller mutation changed stored notification preferences")
	}
	encoded, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), stored.Email) || strings.Contains(string(encoded), "NotificationPreferences") {
		t.Fatalf("private notification settings leaked in user JSON: %s", encoded)
	}
}

func TestUserSeedRejectsMalformedEmail(t *testing.T) {
	_, err := NewMemoryStore([]Seed{{
		ID:       "customer-1",
		Phone:    "0911223344",
		Role:     RoleCustomer,
		Password: "test-password",
		Email:    "customer@example.test\r\nBcc:attacker@example.test",
	}})
	if err == nil {
		t.Fatal("malformed email seed was accepted")
	}
}
