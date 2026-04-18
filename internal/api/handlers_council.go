package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/council"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

func (h *Handler) ListCouncilEscalations(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "council escalations")
		return
	}

	items, err := h.research.ListCouncilEscalations(r.Context(), research.ListCouncilEscalationsParams{
		Limit:      parseLimit(r),
		ProposalID: strings.TrimSpace(r.URL.Query().Get("proposal_id")),
		Status:     strings.TrimSpace(r.URL.Query().Get("status")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) ListCouncilVotes(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "council votes")
		return
	}

	items, err := h.research.ListCouncilVotes(r.Context(), research.ListCouncilVotesParams{
		Limit:      parseLimit(r),
		ProposalID: strings.TrimSpace(r.URL.Query().Get("proposal_id")),
		Status:     strings.TrimSpace(r.URL.Query().Get("status")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) RunCouncil(w http.ResponseWriter, r *http.Request) {
	if h.council == nil {
		notImplemented(w, "council")
		return
	}

	request, async, ok := decodeCouncilRunRequest(w, r)
	if !ok {
		return
	}

	if async && h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "council", request)
		if err != nil {
			if errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				job := h.jobs.Submit("council", func(ctx context.Context) (any, error) {
					return h.council.Run(ctx, request)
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

	result, err := h.council.Run(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) ResolveCouncilEscalation(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "council escalation resolution")
		return
	}

	escalationID := chi.URLParam(r, "id")
	if strings.TrimSpace(escalationID) == "" {
		writeError(w, http.StatusBadRequest, "missing_id", "")
		return
	}

	var request struct {
		Decision   string `json:"decision"`
		Summary    string `json:"summary"`
		ResolvedBy string `json:"resolved_by"`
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
	case "approve", "revise", "reject":
	default:
		writeError(w, http.StatusBadRequest, "invalid_decision", "")
		return
	}

	if err := h.research.ResolveCouncilEscalationByHuman(r.Context(), research.ResolveCouncilEscalationParams{
		EscalationID: escalationID,
		Decision:     decision,
		Summary:      strings.TrimSpace(request.Summary),
		ResolvedBy:   strings.TrimSpace(request.ResolvedBy),
	}); err != nil {
		h.serverError(w, err)
		return
	}

	if proposalID, threadID, err := h.lookupCouncilEscalationTargets(r.Context(), escalationID); err == nil {
		refresher := manifests.NewPersistedRefresher(h.research)
		if err := refresher.ScheduleProposalAndThread(r.Context(), proposalID, threadID, "human_resolved_council_escalation"); err != nil {
			h.serverError(w, err)
			return
		}
		if decision == "revise" {
			scheduler := architect.NewPersistedScheduler(h.research)
			if err := scheduler.ScheduleThreadPlan(r.Context(), threadID, "human_override"); err != nil {
				h.serverError(w, err)
				return
			}
		}
	}
	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   defaultResolvedBy(request.ResolvedBy),
		EventType:  "council_escalation.resolved",
		TargetKind: "council_escalation",
		TargetID:   &escalationID,
		PayloadJSON: mustMarshalJSON(map[string]any{
			"decision": decision,
			"summary":  strings.TrimSpace(request.Summary),
		}),
	}); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"escalation_id":   escalationID,
		"decision":        decision,
		"proposal_status": proposalStatusForCouncilDecision(decision),
		"resolved_by":     defaultResolvedBy(request.ResolvedBy),
	})
}

func proposalStatusForCouncilDecision(decision string) string {
	switch strings.ToLower(strings.TrimSpace(decision)) {
	case "approve":
		return "approved"
	case "reject":
		return "rejected"
	default:
		return "revision_requested"
	}
}

func defaultResolvedBy(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "human"
	}
	return value
}

func decodeCouncilRunRequest(w http.ResponseWriter, r *http.Request) (council.RunRequest, bool, bool) {
	var request struct {
		Limit int   `json:"limit"`
		Async *bool `json:"async"`
	}

	if !decodeJSONBody(w, r, &request) {
		return council.RunRequest{}, false, false
	}

	async := false
	if request.Async != nil {
		async = *request.Async
	}

	return council.RunRequest{Limit: request.Limit}, async, true
}
