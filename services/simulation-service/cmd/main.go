package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"simulation-service/internal/database"
	"simulation-service/internal/logging"
	pb "simulation-service/internal/pb"
	"simulation-service/internal/repositories"
	"simulation-service/internal/server"
	"simulation-service/internal/services"
	"simulation-service/internal/telemetry"
)

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	logging.New("simulation-service")

	shutdownTelemetry, err := telemetry.Setup(
		context.Background(),
		getenv("OTEL_SERVICE_NAME", "simulation-service"),
		getenv("METRICS_ADDR", ":2113"),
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

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		slog.Error("DATABASE_URL is required")
		os.Exit(1)
	}
	listenAddr := getenv("GRPC_ADDR", ":9090")

	db, err := database.Connect(dsn)
	if err != nil {
		slog.Error("db connect", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	entityRepo := repositories.NewEntityRepository(db)
	simulationRepo := repositories.NewSimulationRepository(db)

	entityService := services.NewEntityService(entityRepo)
	simulationService := services.NewSimulationService(simulationRepo, entityRepo)

	grpcServer := grpc.NewServer(server.ServerOptions()...)
	pb.RegisterSimulationServiceServer(grpcServer, server.NewSimulationServer(entityService, simulationService))

	hs := health.NewServer()
	healthpb.RegisterHealthServer(grpcServer, hs)
	hs.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	lis, err := net.Listen("tcp", listenAddr)
	if err != nil {
		slog.Error("listen", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", listenAddr)
		if err := grpcServer.Serve(lis); err != nil {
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
		hs.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
		grpcServer.GracefulStop()
		slog.Info("shutdown complete")
	}
}
