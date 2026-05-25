package repositories

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"version-service/internal/models"
)

type VersionRepository struct {
	db *sql.DB
}

func NewVersionRepository(db *sql.DB) *VersionRepository {
	return &VersionRepository{db: db}
}

func (r *VersionRepository) Create(simulationID, entityID, version string) (*models.Version, error) {
	v := &models.Version{}
	err := r.db.QueryRow(`
		INSERT INTO version.versions (simulation_id, entity_id, version)
		VALUES ($1, $2, $3)
		RETURNING id, simulation_id, entity_id, version, hash, created_at`,
		simulationID, entityID, version,
	).Scan(&v.ID, &v.SimulationID, &v.EntityID, &v.Version, &v.Hash, &v.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create version: %w", err)
	}
	return v, nil
}

func (r *VersionRepository) GetByID(id string) (*models.Version, error) {
	v := &models.Version{}
	err := r.db.QueryRow(`
		SELECT id, simulation_id, entity_id, version, hash, created_at
		FROM version.versions WHERE id = $1`, id,
	).Scan(&v.ID, &v.SimulationID, &v.EntityID, &v.Version, &v.Hash, &v.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get version: %w", err)
	}
	return v, nil
}

func (r *VersionRepository) UpdateHash(id, hash string) error {
	_, err := r.db.Exec(`UPDATE version.versions SET hash = $1 WHERE id = $2`, hash, id)
	if err != nil {
		return fmt.Errorf("update hash: %w", err)
	}
	return nil
}

func (r *VersionRepository) CreateDataEntry(
	versionID, entityID, simulationID, ver, key string,
	value json.RawMessage,
	changeType, baseVersion, hash string,
) (*models.DataEntry, error) {
	entry := &models.DataEntry{}
	var base sql.NullString
	if baseVersion != "" {
		base = sql.NullString{String: baseVersion, Valid: true}
	}

	err := r.db.QueryRow(`
		INSERT INTO version.entity_data
			(version_id, entity_id, simulation_id, version, key, value, change_type, base_version, hash)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, version_id, entity_id, simulation_id, version, key, value, change_type, COALESCE(base_version, ''), hash, created_at`,
		versionID, entityID, simulationID, ver, key, value, changeType, base, hash,
	).Scan(
		&entry.ID, &entry.VersionID, &entry.EntityID, &entry.SimulationID,
		&entry.Version, &entry.Key, &entry.Value, &entry.ChangeType,
		&entry.BaseVersion, &entry.Hash, &entry.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create data entry: %w", err)
	}
	return entry, nil
}

func (r *VersionRepository) GetDataByVersionID(versionID string) ([]*models.DataEntry, error) {
	rows, err := r.db.Query(`
		SELECT id, version_id, entity_id, simulation_id, version, key, value,
		       change_type, COALESCE(base_version, ''), hash, created_at
		FROM version.entity_data
		WHERE version_id = $1
		ORDER BY key`, versionID,
	)
	if err != nil {
		return nil, fmt.Errorf("get data entries: %w", err)
	}
	defer rows.Close()

	var entries []*models.DataEntry
	for rows.Next() {
		e := &models.DataEntry{}
		if err := rows.Scan(
			&e.ID, &e.VersionID, &e.EntityID, &e.SimulationID,
			&e.Version, &e.Key, &e.Value, &e.ChangeType,
			&e.BaseVersion, &e.Hash, &e.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan data entry: %w", err)
		}
		entries = append(entries, e)
	}
	return entries, nil
}
