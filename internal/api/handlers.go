package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/cache"
	"github.com/Hrishnugg/AutoLab/internal/chronicler"
	"github.com/Hrishnugg/AutoLab/internal/council"
	"github.com/Hrishnugg/AutoLab/internal/discoverymesh"
	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/fulltext"
	"github.com/Hrishnugg/AutoLab/internal/ingest"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/live"
	"github.com/Hrishnugg/AutoLab/internal/manifests"
	"github.com/Hrishnugg/AutoLab/internal/memory"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/reviewer"
	"github.com/Hrishnugg/AutoLab/internal/scout"
	"github.com/Hrishnugg/AutoLab/internal/storage"
	"github.com/Hrishnugg/AutoLab/internal/strategic"
	"github.com/Hrishnugg/AutoLab/internal/taste"
)

type ReadyChecker func(context.Context) error

const listExperimentsBaseQuery = `
	FROM (
		SELECT
			experiments.id::text AS id,
			experiments.proposal_id::text AS proposal_id,
			experiments.thread_id::text AS thread_id,
			experiments.name AS name,
			COALESCE(
				CASE latest_run.status
					WHEN 'starting' THEN 'running'
					WHEN 'running' THEN 'running'
					WHEN 'queued' THEN 'queued'
					WHEN 'succeeded' THEN 'succeeded'
					WHEN 'failed' THEN 'failed'
					WHEN 'timed_out' THEN 'failed'
					WHEN 'cancelled' THEN 'cancelled'
					ELSE NULL
				END,
				experiments.status
			) AS status,
			COALESCE(latest_run.provider_name, '') AS provider_name,
			COALESCE(latest_run.status, '') AS latest_run_status,
			COALESCE(latest_run.failure_class, '') AS latest_run_failure_class,
			experiments.updated_at AS updated_at
		FROM experiments
		LEFT JOIN LATERAL (
			SELECT provider_name, status, failure_class
			FROM experiment_runs er
			WHERE er.experiment_id = experiments.id
			ORDER BY er.created_at DESC, er.updated_at DESC
			LIMIT 1
		) latest_run ON TRUE
	) experiment_list
`

type Handler struct {
	logger           *slog.Logger
	readyCheck       ReadyChecker
	db               *pgxpool.Pool
	arxivSync        ingest.ArxivSyncer
	discoverySync    discoverysources.DefaultSyncer
	discoveryMesh    discoverymesh.Planner
	fullText         fulltext.Hydrator
	research         *research.Store
	scout            scout.Runner
	architect        architect.Runner
	reviewer         reviewer.Runner
	council          council.Runner
	strategic        strategic.Runner
	engineerDispatch engineer.Dispatcher
	engineerSync     engineer.Syncer
	engineerRead     engineer.Reader
	engineerControl  engineer.Controller
	chronicler       chronicler.Runner
	manifestRebuild  manifests.Rebuilder
	memoryEmbed      memory.Embedder
	memorySearch     memory.Searcher
	tasteBacktest    taste.Backtester
	tasteCompare     taste.Comparator
	tasteConvergence taste.ConvergenceRunner
	tasteInternal    taste.InternalConsistencyRunner
	tasteOutcomes    taste.OutcomeBackfiller
	jobs             *jobs.Manager
	artifactStore    *storage.LocalStore
	live             *live.Broker
	overviewCache    *cache.SingleValue[research.ControlPlaneOverview]
}

func NewHandler(
	logger *slog.Logger,
	readyCheck ReadyChecker,
	db *pgxpool.Pool,
	arxivSync ingest.ArxivSyncer,
	discoverySync discoverysources.DefaultSyncer,
	discoveryMesh discoverymesh.Planner,
	fullTextHydrator fulltext.Hydrator,
	researchStore *research.Store,
	scoutRunner scout.Runner,
	architectRunner architect.Runner,
	reviewerRunner reviewer.Runner,
	councilRunner council.Runner,
	strategicRunner strategic.Runner,
	engineerDispatcher engineer.Dispatcher,
	engineerSyncer engineer.Syncer,
	engineerReader engineer.Reader,
	engineerController engineer.Controller,
	chroniclerRunner chronicler.Runner,
	manifestRebuilder manifests.Rebuilder,
	memoryEmbedder memory.Embedder,
	memorySearcher memory.Searcher,
	tasteBacktester taste.Backtester,
	tasteConvergenceRunner taste.ConvergenceRunner,
	tasteInternalRunner taste.InternalConsistencyRunner,
	jobManager *jobs.Manager,
) *Handler {
	tasteComparator, _ := any(tasteBacktester).(taste.Comparator)
	if tasteComparator == nil {
		tasteComparator, _ = any(tasteConvergenceRunner).(taste.Comparator)
	}
	tasteOutcomeBackfiller, _ := any(tasteBacktester).(taste.OutcomeBackfiller)
	if tasteOutcomeBackfiller == nil {
		tasteOutcomeBackfiller, _ = any(tasteInternalRunner).(taste.OutcomeBackfiller)
	}
	return &Handler{
		logger:           logger,
		readyCheck:       readyCheck,
		db:               db,
		arxivSync:        arxivSync,
		discoverySync:    discoverySync,
		discoveryMesh:    discoveryMesh,
		fullText:         fullTextHydrator,
		research:         researchStore,
		scout:            scoutRunner,
		architect:        architectRunner,
		reviewer:         reviewerRunner,
		council:          councilRunner,
		strategic:        strategicRunner,
		engineerDispatch: engineerDispatcher,
		engineerSync:     engineerSyncer,
		engineerRead:     engineerReader,
		engineerControl:  engineerController,
		chronicler:       chroniclerRunner,
		manifestRebuild:  manifestRebuilder,
		memoryEmbed:      memoryEmbedder,
		memorySearch:     memorySearcher,
		tasteBacktest:    tasteBacktester,
		tasteCompare:     tasteComparator,
		tasteConvergence: tasteConvergenceRunner,
		tasteInternal:    tasteInternalRunner,
		tasteOutcomes:    tasteOutcomeBackfiller,
		jobs:             jobManager,
		// 15s TTL coalesces bursts of dashboard refreshes from concurrent
		// operator tabs. Tolerable staleness for this surface.
		overviewCache: cache.NewSingleValue[research.ControlPlaneOverview](15 * time.Second),
	}
}

func (h *Handler) WithArtifactStore(store *storage.LocalStore) *Handler {
	h.artifactStore = store
	return h
}

func (h *Handler) WithLiveBroker(broker *live.Broker) *Handler {
	h.live = broker
	return h
}

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": "autolab",
		"status":  "ok",
		"version": "dev",
		"docs": map[string]string{
			"spec":                  "automated-research-lab-spec.md",
			"implementation_plan":   "automated-research-lab-implementation-plan.md",
			"technical_design":      "automated-research-lab-technical-design.md",
			"current_api_namespace": "/api/v1",
		},
	})
}

