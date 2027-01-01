package main

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"Seud-Behru/addis-eats-capstone/internal/auth"
	"Seud-Behru/addis-eats-capstone/internal/store"
	"Seud-Behru/addis-eats-capstone/internal/stream"
	"Seud-Behru/addis-eats-capstone/internal/upload"
)

type application struct {
	logger        *slog.Logger
	store         *store.MemoryStore
	tokens        *auth.TokenManager
	uploads       *upload.Service
	broker        *stream.Broker
	allowedOrigin string
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	port := envOrDefault("PORT", "8080")
	uploadDir := envOrDefault("UPLOAD_DIR", "uploads")
	allowedOrigin := envOrDefault("ALLOWED_ORIGIN", "http://localhost:3000")

	secret := []byte(os.Getenv("JWT_SECRET"))
	if len(secret) < 16 {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			logger.Error("failed to generate ephemeral JWT secret", slog.Any("error", err))
			os.Exit(1)
		}
		logger.Warn("JWT_SECRET not set or shorter than 16 bytes; using ephemeral random secret")
	}

	memStore := store.NewMemoryStore()
	if err := memStore.Seed(); err != nil {
		logger.Error("failed to seed store", slog.Any("error", err))
		os.Exit(1)
	}

	tokenMgr, err := auth.NewTokenManager(secret, auth.DefaultAccessTokenTTL)
	if err != nil {
		logger.Error("failed to initialize token manager", slog.Any("error", err))
		os.Exit(1)
	}

	uploadSvc, err := upload.NewService(uploadDir)
	if err != nil {
		logger.Error("failed to initialize upload service", slog.Any("error", err))
		os.Exit(1)
	}

	app := &application{
		logger:        logger,
		store:         memStore,
		tokens:        tokenMgr,
		uploads:       uploadSvc,
		broker:        stream.NewBroker(),
		allowedOrigin: allowedOrigin,
	}

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      app.routes(),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting Addis Eats API server", slog.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("server error", slog.Any("error", err))
			os.Exit(1)
		}
	case sig := <-stop:
		logger.Info("shutting down gracefully", slog.String("signal", sig.String()))
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			logger.Error("graceful shutdown failed", slog.Any("error", err))
			os.Exit(1)
		}
	}
	logger.Info("server stopped")
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
