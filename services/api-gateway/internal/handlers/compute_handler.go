package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	compb "api-gateway/internal/pb/computepb"
)

type ComputeHandler struct {
	client compb.ComputeServiceClient
}

func NewComputeHandler(client compb.ComputeServiceClient) *ComputeHandler {
	return &ComputeHandler{client: client}
}

func (h *ComputeHandler) CreateJob(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SimulationID    string   `json:"simulation_id"`
		EntityID        string   `json:"entity_id"`
		EntityType      string   `json:"entity_type"`
		InputVersionIDs []string `json:"input_version_ids"`
		Priority        int32    `json:"priority"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	resp, err := h.client.CreateJob(context.Background(), &compb.CreateJobRequest{
		SimulationId:    body.SimulationID,
		EntityId:        body.EntityID,
		EntityType:      body.EntityType,
		InputVersionIds: body.InputVersionIDs,
		Priority:        body.Priority,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (h *ComputeHandler) GetJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	resp, err := h.client.GetJob(context.Background(), &compb.GetJobRequest{Id: id})
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
