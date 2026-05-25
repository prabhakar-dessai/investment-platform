package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	compb "api-gateway/internal/pb/computepb"
	simpb "api-gateway/internal/pb/simulationpb"
	verpb "api-gateway/internal/pb/versionpb"
)

type ExecuteHandler struct {
	sim  simpb.SimulationServiceClient
	ver  verpb.VersionServiceClient
	comp compb.ComputeServiceClient
}

func NewExecuteHandler(
	sim simpb.SimulationServiceClient,
	ver verpb.VersionServiceClient,
	comp compb.ComputeServiceClient,
) *ExecuteHandler {
	return &ExecuteHandler{sim: sim, ver: ver, comp: comp}
}

func (h *ExecuteHandler) Company(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EntityName     string                     `json:"entity_name"`
		SimulationName string                     `json:"simulation_name"`
		EntityID       string                     `json:"entity_id"`
		SimulationID   string                     `json:"simulation_id"`
		Data           map[string]json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(body.Data) == 0 {
		writeError(w, http.StatusBadRequest, "data is required")
		return
	}

	ctx := r.Context()
	entityID, simID, err := h.ensureEntityAndSimulation(ctx,
		body.EntityName, "portfolio_company", body.EntityID,
		body.SimulationName, body.SimulationID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	verResp, err := h.ver.CreateVersion(ctx, &verpb.CreateVersionRequest{
		SimulationId: simID,
		EntityId:     entityID,
		Version:      "input",
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create version: %v", err))
		return
	}

	_, err = h.ver.StoreData(ctx, &verpb.StoreDataRequest{
		VersionId: verResp.Id,
		Entries:   dataMapToEntries(body.Data),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("store data: %v", err))
		return
	}

	jobResp, err := h.comp.CreateJob(ctx, &compb.CreateJobRequest{
		SimulationId:    simID,
		EntityId:        entityID,
		EntityType:      "portfolio_company",
		InputVersionIds: []string{verResp.Id},
		Priority:        0,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create job: %v", err))
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"job_id":           jobResp.Id,
		"simulation_id":    simID,
		"entity_id":        entityID,
		"input_version_id": verResp.Id,
	})
}

func (h *ExecuteHandler) Fund(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EntityName        string   `json:"entity_name"`
		SimulationName    string   `json:"simulation_name"`
		EntityID          string   `json:"entity_id"`
		SimulationID      string   `json:"simulation_id"`
		CompanyVersionIDs []string `json:"company_version_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(body.CompanyVersionIDs) == 0 {
		writeError(w, http.StatusBadRequest, "company_version_ids is required")
		return
	}

	ctx := r.Context()
	entityID, simID, err := h.ensureEntityAndSimulation(ctx,
		body.EntityName, "fund", body.EntityID,
		body.SimulationName, body.SimulationID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	jobResp, err := h.comp.CreateJob(ctx, &compb.CreateJobRequest{
		SimulationId:    simID,
		EntityId:        entityID,
		EntityType:      "fund",
		InputVersionIds: body.CompanyVersionIDs,
		Priority:        0,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create job: %v", err))
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"job_id":        jobResp.Id,
		"simulation_id": simID,
		"entity_id":     entityID,
	})
}

func (h *ExecuteHandler) Deal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EntityName     string   `json:"entity_name"`
		SimulationName string   `json:"simulation_name"`
		EntityID       string   `json:"entity_id"`
		SimulationID   string   `json:"simulation_id"`
		FundVersionIDs []string `json:"fund_version_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if len(body.FundVersionIDs) == 0 {
		writeError(w, http.StatusBadRequest, "fund_version_ids is required")
		return
	}

	ctx := r.Context()
	entityID, simID, err := h.ensureEntityAndSimulation(ctx,
		body.EntityName, "deal", body.EntityID,
		body.SimulationName, body.SimulationID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	jobResp, err := h.comp.CreateJob(ctx, &compb.CreateJobRequest{
		SimulationId:    simID,
		EntityId:        entityID,
		EntityType:      "deal",
		InputVersionIds: body.FundVersionIDs,
		Priority:        0,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("create job: %v", err))
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"job_id":        jobResp.Id,
		"simulation_id": simID,
		"entity_id":     entityID,
	})
}

// ensureEntityAndSimulation creates entity and/or simulation only when their IDs are not supplied.
func (h *ExecuteHandler) ensureEntityAndSimulation(
	ctx context.Context,
	entityName, entityType, entityID,
	simulationName, simulationID string,
) (string, string, error) {
	if entityID == "" {
		if entityName == "" {
			return "", "", fmt.Errorf("entity_name is required when entity_id is not provided")
		}
		er, err := h.sim.CreateEntity(ctx, &simpb.CreateEntityRequest{
			Name:       entityName,
			EntityType: entityType,
		})
		if err != nil {
			return "", "", fmt.Errorf("create entity: %w", err)
		}
		entityID = er.Id
	}

	if simulationID == "" {
		if simulationName == "" {
			return "", "", fmt.Errorf("simulation_name is required when simulation_id is not provided")
		}
		sr, err := h.sim.CreateSimulation(ctx, &simpb.CreateSimulationRequest{
			EntityId: entityID,
			Name:     simulationName,
		})
		if err != nil {
			return "", "", fmt.Errorf("create simulation: %w", err)
		}
		simulationID = sr.Id
	}

	return entityID, simulationID, nil
}

// dataMapToEntries converts a flat JSON object into the DataEntry slice that version-service expects.
// Each map key becomes an entry key; the value is kept as its raw JSON string.
func dataMapToEntries(data map[string]json.RawMessage) []*verpb.DataEntry {
	entries := make([]*verpb.DataEntry, 0, len(data))
	for k, v := range data {
		entries = append(entries, &verpb.DataEntry{Key: k, Value: string(v)})
	}
	return entries
}
