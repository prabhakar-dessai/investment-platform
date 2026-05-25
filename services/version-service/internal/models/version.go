package models

import (
	"encoding/json"
	"time"
)

type Version struct {
	ID           string    `json:"id"`
	SimulationID string    `json:"simulation_id"`
	EntityID     string    `json:"entity_id"`
	Version      string    `json:"version"`
	Hash         string    `json:"hash"`
	CreatedAt    time.Time `json:"created_at"`
}

type DataEntry struct {
	ID           string          `json:"id"`
	VersionID    string          `json:"version_id"`
	EntityID     string          `json:"entity_id"`
	SimulationID string          `json:"simulation_id"`
	Version      string          `json:"version"`
	Key          string          `json:"key"`
	Value        json.RawMessage `json:"value"`
	ChangeType   string          `json:"change_type"`
	BaseVersion  string          `json:"base_version,omitempty"`
	Hash         string          `json:"hash"`
	CreatedAt    time.Time       `json:"created_at"`
}

type DiffEntry struct {
	Key      string          `json:"key"`
	OldValue json.RawMessage `json:"old_value,omitempty"`
	NewValue json.RawMessage `json:"new_value,omitempty"`
}

type DiffResult struct {
	Added   []DiffEntry `json:"added"`
	Removed []DiffEntry `json:"removed"`
	Changed []DiffEntry `json:"changed"`
}
