package server

import (
	"context"
	"encoding/json"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "version-service/internal/pb"
	"version-service/internal/models"
	"version-service/internal/services"
)

type VersionServer struct {
	pb.UnimplementedVersionServiceServer
	service *services.VersionService
}

func NewVersionServer(service *services.VersionService) *VersionServer {
	return &VersionServer{service: service}
}

func (s *VersionServer) CreateVersion(ctx context.Context, req *pb.CreateVersionRequest) (*pb.VersionResponse, error) {
	v, err := s.service.CreateVersion(req.SimulationId, req.EntityId, req.Version)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, err.Error())
	}
	return versionToProto(v), nil
}

func (s *VersionServer) GetVersion(ctx context.Context, req *pb.GetVersionRequest) (*pb.VersionResponse, error) {
	v, err := s.service.GetVersion(req.Id)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, err.Error())
	}
	return versionToProto(v), nil
}

func (s *VersionServer) StoreData(ctx context.Context, req *pb.StoreDataRequest) (*pb.StoreDataResponse, error) {
	entries := make([]services.DataEntryInput, len(req.Entries))
	for i, e := range req.Entries {
		entries[i] = services.DataEntryInput{
			Key:   e.Key,
			Value: json.RawMessage(e.Value),
		}
	}

	if err := s.service.StoreData(req.VersionId, entries); err != nil {
		return nil, status.Errorf(codes.Internal, err.Error())
	}
	return &pb.StoreDataResponse{Status: "stored"}, nil
}

func (s *VersionServer) GetData(ctx context.Context, req *pb.GetDataRequest) (*pb.GetDataResponse, error) {
	entries, err := s.service.GetData(req.VersionId)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, err.Error())
	}

	pbEntries := make([]*pb.DataEntry, len(entries))
	for i, e := range entries {
		pbEntries[i] = &pb.DataEntry{
			Key:   e.Key,
			Value: string(e.Value),
		}
	}
	return &pb.GetDataResponse{Entries: pbEntries}, nil
}

func (s *VersionServer) Diff(ctx context.Context, req *pb.DiffRequest) (*pb.DiffResponse, error) {
	result, err := s.service.Diff(req.FromVersionId, req.ToVersionId)
	if err != nil {
		return nil, status.Errorf(codes.Internal, err.Error())
	}
	return diffToProto(result), nil
}

// ── Mappers ───────────────────────────────────────────────

func versionToProto(v *models.Version) *pb.VersionResponse {
	return &pb.VersionResponse{
		Id:           v.ID,
		SimulationId: v.SimulationID,
		EntityId:     v.EntityID,
		Version:      v.Version,
		Hash:         v.Hash,
		CreatedAt:    v.CreatedAt.String(),
	}
}

func diffToProto(d *models.DiffResult) *pb.DiffResponse {
	toEntries := func(entries []models.DiffEntry) []*pb.DiffEntry {
		out := make([]*pb.DiffEntry, len(entries))
		for i, e := range entries {
			out[i] = &pb.DiffEntry{
				Key:      e.Key,
				OldValue: string(e.OldValue),
				NewValue: string(e.NewValue),
			}
		}
		return out
	}
	return &pb.DiffResponse{
		Added:   toEntries(d.Added),
		Removed: toEntries(d.Removed),
		Changed: toEntries(d.Changed),
	}
}
