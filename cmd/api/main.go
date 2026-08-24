package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/maoni/backend-takehome/internal/api"
	"github.com/maoni/backend-takehome/internal/auth"
	cachepkg "github.com/maoni/backend-takehome/internal/cache"
	"github.com/maoni/backend-takehome/internal/config"
	"github.com/maoni/backend-takehome/internal/payments"
	"github.com/maoni/backend-takehome/internal/rediscache"
	"github.com/maoni/backend-takehome/internal/service"
	"github.com/maoni/backend-takehome/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	cfg := config.Load()
	st := store.NewMemoryStore()

	var businessCache cachepkg.BusinessCache = cachepkg.NoopBusinessCache{}
	rc := rediscache.New(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	redisConnected := false
	pingCtx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	err := rc.Ping(pingCtx)
	cancel()
	if err != nil {
		logger.Warn("redis unavailable; continuing without cache", "address", cfg.RedisAddr, "error", err)
		_ = rc.Close()
	} else {
		redisConnected = true
		businessCache = rc
		defer rc.Close()
		logger.Info("redis connected", "address", cfg.RedisAddr)
	}

	redisHealthy := func() bool {
		if !redisConnected {
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		return rc.Ping(ctx) == nil
	}

	httpClient := &http.Client{Timeout: cfg.PaystackTimeout}
	google := &auth.GoogleVerifier{ClientID: cfg.GoogleClientID, TokenInfoURL: cfg.GoogleTokenInfoURL, HTTPClient: httpClient}
	paystack := &payments.PaystackClient{SecretKey: cfg.PaystackSecretKey, BaseURL: cfg.PaystackBaseURL, HTTPClient: httpClient}

	srv := api.New(
		&service.BusinessService{Store: st, Cache: businessCache, CacheTTL: cfg.RedisBusinessTTL, Logger: logger},
		&service.AuthService{Store: st, Verifier: google},
		&service.SubscriptionService{Store: st, Provider: paystack, Logger: logger},
		redisHealthy,
		cfg.AllowedOrigins,
		logger,
	)
	srv.Echo.Server.ReadHeaderTimeout = 5 * time.Second
	srv.Echo.Server.ReadTimeout = 10 * time.Second
	srv.Echo.Server.WriteTimeout = 10 * time.Second

	logger.Info("api starting", "port", cfg.Port)
	if err := srv.Echo.Start(":" + cfg.Port); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("api stopped unexpectedly", "error", err)
		os.Exit(1)
	}
}
