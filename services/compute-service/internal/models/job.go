package models

import "time"

type JobStatus string

const (
	JobStatusPending   JobStatus = "pending"
	JobStatusRunning   JobStatus = "running"
	JobStatusCompleted JobStatus = "completed"
	JobStatusFailed    JobStatus = "failed"
)

type Job struct {
	ID               string    `json:"id"`
	SimulationID     string    `json:"simulation_id"`
	EntityID         string    `json:"entity_id"`
	EntityType       string    `json:"entity_type"`
	Status           JobStatus `json:"status"`
	Priority         int       `json:"priority"`
	InputVersionIDs  []string  `json:"input_version_ids"`
	OutputVersionID  string    `json:"output_version_id,omitempty"`
	Error            string    `json:"error,omitempty"`
	RetryCount       int       `json:"retry_count"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}
