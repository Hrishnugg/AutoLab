package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/strategic"
)

func (h *Handler) ListStrategicCouncilSessions(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "strategic council sessions")
		return
	}

	items, err := h.research.ListStrategicCouncilSessions(r.Context(), research.ListStrategicCouncilSessionsParams{
		Limit:       parseLimit(r),
		SessionKind: strings.TrimSpace(r.URL.Query().Get("session_kind")),
		Status:      strings.TrimSpace(r.URL.Query().Get("status")),
		ScopeKind:   strings.TrimSpace(r.URL.Query().Get("scope_kind")),
		ScopeRef:    strings.TrimSpace(r.URL.Query().Get("scope_ref")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) GetStrategicCouncilSession(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "strategic council session")
		return
	}

	sessionID := strings.TrimSpace(chi.URLParam(r, "id"))
	if sessionID == "" {
		writeError(w, http.StatusBadRequest, "missing_session_id", "")
		return
	}

	session, ok, err := h.research.GetStrategicCouncilSession(r.Context(), sessionID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "strategic_session_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"session": session})
}

func (h *Handler) ListStrategicCouncilVotes(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "strategic council votes")
		return
	}

	round := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("round")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			round = parsed
		}
	}

	items, err := h.research.ListStrategicCouncilVotes(r.Context(), research.ListStrategicCouncilVotesParams{
		Limit:     parseLimit(r),
		SessionID: strings.TrimSpace(r.URL.Query().Get("session_id")),
		Round:     round,
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) RunStrategicCouncil(w http.ResponseWriter, r *http.Request) {
	if h.strategic == nil {
		notImplemented(w, "strategic council")
		return
	}

	var request strategic.RunRequest
	async := true
	if r.Body != nil {
		defer r.Body.Close()
		var payload struct {
			Limit       int    `json:"limit"`
			SessionKind string `json:"session_kind"`
			ThreadID    string `json:"thread_id"`
			TriggerKind string `json:"trigger_kind"`
			Async       *bool  `json:"async"`
		}
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&payload); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_json", "")
			return
		}
		request = strategic.RunRequest{
			Limit:       payload.Limit,
			SessionKind: payload.SessionKind,
			ThreadID:    payload.ThreadID,
			TriggerKind: payload.TriggerKind,
		}
		if payload.Async != nil {
			async = *payload.Async
		}
	}

	if async && h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "strategic_council", request)
		if err != nil {
			if errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				job := h.jobs.Submit("strategic_council", func(ctx context.Context) (any, error) {
					return h.strategic.Run(ctx, request)
				})
				writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
				return
			}
			h.serverError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
		return
	}

	result, err := h.strategic.Run(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) ResolveStrategicCouncilSession(w http.ResponseWriter, r *http.Request) {
	if h.strategic == nil {
		notImplemented(w, "strategic council")
		return
	}

	sessionID := strings.TrimSpace(chi.URLParam(r, "id"))
	if sessionID == "" {
		writeError(w, http.StatusBadRequest, "missing_session_id", "")
		return
	}

	var request struct {
		Decision string `json:"decision"`
		Summary  string `json:"summary"`
	}
	if r.Body != nil {
		defer r.Body.Close()
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_json", "")
			return
		}
	}

	decision := strings.ToLower(strings.TrimSpace(request.Decision))
	switch decision {
	case "apply", "dismiss":
	default:
		writeError(w, http.StatusBadRequest, "invalid_decision", "")
		return
	}

	if err := h.strategic.Resolve(r.Context(), strategic.ResolveRequest{
		SessionID: sessionID,
		Decision:  decision,
		Summary:   strings.TrimSpace(request.Summary),
	}); err != nil {
		h.serverError(w, err)
		return
	}
	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   "human",
		EventType:  "strategic_council_session.resolved",
		TargetKind: "strategic_council_session",
		TargetID:   &sessionID,
		PayloadJSON: mustMarshalJSON(map[string]any{
			"decision": decision,
			"summary":  strings.TrimSpace(request.Summary),
		}),
	}); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"session_id": sessionID,
		"decision":   decision,
		"status":     "resolved",
	})
}
