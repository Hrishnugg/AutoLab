package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	if h.research != nil {
		items, nextCursor, err := h.research.ListWorkflowRunOperatorRecords(r.Context(), research.ListWorkflowRunOperatorParams{
			Limit:        parseLimit(r),
			Cursor:       strings.TrimSpace(r.URL.Query().Get("cursor")),
			WorkflowKind: strings.TrimSpace(r.URL.Query().Get("workflow_kind")),
			Status:       strings.TrimSpace(r.URL.Query().Get("status")),
			TargetKind:   strings.TrimSpace(r.URL.Query().Get("target_kind")),
			TargetID:     strings.TrimSpace(r.URL.Query().Get("target_id")),
			FailureClass: strings.TrimSpace(r.URL.Query().Get("failure_class")),
		})
		if err != nil {
			h.serverError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":       items,
			"next_cursor": nextCursor,
		})
		return
	}

	if h.jobs == nil {
		notImplemented(w, "jobs")
		return
	}

	items, err := h.jobs.ListContext(r.Context(), parseLimit(r))
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	jobID := chi.URLParam(r, "id")
	if jobID == "" {
		writeError(w, http.StatusBadRequest, "missing_job_id", "")
		return
	}

	if h.research != nil {
		job, ok, err := h.research.GetWorkflowRunOperatorRecord(r.Context(), jobID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		if !ok {
			writeError(w, http.StatusNotFound, "job_not_found", "")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"job": job,
		})
		return
	}

	if h.jobs == nil {
		notImplemented(w, "jobs")
		return
	}

	job, ok, err := h.jobs.GetContext(r.Context(), jobID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "job_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"job": job,
	})
}