// RecordClientError logs client-side rendering errors forwarded by the
// frontend ErrorBoundary. We accept the payload, log it via slog (so it
// lands in server logs and can be piped to any real telemetry backend),
// and return 204. Never errors — telemetry should be best-effort from the
// client's perspective.
func (h *Handler) RecordClientError(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Type  string `json:"type"`
		Route string `json:"route"`
		Error struct {
			Name    string `json:"name"`
			Message string `json:"message"`
			Stack   string `json:"stack,omitempty"`
		} `json:"error"`
		UserAgent      string `json:"user_agent"`
		At             string `json:"at"`
		ComponentStack string `json:"component_stack,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		// Silently accept — we don't want a malformed client payload to
		// surface as an error on the client; the goal is to capture what we
		// can and move on.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	h.logger.Error("client error reported",
		"route", payload.Route,
		"error_name", payload.Error.Name,
		"error_message", redactSecrets(payload.Error.Message),
		"error_stack", redactSecrets(payload.Error.Stack),
		"user_agent", payload.UserAgent,
		"at", payload.At,
		"component_stack", redactSecrets(payload.ComponentStack),
	)
	w.WriteHeader(http.StatusNoContent)
}

// redactSecrets scrubs obvious credential patterns before log emission so
// frontend telemetry can't leak tokens or API keys that slipped into an
// error message or stack trace. Coverage is deliberately broad, not
// exhaustive — callers should keep adding patterns as new leakage paths
// surface.
var secretRedactPatterns = []*regexp.Regexp{
	// Authorization: Bearer <jwt>. Pattern first so the bearer token is
	// redacted in full, not just the "Authorization: Bearer" prefix.
	regexp.MustCompile(`(?i)authorization\s*[:=]\s*bearer\s+[A-Za-z0-9\-._~+/=]+`),
	// Bearer headers that appear on their own.
	regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9\-._~+/=]{12,}`),
	// Quoted-value assignments: `password="..."` or `api_key="..."`.
	regexp.MustCompile(`(?i)(authorization|api[_-]?key|password|secret|token)\s*[:=]\s*"[^"]*"`),
	// Typed-value assignments (unquoted): `token=...`, `api_key: ...`.
	regexp.MustCompile(`(?i)(authorization|api[_-]?key|password|secret|token)\s*[:=]\s*[^\s&"',;)]+`),
	// Our own dev-token prefix (defence in depth if it ever lands in a message).
	regexp.MustCompile(`dev-operator-token-[A-Za-z0-9]{8,}`),
}

func redactSecrets(input string) string {
	if input == "" {
		return input
	}
	out := input
	for _, re := range secretRedactPatterns {
		out = re.ReplaceAllString(out, "[REDACTED]")
	}
	return out
}

// overviewCacheInvalidateTopics lists the broker topics whose events should
// invalidate the /control-plane/overview TTL cache immediately instead of
// waiting for the 15s TTL. Anything that affects the dashboard's aggregation
// belongs here.
var overviewCacheInvalidateTopics = map[string]struct{}{
	"control-plane": {},
	"proposals":     {},
	"experiments":   {},
	"jobs":          {},
	"discovery":     {},
	"manifests":     {},
	"reports":       {},
	"council":       {},
}

// StartOverviewCacheInvalidator subscribes to the live broker and invalidates
// the overview cache on every event whose topics overlap
// overviewCacheInvalidateTopics. The goroutine exits when ctx is cancelled.
func (h *Handler) StartOverviewCacheInvalidator(ctx context.Context, broker *live.Broker) {
	if h == nil || h.overviewCache == nil || broker == nil {
		return
	}
	_, ch, unsubscribe := broker.Subscribe()
	go func() {
		defer unsubscribe()
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-ch:
				if !ok {
					return
				}
				for _, topic := range event.Topics {
					if _, matched := overviewCacheInvalidateTopics[topic]; matched {
						h.overviewCache.Invalidate()
						break
					}
				}
			}
		}
	}()
}

// LiveStats returns broker observability counters (subscribers, total
// events published, total events dropped on buffer overflow, plus a
// per-subscriber snapshot). Surfaced on the /admin namespace because this
// is operator-only diagnostic data.
func (h *Handler) LiveStats(w http.ResponseWriter, r *http.Request) {
	if h.live == nil {
		writeError(w, http.StatusServiceUnavailable, "live_broker_unavailable",
			"Live broker is not configured on this server.")
		return
	}
	writeJSON(w, http.StatusOK, h.live.Stats())
}

func (h *Handler) Healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	})
}

