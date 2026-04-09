package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

func (h *Handler) GetControlPlaneOverview(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "control plane overview")
		return
	}

	overview, err := h.research.GetControlPlaneOverview(r.Context())
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"overview": overview})
}

func (h *Handler) ListLLMRuns(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "llm runs")
		return
	}

	items, nextCursor, err := h.research.ListLLMRuns(r.Context(), research.ListLLMRunsParams{
		Limit:         parseLimit(r),
		Cursor:        strings.TrimSpace(r.URL.Query().Get("cursor")),
		ModelProvider: strings.TrimSpace(r.URL.Query().Get("model_provider")),
		ModelName:     strings.TrimSpace(r.URL.Query().Get("model_name")),
		Status:        strings.TrimSpace(r.URL.Query().Get("status")),
		PromptRole:    strings.TrimSpace(r.URL.Query().Get("prompt_role")),
		WorkflowKind:  strings.TrimSpace(r.URL.Query().Get("workflow_kind")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": nextCursor,
	})
}

func (h *Handler) GetLLMRun(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "llm runs")
		return
	}

	runID := strings.TrimSpace(chi.URLParam(r, "id"))
	if runID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing_llm_run_id"})
		return
	}

	item, ok, err := h.research.GetLLMRun(r.Context(), runID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "llm_run_not_found"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"llm_run": item})
}

func (h *Handler) ListPromptVersions(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "prompt versions")
		return
	}

	items, nextCursor, err := h.research.ListPromptVersions(r.Context(), research.ListPromptVersionsParams{
		Limit:  parseLimit(r),
		Cursor: strings.TrimSpace(r.URL.Query().Get("cursor")),
		Role:   strings.TrimSpace(r.URL.Query().Get("role")),
		Status: strings.TrimSpace(r.URL.Query().Get("status")),
		Name:   strings.TrimSpace(r.URL.Query().Get("name")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": nextCursor,
	})
}

func (h *Handler) ListArtifacts(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "artifacts")
		return
	}

	items, nextCursor, err := h.research.ListArtifacts(r.Context(), research.ListArtifactsParams{
		Limit:        parseLimit(r),
		Cursor:       strings.TrimSpace(r.URL.Query().Get("cursor")),
		OwnerKind:    strings.TrimSpace(r.URL.Query().Get("owner_kind")),
		OwnerID:      strings.TrimSpace(r.URL.Query().Get("owner_id")),
		ArtifactKind: strings.TrimSpace(r.URL.Query().Get("artifact_kind")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": nextCursor,
	})
}

func (h *Handler) ListManifests(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "manifests")
		return
	}

	latestOnly := true
	if raw := strings.TrimSpace(r.URL.Query().Get("latest_only")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_latest_only"})
			return
		}
		latestOnly = parsed
	}

	items, nextCursor, err := h.research.ListManifests(r.Context(), research.ListManifestsParams{
		Limit:      parseLimit(r),
		Cursor:     strings.TrimSpace(r.URL.Query().Get("cursor")),
		Scope:      strings.TrimSpace(r.URL.Query().Get("scope")),
		ThreadID:   strings.TrimSpace(r.URL.Query().Get("thread_id")),
		ProposalID: strings.TrimSpace(r.URL.Query().Get("proposal_id")),
		LatestOnly: latestOnly,
	})
	if err != nil {
		if strings.Contains(err.Error(), "unsupported manifest scope") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_manifest_scope"})
			return
		}
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": nextCursor,
	})
}

func (h *Handler) GetArtifact(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "artifacts")
		return
	}

	artifactID := strings.TrimSpace(chi.URLParam(r, "id"))
	if artifactID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing_artifact_id"})
		return
	}

	item, ok, err := h.research.GetArtifact(r.Context(), artifactID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "artifact_not_found"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"artifact": item})
}

