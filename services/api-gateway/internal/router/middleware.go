package router

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const requestIDHeader = "X-Request-ID"

var (
	metricsOnce      sync.Once
	httpRequestCount metric.Int64Counter
	httpDuration     metric.Float64Histogram
)

// initMetrics is called lazily on the first request so the OTel global
// MeterProvider is already set by telemetry.Setup at that point.
func initMetrics() {
	metricsOnce.Do(func() {
		m := otel.GetMeterProvider().Meter("http-server")
		httpRequestCount, _ = m.Int64Counter("http_requests_total",
			metric.WithDescription("Total HTTP requests by method, route, and status code"),
		)
		httpDuration, _ = m.Float64Histogram("http_request_duration_seconds",
			metric.WithDescription("HTTP request latency"),
			metric.WithUnit("s"),
			metric.WithExplicitBucketBoundaries(0.005, 0.01, 0.025, 0.05, 0.1, 0.2, 0.5, 1, 2.5),
		)
	})
}

func newRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "00000000"
	}
	return hex.EncodeToString(b[:])
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// routeGroup returns "METHOD /first/second" from the URL path, capping at two
// segments to keep metric cardinality low without UUIDs inflating label values.
func routeGroup(method, path string) string {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return method + " /"
	}
	parts := strings.SplitN(trimmed, "/", 3)
	switch len(parts) {
	case 1:
		return method + " /" + parts[0]
	default:
		return method + " /" + parts[0] + "/" + parts[1]
	}
}

// withObservability injects a request ID, records HTTP metrics, and logs each
// request as one JSON line.
func withObservability(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		initMetrics()

		rid := r.Header.Get(requestIDHeader)
		if rid == "" {
			rid = newRequestID()
		}
		w.Header().Set(requestIDHeader, rid)

		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(rec, r)
		duration := time.Since(start).Seconds()

		route := routeGroup(r.Method, r.URL.Path)
		attrs := metric.WithAttributes(
			attribute.String("method", r.Method),
			attribute.String("route", route),
			attribute.String("status_code", http.StatusText(rec.status)),
		)
		httpRequestCount.Add(r.Context(), 1, attrs)
		httpDuration.Record(r.Context(), duration, attrs)

		slog.Info("http",
			"request_id", rid,
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}
