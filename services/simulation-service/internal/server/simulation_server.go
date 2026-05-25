package server

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "simulation-service/internal/pb"
	"simulation-service/internal/models"
	"simulation-service/internal/services"
)

type SimulationServer struct {
	pb.UnimplementedSimulationServiceServer
	entityService     *services.EntityService
	simulationService *services.SimulationService
}

func NewSimulationServer(
	entityService *services.EntityService,
	simulationService *services.SimulationService,
) *SimulationServer {
	return &SimulationServer{
		entityService:     entityService,
		simulationService: simulationService,
	}
}

// ── Entities ──────────────────────────────────────────────

func (s *SimulationServer) CreateEntity(ctx context.Context, req *pb.CreateEntityRequest) (*pb.EntityResponse, error) {
	entity, err := s.entityService.Create(req.Name, models.EntityType(req.EntityType))
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, err.Error())
	}
	return entityToProto(entity), nil
}

func (s *SimulationServer) GetEntity(ctx context.Context, req *pb.GetEntityRequest) (*pb.EntityResponse, error) {
	entity, err := s.entityService.GetByID(req.Id)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, err.Error())
	}
	return entityToProto(entity), nil
}

// ── Simulations ───────────────────────────────────────────

func (s *SimulationServer) CreateSimulation(ctx context.Context, req *pb.CreateSimulationRequest) (*pb.SimulationResponse, error) {
	sim, err := s.simulationService.Create(req.EntityId, req.Name)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, err.Error())
	}
	return simToProto(sim), nil
}

func (s *SimulationServer) GetSimulation(ctx context.Context, req *pb.GetSimulationRequest) (*pb.SimulationResponse, error) {
	sim, err := s.simulationService.GetByID(req.Id)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, err.Error())
	}
	return simToProto(sim), nil
}

func (s *SimulationServer) PublishSimulation(ctx context.Context, req *pb.PublishSimulationRequest) (*pb.SimulationResponse, error) {
	sim, err := s.simulationService.Publish(req.Id)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, err.Error())
	}
	return simToProto(sim), nil
}

// ── Mappers ───────────────────────────────────────────────

func entityToProto(e *models.Entity) *pb.EntityResponse {
	return &pb.EntityResponse{
		Id:         e.ID,
		Name:       e.Name,
		EntityType: string(e.EntityType),
		CreatedAt:  e.CreatedAt.String(),
	}
}

func simToProto(s *models.Simulation) *pb.SimulationResponse {
	return &pb.SimulationResponse{
		Id:        s.ID,
		EntityId:  s.EntityID,
		Name:      s.Name,
		Version:   s.Version,
		Status:    string(s.Status),
		CreatedAt: s.CreatedAt.String(),
	}
}
