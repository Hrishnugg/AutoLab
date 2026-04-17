package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/strategic"
	"github.com/Hrishnugg/AutoLab/internal/taste"
)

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
