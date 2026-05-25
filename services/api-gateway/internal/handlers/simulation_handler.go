package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	simpb "api-gateway/internal/pb/simulationpb"
)

type SimulationHandler struct {
	client simpb.SimulationServiceClient
}

func NewSimulationHandler(client simpb.SimulationServiceClient) *SimulationHandler {
	return &SimulationHandler{client: client}
}

func (h *SimulationHandler) CreateEntity(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string `json:"name"`
		EntityType string `json:"entity_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	resp, err := h.client.CreateEntity(context.Background(), &simpb.CreateEntityRequest{
		Name:       body.Name,
		EntityType: body.EntityType,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (h *SimulationHandler) GetEntity(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	resp, err := h.client.GetEntity(context.Background(), &simpb.GetEntityRequest{Id: id})
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *SimulationHandler) CreateSimulation(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EntityID string `json:"entity_id"`
		Name     string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	resp, err := h.client.CreateSimulation(context.Background(), &simpb.CreateSimulationRequest{
		EntityId: body.EntityID,
		Name:     body.Name,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (h *SimulationHandler) GetSimulation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	resp, err := h.client.GetSimulation(context.Background(), &simpb.GetSimulationRequest{Id: id})
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *SimulationHandler) PublishSimulation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	resp, err := h.client.PublishSimulation(context.Background(), &simpb.PublishSimulationRequest{Id: id})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
