package server

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ServerOptions returns the grpc.ServerOption slice that wires OTel tracing
// (via the stats handler) and a custom interceptor for panic recovery, duration
// recording, and error counting.
// Call this after telemetry.Setup so metrics bind to the real provider.
func ServerOptions() []grpc.ServerOption {
	m := otel.GetMeterProvider().Meter("grpc-server")

	rpcDuration, _ := m.Float64Histogram("grpc_request_duration_seconds",
		metric.WithDescription("gRPC request duration"),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5),
	)
	rpcErrors, _ := m.Int64Counter("grpc_errors_total",
		metric.WithDescription("Total gRPC errors by method and code"),
	)

	interceptor := func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		start := time.Now()
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic in handler", "method", info.FullMethod, "panic", r, "stack", string(debug.Stack()))
				err = status.Errorf(codes.Internal, "internal error")
			}
			code := codes.OK
			if err != nil {
				code = status.Code(err)
			}
			duration := time.Since(start).Seconds()
			attrs := metric.WithAttributes(
				attribute.String("method", info.FullMethod),
				attribute.String("code", code.String()),
			)
			rpcDuration.Record(ctx, duration, attrs)
			if err != nil {
				rpcErrors.Add(ctx, 1, attrs)
			}
			slog.Info("grpc", "method", info.FullMethod, "code", code, "duration_ms", int64(duration*1000))
		}()
		resp, err = handler(ctx, req)
		return resp, err
	}

	return []grpc.ServerOption{
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.ChainUnaryInterceptor(interceptor),
	}
}
