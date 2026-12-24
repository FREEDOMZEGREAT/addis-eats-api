package main

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/auth"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/menu"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/notify"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/order"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/storage"
	"github.com/FREEDOMZEGREAT/addis-eats-api/internal/user"
)

const defaultMaxUploadBytes int64 = 5 << 20

type application struct {
	logger       *slog.Logger
	config       config
	dishes       menu.DishStore
	orders       order.Store
	users        user.Store
	auth         *auth.Service
	files        storage.Store
	notifier     notify.Notifier
	dispatcher   *notify.Dispatcher
	backgroundWG sync.WaitGroup
}

type config struct {
	origins        []string
	maxUploadBytes int64
}

// @title Addis Eats API
// @version 1.0
// @description Food delivery API for Addis Ababa.
// @host localhost:8080
// @BasePath /
// @securityDefinitions.apikey BearerAuth
// @description Enter "Bearer" followed by a space and the access token.
// @in header
// @name Authorization
func main() {
	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "development"
	}
	logger := newLogger(os.Stdout, env)

	jwtSecret := []byte(os.Getenv("JWT_SECRET"))
	if len(jwtSecret) < 32 {
		logger.Error("JWT_SECRET must contain at least 32 bytes")
		os.Exit(1)
	}
	seeds, err := seededUsersFromEnv()
	if err != nil {
		logger.Error("authentication seed configuration is invalid", "err", err)
		os.Exit(1)
	}
	users, err := user.NewMemoryStore(seeds)
	if err != nil {
		logger.Error("authentication seed configuration is invalid", "err", err)
		os.Exit(1)
	}
	authService, err := auth.NewService(jwtSecret, auth.NewMemoryRefreshTokenStore())
	if err != nil {
		logger.Error("authentication configuration is invalid", "err", err)
		os.Exit(1)
	}
	maxUploadBytes := defaultMaxUploadBytes
	if value := os.Getenv("MAX_UPLOAD_BYTES"); value != "" {
		maxUploadBytes, err = strconv.ParseInt(value, 10, 64)
		if err != nil || maxUploadBytes < 1 || maxUploadBytes > defaultMaxUploadBytes {
			logger.Error("MAX_UPLOAD_BYTES must be between 1 and 5242880")
			os.Exit(1)
		}
	}
	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "uploads"
	}
	files, err := storage.NewLocalStore(uploadDir)
	if err != nil {
		logger.Error("upload storage configuration is invalid", "err", err)
		os.Exit(1)
	}
	var notifier notify.Notifier
	smtpHost := os.Getenv("SMTP_HOST")
	if smtpHost == "" {
		notifier = notify.NewLogNotifier(logger)
	} else {
		smtpPort := os.Getenv("SMTP_PORT")
		if smtpPort == "" {
			smtpPort = "587"
		}
		port, portErr := strconv.Atoi(smtpPort)
		if portErr != nil || port < 1 || port > 65535 {
			logger.Error("SMTP_PORT must be between 1 and 65535")
			os.Exit(1)
		}
		smtpNotifier, smtpErr := notify.NewSMTPNotifier(notify.SMTPConfig{
			Address:  net.JoinHostPort(smtpHost, smtpPort),
			Host:     smtpHost,
			Username: os.Getenv("SMTP_USERNAME"),
			Password: os.Getenv("SMTP_PASSWORD"),
			From:     os.Getenv("SMTP_FROM"),
		})
		if smtpErr != nil {
			logger.Error("SMTP configuration is invalid", "err", smtpErr)
			os.Exit(1)
		}
		notifier = smtpNotifier
	}
	dispatcher, err := notify.NewDispatcher(notifier, logger)
	if err != nil {
		logger.Error("notification configuration is invalid", "err", err)
		os.Exit(1)
	}

	app := &application{
		logger: logger,
		config: config{
			origins:        parseOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")),
			maxUploadBytes: maxUploadBytes,
		},
		dishes:     menu.NewMemoryStore(),
		orders:     order.NewMemoryStore(),
		users:      users,
		auth:       authService,
		files:      files,
		notifier:   notifier,
		dispatcher: dispatcher,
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
