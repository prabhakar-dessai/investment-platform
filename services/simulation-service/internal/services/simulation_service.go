package services

import (
	"fmt"

	"simulation-service/internal/models"
	"simulation-service/internal/repositories"
)

type SimulationService struct {
	simRepo    *repositories.SimulationRepository
	entityRepo *repositories.EntityRepository
}

func NewSimulationService(
	simRepo *repositories.SimulationRepository,
	entityRepo *repositories.EntityRepository,
) *SimulationService {
	return &SimulationService{
		simRepo:    simRepo,
		entityRepo: entityRepo,
	}
}

func (s *SimulationService) Create(entityID, name string) (*models.Simulation, error) {
	entity, err := s.entityRepo.GetByID(entityID)
	if err != nil {
		return nil, err
	}
	if entity == nil {
		return nil, fmt.Errorf("entity not found: %s", entityID)
	}

	return s.simRepo.Create(entityID, name)
}

func (s *SimulationService) GetByID(id string) (*models.Simulation, error) {
	sim, err := s.simRepo.GetByID(id)
	if err != nil {
		return nil, err
	}
	if sim == nil {
		return nil, fmt.Errorf("simulation not found: %s", id)
	}
	return sim, nil
}

func (s *SimulationService) Publish(id string) (*models.Simulation, error) {
	sim, err := s.simRepo.Publish(id)
	if err != nil {
		return nil, err
	}
	if sim == nil {
		return nil, fmt.Errorf("simulation not found or already published: %s", id)
	}

	if err := s.simRepo.CreateAuditLog(sim.EntityID, sim.ID, "published"); err != nil {
		return nil, fmt.Errorf("audit log after publish: %w", err)
	}

	return sim, nil
}