func (h *Handler) GetArtifactContent(w http.ResponseWriter, r *http.Request) {
	if h.research == nil || h.artifactStore == nil {
		notImplemented(w, "artifact content")
		return
	}

	artifactID := strings.TrimSpace(chi.URLParam(r, "id"))
	if artifactID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing_artifact_id"})
		return
	}

	item, ok, err := h.research.GetArtifact(r.Context(), artifactID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "artifact_not_found"})
		return
	}

	content, _, err := h.artifactStore.ReadURI(r.Context(), item.StorageURI)
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "escapes configured root"),
			strings.Contains(err.Error(), "unsupported artifact scheme"),
			strings.Contains(err.Error(), "artifact path missing"):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_artifact_location"})
		case strings.Contains(err.Error(), "no such file or directory"):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "artifact_content_not_found"})
		default:
			h.serverError(w, err)
		}
		return
	}

	w.Header().Set("Content-Type", item.ContentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

func (h *Handler) ListAuditEvents(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "audit events")
		return
	}

	items, nextCursor, err := h.research.ListAuditEvents(r.Context(), research.ListAuditEventsParams{
		Limit:      parseLimit(r),
		Cursor:     strings.TrimSpace(r.URL.Query().Get("cursor")),
		ActorKind:  strings.TrimSpace(r.URL.Query().Get("actor_kind")),
		EventType:  strings.TrimSpace(r.URL.Query().Get("event_type")),
		TargetKind: strings.TrimSpace(r.URL.Query().Get("target_kind")),
		TargetID:   strings.TrimSpace(r.URL.Query().Get("target_id")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": nextCursor,
	})
}

func (h *Handler) PutThreadAllocationOverride(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "thread allocation override")
		return
	}

	threadID := strings.TrimSpace(chi.URLParam(r, "id"))
	if threadID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing_thread_id"})
		return
	}

	var request struct {
		PortfolioTier          *string `json:"portfolio_tier"`
		QueuePriority          *int    `json:"queue_priority"`
		DispatchPolicy         *string `json:"dispatch_policy"`
		TargetBudgetCents      *int64  `json:"target_budget_cents"`
		MaxParallelExperiments *int    `json:"max_parallel_experiments"`
		Rationale              string  `json:"rationale"`
		CreatedBy              string  `json:"created_by"`
		UpdatedBy              string  `json:"updated_by"`
	}
	if !decodeJSONBody(w, r, &request) {
		return
	}

	current, ok, err := h.research.GetThreadAllocation(r.Context(), threadID)
	if err != nil {
		h.serverError(w, err)
		return
	}

	portfolioTier := mergeStringField(request.PortfolioTier, current.PortfolioTier, "core")
	dispatchPolicy := mergeStringField(request.DispatchPolicy, current.DispatchPolicy, "eligible")
	queuePriority := mergeIntField(request.QueuePriority, current.QueuePriority, 50)
	targetBudgetCents := mergeInt64Field(request.TargetBudgetCents, current.TargetBudgetCents, 0)
	maxParallel := mergeIntField(request.MaxParallelExperiments, current.MaxParallelExperiments, 1)

	if portfolioTier != "moonshot" && portfolioTier != "core" && portfolioTier != "micro" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_portfolio_tier"})
		return
	}
	if dispatchPolicy != "eligible" && dispatchPolicy != "hold" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_dispatch_policy"})
		return
	}
	if queuePriority < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_queue_priority"})
		return
	}
	if maxParallel <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_max_parallel_experiments"})
		return
	}

	allocation, err := h.research.UpsertThreadAllocationOverride(r.Context(), research.UpsertThreadAllocationOverrideParams{
		ThreadID:               threadID,
		PortfolioTier:          portfolioTier,
		QueuePriority:          queuePriority,
		DispatchPolicy:         dispatchPolicy,
		TargetBudgetCents:      targetBudgetCents,
		MaxParallelExperiments: maxParallel,
		Rationale:              strings.TrimSpace(request.Rationale),
		CreatedBy:              strings.TrimSpace(request.CreatedBy),
		UpdatedBy:              strings.TrimSpace(request.UpdatedBy),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   defaultResolvedBy(firstNonEmpty(request.UpdatedBy, request.CreatedBy)),
		EventType:  "thread_allocation_override.upserted",
		TargetKind: "thread",
		TargetID:   &threadID,
		PayloadJSON: mustMarshalJSON(map[string]any{
			"previous_allocation_found": ok,
			"allocation":                allocation,
		}),
	}); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{"allocation": allocation})
}

