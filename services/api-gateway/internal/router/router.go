package router

import (
	"net/http"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"api-gateway/internal/handlers"
)

func NewRouter(
	simHandler   *handlers.SimulationHandler,
	verHandler   *handlers.VersionHandler,
	compHandler  *handlers.ComputeHandler,
	execHandler  *handlers.ExecuteHandler,
	loadHandler  *handlers.LoadHandler,
	readyHandler *handlers.ReadyHandler,
) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handlers.HealthHandler)
	mux.Handle("GET /ready", readyHandler)

	// simulation-service
	mux.HandleFunc("POST /entities", simHandler.CreateEntity)
	mux.HandleFunc("GET /entities/{id}", simHandler.GetEntity)
	mux.HandleFunc("POST /simulations", simHandler.CreateSimulation)
	mux.HandleFunc("GET /simulations/{id}", simHandler.GetSimulation)
	mux.HandleFunc("POST /simulations/{id}/publish", simHandler.PublishSimulation)

	// version-service
	mux.HandleFunc("POST /versions", verHandler.CreateVersion)
	mux.HandleFunc("GET /versions/diff", verHandler.Diff)
	mux.HandleFunc("GET /versions/{id}", verHandler.GetVersion)
	mux.HandleFunc("POST /versions/{id}/data", verHandler.StoreData)
	mux.HandleFunc("GET /versions/{id}/data", verHandler.GetData)

	// compute-service
	mux.HandleFunc("POST /jobs", compHandler.CreateJob)
	mux.HandleFunc("GET /jobs/{id}", compHandler.GetJob)

	// orchestrated execute endpoints
	mux.HandleFunc("POST /execute/company", execHandler.Company)
	mux.HandleFunc("POST /execute/fund",    execHandler.Fund)
	mux.HandleFunc("POST /execute/deal",    execHandler.Deal)

	// orchestrated load endpoints
	mux.HandleFunc("GET /load/company/{id}", loadHandler.Company)
	mux.HandleFunc("GET /load/fund/{id}",    loadHandler.Fund)
	mux.HandleFunc("GET /load/deal/{id}",    loadHandler.Deal)

	// otelhttp wraps the full mux: creates spans from inbound requests and
	// propagates trace context to outbound gRPC calls.
	return otelhttp.NewHandler(withObservability(mux), "api-gateway")
}
