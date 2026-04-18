package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/reviewer"
	"github.com/Hrishnugg/AutoLab/internal/strategic"
)

func (h *Handler) ListProposals(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}

	rows, err := h.db.Query(r.Context(), `
		SELECT
			id::text,
			thread_id::text,
			COALESCE(source_research_item_id::text, '') AS source_research_item_id,
			title,
			status,
			COALESCE(approved_by, '') AS approved_by,
			CASE WHEN current_manifest_id IS NULL THEN NULL ELSE current_manifest_id::text END AS current_manifest_id,
			(
				SELECT COUNT(*)
				FROM proposal_reviews pr
				WHERE pr.proposal_id = proposals.id
			) AS review_count,
			created_at,
			updated_at
		FROM proposals
		ORDER BY updated_at DESC
		LIMIT $1
	`, parseLimit(r))
	if err != nil {
		h.serverError(w, err)
		return
	}
	defer rows.Close()

	type proposal struct {
		ID                   string    `json:"id"`
		ThreadID             string    `json:"thread_id"`
		SourceResearchItemID string    `json:"source_research_item_id"`
		Title                string    `json:"title"`
		Status               string    `json:"status"`
		ApprovedBy           string    `json:"approved_by"`
		CurrentManifestID    *string   `json:"current_manifest_id"`
		ReviewCount          int       `json:"review_count"`
		CreatedAt            time.Time `json:"created_at"`
		UpdatedAt            time.Time `json:"updated_at"`
	}

	items := make([]proposal, 0)
	for rows.Next() {
		var item proposal
		if err := rows.Scan(
			&item.ID,
			&item.ThreadID,
			&item.SourceResearchItemID,
			&item.Title,
			&item.Status,
			&item.ApprovedBy,
			&item.CurrentManifestID,
			&item.ReviewCount,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			h.serverError(w, err)
			return
		}
		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) GetProposalDetail(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "proposal detail")
		return
	}

	proposalID := chi.URLParam(r, "id")
	if strings.TrimSpace(proposalID) == "" {
		writeError(w, http.StatusBadRequest, "missing_proposal_id", "")
		return
	}

	detail, err := h.research.GetProposalDetail(r.Context(), proposalID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "proposal_not_found", "")
			return
		}
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"proposal": detail})
}