func (h *Handler) DeleteThreadAllocationOverride(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "thread allocation override")
		return
	}

	threadID := strings.TrimSpace(chi.URLParam(r, "id"))
	if threadID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing_thread_id"})
		return
	}

	if err := h.research.DeleteThreadAllocationOverride(r.Context(), threadID); err != nil {
		h.serverError(w, err)
		return
	}

	effective, found, err := h.research.GetThreadAllocation(r.Context(), threadID)
	if err != nil {
		h.serverError(w, err)
		return
	}

	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   "human",
		EventType:  "thread_allocation_override.deleted",
		TargetKind: "thread",
		TargetID:   &threadID,
		PayloadJSON: mustMarshalJSON(map[string]any{
			"effective_allocation_found": found,
			"effective_allocation":       effective,
		}),
	}); err != nil {
		h.serverError(w, err)
		return
	}

	response := map[string]any{
		"thread_id": threadID,
		"cleared":   true,
	}
	if found {
		response["effective_allocation"] = effective
	} else {
		response["effective_allocation"] = nil
	}
	writeJSON(w, http.StatusAccepted, response)
}

func (h *Handler) ReplanThread(w http.ResponseWriter, r *http.Request) {
	threadID := strings.TrimSpace(chi.URLParam(r, "id"))
	if threadID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing_thread_id"})
		return
	}

	request := architect.RunRequest{
		Mode:        architect.RunModeThreadPlan,
		ThreadID:    threadID,
		TriggerKind: "human_override",
		Limit:       1,
	}

	if h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "architect_thread_plan", request)
		if err == nil {
			if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
				ActorKind:  "human",
				ActorRef:   "human",
				EventType:  "thread.replan_scheduled",
				TargetKind: "thread",
				TargetID:   &threadID,
				PayloadJSON: mustMarshalJSON(map[string]any{
					"job_id":       job.ID,
					"trigger_kind": request.TriggerKind,
				}),
			}); err != nil {
				h.serverError(w, err)
				return
			}
			writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
			return
		}
		if !errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
			h.serverError(w, err)
			return
		}
	}

	if h.architect == nil {
		notImplemented(w, "thread replan")
		return
	}

	result, err := h.architect.Run(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   "human",
		EventType:  "thread.replan_scheduled",
		TargetKind: "thread",
		TargetID:   &threadID,
		PayloadJSON: mustMarshalJSON(map[string]any{
			"trigger_kind": request.TriggerKind,
			"result":       result,
		}),
	}); err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) RerunExperiment(w http.ResponseWriter, r *http.Request) {
	if h.engineerControl == nil {
		notImplemented(w, "experiment rerun")
		return
	}

	experimentID := strings.TrimSpace(chi.URLParam(r, "id"))
	if experimentID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing_experiment_id"})
		return
	}

	run, err := h.engineerControl.Rerun(r.Context(), experimentID)
	if err != nil {
		if errors.Is(err, research.ErrExperimentNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "experiment_not_found"})
			return
		}
		if strings.Contains(err.Error(), "active run already exists") {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "active_run_exists"})
			return
		}
		h.serverError(w, err)
		return
	}

	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   "human",
		EventType:  "experiment.rerun_requested",
		TargetKind: "experiment",
		TargetID:   &experimentID,
		PayloadJSON: mustMarshalJSON(map[string]any{
			"run_id": run.ID,
			"status": run.Status,
		}),
	}); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"experiment_id": experimentID,
		"run":           run,
	})
}

func (h *Handler) recordAuditEvent(ctx context.Context, params research.CreateAuditEventParams) error {
	if h.research == nil {
		return nil
	}
	_, err := h.research.CreateAuditEvent(ctx, params)
	return err
}

func mergeStringField(override *string, current string, fallback string) string {
	if override != nil {
		return strings.TrimSpace(*override)
	}
	if trimmed := strings.TrimSpace(current); trimmed != "" {
		return trimmed
	}
	return fallback
}

func mergeIntField(override *int, current int, fallback int) int {
	if override != nil {
		return *override
	}
	if current != 0 {
		return current
	}
	return fallback
}

func mergeInt64Field(override *int64, current int64, fallback int64) int64 {
	if override != nil {
		return *override
	}
	if current != 0 {
		return current
	}
	return fallback
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func mustMarshalJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		return []byte(`{}`)
	}
	return data
}
