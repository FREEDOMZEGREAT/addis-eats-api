package main

import (
	"fmt"
	"os"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
)

func seededUsersFromEnv() ([]user.Seed, error) {
	seeds := []user.Seed{
		{ID: "seed-customer", Role: user.RoleCustomer},
		{ID: "seed-courier", Role: user.RoleCourier},
		{ID: "seed-restaurant", Role: user.RoleRestaurant},
	}
	envNames := [][2]string{
		{"SEED_CUSTOMER_PHONE", "SEED_CUSTOMER_PASSWORD"},
		{"SEED_COURIER_PHONE", "SEED_COURIER_PASSWORD"},
		{"SEED_RESTAURANT_PHONE", "SEED_RESTAURANT_PASSWORD"},
	}
	emailNames := []string{"SEED_CUSTOMER_EMAIL", "SEED_COURIER_EMAIL", "SEED_RESTAURANT_EMAIL"}
	for i, names := range envNames {
		seeds[i].Phone = os.Getenv(names[0])
		seeds[i].Password = os.Getenv(names[1])
		seeds[i].Email = os.Getenv(emailNames[i])
		if seeds[i].Phone == "" || seeds[i].Password == "" {
			return nil, fmt.Errorf("%s and %s must be set", names[0], names[1])
		}
	}
	return seeds, nil
}
