package clients

import (
	"fmt"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	compb "api-gateway/internal/pb/computepb"
	simpb "api-gateway/internal/pb/simulationpb"
	verpb "api-gateway/internal/pb/versionpb"
)

type Clients struct {
	Simulation simpb.SimulationServiceClient
	Version    verpb.VersionServiceClient
	Compute    compb.ComputeServiceClient

	// Conns are kept so callers can close them on shutdown and probe gRPC health.
	Conns map[string]*grpc.ClientConn
}

func New(simulationAddr, versionAddr, computeAddr string) (*Clients, error) {
	simConn, err := dial(simulationAddr)
	if err != nil {
		return nil, fmt.Errorf("simulation-service: %w", err)
	}

	verConn, err := dial(versionAddr)
	if err != nil {
		simConn.Close()
		return nil, fmt.Errorf("version-service: %w", err)
	}

	compConn, err := dial(computeAddr)
	if err != nil {
		simConn.Close()
		verConn.Close()
		return nil, fmt.Errorf("compute-service: %w", err)
	}

	return &Clients{
		Simulation: simpb.NewSimulationServiceClient(simConn),
		Version:    verpb.NewVersionServiceClient(verConn),
		Compute:    compb.NewComputeServiceClient(compConn),
		Conns: map[string]*grpc.ClientConn{
			"simulation-service": simConn,
			"version-service":    verConn,
			"compute-service":    compConn,
		},
	}, nil
}

func (c *Clients) Close() {
	for _, conn := range c.Conns {
		conn.Close()
	}
}

func dial(addr string) (*grpc.ClientConn, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}
	return conn, nil
}
