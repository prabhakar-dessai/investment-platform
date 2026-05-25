package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"api-gateway/internal/cache"
	compb "api-gateway/internal/pb/computepb"
	verpb "api-gateway/internal/pb/versionpb"
)

type LoadHandler struct {
	ver   verpb.VersionServiceClient
	comp  compb.ComputeServiceClient
	cache cache.Cache
	ttl   time.Duration
}

func NewLoadHandler(ver verpb.VersionServiceClient, comp compb.ComputeServiceClient, c cache.Cache, ttl time.Duration) *LoadHandler {
	return &LoadHandler{ver: ver, comp: comp, cache: c, ttl: ttl}
}

func loadCacheKey(jobID string) string         { return "load:v1:" + jobID }
func loadByVersionKey(versionID string) string { return "load_by_version:v1:" + versionID }

func (h *LoadHandler) Company(w http.ResponseWriter, r *http.Request) {
	h.loadRun(w, r, "portfolio_company")
}

func (h *LoadHandler) Fund(w http.ResponseWriter, r *http.Request) {
	h.loadRun(w, r, "fund")
}

func (h *LoadHandler) Deal(w http.ResponseWriter, r *http.Request) {
	h.loadRun(w, r, "deal")
}

func (h *LoadHandler) loadRun(w http.ResponseWriter, r *http.Request, expectedType string) {
	jobID := r.PathValue("id")
	ctx := r.Context()
	cacheKey := loadCacheKey(jobID)

	if cached, ok := h.cache.Get(ctx, cacheKey); ok {
		slog.Debug("cache", "key", cacheKey, "hit", true)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Cache", "HIT")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(cached)
		return
	}
	slog.Debug("cache", "key", cacheKey, "hit", false)

	jobResp, err := h.comp.GetJob(ctx, &compb.GetJobRequest{Id: jobID})
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Sprintf("job not found: %v", err))
		return
	}
	if jobResp.EntityType != expectedType {
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("job %s is a %s job, not %s", jobID, jobResp.EntityType, expectedType))
		return
	}

	type inputEntry struct {
		VersionID string                     `json:"version_id"`
		Data      map[string]json.RawMessage `json:"data"`
	}

	inputs := make([]inputEntry, 0, len(jobResp.InputVersionIds))
	for _, vid := range jobResp.InputVersionIds {
		data, err := h.fetchData(ctx, vid)
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("fetch input %s: %v", vid, err))
			return
		}
		inputs = append(inputs, inputEntry{VersionID: vid, Data: data})
	}

	type outputEntry struct {
		VersionID string                     `json:"version_id"`
		Data      map[string]json.RawMessage `json:"data"`
	}

	var output *outputEntry
	if jobResp.OutputVersionId != "" {
		data, err := h.fetchData(ctx, jobResp.OutputVersionId)
		if err != nil {
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("fetch output: %v", err))
			return
		}
		output = &outputEntry{VersionID: jobResp.OutputVersionId, Data: data}
	}

	body, err := json.Marshal(map[string]any{
		"job":    jobResp,
		"inputs": inputs,
		"output": output,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("marshal response: %v", err))
		return
	}

	if jobResp.Status == "completed" {
		h.cache.Set(ctx, cacheKey, body, h.ttl)
		for _, vid := range jobResp.InputVersionIds {
			h.cache.AddToSet(ctx, loadByVersionKey(vid), jobID, h.ttl)
		}
		if jobResp.OutputVersionId != "" {
			h.cache.AddToSet(ctx, loadByVersionKey(jobResp.OutputVersionId), jobID, h.ttl)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cache", "MISS")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (h *LoadHandler) fetchData(ctx context.Context, versionID string) (map[string]json.RawMessage, error) {
	resp, err := h.ver.GetData(ctx, &verpb.GetDataRequest{VersionId: versionID})
	if err != nil {
		return nil, err
	}
	return entriesToMap(resp.Entries), nil
}

// entriesToMap converts [{key, value}] DataEntry pairs into a plain map so load responses
// are readable JSON objects instead of lists.
func entriesToMap(entries []*verpb.DataEntry) map[string]json.RawMessage {
	m := make(map[string]json.RawMessage, len(entries))
	for _, e := range entries {
		m[e.Key] = json.RawMessage(e.Value)
	}
	return m
}
