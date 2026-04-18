package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/manifests"
)

func (h *Handler) CurrentManifest(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "current manifest")
		return
	}

	current, ok, err := h.research.GetLatestManifest(r.Context(), "global", nil, nil)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"manifest": nil})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"manifest": current,
	})
}

func (h *Handler) GetManifest(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "manifest detail")
		return
	}

	manifestID := strings.TrimSpace(chi.URLParam(r, "id"))
	if manifestID == "" {
		writeError(w, http.StatusBadRequest, "missing_manifest_id", "")
		return
	}

	manifest, ok, err := h.research.GetManifest(r.Context(), manifestID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "manifest_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"manifest": manifest})
}

func (h *Handler) GetThreadManifest(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "thread manifest")
		return
	}

	threadID := strings.TrimSpace(chi.URLParam(r, "id"))
	if threadID == "" {
		writeError(w, http.StatusBadRequest, "missing_thread_id", "")
		return
	}

	manifest, ok, err := h.research.GetLatestManifest(r.Context(), "thread", &threadID, nil)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"manifest": nil})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"manifest": manifest})
}

func (h *Handler) GetProposalManifest(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "proposal manifest")
		return
	}

	proposalID := strings.TrimSpace(chi.URLParam(r, "id"))
	if proposalID == "" {
		writeError(w, http.StatusBadRequest, "missing_proposal_id", "")
		return
	}

	manifest, ok, err := h.research.GetLatestManifest(r.Context(), "proposal", nil, &proposalID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"manifest": nil})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"manifest": manifest})
}

func (h *Handler) RebuildManifest(w http.ResponseWriter, r *http.Request) {
	if h.manifestRebuild == nil {
		notImplemented(w, "manifest rebuild")
		return
	}

	var request manifests.RebuildRequest
	if r.Body != nil {
		defer r.Body.Close()
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_json", "")
			return
		}
	}

	result, err := h.manifestRebuild.Rebuild(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}
