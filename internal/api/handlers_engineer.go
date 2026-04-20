package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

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
