package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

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
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/reviewer"
	"github.com/Hrishnugg/AutoLab/internal/scout"
	"github.com/Hrishnugg/AutoLab/internal/storage"
	"github.com/Hrishnugg/AutoLab/internal/strategic"
	"github.com/Hrishnugg/AutoLab/internal/taste"
)

type ReadyChecker func(context.Context) error

type Handler struct {
	logger                *slog.Logger
	readyCheck            ReadyChecker
	db                    *pgxpool.Pool
	arxivSync             ingest.ArxivSyncer
	discoverySync         discoverysources.DefaultSyncer
	discoveryMesh         discoverymesh.Planner
	fullText              fulltext.Hydrator
	research              *research.Store
	scout                 scout.Runner
	architect             architect.Runner
	reviewer              reviewer.Runner
	council               council.Runner
	strategic             strategic.Runner
	engineerDispatch      engineer.Dispatcher
	engineerSync          engineer.Syncer
	engineerRead          engineer.Reader
	engineerControl       engineer.Controller
	chronicler            chronicler.Runner
	manifestRebuild       manifests.Rebuilder
	memoryEmbed           memory.Embedder
	memorySearch          memory.Searcher
	tasteBacktest         taste.Backtester
	tasteCompare          taste.Comparator
	tasteConvergence      taste.ConvergenceRunner
	tasteInternal         taste.InternalConsistencyRunner
	tasteOutcomes         taste.OutcomeBackfiller
	jobs                  *jobs.Manager
	artifactStore         *storage.LocalStore
	live                  *live.Broker
	overviewCache         *cache.SingleValue[research.ControlPlaneOverview]
	criticReviseRateAlert float64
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

func (h *Handler) WithCriticReviseRateAlert(threshold float64) *Handler {
	h.criticReviseRateAlert = threshold
	return h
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
