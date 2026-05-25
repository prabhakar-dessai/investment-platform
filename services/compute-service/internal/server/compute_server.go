package server

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "compute-service/internal/pb"
	"compute-service/internal/models"
	"compute-service/internal/services"
)

type ComputeServer struct {
	pb.UnimplementedComputeServiceServer
	service *services.JobService
}

func NewComputeServer(service *services.JobService) *ComputeServer {
	return &ComputeServer{service: service}
}

func (s *ComputeServer) CreateJob(ctx context.Context, req *pb.CreateJobRequest) (*pb.JobResponse, error) {
	job, err := s.service.Create(
		req.SimulationId,
		req.EntityId,
		req.EntityType,
		req.InputVersionIds,
		int(req.Priority),
	)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, err.Error())
	}
	return jobToProto(job), nil
}

func (s *ComputeServer) GetJob(ctx context.Context, req *pb.GetJobRequest) (*pb.JobResponse, error) {
	job, err := s.service.GetByID(req.Id)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, err.Error())
	}
	return jobToProto(job), nil
}

func (s *ComputeServer) UpdateJobStatus(ctx context.Context, req *pb.UpdateJobStatusRequest) (*pb.UpdateJobStatusResponse, error) {
	err := s.service.UpdateStatus(req.JobId, req.Status, req.OutputVersionId, req.Error)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, err.Error())
	}
	return &pb.UpdateJobStatusResponse{Status: "updated"}, nil
}

// ── Mapper ────────────────────────────────────────────────

func jobToProto(j *models.Job) *pb.JobResponse {
	return &pb.JobResponse{
		Id:              j.ID,
		SimulationId:    j.SimulationID,
		EntityId:        j.EntityID,
		EntityType:      j.EntityType,
		Status:          string(j.Status),
		Priority:        int32(j.Priority),
		InputVersionIds: j.InputVersionIDs,
		OutputVersionId: j.OutputVersionID,
		Error:           j.Error,
		CreatedAt:       j.CreatedAt.String(),
		UpdatedAt:       j.UpdatedAt.String(),
	}
}
