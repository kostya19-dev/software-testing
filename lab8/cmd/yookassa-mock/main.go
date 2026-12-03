package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"lab8/internal/mock"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck(env("MOCK_ADDRESS", ":8080")))
	}

	ttl, err := time.ParseDuration(env("MOCK_PAYMENT_TTL", "1h"))
	if err != nil {
		logger.Error("MOCK_PAYMENT_TTL", "error", err)
		os.Exit(2)
	}
	cfg := mock.Config{
		ShopID:     env("MOCK_SHOP_ID", "100500"),
		SecretKey:  env("MOCK_SECRET_KEY", "test_mock_secret_key"),
		PublicURL:  env("MOCK_PUBLIC_URL", "http://localhost:9095"),
		Latency:    milliseconds("MOCK_LATENCY_MS"),
		Jitter:     milliseconds("MOCK_JITTER_MS"),
		PaymentTTL: ttl,
		Logger:     logger,
	}
	server := &http.Server{
		Addr:              env("MOCK_ADDRESS", ":8080"),
		Handler:           mock.New(cfg),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()

	logger.Info("yookassa mock listening", "address", server.Addr, "public_url", cfg.PublicURL,
		"shop_id", cfg.ShopID, "latency", cfg.Latency, "jitter", cfg.Jitter)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func milliseconds(name string) time.Duration {
	ms, _ := strconv.Atoi(os.Getenv(name))
	return time.Duration(max(ms, 0)) * time.Millisecond
}

func healthcheck(address string) int {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return 1
	}
	client := http.Client{Timeout: 2 * time.Second}
	response, err := client.Get("http://127.0.0.1:" + port + "/health")
	if err != nil {
		return 1
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
