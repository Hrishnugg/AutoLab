package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/discoverymesh"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/scout"
)

func (h *Handler) RunScout(w http.ResponseWriter, r *http.Request) {
	if h.scout == nil && h.discoveryMesh == nil {
		notImplemented(w, "scout")
		return
	}

	request, async, ok := decodeScoutRunRequest(w, r)
	if !ok {
		return
	}

	if h.discoveryMesh != nil {
		result, err := h.discoveryMesh.RunMerge(r.Context(), discoverymesh.MergeRequest{
			Limit:      request.Limit,
			Source:     request.Source,
			TopicShard: request.TopicShard,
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
			"batch": map[string]any{
				"batch_id":          waited.BatchID,
				"status":            waited.Status,
				"root_task_count":   waited.RootTaskCount,
				"task_count":        waited.TaskCount,
				"latest_error":      waited.LatestError,
				"summary":           waited.SummaryJSON,
				"research_item_ids": result.ResearchItemIDs,
				"enqueued":          result.Enqueued,
			},
		})
		return
	}

	if async && h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "scout", request)
		if err != nil {
			if errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				job := h.jobs.Submit("scout", func(ctx context.Context) (any, error) {
					return h.scout.Run(ctx, request)
				})
				writeJSON(w, http.StatusAccepted, map[string]any{
					"job": job,
				})
				return
			}
			h.serverError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"job": job,
		})
		return
	}

	result, err := h.scout.Run(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) GetDiscoveryBatch(w http.ResponseWriter, r *http.Request) {
	if h.discoveryMesh == nil {
		notImplemented(w, "discovery mesh")
		return
	}

	batchID := chi.URLParam(r, "id")
	if batchID == "" {
		writeError(w, http.StatusBadRequest, "missing_batch_id", "")
		return
	}

	batch, ok, err := h.discoveryMesh.GetBatch(r.Context(), batchID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "batch_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"batch": batch,
	})
}

func (h *Handler) ListDiscoveryTasks(w http.ResponseWriter, r *http.Request) {
	params := research.ListDiscoveryTasksParams{
		Limit:        parseLimit(r),
		BatchID:      strings.TrimSpace(r.URL.Query().Get("batch_id")),
		Status:       strings.TrimSpace(r.URL.Query().Get("status")),
		TaskKind:     strings.TrimSpace(r.URL.Query().Get("task_kind")),
		TargetKind:   strings.TrimSpace(r.URL.Query().Get("target_kind")),
		TargetID:     strings.TrimSpace(r.URL.Query().Get("target_id")),
		DirectionKey: strings.TrimSpace(r.URL.Query().Get("direction_key")),
	}

	var (
		items []research.DiscoveryTask
		err   error
	)
	switch {
	case h.discoveryMesh != nil:
		items, err = h.discoveryMesh.ListTasks(r.Context(), params)
	case h.research != nil:
		items, err = h.research.ListDiscoveryTasks(r.Context(), params)
	default:
		notImplemented(w, "discovery tasks")
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) GetDiscoveryTask(w http.ResponseWriter, r *http.Request) {
	taskID := chi.URLParam(r, "id")
	if taskID == "" {
		writeError(w, http.StatusBadRequest, "missing_task_id", "")
		return
	}

	var (
		task research.DiscoveryTask
		ok   bool
		err  error
	)
	switch {
	case h.discoveryMesh != nil:
		task, ok, err = h.discoveryMesh.GetTask(r.Context(), taskID)
	case h.research != nil:
		task, ok, err = h.research.GetDiscoveryTask(r.Context(), taskID)
	default:
		notImplemented(w, "discovery task")
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "task_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"task": task,
	})
}

func (h *Handler) ListScoutEvidence(w http.ResponseWriter, r *http.Request) {
	params := research.ListScoutEvidenceParams{
		Limit:           parseLimit(r),
		ResearchItemID:  strings.TrimSpace(r.URL.Query().Get("research_item_id")),
		DiscoveryTaskID: strings.TrimSpace(r.URL.Query().Get("discovery_task_id")),
		Source:          strings.TrimSpace(r.URL.Query().Get("source")),
		TopicShard:      strings.TrimSpace(r.URL.Query().Get("topic_shard")),
	}

	var (
		items []research.ScoutEvidence
		err   error
	)
	switch {
	case h.discoveryMesh != nil:
		items, err = h.discoveryMesh.ListScoutEvidence(r.Context(), params)
	case h.research != nil:
		items, err = h.research.ListScoutEvidence(r.Context(), params)
	default:
		notImplemented(w, "scout evidence")
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) ListScoutFindings(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "scout findings")
		return
	}

	items, err := h.research.ListScoutFindings(r.Context(), research.ListScoutFindingsParams{
		Limit:      parseLimit(r),
		Source:     strings.TrimSpace(r.URL.Query().Get("source")),
		TopicShard: strings.TrimSpace(r.URL.Query().Get("topic_shard")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func decodeScoutRunRequest(w http.ResponseWriter, r *http.Request) (scout.RunRequest, bool, bool) {
	var request struct {
		Limit      int    `json:"limit"`
		Source     string `json:"source"`
		TopicShard string `json:"topic_shard"`
		Async      *bool  `json:"async"`
	}

	if !decodeJSONBody(w, r, &request) {
		return scout.RunRequest{}, false, false
	}

	async := false
	if request.Async != nil {
		async = *request.Async
	}

	return scout.RunRequest{
		Limit:      request.Limit,
		Source:     strings.TrimSpace(request.Source),
		TopicShard: strings.TrimSpace(request.TopicShard),
	}, async, true
}
