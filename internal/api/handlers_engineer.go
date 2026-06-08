package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type engineerSessionEnvelope struct {
	research.EngineerSession
	WorkspacePath    *string `json:"workspace_path,omitempty"`
	WorkspaceGitRoot *string `json:"workspace_git_root,omitempty"`
}

func parseEngineerSessionsLimit(r *http.Request) int {
	raw := strings.TrimSpace(r.URL.Query().Get("limit"))
	if raw == "" {
		return 50
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 50
	}
	if value > 100 {
		return 100
	}
	return value
}

func (h *Handler) ListEngineerSessions(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}

	sessions, err := h.research.ListEngineerSessionSummaries(r.Context(), research.ListEngineerSessionSummariesParams{
		Status: strings.TrimSpace(r.URL.Query().Get("status")),
		Limit:  parseEngineerSessionsLimit(r),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"sessions": sessions,
	})
}

func (h *Handler) GetEngineerSession(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}

	sessionID := strings.TrimSpace(chi.URLParam(r, "sessionId"))
	if sessionID == "" {
		writeError(w, http.StatusBadRequest, "invalid_session_id", "")
		return
	}

	session, ok, err := h.research.GetEngineerSessionSummary(r.Context(), sessionID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "engineer_session_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"session": session,
	})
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
