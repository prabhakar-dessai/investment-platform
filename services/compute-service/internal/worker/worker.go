package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"compute-service/internal/models"
	modelpb "compute-service/internal/pb/modelpb"
	"compute-service/internal/queue"
	"compute-service/internal/repositories"
)

type retryConfig struct {
	maxRetries int
	delays     []time.Duration
}

var entityRetryConfigs = map[string]retryConfig{
	"portfolio_company": {
		maxRetries: 3,
		delays:     []time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second},
	},
	"fund": {
		maxRetries: 3,
		delays:     []time.Duration{10 * time.Second, 30 * time.Second, 60 * time.Second},
	},
	"deal": {
		maxRetries: 3,
		delays:     []time.Duration{15 * time.Second, 45 * time.Second, 90 * time.Second},
	},
}

type ModelClients struct {
	Company modelpb.ModelServiceClient
	Fund    modelpb.ModelServiceClient
	Deal    modelpb.ModelServiceClient
}

func NewModelClients(companyAddr, fundAddr, dealAddr string) (*ModelClients, error) {
	company, err := dialModel(companyAddr)
	if err != nil {
		return nil, fmt.Errorf("company-model-service: %w", err)
	}
	fund, err := dialModel(fundAddr)
	if err != nil {
		return nil, fmt.Errorf("fund-model-service: %w", err)
	}
	deal, err := dialModel(dealAddr)
	if err != nil {
		return nil, fmt.Errorf("deal-model-service: %w", err)
	}
	return &ModelClients{Company: company, Fund: fund, Deal: deal}, nil
}

func dialModel(addr string) (modelpb.ModelServiceClient, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, err
	}
	return modelpb.NewModelServiceClient(conn), nil
}

type Worker struct {
	repo          *repositories.JobRepository
	queue         *queue.RabbitMQ
	versionClient *VersionClient
	modelClients  *ModelClients
}

func NewWorker(
	repo *repositories.JobRepository,
	queue *queue.RabbitMQ,
	versionClient *VersionClient,
	modelClients *ModelClients,
) *Worker {
	return &Worker{
		repo:          repo,
		queue:         queue,
		versionClient: versionClient,
		modelClients:  modelClients,
	}
}

// Start runs the consume loop, reconnecting after broker failures, until ctx is cancelled.
func (w *Worker) Start(ctx context.Context) {
	const reconnectDelay = 5 * time.Second
	for {
		if err := w.runLoop(ctx); err != nil {
			if ctx.Err() != nil {
				slog.Info("worker: stopping (context cancelled)")
				return
			}
			slog.Warn("worker: consume loop exited", "err", err, "reconnect_in", reconnectDelay)
			select {
			case <-time.After(reconnectDelay):
			case <-ctx.Done():
				return
			}
			continue
		}
		// runLoop returned nil only on ctx cancellation.
		return
	}
}

// runLoop reconnects, starts consuming, and processes messages until the channel closes or ctx is cancelled.
func (w *Worker) runLoop(ctx context.Context) error {
	if err := w.queue.Reconnect(); err != nil {
		return fmt.Errorf("reconnect: %w", err)
	}

	msgs, err := w.queue.Consume()
	if err != nil {
		return fmt.Errorf("consume: %w", err)
	}

	connClosed := w.queue.NotifyClose()
	slog.Info("worker: listening for jobs")

	for {
		select {
		case <-ctx.Done():
			return nil

		case msg, ok := <-msgs:
			if !ok {
				return fmt.Errorf("delivery channel closed")
			}
			var job models.Job
			if err := json.Unmarshal(msg.Body, &job); err != nil {
				slog.Warn("worker: bad message body", "err", err)
				msg.Nack(false, false)
				continue
			}

			if err := w.process(&job); err != nil {
				slog.Warn("worker: job failed", "job_id", job.ID, "attempt", job.RetryCount+1, "err", err)
				w.handleFailure(&job, err)
			}
			// Ack after all handling is done. On a crash before this line,
			// RabbitMQ will redeliver — so jobs are never silently dropped.
			msg.Ack(false)

		case brokerErr := <-connClosed:
			return fmt.Errorf("broker connection closed: %v", brokerErr)
		}
	}
}

