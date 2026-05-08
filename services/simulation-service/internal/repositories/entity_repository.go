package repositories

import (
	"database/sql"
	"fmt"

	"simulation-service/internal/models"
)

type EntityRepository struct {
	db *sql.DB
}

func NewEntityRepository(db *sql.DB) *EntityRepository {
	return &EntityRepository{db: db}
}

func (r *EntityRepository) Create(name string, entityType models.EntityType) (*models.Entity, error) {
	entity := &models.Entity{}
	err := r.db.QueryRow(`INSERT INTO simulation.entities (name, entity_type)
				VALUES ($1,$2)
				RETURNING id, name, entity_type, created_at`, name, entityType).Scan(&entity.ID, &entity.Name, &entity.EntityType, &entity.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("create entity: %w", err)
	}
	return entity, nil
}

func (r *EntityRepository) GetByID(id string) (*models.Entity, error) {
	entity := &models.Entity{}
	err := r.db.QueryRow(`SELECT id, name , entity_type, created_at FROM simulation.entities
	WHERE id = $1`, id).Scan(&entity.ID, &entity.Name, &entity.EntityType, &entity.CreatedAt)

	if err == sql.ErrNoRows {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("get entity: %w", err)
	}
	return entity, nil
}