func (h *Handler) Readyz(w http.ResponseWriter, r *http.Request) {
	if h.readyCheck == nil {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := h.readyCheck(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (h *Handler) ListResearchItems(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}

	query, args := buildListResearchItemsQuery(r)
	rows, err := h.db.Query(r.Context(), query, args...)
	if err != nil {
		h.serverError(w, err)
		return
	}
	defer rows.Close()

	type researchItem struct {
		ID                  string     `json:"id"`
		Kind                string     `json:"kind"`
		Source              string     `json:"source"`
		Title               string     `json:"title"`
		Status              string     `json:"status"`
		Domain              string     `json:"domain"`
		ScoutKey            string     `json:"scout_key"`
		ScoutRecommendation string     `json:"scout_recommendation"`
		ScoutRelevance      float64    `json:"scout_relevance"`
		ScoutNovelty        float64    `json:"scout_novelty"`
		ScoutUrgency        float64    `json:"scout_urgency"`
		ScoutConfidence     float64    `json:"scout_confidence"`
		TasteVersion        string     `json:"taste_version"`
		TasteScore          float64    `json:"taste_score"`
		TasteConfidence     float64    `json:"taste_confidence"`
		HasPDFArtifact      bool       `json:"has_pdf_artifact"`
		HasFullText         bool       `json:"has_full_text"`
		PublishedAt         *time.Time `json:"published_at"`
		CreatedAt           time.Time  `json:"created_at"`
	}

	items := make([]researchItem, 0)
	for rows.Next() {
		var item researchItem
		if err := rows.Scan(
			&item.ID,
			&item.Kind,
			&item.Source,
			&item.Title,
			&item.Status,
			&item.Domain,
			&item.ScoutKey,
			&item.ScoutRecommendation,
			&item.ScoutRelevance,
			&item.ScoutNovelty,
			&item.ScoutUrgency,
			&item.ScoutConfidence,
			&item.TasteVersion,
			&item.TasteScore,
			&item.TasteConfidence,
			&item.HasPDFArtifact,
			&item.HasFullText,
			&item.PublishedAt,
			&item.CreatedAt,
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

func buildListResearchItemsQuery(r *http.Request) (string, []any) {
	clauses := []string{"1=1"}
	args := make([]any, 0, 5)
	queryValues := r.URL.Query()
	appendQueryFilter(&clauses, &args, "research_items.status", queryValues.Get("status"))
	appendQueryFilter(&clauses, &args, "research_items.kind", queryValues.Get("kind"))
	appendQueryFilter(&clauses, &args, "research_items.domain", queryValues.Get("domain"))
	appendQueryFilter(&clauses, &args, "research_items.source", queryValues.Get("source"))
	args = append(args, parseLimit(r))

	return fmt.Sprintf(`
		SELECT
			id::text,
			kind,
			source,
			title,
			status,
			domain,
			COALESCE(sf.scout_key, '') AS scout_key,
			COALESCE(sf.recommendation, '') AS scout_recommendation,
			COALESCE(sf.relevance_score, 0) AS scout_relevance,
			COALESCE(sf.novelty_score, 0) AS scout_novelty,
			COALESCE(sf.urgency_score, 0) AS scout_urgency,
			COALESCE(sf.confidence, 0) AS scout_confidence,
			COALESCE(ts.version_name, '') AS taste_version,
			COALESCE(ts.final_score, 0) AS taste_score,
			COALESCE(ts.confidence, 0) AS taste_confidence,
			EXISTS (
				SELECT 1
				FROM artifacts a
				WHERE a.owner_kind = 'research_item'
				  AND a.owner_id = research_items.id
				  AND a.artifact_kind = 'source_pdf'
			) AS has_pdf_artifact,
			EXISTS (
				SELECT 1
				FROM source_documents sd
				WHERE sd.research_item_id = research_items.id
				  AND sd.content_type = 'full_text'
			) AS has_full_text,
			published_at,
			created_at
		FROM research_items
		LEFT JOIN LATERAL (
			SELECT scout_key, recommendation, relevance_score, novelty_score, urgency_score, confidence
			FROM scout_findings sf
			WHERE sf.research_item_id = research_items.id
			  AND sf.scout_key = 'merged__all'
			ORDER BY sf.updated_at DESC
			LIMIT 1
		) sf ON TRUE
		LEFT JOIN LATERAL (
			SELECT tsv.name AS version_name, ts.final_score, ts.confidence
			FROM taste_scores ts
			JOIN taste_score_versions tsv ON tsv.id = ts.version_id
			WHERE ts.target_kind = 'research_item'
			  AND ts.target_id = research_items.id
			ORDER BY ts.scored_at DESC
			LIMIT 1
		) ts ON TRUE
		WHERE %s
		ORDER BY research_items.created_at DESC
		LIMIT $%d
	`, strings.Join(clauses, " AND "), len(args)), args
}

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

func (h *Handler) ListReports(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "reports")
		return
	}

	items, err := h.research.ListReports(r.Context(), research.ListReportsParams{
		Limit:        parseLimit(r),
		Status:       strings.TrimSpace(r.URL.Query().Get("status")),
		ThreadID:     strings.TrimSpace(r.URL.Query().Get("thread_id")),
		ProposalID:   strings.TrimSpace(r.URL.Query().Get("proposal_id")),
		ExperimentID: strings.TrimSpace(r.URL.Query().Get("experiment_id")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) ListExperiments(w http.ResponseWriter, r *http.Request) {
	if !h.requireDB(w) {
		return
	}

	query, args := buildListExperimentsQuery(r)
	rows, err := h.db.Query(r.Context(), query, args...)
	if err != nil {
		h.serverError(w, err)
		return
	}
	defer rows.Close()

	type experiment struct {
		ID              string    `json:"id"`
		ProposalID      string    `json:"proposal_id"`
		Name            string    `json:"name"`
		Status          string    `json:"status"`
		ProviderName    string    `json:"provider_name"`
		LatestRunStatus string    `json:"latest_run_status"`
		UpdatedAt       time.Time `json:"updated_at"`
	}

	items := make([]experiment, 0)
	for rows.Next() {
		var item experiment
		if err := rows.Scan(
			&item.ID,
			&item.ProposalID,
			&item.Name,
			&item.Status,
			&item.ProviderName,
			&item.LatestRunStatus,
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

func buildListExperimentsQuery(r *http.Request) (string, []any) {
	clauses := []string{"1=1"}
	args := make([]any, 0, 7)
	queryValues := r.URL.Query()
	appendQueryFilter(&clauses, &args, "experiment_list.status", queryValues.Get("status"))
	appendQueryFilter(&clauses, &args, "experiment_list.provider_name", queryValues.Get("provider_name"))
	appendQueryFilter(&clauses, &args, "experiment_list.proposal_id", queryValues.Get("proposal_id"))
	appendQueryFilter(&clauses, &args, "experiment_list.thread_id", queryValues.Get("thread_id"))
	appendQueryFilter(&clauses, &args, "experiment_list.latest_run_status", queryValues.Get("latest_run_status"))
	appendQueryFilter(&clauses, &args, "experiment_list.latest_run_failure_class", queryValues.Get("failure_class"))
	args = append(args, parseLimit(r))

	return fmt.Sprintf(`
		SELECT
			id,
			proposal_id,
			name,
			status,
			provider_name,
			latest_run_status,
			updated_at
		%s
		WHERE %s
		ORDER BY updated_at DESC
		LIMIT $%d
	`, listExperimentsBaseQuery, strings.Join(clauses, " AND "), len(args)), args
}

func (h *Handler) GetExperiment(w http.ResponseWriter, r *http.Request) {
	if h.engineerRead == nil {
		notImplemented(w, "experiment detail")
		return
	}

	experimentID := strings.TrimSpace(chi.URLParam(r, "id"))
	if experimentID == "" {
		writeError(w, http.StatusBadRequest, "missing_experiment_id", "")
		return
	}

	detail, err := h.engineerRead.GetExperiment(r.Context(), experimentID)
	if err != nil {
		if errors.Is(err, research.ErrExperimentNotFound) {
			writeError(w, http.StatusNotFound, "experiment_not_found", "")
			return
		}
		h.serverError(w, err)
		return
	}

	type run struct {
		ID                string          `json:"id"`
		ParentRunID       *string         `json:"parent_run_id"`
		ProviderName      string          `json:"provider_name"`
		ProviderRunID     string          `json:"provider_run_id"`
		Status            string          `json:"status"`
		CodeRef           string          `json:"code_ref"`
		EnvironmentRef    string          `json:"environment_ref"`
		WorkspaceURI      string          `json:"workspace_uri"`
		FailureSummary    string          `json:"failure_summary"`
		FailureClass      string          `json:"failure_class"`
		FailureStage      string          `json:"failure_stage"`
		Retryable         bool            `json:"retryable"`
		RecommendedAction string          `json:"recommended_operator_action"`
		CostCents         int64           `json:"cost_cents"`
		Seed              int             `json:"seed"`
		Metrics           json.RawMessage `json:"metrics"`
		ProviderMetadata  json.RawMessage `json:"provider_metadata"`
		StartedAt         *time.Time      `json:"started_at"`
		FinishedAt        *time.Time      `json:"finished_at"`
		CreatedAt         time.Time       `json:"created_at"`
		UpdatedAt         time.Time       `json:"updated_at"`
	}

	runs := make([]run, 0, len(detail.Runs))
	for _, item := range detail.Runs {
		runs = append(runs, run{
			ID:                item.ID,
			ParentRunID:       item.ParentRunID,
			ProviderName:      item.ProviderName,
			ProviderRunID:     item.ProviderRunID,
			Status:            item.Status,
			CodeRef:           item.CodeRef,
			EnvironmentRef:    item.EnvironmentRef,
			WorkspaceURI:      item.WorkspaceURI,
			FailureSummary:    item.FailureSummary,
			FailureClass:      item.FailureClass,
			FailureStage:      item.FailureStage,
			Retryable:         item.Retryable,
			RecommendedAction: item.RecommendedOperatorAction,
			CostCents:         item.CostCents,
			Seed:              item.Seed,
			Metrics:           item.MetricsJSON,
			ProviderMetadata:  item.ProviderMetadata,
			StartedAt:         item.StartedAt,
			FinishedAt:        item.FinishedAt,
			CreatedAt:         item.CreatedAt,
			UpdatedAt:         item.UpdatedAt,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"experiment": map[string]any{
			"id":            detail.Experiment.ID,
			"proposal_id":   detail.Experiment.ProposalID,
			"thread_id":     detail.Experiment.ThreadID,
			"name":          detail.Experiment.Name,
			"objective":     detail.Experiment.Objective,
			"template_name": detail.Experiment.TemplateName,
			"status":        detail.Experiment.Status,
			"budget_cents":  detail.Experiment.BudgetCents,
			"spec":          detail.Experiment.SpecJSON,
			"runs":          runs,
		},
	})
}

func (h *Handler) CancelExperiment(w http.ResponseWriter, r *http.Request) {
	if h.engineerControl == nil {
		notImplemented(w, "experiment cancel")
		return
	}

	experimentID := strings.TrimSpace(chi.URLParam(r, "id"))
	if experimentID == "" {
		writeError(w, http.StatusBadRequest, "missing_experiment_id", "")
		return
	}

	if err := h.engineerControl.Cancel(r.Context(), experimentID); err != nil {
		if errors.Is(err, research.ErrExperimentNotFound) {
			writeError(w, http.StatusNotFound, "experiment_not_found", "")
			return
		}
		if strings.Contains(err.Error(), "no active run found") {
			writeError(w, http.StatusConflict, "no_active_run", "")
			return
		}
		h.serverError(w, err)
		return
	}
	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   "human",
		EventType:  "experiment.cancelled",
		TargetKind: "experiment",
		TargetID:   &experimentID,
	}); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":        "cancelled",
		"experiment_id": experimentID,
	})
}

func (h *Handler) PauseExperiment(w http.ResponseWriter, r *http.Request) {
	if h.engineerControl == nil {
		notImplemented(w, "experiment pause")
		return
	}

	experimentID := strings.TrimSpace(chi.URLParam(r, "id"))
	if experimentID == "" {
		writeError(w, http.StatusBadRequest, "missing_experiment_id", "")
		return
	}

	if err := h.engineerControl.Pause(r.Context(), experimentID); err != nil {
		if errors.Is(err, research.ErrExperimentNotFound) {
			writeError(w, http.StatusNotFound, "experiment_not_found", "")
			return
		}
		if errors.Is(err, providers.ErrPauseUnsupported) {
			writeError(w, http.StatusConflict, "pause_unsupported", "")
			return
		}
		if strings.Contains(err.Error(), "no active run found") {
			writeError(w, http.StatusConflict, "no_active_run", "")
			return
		}
		h.serverError(w, err)
		return
	}
	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   "human",
		EventType:  "experiment.pause_requested",
		TargetKind: "experiment",
		TargetID:   &experimentID,
	}); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":        "pause_requested",
		"experiment_id": experimentID,
	})
}

func (h *Handler) ListDiscoveryEntries(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "discovery entries")
		return
	}

	items, err := h.research.ListDiscoveryEntries(r.Context(), research.ListDiscoveryEntriesParams{
		Limit:           parseLimit(r),
		SourceWorkflow:  strings.TrimSpace(r.URL.Query().Get("source_workflow")),
		EntryType:       strings.TrimSpace(r.URL.Query().Get("entry_type")),
		ThreadID:        strings.TrimSpace(r.URL.Query().Get("thread_id")),
		ProposalID:      strings.TrimSpace(r.URL.Query().Get("proposal_id")),
		ExperimentRunID: strings.TrimSpace(r.URL.Query().Get("experiment_run_id")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) ListDiscoveryDirectionWatches(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "discovery direction watches")
		return
	}

	items, err := h.research.ListDiscoveryDirectionWatches(r.Context(), research.ListDiscoveryDirectionWatchesParams{
		Limit:        parseLimit(r),
		Status:       strings.TrimSpace(r.URL.Query().Get("status")),
		TopicShard:   strings.TrimSpace(r.URL.Query().Get("topic_shard")),
		DirectionKey: strings.TrimSpace(r.URL.Query().Get("direction_key")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) GetDiscoveryDirectionDetail(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "discovery direction detail")
		return
	}

	directionKey := strings.TrimSpace(chi.URLParam(r, "direction_key"))
	if directionKey == "" {
		writeError(w, http.StatusBadRequest, "missing_direction_key", "")
		return
	}

	detail, ok, err := h.research.GetDiscoveryDirectionDetail(r.Context(), directionKey, parseLimit(r))
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "direction_watch_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"direction": detail,
	})
}

