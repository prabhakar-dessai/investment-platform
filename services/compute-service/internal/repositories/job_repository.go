package repositories

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/lib/pq"

	"compute-service/internal/models"
)

type JobRepository struct {
	db *sql.DB
}

func NewJobRepository(db *sql.DB) *JobRepository {
	return &JobRepository{db: db}
}

func (r *JobRepository) Create(simulationID, entityID, entityType string, inputVersionIDs []string, priority int) (*models.Job, error) {
	job := &models.Job{}
	err := r.db.QueryRow(`
		INSERT INTO compute.jobs (simulation_id, entity_id, entity_type, input_version_ids, priority)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, simulation_id, entity_id, entity_type, status, priority,
		          input_version_ids, output_version_id, error, retry_count, created_at, updated_at`,
		simulationID, entityID, entityType, pq.Array(inputVersionIDs), priority,
	).Scan(
		&job.ID, &job.SimulationID, &job.EntityID, &job.EntityType,
		&job.Status, &job.Priority, pq.Array(&job.InputVersionIDs),
		&job.OutputVersionID, &job.Error, &job.RetryCount, &job.CreatedAt, &job.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create job: %w", err)
	}
	return job, nil
}

func (r *JobRepository) GetByID(id string) (*models.Job, error) {
	job := &models.Job{}
	err := r.db.QueryRow(`
		SELECT id, simulation_id, entity_id, entity_type, status, priority,
		       input_version_ids, output_version_id, error, retry_count, created_at, updated_at
		FROM compute.jobs WHERE id = $1`, id,
	).Scan(
		&job.ID, &job.SimulationID, &job.EntityID, &job.EntityType,
		&job.Status, &job.Priority, pq.Array(&job.InputVersionIDs),
		&job.OutputVersionID, &job.Error, &job.RetryCount, &job.CreatedAt, &job.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get job: %w", err)
	}
	return job, nil
}

func (r *JobRepository) MarkRunning(id string) error {
	_, err := r.db.Exec(`
		UPDATE compute.jobs SET status = 'running', updated_at = NOW() WHERE id = $1`, id)
	return err
}

func (r *JobRepository) MarkCompleted(id, outputVersionID string) error {
	_, err := r.db.Exec(`
		UPDATE compute.jobs
		SET status = 'completed', output_version_id = $2, updated_at = NOW()
		WHERE id = $1`, id, outputVersionID)
	return err
}

func (r *JobRepository) MarkFailed(id, errMsg string) error {
	_, err := r.db.Exec(`
		UPDATE compute.jobs SET status = 'failed', error = $2, updated_at = NOW() WHERE id = $1`,
		id, errMsg)
	return err
}

func (r *JobRepository) IncrementRetry(id string) error {
	_, err := r.db.Exec(`
		UPDATE compute.jobs
		SET retry_count = retry_count + 1, status = 'pending', updated_at = NOW()
		WHERE id = $1`, id)
	return err
}

// GetStuck returns jobs that have been in pending or running state for longer than
// olderThan without advancing. These are candidates for reconciler republishing.
func (r *JobRepository) GetStuck(olderThan time.Duration) ([]*models.Job, error) {
	cutoff := time.Now().Add(-olderThan)
	rows, err := r.db.Query(`
		SELECT id, simulation_id, entity_id, entity_type, status, priority,
		       input_version_ids, output_version_id, error, retry_count, created_at, updated_at
		FROM compute.jobs
		WHERE status IN ('pending', 'running')
		  AND updated_at < $1`, cutoff)
	if err != nil {
		return nil, fmt.Errorf("get stuck jobs: %w", err)
	}
	defer rows.Close()

	var jobs []*models.Job
	for rows.Next() {
		job := &models.Job{}
		if err := rows.Scan(
			&job.ID, &job.SimulationID, &job.EntityID, &job.EntityType,
			&job.Status, &job.Priority, pq.Array(&job.InputVersionIDs),
			&job.OutputVersionID, &job.Error, &job.RetryCount, &job.CreatedAt, &job.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan stuck job: %w", err)
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

// ResetToPending moves a stuck job back to pending and bumps updated_at so the
// reconciler doesn't pick it up again immediately on the next interval.
func (r *JobRepository) ResetToPending(id string) error {
	_, err := r.db.Exec(`
		UPDATE compute.jobs SET status = 'pending', updated_at = NOW() WHERE id = $1`, id)
	return err
}
