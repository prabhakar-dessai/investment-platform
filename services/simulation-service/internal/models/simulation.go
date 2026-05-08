package models

import "time"

type SimulationStatus string

const (
	SimulationStatusDraft     SimulationStatus = "draft"
	SimulationStatusPublished SimulationStatus = "published"
)

type Simulation struct {
	ID        string           `json:"id"`
	EntityID  string           `json:"entity_id"`
	Name      string           `json:"name"`
	Version   string           `json:"version"`
	Status    SimulationStatus `json:"status"`
	CreatedAt time.Time        `json:"created_at"`
}

type AuditLog struct {
	ID           string    `json:"id"`
	EntityID     string    `json:"entity_id"`
	SimulationID string    `json:"simulation_id"`
	Action       string    `json:"action"`
	CreatedAt    time.Time `json:"created_at"`
}
