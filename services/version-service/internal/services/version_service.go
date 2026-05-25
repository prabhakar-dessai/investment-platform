package services

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"version-service/internal/models"
	"version-service/internal/repositories"
)

type DataEntryInput struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

type VersionService struct {
	repo *repositories.VersionRepository
}

func NewVersionService(repo *repositories.VersionRepository) *VersionService {
	return &VersionService{repo: repo}
}

func (s *VersionService) CreateVersion(simulationID, entityID, version string) (*models.Version, error) {
	existing, err := s.repo.GetByID(simulationID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, fmt.Errorf("version %s already exists for simulation %s", version, simulationID)
	}

	return s.repo.Create(simulationID, entityID, version)
}

func (s *VersionService) GetVersion(id string) (*models.Version, error) {
	v, err := s.repo.GetByID(id)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, fmt.Errorf("version not found: %s", id)
	}
	return v, nil
}

func (s *VersionService) StoreData(versionID string, entries []DataEntryInput) error {
	v, err := s.repo.GetByID(versionID)
	if err != nil {
		return err
	}
	if v == nil {
		return fmt.Errorf("version not found: %s", versionID)
	}

	for _, input := range entries {
		entryHash := hashValue(input.Value)
		_, err := s.repo.CreateDataEntry(
			versionID, v.EntityID, v.SimulationID, v.Version,
			input.Key, input.Value, "snapshot", "", entryHash,
		)
		if err != nil {
			return fmt.Errorf("store entry %q: %w", input.Key, err)
		}
	}

	datasetHash := hashDataset(entries)
	return s.repo.UpdateHash(versionID, datasetHash)
}

func (s *VersionService) GetData(versionID string) ([]*models.DataEntry, error) {
	v, err := s.repo.GetByID(versionID)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, fmt.Errorf("version not found: %s", versionID)
	}
	return s.repo.GetDataByVersionID(versionID)
}

func (s *VersionService) Diff(fromID, toID string) (*models.DiffResult, error) {
	fromEntries, err := s.repo.GetDataByVersionID(fromID)
	if err != nil {
		return nil, fmt.Errorf("load from version: %w", err)
	}
	toEntries, err := s.repo.GetDataByVersionID(toID)
	if err != nil {
		return nil, fmt.Errorf("load to version: %w", err)
	}

	fromMap := make(map[string]json.RawMessage)
	for _, e := range fromEntries {
		fromMap[e.Key] = e.Value
	}

	toMap := make(map[string]json.RawMessage)
	for _, e := range toEntries {
		toMap[e.Key] = e.Value
	}

	result := &models.DiffResult{
		Added:   []models.DiffEntry{},
		Removed: []models.DiffEntry{},
		Changed: []models.DiffEntry{},
	}

	for key, newVal := range toMap {
		oldVal, existed := fromMap[key]
		if !existed {
			result.Added = append(result.Added, models.DiffEntry{Key: key, NewValue: newVal})
		} else if string(oldVal) != string(newVal) {
			result.Changed = append(result.Changed, models.DiffEntry{Key: key, OldValue: oldVal, NewValue: newVal})
		}
	}

	for key, oldVal := range fromMap {
		if _, exists := toMap[key]; !exists {
			result.Removed = append(result.Removed, models.DiffEntry{Key: key, OldValue: oldVal})
		}
	}

	return result, nil
}

func hashValue(value json.RawMessage) string {
	h := sha256.Sum256(value)
	return fmt.Sprintf("%x", h)
}

func hashDataset(entries []DataEntryInput) string {
	h := sha256.New()
	for _, e := range entries {
		h.Write([]byte(e.Key))
		h.Write(e.Value)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
