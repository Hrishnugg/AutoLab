package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

// ListAdminTokens returns all operator tokens (active + revoked), newest
// first. Never includes the raw token — only metadata (name, prefix, timestamps).
func (h *Handler) ListAdminTokens(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}
	tokens, err := h.research.ListOperatorTokens(r.Context())
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": tokens})
}

// IssueAdminToken creates a new operator token. Body: `{"operator_name": "..."}`.
// The response includes the raw token *once* — it cannot be recovered later.
// The caller must be authenticated via the admin-token middleware (either
// a per-operator token or the env fallback).
func (h *Handler) IssueAdminToken(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}
	var body struct {
		OperatorName string `json:"operator_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body",
			"Request body must be JSON with an operator_name field.")
		return
	}
	name := strings.TrimSpace(body.OperatorName)
	if name == "" {
		writeError(w, http.StatusBadRequest, "missing_operator_name",
			"operator_name must be a non-empty string.")
		return
	}
	token, raw, err := h.research.IssueOperatorToken(r.Context(), name)
	if err != nil {
		h.serverError(w, err)
		return
	}
	issuer := OperatorNameFromContext(r.Context())
	h.logger.Info("operator token issued",
		"issued_by", issuer,
		"token_id", token.ID,
		"operator_name", token.OperatorName,
		"token_prefix", token.TokenPrefix,
	)
	writeJSON(w, http.StatusCreated, map[string]any{
		"token": raw,
		"meta":  token,
	})
}

// RevokeAdminToken soft-deletes an operator token by id. Already-revoked
// tokens are a no-op (the original revoked_at is preserved).
func (h *Handler) RevokeAdminToken(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}
	id := chi.URLParam(r, "id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing_id",
			"Token id path parameter is required.")
		return
	}
	if err := h.research.RevokeOperatorToken(r.Context(), id); err != nil {
		if errors.Is(err, research.ErrOperatorTokenNotFound) {
			writeError(w, http.StatusNotFound, "token_not_found",
				"No operator token with that id.")
			return
		}
		h.serverError(w, err)
		return
	}
	issuer := OperatorNameFromContext(r.Context())
	h.logger.Info("operator token revoked",
		"revoked_by", issuer,
		"token_id", id,
	)
	w.WriteHeader(http.StatusNoContent)
}