func (h *Handler) ListDiscoveryDirectionPlans(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "discovery direction plans")
		return
	}

	directionKey := strings.TrimSpace(chi.URLParam(r, "direction_key"))
	if directionKey == "" {
		writeError(w, http.StatusBadRequest, "missing_direction_key", "")
		return
	}

	items, err := h.research.ListDiscoveryDirectionPlans(r.Context(), research.ListDiscoveryDirectionPlansParams{
		DirectionKey: directionKey,
		Limit:        parseLimit(r),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) GetDiscoveryDirectionPlan(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "discovery direction plan")
		return
	}

	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		writeError(w, http.StatusBadRequest, "missing_plan_id", "")
		return
	}

	plan, ok, err := h.research.GetDiscoveryDirectionPlan(r.Context(), planID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "direction_plan_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"plan": plan,
	})
}

func (h *Handler) UpdateDiscoveryDirectionWatchStatus(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "discovery direction watch status")
		return
	}

	directionKey := strings.TrimSpace(chi.URLParam(r, "direction_key"))
	if directionKey == "" {
		writeError(w, http.StatusBadRequest, "missing_direction_key", "")
		return
	}

	var request struct {
		Status string `json:"status"`
	}
	if !decodeJSONBody(w, r, &request) {
		return
	}

	status := normalizeDiscoveryDirectionWatchStatus(request.Status)
	if !isValidDiscoveryDirectionWatchStatus(status) {
		writeError(w, http.StatusBadRequest, "invalid_status", "")
		return
	}

	watch, ok, err := h.research.UpdateDiscoveryDirectionWatchStatus(r.Context(), research.UpdateDiscoveryDirectionWatchStatusParams{
		DirectionKey: directionKey,
		Status:       status,
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "direction_watch_not_found", "")
		return
	}
	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   "human",
		EventType:  "discovery_direction_watch.updated",
		TargetKind: "discovery_direction_watch",
		PayloadJSON: mustMarshalJSON(map[string]any{
			"direction_key": directionKey,
			"status":        status,
		}),
	}); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"watch": watch,
	})
}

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

func (h *Handler) ListThreadAllocations(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "thread allocations")
		return
	}

	items, err := h.research.ListThreadAllocations(r.Context(), parseLimit(r))
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) GetAllocationPolicy(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "allocation policy")
		return
	}

	policy, ok, err := h.research.GetActivePortfolioPolicy(r.Context())
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"policy": nil})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"policy": policy})
}

func (h *Handler) ListTasteBacktests(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "taste backtests")
		return
	}
	items, err := h.research.ListTasteBacktestRuns(r.Context(), research.ListTasteBacktestRunsParams{
		Limit:     parseLimit(r),
		VersionID: strings.TrimSpace(r.URL.Query().Get("version_id")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) GetTasteBacktest(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "taste backtest detail")
		return
	}
	backtestID := strings.TrimSpace(chi.URLParam(r, "id"))
	if backtestID == "" {
		writeError(w, http.StatusBadRequest, "missing_backtest_id", "")
		return
	}
	run, examples, ok, err := h.research.GetTasteBacktestRun(r.Context(), backtestID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "taste_backtest_not_found", "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"run":      run,
		"examples": examples,
	})
}

func (h *Handler) ListTasteComparisons(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "taste comparisons")
		return
	}
	items, err := h.research.ListTasteComparisonRuns(r.Context(), research.ListTasteComparisonRunsParams{
		Limit:     parseLimit(r),
		VersionID: strings.TrimSpace(r.URL.Query().Get("version_id")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) GetTasteComparison(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "taste comparison detail")
		return
	}
	comparisonID := strings.TrimSpace(chi.URLParam(r, "id"))
	if comparisonID == "" {
		writeError(w, http.StatusBadRequest, "missing_comparison_id", "")
		return
	}
	run, examples, ok, err := h.research.GetTasteComparisonRun(r.Context(), comparisonID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "taste_comparison_not_found", "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"run":      run,
		"examples": examples,
	})
}

