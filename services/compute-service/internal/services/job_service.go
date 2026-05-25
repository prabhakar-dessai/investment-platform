package services

import (
	"fmt"

	"compute-service/internal/models"
	"compute-service/internal/queue"
	"compute-service/internal/repositories"
)

type JobService struct {
	repo  *repositories.JobRepository
	queue *queue.RabbitMQ
}

func NewJobService(repo *repositories.JobRepository, queue *queue.RabbitMQ) *JobService {
	return &JobService{repo: repo, queue: queue}
}

func (s *JobService) Create(simulationID, entityID, entityType string, inputVersionIDs []string, priority int) (*models.Job, error) {
	switch entityType {
	case "portfolio_company", "fund", "deal":
	default:
		return nil, fmt.Errorf("invalid entity type: %s", entityType)
	}

	job, err := s.repo.Create(simulationID, entityID, entityType, inputVersionIDs, priority)
	if err != nil {
		return nil, err
	}

	if err := s.queue.PublishJob(job); err != nil {
		return nil, fmt.Errorf("publish job to queue: %w", err)
	}

	return job, nil
}

func (s *JobService) GetByID(id string) (*models.Job, error) {
	job, err := s.repo.GetByID(id)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, fmt.Errorf("job not found: %s", id)
	}
	return job, nil
}

func (s *JobService) UpdateStatus(jobID, status, outputVersionID, errMsg string) error {
	switch status {
	case "completed":
		return s.repo.MarkCompleted(jobID, outputVersionID)
	case "failed":
		return s.repo.MarkFailed(jobID, errMsg)
	default:
		return fmt.Errorf("invalid status: %s", status)
	}
}
