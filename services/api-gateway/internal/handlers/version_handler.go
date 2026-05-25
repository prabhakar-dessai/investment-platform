package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	"api-gateway/internal/cache"
	verpb "api-gateway/internal/pb/versionpb"
)

type VersionHandler struct {
	client verpb.VersionServiceClient
	cache  cache.Cache
}

func NewVersionHandler(client verpb.VersionServiceClient, c cache.Cache) *VersionHandler {
	return &VersionHandler{client: client, cache: c}
}

func (h *VersionHandler) CreateVersion(w http.ResponseWriter, r *http.Request) {
	var body struct {
		SimulationID string `json:"simulation_id"`
		EntityID     string `json:"entity_id"`
		Version      string `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	resp, err := h.client.CreateVersion(context.Background(), &verpb.CreateVersionRequest{
		SimulationId: body.SimulationID,
		EntityId:     body.EntityID,
		Version:      body.Version,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (h *VersionHandler) GetVersion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	resp, err := h.client.GetVersion(context.Background(), &verpb.GetVersionRequest{Id: id})
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *VersionHandler) StoreData(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var body []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	entries := make([]*verpb.DataEntry, len(body))
	for i, e := range body {
		entries[i] = &verpb.DataEntry{Key: e.Key, Value: e.Value}
	}

	resp, err := h.client.StoreData(context.Background(), &verpb.StoreDataRequest{
		VersionId: id,
		Entries:   entries,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx := r.Context()
	if jobs := h.cache.PopSet(ctx, loadByVersionKey(id)); len(jobs) > 0 {
		keys := make([]string, len(jobs))
		for i, jobID := range jobs {
			keys[i] = loadCacheKey(jobID)
		}
		h.cache.Del(ctx, keys...)
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *VersionHandler) GetData(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	resp, err := h.client.GetData(context.Background(), &verpb.GetDataRequest{VersionId: id})
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *VersionHandler) Diff(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" || to == "" {
		writeError(w, http.StatusBadRequest, "from and to query params are required")
		return
	}

	resp, err := h.client.Diff(context.Background(), &verpb.DiffRequest{
		FromVersionId: from,
		ToVersionId:   to,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}