func (h *Handler) GetTasteDiagnostics(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "taste diagnostics")
		return
	}
	versionID := strings.TrimSpace(r.URL.Query().Get("version_id"))
	versionName := ""
	if versionID == "" {
		if active, ok, err := h.research.GetActiveTasteScoreVersion(r.Context()); err != nil {
			h.serverError(w, err)
			return
		} else if ok {
			versionID = active.ID
			versionName = active.Name
		}
	} else if version, ok, err := h.research.GetTasteScoreVersion(r.Context(), versionID); err != nil {
		h.serverError(w, err)
		return
	} else if ok {
		versionName = version.Name
	}

	metrics, err := h.research.ListTasteMetricSnapshots(r.Context(), research.ListTasteMetricSnapshotsParams{
		Limit:     200,
		VersionID: versionID,
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	latestMetrics := make(map[string]research.TasteMetricSnapshot)
	for _, item := range metrics {
		if _, ok := latestMetrics[item.MetricKind]; ok {
			continue
		}
		latestMetrics[item.MetricKind] = item
	}

	comparison, hasComparison, err := h.research.GetLatestTasteComparisonRunForVersion(r.Context(), versionID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	rollups, err := h.research.ListThreadTasteRollups(r.Context(), research.ListThreadTasteRollupsParams{
		VersionID: versionID,
		Limit:     parseLimit(r),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	portfolio, hasPortfolio, err := h.research.GetLatestTasteMetricSnapshot(r.Context(), versionID, "portfolio")
	if err != nil {
		h.serverError(w, err)
		return
	}

	response := map[string]any{
		"version_id":     versionID,
		"version_name":   versionName,
		"latest_metrics": latestMetrics,
		"thread_rollups": rollups,
	}
	if hasComparison {
		response["latest_comparison"] = comparison
	}
	if hasPortfolio {
		response["portfolio_snapshot"] = portfolio
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) ListTasteMetrics(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "taste metrics")
		return
	}
	items, err := h.research.ListTasteMetricSnapshots(r.Context(), research.ListTasteMetricSnapshotsParams{
		Limit:     200,
		VersionID: strings.TrimSpace(r.URL.Query().Get("version_id")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	latest := make(map[string]research.TasteMetricSnapshot)
	for _, item := range items {
		key := item.VersionID + "::" + item.MetricKind
		if _, ok := latest[key]; ok {
			continue
		}
		latest[key] = item
	}
	out := make([]research.TasteMetricSnapshot, 0, len(latest))
	for _, item := range latest {
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h *Handler) ListTasteConvergence(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "taste convergence")
		return
	}
	items, err := h.research.ListTasteConvergenceEvents(r.Context(), research.ListTasteConvergenceEventsParams{
		Limit:          parseLimit(r),
		ResearchItemID: strings.TrimSpace(r.URL.Query().Get("research_item_id")),
		VersionID:      strings.TrimSpace(r.URL.Query().Get("version_id")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) ListTasteInternalConsistency(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "taste internal consistency")
		return
	}
	items, err := h.research.ListTasteInternalConsistencyEvents(r.Context(), research.ListTasteInternalConsistencyEventsParams{
		Limit:          parseLimit(r),
		ResearchItemID: strings.TrimSpace(r.URL.Query().Get("research_item_id")),
		ProposalID:     strings.TrimSpace(r.URL.Query().Get("proposal_id")),
		VersionID:      strings.TrimSpace(r.URL.Query().Get("version_id")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) ListTasteOutcomes(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "taste outcomes")
		return
	}
	items, err := h.research.ListTasteOutcomeSignals(r.Context(), research.ListTasteOutcomeSignalsParams{
		Limit:          parseLimit(r),
		ResearchItemID: strings.TrimSpace(r.URL.Query().Get("research_item_id")),
		ThreadID:       strings.TrimSpace(r.URL.Query().Get("thread_id")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) ListTasteThreads(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "taste thread rollups")
		return
	}
	items, err := h.research.ListThreadTasteRollups(r.Context(), research.ListThreadTasteRollupsParams{
		Limit:     parseLimit(r),
		VersionID: strings.TrimSpace(r.URL.Query().Get("version_id")),
		ThreadID:  strings.TrimSpace(r.URL.Query().Get("thread_id")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) GetTastePortfolio(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "taste portfolio")
		return
	}
	versionID := strings.TrimSpace(r.URL.Query().Get("version_id"))
	if versionID == "" {
		if active, ok, err := h.research.GetActiveTasteScoreVersion(r.Context()); err != nil {
			h.serverError(w, err)
			return
		} else if ok {
			versionID = active.ID
		}
	}
	snapshot, ok, err := h.research.GetLatestTasteMetricSnapshot(r.Context(), versionID, "portfolio")
	if err != nil {
		h.serverError(w, err)
		return
	}
	threads, err := h.research.ListThreadTasteRollups(r.Context(), research.ListThreadTasteRollupsParams{
		VersionID: versionID,
		Limit:     parseLimit(r),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}
	var snapshotValue any
	if ok {
		snapshotValue = snapshot
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"portfolio": snapshotValue,
		"threads":   threads,
	})
}

func (h *Handler) TriggerArxivIngest(w http.ResponseWriter, r *http.Request) {
	if h.arxivSync == nil {
		notImplemented(w, "arxiv ingest")
		return
	}

	var request struct {
		Categories []string `json:"categories"`
		MaxResults int      `json:"max_results"`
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

	result, err := h.arxivSync.SyncArxiv(r.Context(), ingest.SyncRequest{
		Categories: request.Categories,
		MaxResults: request.MaxResults,
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) TriggerDiscoverySync(w http.ResponseWriter, r *http.Request) {
	if h.discoverySync == nil && h.discoveryMesh == nil {
		notImplemented(w, "discovery sync")
		return
	}

	type requestBody struct {
		Source           string   `json:"source"`
		Query            string   `json:"query"`
		Topics           []string `json:"topics"`
		TopicShard       string   `json:"topic_shard"`
		MaxResults       int      `json:"max_results"`
		SearchEngine     string   `json:"search_engine"`
		AllowlistProfile string   `json:"allowlist_profile"`
		AuthProfile      string   `json:"auth_profile"`
		MaxPages         int      `json:"max_pages"`
		Async            *bool    `json:"async"`
	}

	var request requestBody
	if r.Body != nil {
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_json", "")
			return
		}
	}

	async := request.Async != nil && *request.Async

	if h.discoveryMesh != nil {
		result, err := h.discoveryMesh.PlanBatch(r.Context(), discoverymesh.BatchRequest{
			TriggerKind:      "manual",
			Source:           strings.TrimSpace(request.Source),
			Query:            strings.TrimSpace(request.Query),
			TopicShard:       strings.TrimSpace(request.TopicShard),
			MaxResults:       request.MaxResults,
			SearchEngine:     strings.TrimSpace(request.SearchEngine),
			AllowlistProfile: strings.TrimSpace(request.AllowlistProfile),
			AuthProfile:      strings.TrimSpace(request.AuthProfile),
			MaxPages:         request.MaxPages,
		})
		if err != nil {
			h.serverError(w, err)
			return
		}
		if async {
			writeJSON(w, http.StatusAccepted, map[string]any{
				"batch": result,
			})
			return
		}

		waited, err := h.discoveryMesh.WaitBatch(r.Context(), result.BatchID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"batch": waited,
		})
		return
	}

	if async && h.jobs != nil {
		jobKind := "discovery_sync"
		if strings.EqualFold(strings.TrimSpace(request.Source), "websearch") {
			jobKind = "web_discovery"
		}
		job, err := h.jobs.SubmitPersisted(r.Context(), jobKind, request)
		if err != nil {
			if !errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				h.serverError(w, err)
				return
			}
		} else {
			writeJSON(w, http.StatusAccepted, map[string]any{"job": job})
			return
		}
	}

	if source := strings.TrimSpace(request.Source); source != "" {
		result, err := h.discoverySync.SyncSource(r.Context(), source, discoverysources.DiscoverRequest{
			Query:            strings.TrimSpace(request.Query),
			Topics:           request.Topics,
			TopicShard:       strings.TrimSpace(request.TopicShard),
			MaxResults:       request.MaxResults,
			SearchEngine:     strings.TrimSpace(request.SearchEngine),
			AllowlistProfile: strings.TrimSpace(request.AllowlistProfile),
			AuthProfile:      strings.TrimSpace(request.AuthProfile),
			MaxPages:         request.MaxPages,
		})
		if err != nil {
			h.serverError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"result": result,
		})
		return
	}

	results, err := h.discoverySync.SyncDefaults(r.Context())
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"results": results,
	})
}

func (h *Handler) HydrateResearchItemFullText(w http.ResponseWriter, r *http.Request) {
	if h.fullText == nil {
		notImplemented(w, "full text hydration")
		return
	}

	researchItemID := chi.URLParam(r, "id")
	if researchItemID == "" {
		writeError(w, http.StatusBadRequest, "missing_research_item_id", "")
		return
	}

	result, err := h.fullText.HydrateResearchItem(r.Context(), researchItemID)
	if err != nil {
		if fulltext.IsNotFound(err) {
			writeError(w, http.StatusNotFound, "research_item_not_found", "")
			return
		}
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) RunScout(w http.ResponseWriter, r *http.Request) {
	if h.scout == nil && h.discoveryMesh == nil {
		notImplemented(w, "scout")
		return
	}

	request, async, ok := decodeScoutRunRequest(w, r)
	if !ok {
		return
	}

	if h.discoveryMesh != nil {
		result, err := h.discoveryMesh.RunMerge(r.Context(), discoverymesh.MergeRequest{
			Limit:      request.Limit,
			Source:     request.Source,
			TopicShard: request.TopicShard,
		})
		if err != nil {
			h.serverError(w, err)
			return
		}
		if async {
			writeJSON(w, http.StatusAccepted, map[string]any{
				"batch": result,
			})
			return
		}

		waited, err := h.discoveryMesh.WaitBatch(r.Context(), result.BatchID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{
			"batch": map[string]any{
				"batch_id":          waited.BatchID,
				"status":            waited.Status,
				"root_task_count":   waited.RootTaskCount,
				"task_count":        waited.TaskCount,
				"latest_error":      waited.LatestError,
				"summary":           waited.SummaryJSON,
				"research_item_ids": result.ResearchItemIDs,
				"enqueued":          result.Enqueued,
			},
		})
		return
	}

	if async && h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "scout", request)
		if err != nil {
			if errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				job := h.jobs.Submit("scout", func(ctx context.Context) (any, error) {
					return h.scout.Run(ctx, request)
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

	result, err := h.scout.Run(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) GetDiscoveryBatch(w http.ResponseWriter, r *http.Request) {
	if h.discoveryMesh == nil {
		notImplemented(w, "discovery mesh")
		return
	}

	batchID := chi.URLParam(r, "id")
	if batchID == "" {
		writeError(w, http.StatusBadRequest, "missing_batch_id", "")
		return
	}

	batch, ok, err := h.discoveryMesh.GetBatch(r.Context(), batchID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "batch_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"batch": batch,
	})
}

func (h *Handler) ListDiscoveryTasks(w http.ResponseWriter, r *http.Request) {
	params := research.ListDiscoveryTasksParams{
		Limit:        parseLimit(r),
		BatchID:      strings.TrimSpace(r.URL.Query().Get("batch_id")),
		Status:       strings.TrimSpace(r.URL.Query().Get("status")),
		TaskKind:     strings.TrimSpace(r.URL.Query().Get("task_kind")),
		TargetKind:   strings.TrimSpace(r.URL.Query().Get("target_kind")),
		TargetID:     strings.TrimSpace(r.URL.Query().Get("target_id")),
		DirectionKey: strings.TrimSpace(r.URL.Query().Get("direction_key")),
	}

	var (
		items []research.DiscoveryTask
		err   error
	)
	switch {
	case h.discoveryMesh != nil:
		items, err = h.discoveryMesh.ListTasks(r.Context(), params)
	case h.research != nil:
		items, err = h.research.ListDiscoveryTasks(r.Context(), params)
	default:
		notImplemented(w, "discovery tasks")
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) GetDiscoveryTask(w http.ResponseWriter, r *http.Request) {
	taskID := chi.URLParam(r, "id")
	if taskID == "" {
		writeError(w, http.StatusBadRequest, "missing_task_id", "")
		return
	}

	var (
		task research.DiscoveryTask
		ok   bool
		err  error
	)
	switch {
	case h.discoveryMesh != nil:
		task, ok, err = h.discoveryMesh.GetTask(r.Context(), taskID)
	case h.research != nil:
		task, ok, err = h.research.GetDiscoveryTask(r.Context(), taskID)
	default:
		notImplemented(w, "discovery task")
		return
	}
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "task_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"task": task,
	})
}

func (h *Handler) ListScoutEvidence(w http.ResponseWriter, r *http.Request) {
	params := research.ListScoutEvidenceParams{
		Limit:           parseLimit(r),
		ResearchItemID:  strings.TrimSpace(r.URL.Query().Get("research_item_id")),
		DiscoveryTaskID: strings.TrimSpace(r.URL.Query().Get("discovery_task_id")),
		Source:          strings.TrimSpace(r.URL.Query().Get("source")),
		TopicShard:      strings.TrimSpace(r.URL.Query().Get("topic_shard")),
	}

	var (
		items []research.ScoutEvidence
		err   error
	)
	switch {
	case h.discoveryMesh != nil:
		items, err = h.discoveryMesh.ListScoutEvidence(r.Context(), params)
	case h.research != nil:
		items, err = h.research.ListScoutEvidence(r.Context(), params)
	default:
		notImplemented(w, "scout evidence")
		return
	}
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

func (h *Handler) RunEngineerDispatch(w http.ResponseWriter, r *http.Request) {
	if h.engineerDispatch == nil {
		notImplemented(w, "engineer dispatch")
		return
	}

	var request engineer.DispatchRequest
	if r.Body != nil {
		defer r.Body.Close()
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_json", "")
			return
		}
	}

	result, err := h.engineerDispatch.Dispatch(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) RunEngineerSync(w http.ResponseWriter, r *http.Request) {
	if h.engineerSync == nil {
		notImplemented(w, "engineer sync")
		return
	}

	var request engineer.SyncRequest
	if r.Body != nil {
		defer r.Body.Close()
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_json", "")
			return
		}
	}

	result, err := h.engineerSync.Sync(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) RunChronicler(w http.ResponseWriter, r *http.Request) {
	if h.chronicler == nil {
		notImplemented(w, "chronicler")
		return
	}

	var request chronicler.RunRequest
	if r.Body != nil {
		defer r.Body.Close()
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_json", "")
			return
		}
	}

	result, err := h.chronicler.Run(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, result)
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

func (h *Handler) RunTasteBacktest(w http.ResponseWriter, r *http.Request) {
	if h.tasteBacktest == nil {
		notImplemented(w, "taste backtest")
		return
	}
	request, async, ok := decodeTasteBacktestRequest(w, r)
	if !ok {
		return
	}
	if async && h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "taste_backtest", request)
		if err != nil {
			if errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				job := h.jobs.Submit("taste_backtest", func(ctx context.Context) (any, error) {
					return h.tasteBacktest.RunBacktest(ctx, request)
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
	result, err := h.tasteBacktest.RunBacktest(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) RunTasteComparison(w http.ResponseWriter, r *http.Request) {
	if h.tasteCompare == nil {
		notImplemented(w, "taste comparison")
		return
	}
	request, ok := decodeTasteComparisonRequest(w, r)
	if !ok {
		return
	}
	if h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "taste_compare", request)
		if err != nil {
			if errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				job := h.jobs.Submit("taste_compare", func(ctx context.Context) (any, error) {
					return h.tasteCompare.RunComparison(ctx, request)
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
	result, err := h.tasteCompare.RunComparison(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) RunTasteConvergence(w http.ResponseWriter, r *http.Request) {
	if h.tasteConvergence == nil {
		notImplemented(w, "taste convergence")
		return
	}
	request, async, ok := decodeTasteConvergenceRequest(w, r)
	if !ok {
		return
	}
	if async && h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "taste_convergence", request)
		if err != nil {
			if errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				job := h.jobs.Submit("taste_convergence", func(ctx context.Context) (any, error) {
					return h.tasteConvergence.RunConvergence(ctx, request)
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
	result, err := h.tasteConvergence.RunConvergence(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) RunTasteOutcomeBackfill(w http.ResponseWriter, r *http.Request) {
	if h.tasteOutcomes == nil {
		notImplemented(w, "taste outcome backfill")
		return
	}
	request, async, ok := decodeTasteOutcomeBackfillRequest(w, r)
	if !ok {
		return
	}
	if async && h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "taste_outcome_backfill", request)
		if err != nil {
			if errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				job := h.jobs.Submit("taste_outcome_backfill", func(ctx context.Context) (any, error) {
					return h.tasteOutcomes.RunOutcomeBackfill(ctx, request)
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
	result, err := h.tasteOutcomes.RunOutcomeBackfill(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, result)
}

func (h *Handler) RunTasteInternalConsistency(w http.ResponseWriter, r *http.Request) {
	if h.tasteInternal == nil {
		notImplemented(w, "taste internal consistency")
		return
	}
	request, async, ok := decodeTasteInternalConsistencyRequest(w, r)
	if !ok {
		return
	}
	if async && h.jobs != nil {
		job, err := h.jobs.SubmitPersisted(r.Context(), "taste_internal_consistency", request)
		if err != nil {
			if errors.Is(err, jobs.ErrPersistentStoreNotConfigured) {
				job := h.jobs.Submit("taste_internal_consistency", func(ctx context.Context) (any, error) {
					return h.tasteInternal.RunInternalConsistency(ctx, request)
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
	result, err := h.tasteInternal.RunInternalConsistency(r.Context(), request)
	if err != nil {
		h.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, result)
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

func (h *Handler) UpdateAllocationPolicy(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "allocation policy")
		return
	}

	var request struct {
		MoonshotTargetPct  int             `json:"moonshot_target_pct"`
		CoreTargetPct      int             `json:"core_target_pct"`
		MicroTargetPct     int             `json:"micro_target_pct"`
		MinActiveMoonshots int             `json:"min_active_moonshots"`
		TierDefaults       json.RawMessage `json:"tier_defaults"`
		Rationale          string          `json:"rationale"`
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

	policy, err := h.research.UpsertPortfolioPolicy(r.Context(), research.UpsertPortfolioPolicyParams{
		MoonshotTargetPct:  request.MoonshotTargetPct,
		CoreTargetPct:      request.CoreTargetPct,
		MicroTargetPct:     request.MicroTargetPct,
		MinActiveMoonshots: request.MinActiveMoonshots,
		TierDefaultsJSON:   request.TierDefaults,
		Rationale:          strings.TrimSpace(request.Rationale),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	if h.jobs != nil {
		if _, err := h.jobs.SubmitPersisted(r.Context(), "strategic_council", strategic.RunRequest{
			SessionKind: "portfolio_review",
			TriggerKind: "human_override",
		}); err != nil {
			h.logger.Error("allocation_policy.updated: strategic_council job submission failed (policy persisted)",
				"policy_id", policy.ID,
				"error", err)
		}
	}
	targetID := policy.ID
	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   "human",
		EventType:  "allocation_policy.updated",
		TargetKind: "portfolio_policy",
		TargetID:   &targetID,
		PayloadJSON: mustMarshalJSON(map[string]any{
			"version":              policy.Version,
			"moonshot_target_pct":  policy.MoonshotTargetPct,
			"core_target_pct":      policy.CoreTargetPct,
			"micro_target_pct":     policy.MicroTargetPct,
			"min_active_moonshots": policy.MinActiveMoonshots,
		}),
	}); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{"policy": policy})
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

func (h *Handler) ListScoutFindings(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "scout findings")
		return
	}

	items, err := h.research.ListScoutFindings(r.Context(), research.ListScoutFindingsParams{
		Limit:      parseLimit(r),
		Source:     strings.TrimSpace(r.URL.Query().Get("source")),
		TopicShard: strings.TrimSpace(r.URL.Query().Get("topic_shard")),
	})
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	if h.research != nil {
		items, nextCursor, err := h.research.ListWorkflowRunOperatorRecords(r.Context(), research.ListWorkflowRunOperatorParams{
			Limit:        parseLimit(r),
			Cursor:       strings.TrimSpace(r.URL.Query().Get("cursor")),
			WorkflowKind: strings.TrimSpace(r.URL.Query().Get("workflow_kind")),
			Status:       strings.TrimSpace(r.URL.Query().Get("status")),
			TargetKind:   strings.TrimSpace(r.URL.Query().Get("target_kind")),
			TargetID:     strings.TrimSpace(r.URL.Query().Get("target_id")),
			FailureClass: strings.TrimSpace(r.URL.Query().Get("failure_class")),
		})
		if err != nil {
			h.serverError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":       items,
			"next_cursor": nextCursor,
		})
		return
	}

	if h.jobs == nil {
		notImplemented(w, "jobs")
		return
	}

	items, err := h.jobs.ListContext(r.Context(), parseLimit(r))
	if err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	jobID := chi.URLParam(r, "id")
	if jobID == "" {
		writeError(w, http.StatusBadRequest, "missing_job_id", "")
		return
	}

	if h.research != nil {
		job, ok, err := h.research.GetWorkflowRunOperatorRecord(r.Context(), jobID)
		if err != nil {
			h.serverError(w, err)
			return
		}
		if !ok {
			writeError(w, http.StatusNotFound, "job_not_found", "")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"job": job,
		})
		return
	}

	if h.jobs == nil {
		notImplemented(w, "jobs")
		return
	}

	job, ok, err := h.jobs.GetContext(r.Context(), jobID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "job_not_found", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"job": job,
	})
}

func decodeScoutRunRequest(w http.ResponseWriter, r *http.Request) (scout.RunRequest, bool, bool) {
	var request struct {
		Limit      int    `json:"limit"`
		Source     string `json:"source"`
		TopicShard string `json:"topic_shard"`
		Async      *bool  `json:"async"`
	}

	if !decodeJSONBody(w, r, &request) {
		return scout.RunRequest{}, false, false
	}

	async := false
	if request.Async != nil {
		async = *request.Async
	}

	return scout.RunRequest{
		Limit:      request.Limit,
		Source:     strings.TrimSpace(request.Source),
		TopicShard: strings.TrimSpace(request.TopicShard),
	}, async, true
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

func decodeTasteBacktestRequest(w http.ResponseWriter, r *http.Request) (taste.BacktestRequest, bool, bool) {
	var request struct {
		VersionID   string   `json:"version_id"`
		VersionName string   `json:"version_name"`
		Source      string   `json:"source"`
		TopicShards []string `json:"topic_shards"`
		FromDate    string   `json:"from_date"`
		ToDate      string   `json:"to_date"`
		SampleLimit int      `json:"sample_limit"`
		Async       *bool    `json:"async"`
	}
	if !decodeJSONBody(w, r, &request) {
		return taste.BacktestRequest{}, false, false
	}
	fromDate, ok := parseOptionalDate(w, request.FromDate)
	if !ok {
		return taste.BacktestRequest{}, false, false
	}
	toDate, ok := parseOptionalDate(w, request.ToDate)
	if !ok {
		return taste.BacktestRequest{}, false, false
	}
	async := true
	if request.Async != nil {
		async = *request.Async
	}
	return taste.BacktestRequest{
		VersionID:   strings.TrimSpace(request.VersionID),
		VersionName: strings.TrimSpace(request.VersionName),
		Source:      strings.TrimSpace(request.Source),
		TopicShards: request.TopicShards,
		FromDate:    fromDate,
		ToDate:      toDate,
		SampleLimit: request.SampleLimit,
		Async:       request.Async,
	}, async, true
}

func decodeTasteComparisonRequest(w http.ResponseWriter, r *http.Request) (taste.ComparisonRequest, bool) {
	var request struct {
		BaselineVersionID    string   `json:"baseline_version_id"`
		BaselineVersionName  string   `json:"baseline_version_name"`
		CandidateVersionID   string   `json:"candidate_version_id"`
		CandidateVersionName string   `json:"candidate_version_name"`
		Source               string   `json:"source"`
		TopicShards          []string `json:"topic_shards"`
		FromDate             string   `json:"from_date"`
		ToDate               string   `json:"to_date"`
		SampleLimit          int      `json:"sample_limit"`
		Async                *bool    `json:"async"`
	}
	if !decodeJSONBody(w, r, &request) {
		return taste.ComparisonRequest{}, false
	}
	fromDate, ok := parseOptionalDate(w, request.FromDate)
	if !ok {
		return taste.ComparisonRequest{}, false
	}
	toDate, ok := parseOptionalDate(w, request.ToDate)
	if !ok {
		return taste.ComparisonRequest{}, false
	}
	return taste.ComparisonRequest{
		BaselineVersionID:    strings.TrimSpace(request.BaselineVersionID),
		BaselineVersionName:  strings.TrimSpace(request.BaselineVersionName),
		CandidateVersionID:   strings.TrimSpace(request.CandidateVersionID),
		CandidateVersionName: strings.TrimSpace(request.CandidateVersionName),
		Source:               strings.TrimSpace(request.Source),
		TopicShards:          request.TopicShards,
		FromDate:             fromDate,
		ToDate:               toDate,
		SampleLimit:          request.SampleLimit,
		Async:                request.Async,
	}, true
}

func decodeTasteConvergenceRequest(w http.ResponseWriter, r *http.Request) (taste.ConvergenceRequest, bool, bool) {
	var request struct {
		VersionID     string   `json:"version_id"`
		VersionName   string   `json:"version_name"`
		SinceDays     int      `json:"since_days"`
		TopicShards   []string `json:"topic_shards"`
		MinScore      float64  `json:"min_score"`
		MinConfidence float64  `json:"min_confidence"`
		Async         *bool    `json:"async"`
	}
	if !decodeJSONBody(w, r, &request) {
		return taste.ConvergenceRequest{}, false, false
	}
	async := true
	if request.Async != nil {
		async = *request.Async
	}
	return taste.ConvergenceRequest{
		VersionID:     strings.TrimSpace(request.VersionID),
		VersionName:   strings.TrimSpace(request.VersionName),
		SinceDays:     request.SinceDays,
		TopicShards:   request.TopicShards,
		MinScore:      request.MinScore,
		MinConfidence: request.MinConfidence,
		Async:         request.Async,
	}, async, true
}

func decodeTasteOutcomeBackfillRequest(w http.ResponseWriter, r *http.Request) (taste.OutcomeBackfillRequest, bool, bool) {
	var request struct {
		Limit int   `json:"limit"`
		Async *bool `json:"async"`
	}
	if !decodeJSONBody(w, r, &request) {
		return taste.OutcomeBackfillRequest{}, false, false
	}
	async := true
	if request.Async != nil {
		async = *request.Async
	}
	return taste.OutcomeBackfillRequest{
		Limit: request.Limit,
		Async: request.Async,
	}, async, true
}

func decodeTasteInternalConsistencyRequest(w http.ResponseWriter, r *http.Request) (taste.InternalConsistencyRequest, bool, bool) {
	var request struct {
		VersionID   string `json:"version_id"`
		VersionName string `json:"version_name"`
		SinceDays   int    `json:"since_days"`
		Async       *bool  `json:"async"`
	}
	if !decodeJSONBody(w, r, &request) {
		return taste.InternalConsistencyRequest{}, false, false
	}
	async := true
	if request.Async != nil {
		async = *request.Async
	}
	return taste.InternalConsistencyRequest{
		VersionID:   strings.TrimSpace(request.VersionID),
		VersionName: strings.TrimSpace(request.VersionName),
		SinceDays:   request.SinceDays,
		Async:       request.Async,
	}, async, true
}

func parseOptionalDate(w http.ResponseWriter, raw string) (*time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, true
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_date", "")
		return nil, false
	}
	parsed = parsed.UTC()
	return &parsed, true
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, target any) bool {
	if r.Body == nil {
		return true
	}

	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_json", "")
		return false
	}

	return true
}

func notImplemented(w http.ResponseWriter, resource string) {
	writeError(w, http.StatusNotImplemented, ErrNotImplemented,
		"This endpoint is not yet implemented.",
		map[string]any{"resource": resource})
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(payload); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *Handler) requireDB(w http.ResponseWriter) bool {
	if h.db != nil {
		return true
	}

	writeError(w, http.StatusServiceUnavailable, ErrDatabaseNotConfigured,
		"Database is not configured on this server.")
	return false
}

func (h *Handler) serverError(w http.ResponseWriter, err error) {
	h.logger.Error("request failed", "error", err)
	writeError(w, http.StatusInternalServerError, ErrInternalError,
		"The server couldn't complete the request. Check the server logs for detail.")
}

func parseLimit(r *http.Request) int {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return 25
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 25
	}
	if value > 100 {
		return 100
	}

	return value
}

func appendQueryFilter(clauses *[]string, args *[]any, column, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}

	*args = append(*args, value)
	*clauses = append(*clauses, fmt.Sprintf("%s = $%d", column, len(*args)))
}

func normalizeDiscoveryDirectionWatchStatus(status string) string {
	return strings.ToLower(strings.TrimSpace(status))
}

func isValidDiscoveryDirectionWatchStatus(status string) bool {
	switch normalizeDiscoveryDirectionWatchStatus(status) {
	case "active", "cooling_off", "paused", "dismissed":
		return true
	default:
		return false
	}
}

func (h *Handler) lookupProposalThreadID(ctx context.Context, proposalID string) (string, error) {
	if h.db == nil {
		return "", fmt.Errorf("database not configured")
	}
	var threadID string
	if err := h.db.QueryRow(ctx, `
		SELECT thread_id::text
		FROM proposals
		WHERE id = $1::uuid
	`, proposalID).Scan(&threadID); err != nil {
		return "", err
	}
	return threadID, nil
}

func (h *Handler) lookupCouncilEscalationTargets(ctx context.Context, escalationID string) (string, string, error) {
	if h.db == nil {
		return "", "", fmt.Errorf("database not configured")
	}
	var proposalID string
	var threadID string
	if err := h.db.QueryRow(ctx, `
		SELECT ce.proposal_id::text, p.thread_id::text
		FROM council_escalations ce
		JOIN proposals p ON p.id = ce.proposal_id
		WHERE ce.id = $1::uuid
	`, escalationID).Scan(&proposalID, &threadID); err != nil {
		return "", "", err
	}
	return proposalID, threadID, nil
}
