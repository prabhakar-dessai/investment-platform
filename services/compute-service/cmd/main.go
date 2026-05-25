package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"compute-service/internal/database"
	"compute-service/internal/logging"
	pb "compute-service/internal/pb"
	"compute-service/internal/queue"
	"compute-service/internal/repositories"
	"compute-service/internal/server"
	"compute-service/internal/services"
	"compute-service/internal/telemetry"
	"compute-service/internal/worker"
)

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	logging.New("compute-service")

	shutdownTelemetry, err := telemetry.Setup(
		context.Background(),
		getenv("OTEL_SERVICE_NAME", "compute-service"),
		getenv("METRICS_ADDR", ":2115"),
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
	rabbitmqURL := os.Getenv("RABBITMQ_URL")
	if dsn == "" {
		slog.Error("DATABASE_URL is required")
		os.Exit(1)
	}
	if rabbitmqURL == "" {
		slog.Error("RABBITMQ_URL is required")
		os.Exit(1)
	}

	versionAddr := getenv("VERSION_SERVICE_ADDR", "localhost:9091")
	companyAddr := getenv("COMPANY_MODEL_ADDR", "localhost:50051")
	fundAddr    := getenv("FUND_MODEL_ADDR",    "localhost:50052")
	dealAddr    := getenv("DEAL_MODEL_ADDR",    "localhost:50053")
	listenAddr  := getenv("GRPC_ADDR",          ":9092")

	db, err := database.Connect(dsn)
	if err != nil {
		slog.Error("db connect", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	mq, err := queue.NewRabbitMQ(rabbitmqURL)
	if err != nil {
		slog.Error("rabbitmq connect", "err", err)
		os.Exit(1)
	}
	defer mq.Close()

	// InitMetrics must come after telemetry.Setup so OTel global provider is set.
	worker.InitMetrics(mq)

	jobRepo := repositories.NewJobRepository(db)
	jobService := services.NewJobService(jobRepo, mq)

	verClient, err := worker.NewVersionClient(versionAddr)
	if err != nil {
		slog.Error("version-service client", "err", err)
		os.Exit(1)
	}

	modelClients, err := worker.NewModelClients(companyAddr, fundAddr, dealAddr)
	if err != nil {
		slog.Error("model clients", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	w := worker.NewWorker(jobRepo, mq, verClient, modelClients)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); w.Start(ctx) }()
	go func() { defer wg.Done(); w.StartReconciler(ctx, 2*time.Minute, 5*time.Minute) }()

	grpcServer := grpc.NewServer(server.ServerOptions()...)
	pb.RegisterComputeServiceServer(grpcServer, server.NewComputeServer(jobService))

	hs := health.NewServer()
	healthpb.RegisterHealthServer(grpcServer, hs)
	hs.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	lis, err := net.Listen("tcp", listenAddr)
	if err != nil {
		slog.Error("listen", "err", err)
		os.Exit(1)
	}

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
		wg.Wait()
		slog.Info("shutdown complete")
	}
}
