package services

import (
	"fmt"

	"simulation-service/internal/models"
	"simulation-service/internal/repositories"
)

type EntityService struct {
	repo *repositories.EntityRepository
}

func NewEntityService(repo *repositories.EntityRepository) *EntityService {
	return &EntityService{repo: repo}
}

func (s *EntityService) Create(name string, entityType models.EntityType) (*models.Entity, error) {
	switch entityType {
	case models.EntityTypePortfolioCompany, models.EntityTypeFund, models.EntityTypeDeal:
	default:
		return nil, fmt.Errorf("invalid entity type: %s", entityType)
	}

	return s.repo.Create(name, entityType)
}

func (s *EntityService) GetByID(id string) (*models.Entity, error) {
	entity, err := s.repo.GetByID(id)
	if err != nil {
		return nil, err
	}
	if entity == nil {
		return nil, fmt.Errorf("entity not found: %s", id)
	}
	return entity, nil
}
