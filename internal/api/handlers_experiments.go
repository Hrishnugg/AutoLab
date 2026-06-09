package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Hrishnugg/AutoLab/internal/chronicler"
	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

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

func (h *Handler) PublishReport(w http.ResponseWriter, r *http.Request) {
	if h.research == nil {
		notImplemented(w, "reports")
		return
	}

	reportID := strings.TrimSpace(chi.URLParam(r, "id"))
	if reportID == "" {
		writeError(w, http.StatusBadRequest, "missing_report_id", "")
		return
	}

	var report research.Report
	var err error
	if publisher, ok := h.chronicler.(chronicler.Publisher); ok {
		report, err = publisher.PublishReport(r.Context(), reportID)
	} else {
		report, err = h.research.PublishReport(r.Context(), reportID)
	}
	if err != nil {
		h.serverError(w, err)
		return
	}

	operator := OperatorNameFromContext(r.Context())
	if operator == "" {
		operator = "human"
	}
	if err := h.recordAuditEvent(r.Context(), research.CreateAuditEventParams{
		ActorKind:  "human",
		ActorRef:   operator,
		EventType:  "report.published",
		TargetKind: "report",
		TargetID:   &reportID,
		PayloadJSON: mustMarshalJSON(map[string]any{
			"thread_id":     report.ThreadID,
			"proposal_id":   report.ProposalID,
			"experiment_id": report.ExperimentID,
			"storage_uri":   report.StorageURI,
		}),
	}); err != nil {
		h.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"report": report,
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
		CostSource        string          `json:"cost_source"`
		CostObservedAt    *time.Time      `json:"cost_observed_at"`
		ProviderState     string          `json:"provider_observed_state"`
		ProviderObserved  *time.Time      `json:"provider_observed_at"`
		ProviderExitCode  *int            `json:"provider_exit_code"`
		ReconcileAttempts int             `json:"provider_reconcile_attempts"`
		ProviderLastError string          `json:"provider_last_error"`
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
			CostSource:        item.CostSource,
			CostObservedAt:    item.CostObservedAt,
			ProviderState:     item.ProviderObservedState,
			ProviderObserved:  item.ProviderObservedAt,
			ProviderExitCode:  item.ProviderExitCode,
			ReconcileAttempts: item.ProviderReconcileAttempts,
			ProviderLastError: item.ProviderLastError,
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