func (h *Handler) ListProposalReviews(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "proposal reviews")
		return
	}

	items, err := h.research.ListProposalReviews(r.Context(), research.ListProposalReviewsParams{
		Limit:      parseLimit(r),
		ProposalID: strings.TrimSpace(r.URL.Query().Get("proposal_id")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) RunArchitect(w http.ResponseWriter, r *http.Request) {
	if h.architect == nil {
		notImplemented(w, "architect")
		return
	}

	request, async, ok := decodeArchitectRunRequest(w, r)
	if !ok {
		return
	}

	if async && h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "architect", request)
		if err != nil {
			if errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				job := h.jobs.Submit("architect", func(ctx context.Context) (any, error) {
					return h.architect.Run(ctx, request)
				})
				writeJSON(w, http.StatusAccepted, map[string]any{
					"job": job,
				})
				return
			}
			h.serverError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"job": job,
		})
		return
	}

	result, err := h.architect.Run(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) RunArchitectThreadPlan(w http.ResponseWriter, r *http.Request) {
	if h.architect == nil {
		notImplemented(w, "architect thread plan")
		return
	}

	request, async, ok := decodeArchitectThreadPlanRunRequest(w, r)
	if !ok {
		return
	}

	if async && h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "architect_thread_plan", request)
		if err != nil {
			if errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				job := h.jobs.Submit("architect_thread_plan", func(ctx context.Context) (any, error) {
					return h.architect.Run(ctx, request)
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

	result, err := h.architect.Run(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) RunReview(w http.ResponseWriter, r *http.Request) {
	if h.reviewer == nil {
		notImplemented(w, "review")
		return
	}

	request, async, ok := decodeReviewRunRequest(w, r)
	if !ok {
		return
	}

	if async && h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "review", request)
		if err != nil {
			if errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				job := h.jobs.Submit("review", func(ctx context.Context) (any, error) {
					return h.reviewer.Run(ctx, request)
				})
				writeJSON(w, http.StatusAccepted, map[string]any{
					"job": job,
				})
				return
			}
			h.serverError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"job": job,
		})
		return
	}

	result, err := h.reviewer.Run(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) ApproveProposal(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "proposal approval")
		return
	}

	proposalID := chi.URLParam(r, "id")
	if proposalID == "" {
		writeError(w, http.StatusBadRequest, "missing_proposal_id", "")
		return
	}

	var request struct {
		ApprovedBy string `json:"approved_by"`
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

	approvedBy := strings.TrimSpace(request.ApprovedBy)
	if approvedBy == "" {
		approvedBy = "human"
	}

	if err := h.research.UpdateProposalStatus(r.Context(), proposalID, "approved", &approvedBy); err != nil {
		h.serverError(w, err)
		return
	}

	if threadID, err := h.lookupProposalThreadID(r.Context(), proposalID); err == nil {
		refresher := manifests.NewPersistedRefresher(h.research)
		if err := refresher.ScheduleProposalAndThread(r.Context(), proposalID, threadID, "human_approved_proposal"); err != nil {
			h.serverError(w, err)
			return
		}
		if h.jobs != nil {
			if _, err := h.jobs.SubmitPersisted(r.Context(), "strategic_council", strategic.RunRequest{
				SessionKind: "thread_review",
				ThreadID:    threadID,
				TriggerKind: "human_override",
				Limit:       1,
			}); err != nil {
				h.logger.Error("proposal.approved: strategic_council job submission failed (approval persisted)",
					"proposal_id", proposalID,
					"thread_id", threadID,
					"error", err)
			}
		}
	}
	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   approvedBy,
		EventType:  "proposal.approved",
		TargetKind: "proposal",
		TargetID:   &proposalID,
		PayloadJSON: mustMarshalJSON(map[string]any{
			"approved_by": approvedBy,
		}),
	}); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"proposal_id": proposalID,
		"status":      "approved",
		"approved_by": approvedBy,
	})
}

func decodeArchitectRunRequest(w http.ResponseWriter, r *http.Request) (architect.RunRequest, bool, bool) {
	var request struct {
		Limit int   `json:"limit"`
		Async *bool `json:"async"`
	}

	if !decodeJSONBody(w, r, &request) {
		return architect.RunRequest{}, false, false
	}

	async := false
	if request.Async != nil {
		async = *request.Async
	}

	return architect.RunRequest{Limit: request.Limit}, async, true
}

func decodeArchitectThreadPlanRunRequest(w http.ResponseWriter, r *http.Request) (architect.RunRequest, bool, bool) {
	var request struct {
		Limit       int    `json:"limit"`
		ThreadID    string `json:"thread_id"`
		TriggerKind string `json:"trigger_kind"`
		Async       *bool  `json:"async"`
	}

	if !decodeJSONBody(w, r, &request) {
		return architect.RunRequest{}, false, false
	}

	async := false
	if request.Async != nil {
		async = *request.Async
	}

	return architect.RunRequest{
		Limit:       request.Limit,
		Mode:        architect.RunModeThreadPlan,
		ThreadID:    strings.TrimSpace(request.ThreadID),
		TriggerKind: strings.TrimSpace(request.TriggerKind),
	}, async, true
}

func decodeReviewRunRequest(w http.ResponseWriter, r *http.Request) (reviewer.RunRequest, bool, bool) {
	var request struct {
		Limit int   `json:"limit"`
		Async *bool `json:"async"`
	}

	if !decodeJSONBody(w, r, &request) {
		return reviewer.RunRequest{}, false, false
	}

	async := false
	if request.Async != nil {
		async = *request.Async
	}

	return reviewer.RunRequest{Limit: request.Limit}, async, true
}
