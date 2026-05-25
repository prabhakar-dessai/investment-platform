package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	verpb "compute-service/internal/pb/versionpb"
)

type VersionClient struct {
	client verpb.VersionServiceClient
}

func NewVersionClient(addr string) (*VersionClient, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("dial version-service: %w", err)
	}
	return &VersionClient{client: verpb.NewVersionServiceClient(conn)}, nil
}

// GetData fetches all key-value entries for a version and returns them as a flat map.
func (c *VersionClient) GetData(versionID string) (map[string]any, error) {
	resp, err := c.client.GetData(context.Background(), &verpb.GetDataRequest{VersionId: versionID})
	if err != nil {
		return nil, fmt.Errorf("get data for version %s: %w", versionID, err)
	}

	result := make(map[string]any)
	for _, entry := range resp.Entries {
		var val any
		if err := json.Unmarshal([]byte(entry.Value), &val); err != nil {
			return nil, fmt.Errorf("unmarshal value for key %s: %w", entry.Key, err)
		}
		result[entry.Key] = val
	}
	return result, nil
}

// StoreOutput creates a new version record and stores the model output as data entries.
func (c *VersionClient) StoreOutput(simulationID, entityID, version string, output map[string]any) (string, error) {
	verResp, err := c.client.CreateVersion(context.Background(), &verpb.CreateVersionRequest{
		SimulationId: simulationID,
		EntityId:     entityID,
		Version:      version,
	})
	if err != nil {
		return "", fmt.Errorf("create output version: %w", err)
	}

	entries := make([]*verpb.DataEntry, 0, len(output))
	for key, val := range output {
		raw, err := json.Marshal(val)
		if err != nil {
			return "", fmt.Errorf("marshal value for key %s: %w", key, err)
		}
		entries = append(entries, &verpb.DataEntry{Key: key, Value: string(raw)})
	}

	_, err = c.client.StoreData(context.Background(), &verpb.StoreDataRequest{
		VersionId: verResp.Id,
		Entries:   entries,
	})
	if err != nil {
		return "", fmt.Errorf("store output data: %w", err)
	}

	return verResp.Id, nil
}
