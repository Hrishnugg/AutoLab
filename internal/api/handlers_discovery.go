package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/discoverymesh"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

func (h *Handler) ListDiscoveryEntries(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "discovery entries")
		return
	}

	items, err := h.research.ListDiscoveryEntries(r.Context(), research.ListDiscoveryEntriesParams{
		Limit:           parseLimit(r),
		SourceWorkflow:  strings.TrimSpace(r.URL.Query().Get("source_workflow")),
		EntryType:       strings.TrimSpace(r.URL.Query().Get("entry_type")),
		ThreadID:        strings.TrimSpace(r.URL.Query().Get("thread_id")),
		ProposalID:      strings.TrimSpace(r.URL.Query().Get("proposal_id")),
		ExperimentRunID: strings.TrimSpace(r.URL.Query().Get("experiment_run_id")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) ListDiscoveryDirectionWatches(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "discovery direction watches")
		return
	}

	items, err := h.research.ListDiscoveryDirectionWatches(r.Context(), research.ListDiscoveryDirectionWatchesParams{
		Limit:        parseLimit(r),
		Status:       strings.TrimSpace(r.URL.Query().Get("status")),
		TopicShard:   strings.TrimSpace(r.URL.Query().Get("topic_shard")),
		DirectionKey: strings.TrimSpace(r.URL.Query().Get("direction_key")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) GetDiscoveryDirectionDetail(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "discovery direction detail")
		return
	}

	directionKey := strings.TrimSpace(chi.URLParam(r, "direction_key"))
	if directionKey == "" {
		writeError(w, http.StatusBadRequest, "missing_direction_key", "")
		return
	}

	detail, ok, err := h.research.GetDiscoveryDirectionDetail(r.Context(), directionKey, parseLimit(r))
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "direction_watch_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"direction": detail,
	})
}

func (h *Handler) ListDiscoveryDirectionPlans(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "discovery direction plans")
		return
	}

	directionKey := strings.TrimSpace(chi.URLParam(r, "direction_key"))
	if directionKey == "" {
		writeError(w, http.StatusBadRequest, "missing_direction_key", "")
		return
	}

	items, err := h.research.ListDiscoveryDirectionPlans(r.Context(), research.ListDiscoveryDirectionPlansParams{
		DirectionKey: directionKey,
		Limit:        parseLimit(r),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) GetDiscoveryDirectionPlan(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "discovery direction plan")
		return
	}

	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		writeError(w, http.StatusBadRequest, "missing_plan_id", "")
		return
	}

	plan, ok, err := h.research.GetDiscoveryDirectionPlan(r.Context(), planID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "direction_plan_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"plan": plan,
	})
}

func (h *Handler) UpdateDiscoveryDirectionWatchStatus(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "discovery direction watch status")
		return
	}

	directionKey := strings.TrimSpace(chi.URLParam(r, "direction_key"))
	if directionKey == "" {
		writeError(w, http.StatusBadRequest, "missing_direction_key", "")
		return
	}

	var request struct {
		Status string `json:"status"`
	}
	if !decodeJSONBody(w, r, &request) {
		return
	}

	status := normalizeDiscoveryDirectionWatchStatus(request.Status)
	if !isValidDiscoveryDirectionWatchStatus(status) {
		writeError(w, http.StatusBadRequest, "invalid_status", "")
		return
	}

	watch, ok, err := h.research.UpdateDiscoveryDirectionWatchStatus(r.Context(), research.UpdateDiscoveryDirectionWatchStatusParams{
		DirectionKey: directionKey,
		Status:       status,
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "direction_watch_not_found", "")
		return
	}
	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   "human",
		EventType:  "discovery_direction_watch.updated",
		TargetKind: "discovery_direction_watch",
		PayloadJSON: mustMarshalJSON(map[string]any{
			"direction_key": directionKey,
			"status":        status,
		}),
	}); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"watch": watch,
	})
}

func (h *Handler) TriggerDiscoverySync(w http.ResponseWriter, r *http.Request) {
	if h.discoverySync == nil && h.discoveryMesh == nil {
		notImplemented(w, "discovery sync")
		return
	}

	type requestBody struct {
		Source           string   `json:"source"`
		Query            string   `json:"query"`
		Topics           []string `json:"topics"`
		TopicShard       string   `json:"topic_shard"`
		MaxResults       int      `json:"max_results"`
		SearchEngine     string   `json:"search_engine"`
		AllowlistProfile string   `json:"allowlist_profile"`
		AuthProfile      string   `json:"auth_profile"`
		MaxPages         int      `json:"max_pages"`
		Async            *bool    `json:"async"`
	}

	var request requestBody
	if r.Body != nil {
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_json", "")
			return
		}
	}

	async := request.Async != nil && *request.Async

	if h.discoveryMesh != nil {
		result, err := h.discoveryMesh.PlanBatch(r.Context(), discoverymesh.BatchRequest{
			TriggerKind:      "manual",
			Source:           strings.TrimSpace(request.Source),
			Query:            strings.TrimSpace(request.Query),
			TopicShard:       strings.TrimSpace(request.TopicShard),
			MaxResults:       request.MaxResults,
			SearchEngine:     strings.TrimSpace(request.SearchEngine),
			AllowlistProfile: strings.TrimSpace(request.AllowlistProfile),
			AuthProfile:      strings.TrimSpace(request.AuthProfile),
			MaxPages:         request.MaxPages,
		})
		if err != nil {
			h.serverError(w, err)
			return
		}
		if async {
			writeJSON(w, http.StatusAccepted, map[string]any{
				"batch": result,
			})
			return
		}

		waited, err := h.discoveryMesh.WaitBatch(r.Context(), result.BatchID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"batch": waited,
		})
		return
	}

	if async && h.jobs != nil {
		jobKind := "discovery_sync"
		if strings.EqualFold(strings.TrimSpace(request.Source), "websearch") {
			jobKind = "web_discovery"
		}
		job, err := h.jobs.SubmitPersisted(r.Context(), jobKind, request)
		if err != nil {
			if !errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				h.serverError(w, err)
				return
			}
		} else {
			writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
			return
		}
	}

	if source := strings.TrimSpace(request.Source); source != "" {
		result, err := h.discoverySync.SyncSource(r.Context(), source, discoverysources.DiscoverRequest{
			Query:            strings.TrimSpace(request.Query),
			Topics:           request.Topics,
			TopicShard:       strings.TrimSpace(request.TopicShard),
			MaxResults:       request.MaxResults,
			SearchEngine:     strings.TrimSpace(request.SearchEngine),
			AllowlistProfile: strings.TrimSpace(request.AllowlistProfile),
			AuthProfile:      strings.TrimSpace(request.AuthProfile),
			MaxPages:         request.MaxPages,
		})
		if err != nil {
			h.serverError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"result": result,
		})
		return
	}

	results, err := h.discoverySync.SyncDefaults(r.Context())
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"results": results,
	})
}

func normalizeDiscoveryDirectionWatchStatus(status string) string {
	return strings.ToLower(strings.TrimSpace(status))
}

func isValidDiscoveryDirectionWatchStatus(status string) bool {
	switch normalizeDiscoveryDirectionWatchStatus(status) {
	case "active", "cooling_off", "paused", "dismissed":
		return true
	default:
		return false
	}
}
