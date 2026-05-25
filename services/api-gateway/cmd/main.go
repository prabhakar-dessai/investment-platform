package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"api-gateway/internal/cache"
	"api-gateway/internal/clients"
	"api-gateway/internal/handlers"
	"api-gateway/internal/logging"
	"api-gateway/internal/router"
	"api-gateway/internal/telemetry"
)

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func buildCache() (cache.Cache, time.Duration) {
	ttl := 24 * time.Hour
	if v, err := strconv.Atoi(getenv("CACHE_TTL_SECONDS", "86400")); err == nil && v > 0 {
		ttl = time.Duration(v) * time.Second
	}
	if getenv("CACHE_ENABLED", "true") != "true" {
		slog.Info("cache disabled via CACHE_ENABLED")
		return cache.Noop{}, ttl
	}
	addr := getenv("REDIS_ADDR", "")
	if addr == "" {
		slog.Warn("REDIS_ADDR unset; cache disabled")
		return cache.Noop{}, ttl
	}
	rc, err := cache.NewRedis(addr)
	if err != nil {
		slog.Warn("redis dial failed; cache disabled", "addr", addr, "err", err)
		return cache.Noop{}, ttl
	}
	slog.Info("cache enabled", "addr", addr, "ttl", ttl)
	return rc, ttl
}

func main() {
	logging.New("api-gateway")

	shutdownTelemetry, err := telemetry.Setup(
		context.Background(),
		getenv("OTEL_SERVICE_NAME", "api-gateway"),
		getenv("METRICS_ADDR", ":2112"),
	)
	if err != nil {
		slog.Error("telemetry init", "err", err)
		os.Exit(1)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTelemetry(ctx)
	}()

	simulationAddr := getenv("SIMULATION_SERVICE_ADDR", "localhost:9090")
	versionAddr    := getenv("VERSION_SERVICE_ADDR",    "localhost:9091")
	computeAddr    := getenv("COMPUTE_SERVICE_ADDR",    "localhost:9092")
	listenAddr     := getenv("HTTP_ADDR",               ":8080")

	c, err := clients.New(simulationAddr, versionAddr, computeAddr)
	if err != nil {
		slog.Error("dial downstream services", "err", err)
		os.Exit(1)
	}
	defer c.Close()

	cacheClient, cacheTTL := buildCache()

	simHandler   := handlers.NewSimulationHandler(c.Simulation)
	verHandler   := handlers.NewVersionHandler(c.Version, cacheClient)
	compHandler  := handlers.NewComputeHandler(c.Compute)
	execHandler  := handlers.NewExecuteHandler(c.Simulation, c.Version, c.Compute)
	loadHandler  := handlers.NewLoadHandler(c.Version, c.Compute, cacheClient, cacheTTL)
	readyHandler := handlers.NewReadyHandler(c.Conns)

	r := router.NewRouter(simHandler, verHandler, compHandler, execHandler, loadHandler, readyHandler)

	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", listenAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
		close(serveErr)
	}()

	select {
	case err := <-serveErr:
		if err != nil {
			slog.Error("server failed", "err", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		slog.Info("shutdown signal received, draining")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			slog.Error("graceful shutdown failed", "err", err)
			os.Exit(1)
		}
		slog.Info("shutdown complete")
	}
}
