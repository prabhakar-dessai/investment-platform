package worker

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"compute-service/internal/queue"
)

var (
	jobsProcessed metric.Int64Counter
	jobsFailed    metric.Int64Counter
	jobRetries    metric.Int64Counter
	jobDuration   metric.Float64Histogram
	queueDepth    metric.Int64ObservableGauge
)

// InitMetrics registers all compute worker metrics against the global OTel
// MeterProvider. Must be called after telemetry.Setup so the provider is real.
func InitMetrics(q *queue.RabbitMQ) {
	m := otel.GetMeterProvider().Meter("compute-worker")

	jobsProcessed, _ = m.Int64Counter("jobs_processed_total",
		metric.WithDescription("Jobs successfully completed, by entity_type"),
	)
	jobsFailed, _ = m.Int64Counter("jobs_failed_total",
		metric.WithDescription("Jobs permanently failed after all retries, by entity_type"),
	)
	jobRetries, _ = m.Int64Counter("job_retries_total",
		metric.WithDescription("Job retry attempts scheduled, by entity_type"),
	)
	jobDuration, _ = m.Float64Histogram("job_execution_duration_seconds",
		metric.WithDescription("End-to-end job processing time from dequeue to completion"),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(0.1, 0.5, 1, 5, 10, 30, 60, 120, 300),
	)
	queueDepth, _ = m.Int64ObservableGauge("rabbitmq_queue_depth",
		metric.WithDescription("Messages currently in the compute.worker queue"),
	)
	_, _ = m.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		if depth, err := q.QueueDepth(); err == nil {
			o.ObserveInt64(queueDepth, int64(depth),
				metric.WithAttributes(attribute.String("queue", "compute.worker")),
			)
		}
		return nil
	}, queueDepth)
}
