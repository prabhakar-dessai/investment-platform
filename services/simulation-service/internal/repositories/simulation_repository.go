package repositories

import (
	"database/sql"
	"fmt"

	"simulation-service/internal/models"
)

type SimulationRepository struct {
	db *sql.DB
}

func NewSimulationRepository(db *sql.DB) *SimulationRepository {
	return &SimulationRepository{db: db}
}

func (r *SimulationRepository) Create(entityID, name string) (*models.Simulation, error) {
	simulation := &models.Simulation{}
	err := r.db.QueryRow(`
		INSERT INTO simulation.simulations (entity_id, name)
		VALUES ($1, $2)
		RETURNING id, entity_id, name, version, status, created_at`,
		entityID, name,
	).Scan(
		&simulation.ID,
		&simulation.EntityID,
		&simulation.Name,
		&simulation.Version,
		&simulation.Status,
		&simulation.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create simulation: %w", err)
	}
	return simulation, nil
}

func (r *SimulationRepository) GetByID(id string) (*models.Simulation, error) {
	simulation := &models.Simulation{}
	err := r.db.QueryRow(`
		SELECT id, entity_id, name, version, status, created_at
		FROM simulation.simulations
		WHERE id = $1`, id,
	).Scan(
		&simulation.ID,
		&simulation.EntityID,
		&simulation.Name,
		&simulation.Version,
		&simulation.Status,
		&simulation.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get simulation: %w", err)
	}
	return simulation, nil
}

func (r *SimulationRepository) CreateAuditLog(entityID, simulationID, action string) error {
	_, err := r.db.Exec(`
		INSERT INTO simulation.audit_logs (entity_id, simulation_id, action)
		VALUES ($1, $2, $3)`,
		entityID, simulationID, action,
	)
	if err != nil {
		return fmt.Errorf("create audit log: %w", err)
	}
	return nil
}

func (r *SimulationRepository) Publish(id string) (*models.Simulation, error) {
	simulation := &models.Simulation{}
	err := r.db.QueryRow(`
		UPDATE simulation.simulations
		SET status = 'published'
		WHERE id = $1 AND status = 'draft'
		RETURNING id, entity_id, name, version, status, created_at`, id,
	).Scan(
		&simulation.ID,
		&simulation.EntityID,
		&simulation.Name,
		&simulation.Version,
		&simulation.Status,
		&simulation.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("publish simulation: %w", err)
	}
	return simulation, nil
}
