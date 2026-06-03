package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type engineerSessionEnvelope struct {
	research.EngineerSession
	WorkspacePath    *string `json:"workspace_path,omitempty"`
	WorkspaceGitRoot *string `json:"workspace_git_root,omitempty"`
}

func (h *Handler) GetEngineerSessionForExperiment(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}

	experimentID := strings.TrimSpace(chi.URLParam(r, "id"))
	if experimentID == "" {
		writeError(w, http.StatusBadRequest, "missing_experiment_id", "")
		return
	}

	detail, err := h.research.GetExperimentDetail(r.Context(), experimentID)
	if err != nil {
		if errors.Is(err, research.ErrExperimentNotFound) {
			writeError(w, http.StatusNotFound, "experiment_not_found", "")
			return
		}
		h.serverError(w, err)
		return
	}

	session, ok, err := h.research.GetEngineerSessionByExperiment(r.Context(), experimentID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"session": nil})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"session": engineerSessionEnvelope{
			EngineerSession:  session,
			WorkspacePath:    detail.Experiment.WorkspacePath,
			WorkspaceGitRoot: detail.Experiment.WorkspaceGitRoot,
		},
	})
}

func (h *Handler) ListEngineerIterationsForSession(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}

	sessionID := strings.TrimSpace(chi.URLParam(r, "sessionId"))
	if sessionID == "" {
		writeError(w, http.StatusBadRequest, "invalid_session_id", "")
		return
	}

	iterations, err := h.research.ListEngineerIterationsBySession(r.Context(), sessionID)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"iterations": iterations,
	})
}

func (h *Handler) ListEngineerToolCallsForIteration(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}

	iterationID := strings.TrimSpace(chi.URLParam(r, "iterationId"))
	if iterationID == "" {
		writeError(w, http.StatusBadRequest, "invalid_iteration_id", "")
		return
	}

	calls, err := h.research.ListEngineerToolCallsByIteration(r.Context(), iterationID, parseLimit(r))
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"tool_calls": calls,
	})
}

func (h *Handler) ListCriticReviewsForIteration(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}

	iterationID := strings.TrimSpace(chi.URLParam(r, "iterationId"))
	if iterationID == "" {
		writeError(w, http.StatusBadRequest, "invalid_iteration_id", "")
		return
	}

	reviews, err := h.research.ListCriticReviewsByIteration(r.Context(), iterationID)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"reviews": reviews,
	})
}
