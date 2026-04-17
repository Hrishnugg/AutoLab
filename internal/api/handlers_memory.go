package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/memory"
)

func (h *Handler) SearchMemory(w http.ResponseWriter, r *http.Request) {
	if h.memorySearch == nil {
		notImplemented(w, "memory search")
		return
	}

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		writeError(w, http.StatusBadRequest, "missing_query", "")
		return
	}

	result, err := h.memorySearch.Search(r.Context(), memory.SearchRequest{
		Query: query,
		Limit: parseLimit(r),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) RunMemoryEmbedding(w http.ResponseWriter, r *http.Request) {
	if h.memoryEmbed == nil {
		notImplemented(w, "memory embedding")
		return
	}

	var request memory.RunRequest
	if r.Body != nil {
		defer r.Body.Close()
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_json", "")
			return
		}
	}

	result, err := h.memoryEmbed.Run(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}