func (w *Worker) handleFailure(job *models.Job, processErr error) {
	entityAttr := metric.WithAttributes(attribute.String("entity_type", job.EntityType))
	cfg, ok := entityRetryConfigs[job.EntityType]
	if !ok || job.RetryCount >= cfg.maxRetries {
		slog.Error("worker: job permanently failed", "job_id", job.ID, "attempts", job.RetryCount+1, "err", processErr)
		if err := w.repo.MarkFailed(job.ID, processErr.Error()); err != nil {
			slog.Error("worker: could not mark job failed", "job_id", job.ID, "err", err)
		}
		if jobsFailed != nil {
			jobsFailed.Add(context.Background(), 1, entityAttr)
		}
		return
	}

	delay := cfg.delays[job.RetryCount]
	if err := w.repo.IncrementRetry(job.ID); err != nil {
		slog.Error("worker: could not increment retry, marking failed", "job_id", job.ID, "err", err)
		w.repo.MarkFailed(job.ID, processErr.Error())
		if jobsFailed != nil {
			jobsFailed.Add(context.Background(), 1, entityAttr)
		}
		return
	}

	job.RetryCount++
	slog.Info("worker: job scheduled for retry", "job_id", job.ID, "retry", job.RetryCount, "max", cfg.maxRetries, "delay", delay)
	if jobRetries != nil {
		jobRetries.Add(context.Background(), 1, entityAttr)
	}

	// PublishRetry sends the job to the retry exchange with a per-message TTL.
	// RabbitMQ holds it there and dead-letters it back to the main exchange after the delay.
	if pubErr := w.queue.PublishRetry(job, delay); pubErr != nil {
		slog.Error("worker: failed to publish retry", "job_id", job.ID, "err", pubErr)
		w.repo.MarkFailed(job.ID, pubErr.Error())
	}
}

// StartReconciler periodically finds jobs that are stuck (pending or running for
// longer than stuckAfter) and republishes them. Exits when ctx is cancelled.
func (w *Worker) StartReconciler(ctx context.Context, interval, stuckAfter time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			slog.Info("reconciler: stopping (context cancelled)")
			return
		case <-ticker.C:
			stuck, err := w.repo.GetStuck(stuckAfter)
			if err != nil {
				slog.Error("reconciler: query failed", "err", err)
				continue
			}
			for _, job := range stuck {
				slog.Info("reconciler: republishing stuck job", "job_id", job.ID, "status", job.Status)
				if err := w.repo.ResetToPending(job.ID); err != nil {
					slog.Error("reconciler: reset failed", "job_id", job.ID, "err", err)
					continue
				}
				if err := w.queue.PublishJob(job); err != nil {
					slog.Error("reconciler: republish failed", "job_id", job.ID, "err", err)
				}
			}
		}
	}
}

func (w *Worker) process(job *models.Job) error {
	start := time.Now()
	w.repo.MarkRunning(job.ID)

	inputJSON, err := w.buildInput(job)
	if err != nil {
		return fmt.Errorf("build input: %w", err)
	}

	outputJSON, err := w.runModel(job.EntityType, inputJSON)
	if err != nil {
		return fmt.Errorf("run model: %w", err)
	}

	var output map[string]any
	if err := json.Unmarshal([]byte(outputJSON), &output); err != nil {
		return fmt.Errorf("parse model output: %w", err)
	}

	outputVersionID, err := w.versionClient.StoreOutput(job.SimulationID, job.EntityID, "output-"+job.ID[:8], output)
	if err != nil {
		return fmt.Errorf("store output: %w", err)
	}

	if err := w.repo.MarkCompleted(job.ID, outputVersionID); err != nil {
		return err
	}

	entityAttr := metric.WithAttributes(attribute.String("entity_type", job.EntityType))
	if jobsProcessed != nil {
		jobsProcessed.Add(context.Background(), 1, entityAttr)
	}
	if jobDuration != nil {
		jobDuration.Record(context.Background(), time.Since(start).Seconds(), entityAttr)
	}
	return nil
}

func (w *Worker) buildInput(job *models.Job) (string, error) {
	switch job.EntityType {
	case "portfolio_company":
		if len(job.InputVersionIDs) == 0 {
			return "", fmt.Errorf("portfolio_company job requires exactly one input_version_id")
		}
		data, err := w.versionClient.GetData(job.InputVersionIDs[0])
		if err != nil {
			return "", err
		}
		raw, err := json.Marshal(data)
		return string(raw), err

	case "fund":
		companies := make([]map[string]any, 0, len(job.InputVersionIDs))
		for _, vid := range job.InputVersionIDs {
			data, err := w.versionClient.GetData(vid)
			if err != nil {
				return "", err
			}
			companies = append(companies, data)
		}
		raw, err := json.Marshal(map[string]any{"companies": companies})
		return string(raw), err

	case "deal":
		funds := make([]map[string]any, 0, len(job.InputVersionIDs))
		for _, vid := range job.InputVersionIDs {
			data, err := w.versionClient.GetData(vid)
			if err != nil {
				return "", err
			}
			funds = append(funds, data)
		}
		raw, err := json.Marshal(map[string]any{"funds": funds})
		return string(raw), err

	default:
		return "", fmt.Errorf("unknown entity type: %s", job.EntityType)
	}
}

func (w *Worker) runModel(entityType, inputJSON string) (string, error) {
	var client modelpb.ModelServiceClient
	switch entityType {
	case "portfolio_company":
		client = w.modelClients.Company
	case "fund":
		client = w.modelClients.Fund
	case "deal":
		client = w.modelClients.Deal
	default:
		return "", fmt.Errorf("unknown entity type: %s", entityType)
	}

	resp, err := client.Run(context.Background(), &modelpb.RunRequest{InputJson: inputJSON})
	if err != nil {
		return "", fmt.Errorf("model Run RPC: %w", err)
	}
	return resp.OutputJson, nil
}
