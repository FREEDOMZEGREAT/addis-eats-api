package main

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
)

type application struct {
	logger *slog.Logger
	config config
	dishes menu.DishReader
	orders order.Store
}

type config struct {
	origins []string
}

// @title Addis Eats API
// @version 1.0
// @description Food delivery API for Addis Ababa.
// @host localhost:8080
// @BasePath /
func main() {
	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "development"
	}
	logger := newLogger(os.Stdout, env)

	app := &application{
		logger: logger,
		config: config{
			origins: parseOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")),
		},
		dishes: menu.NewMemoryStore(),
		orders: order.NewMemoryStore(),
	}

	srv := &http.Server{
		Addr:         ":8080",
		Handler:      app.routes(),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  time.Minute,
	}

	logger.Info("server starting", "addr", srv.Addr, "env", env)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func newLogger(output io.Writer, env string) *slog.Logger {
	options := &slog.HandlerOptions{Level: slog.LevelInfo}
	if env == "development" {
		options.Level = slog.LevelDebug
		return slog.New(slog.NewTextHandler(output, options))
	}
	return slog.New(slog.NewJSONHandler(output, options))
}
