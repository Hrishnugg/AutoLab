package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func (h *Handler) ListThreads(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}

	query, args := buildListThreadsQuery(r)
	rows, err := h.db.Query(r.Context(), query, args...)
	if err != nil {
		h.serverError(w, err)
		return
	}
	defer rows.Close()

	type thread struct {
		ID                string  `json:"id"`
		Slug              string  `json:"slug"`
		Title             string  `json:"title"`
		Status            string  `json:"status"`
		CurrentManifestID *string `json:"current_manifest_id"`
		Priority          int     `json:"priority"`
		Allocation        struct {
			PortfolioTier          string `json:"portfolio_tier"`
			QueuePriority          int    `json:"queue_priority"`
			DispatchPolicy         string `json:"dispatch_policy"`
			TargetBudgetCents      int64  `json:"target_budget_cents"`
			MaxParallelExperiments int    `json:"max_parallel_experiments"`
		} `json:"allocation"`
		UpdatedAt time.Time `json:"updated_at"`
	}

	items := make([]thread, 0)
	for rows.Next() {
		var item thread
		if err := rows.Scan(
			&item.ID,
			&item.Slug,
			&item.Title,
			&item.Status,
			&item.CurrentManifestID,
			&item.Priority,
			&item.Allocation.PortfolioTier,
			&item.Allocation.QueuePriority,
			&item.Allocation.DispatchPolicy,
			&item.Allocation.TargetBudgetCents,
			&item.Allocation.MaxParallelExperiments,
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

func buildListThreadsQuery(r *http.Request) (string, []any) {
	clauses := []string{"1=1"}
	args := make([]any, 0, 4)
	queryValues := r.URL.Query()
	appendQueryFilter(&clauses, &args, "t.status", queryValues.Get("status"))
	appendQueryFilter(&clauses, &args, "COALESCE(ta.dispatch_policy, 'eligible')", queryValues.Get("dispatch_policy"))
	appendQueryFilter(&clauses, &args, "COALESCE(ta.portfolio_tier, 'core')", queryValues.Get("portfolio_tier"))
	args = append(args, parseLimit(r))

	return fmt.Sprintf(`
		SELECT
			t.id::text,
			t.slug,
			t.title,
			t.status,
			CASE WHEN t.current_manifest_id IS NULL THEN NULL ELSE t.current_manifest_id::text END,
			t.priority,
			COALESCE(ta.portfolio_tier, 'core'),
			COALESCE(ta.queue_priority, t.priority),
			COALESCE(ta.dispatch_policy, 'eligible'),
			COALESCE(ta.target_budget_cents, 0),
			COALESCE(ta.max_parallel_experiments, 1),
			t.updated_at
		FROM research_threads t
		LEFT JOIN effective_thread_allocations ta ON ta.thread_id = t.id
		WHERE %s
		ORDER BY t.updated_at DESC
		LIMIT $%d
	`, strings.Join(clauses, " AND "), len(args)), args
}

func (h *Handler) GetThreadDetail(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "thread detail")
		return
	}

	threadID := chi.URLParam(r, "id")
	if strings.TrimSpace(threadID) == "" {
		writeError(w, http.StatusBadRequest, "missing_thread_id", "")
		return
	}

	detail, err := h.research.GetThreadDetail(r.Context(), threadID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "thread_not_found", "")
			return
		}
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"thread": detail})
}

func (h *Handler) ListThreadPrograms(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "thread programs")
		return
	}

	threadID := chi.URLParam(r, "id")
	if strings.TrimSpace(threadID) == "" {
		writeError(w, http.StatusBadRequest, "missing_thread_id", "")
		return
	}

	items, err := h.research.ListThreadProgramPlans(r.Context(), threadID, parseLimit(r))
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) ListThreadBacklog(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "thread backlog")
		return
	}

	threadID := chi.URLParam(r, "id")
	if strings.TrimSpace(threadID) == "" {
		writeError(w, http.StatusBadRequest, "missing_thread_id", "")
		return
	}

	items, err := h.research.ListThreadBacklogItems(r.Context(), research.ListThreadBacklogItemsParams{
		ThreadID: threadID,
		Status:   strings.TrimSpace(r.URL.Query().Get("status")),
		Kind:     strings.TrimSpace(r.URL.Query().Get("kind")),
		Limit:    parseLimit(r),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
