package research

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"encoding/json"
	"github.com/jackc/pgx/v5"

	"github.com/Hrishnugg/AutoLab/internal/live"
	"github.com/Hrishnugg/AutoLab/internal/providerstate"
)

type Experiment struct {
	ID                 string
	ProposalID         string
	ThreadID           string
	BacklogItemID      *string
	ParentExperimentID *string
	ExperimentKind     string
	Name               string
	Objective          string
	TemplateName       string
	Status             string
	BudgetCents        int64
	WorkspacePath      *string
	WorkspaceGitRoot   *string
	SpecJSON           json.RawMessage
}

type ExperimentRun struct {
	ID                        string
	ExperimentID              string
	ParentRunID               *string
	ProviderName              string
	ProviderRunID             string
	Status                    string
	WorkspaceURI              string
	GitSHA                    *string
	Iteration                 *int
	FailureSummary            string
	FailureClass              string
	FailureStage              string
	Retryable                 bool
	RecommendedOperatorAction string
	CostSource                string
}

type EnsureExperimentParams struct {
	ProposalID         string
	ThreadID           string
	BacklogItemID      *string
	ParentExperimentID *string
	ExperimentKind     string
	Name               string
	Objective          string
	TemplateName       string
	SpecJSON           json.RawMessage
	Status             string
	BudgetCents        int64
}

type CreateExperimentRunParams struct {
	ExperimentID              string
	ParentRunID               *string
	ProviderName              string
	ProviderRunID             string
	RunStatus                 string
	CodeRef                   string
	DatasetRefsJSON           json.RawMessage
	EnvironmentRef            string
	Seed                      int
	RunConfigJSON             json.RawMessage
	WorkspaceURI              string
	FailureSummary            string
	FailureClass              string
	FailureStage              string
	Retryable                 bool
	RecommendedOperatorAction string
	CostSource                string
	ProviderMetadataJSON      json.RawMessage
}

type UpdateExperimentRunLaunchParams struct {
	ExperimentID              string
	RunID                     string
	ProviderRunID             string
	Status                    string
	CodeRef                   string
	DatasetRefsJSON           json.RawMessage
	EnvironmentRef            string
	Seed                      int
	RunConfigJSON             json.RawMessage
	WorkspaceURI              string
	FailureClass              string
	FailureStage              string
	Retryable                 bool
	RecommendedOperatorAction string
	CostSource                string
	ProviderMetadataJSON      json.RawMessage
}

type EngineerSyncCandidate struct {
	ExperimentID         string
	ExperimentName       string
	ProposalID           string
	ThreadID             string
	RunID                string
	ParentRunID          *string
	ProviderName         string
	ProviderRunID        string
	Status               string
	WorkspaceURI         string
	GitSHA               *string
	Iteration            *int
	ProviderMetadataJSON json.RawMessage
}

type ApplyExperimentRunSyncParams struct {
	ExperimentID              string
	RunID                     string
	Status                    string
	MetricsJSON               json.RawMessage
	CostCents                 int64
	CostSource                string
	CostObservedAt            *time.Time
	StartedAt                 *time.Time
	FinishedAt                *time.Time
	FailureSummary            string
	FailureClass              string
	FailureStage              string
	Retryable                 bool
	RecommendedOperatorAction string
	ProviderObservedState     string
	ProviderObservedAt        *time.Time
	ProviderExitCode          *int
	ProviderReconcileAttempts *int
	ProviderLastError         string
	ProviderMetadataJSON      json.RawMessage
}

type ExperimentRunDetail struct {
	ID                        string          `json:"id"`
	ParentRunID               *string         `json:"parent_run_id,omitempty"`
	ProviderName              string          `json:"provider_name"`
	ProviderRunID             string          `json:"provider_run_id"`
	Status                    string          `json:"status"`
	CodeRef                   string          `json:"code_ref"`
	EnvironmentRef            string          `json:"environment_ref"`
	WorkspaceURI              string          `json:"workspace_uri"`
	GitSHA                    *string         `json:"git_sha,omitempty"`
	Iteration                 *int            `json:"iteration,omitempty"`
	FailureSummary            string          `json:"failure_summary,omitempty"`
	FailureClass              string          `json:"failure_class,omitempty"`
	FailureStage              string          `json:"failure_stage,omitempty"`
	Retryable                 bool            `json:"retryable"`
	RecommendedOperatorAction string          `json:"recommended_operator_action,omitempty"`
	CostCents                 int64           `json:"cost_cents"`
	CostSource                string          `json:"cost_source"`
	CostObservedAt            *time.Time      `json:"cost_observed_at,omitempty"`
	ProviderObservedState     string          `json:"provider_observed_state"`
	ProviderObservedAt        *time.Time      `json:"provider_observed_at,omitempty"`
	ProviderExitCode          *int            `json:"provider_exit_code,omitempty"`
	ProviderReconcileAttempts int             `json:"provider_reconcile_attempts"`
	ProviderLastError         string          `json:"provider_last_error"`
	Seed                      int             `json:"seed"`
	MetricsJSON               json.RawMessage `json:"metrics,omitempty"`
	ProviderMetadata          json.RawMessage `json:"provider_metadata,omitempty"`
	StartedAt                 *time.Time      `json:"started_at,omitempty"`
	FinishedAt                *time.Time      `json:"finished_at,omitempty"`
	CreatedAt                 time.Time       `json:"created_at"`
	UpdatedAt                 time.Time       `json:"updated_at"`
}

type ExperimentDetail struct {
	Experiment Experiment
	Runs       []ExperimentRunDetail
}

func (s *Store) EnsureExperiment(ctx context.Context, params EnsureExperimentParams) (Experiment, bool, error) {
	if s.db == nil {
		return Experiment{}, false, fmt.Errorf("database not configured")
	}

	var experiment Experiment
	created := false

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		queryArgs := []any{params.ProposalID}
		query := `
			SELECT
				id::text,
				proposal_id::text,
				thread_id::text,
				CASE WHEN backlog_item_id IS NULL THEN NULL ELSE backlog_item_id::text END,
				CASE WHEN parent_experiment_id IS NULL THEN NULL ELSE parent_experiment_id::text END,
				experiment_kind,
				name,
				objective,
				template_name,
				status,
				budget_cents,
				workspace_path,
				workspace_git_root,
				spec
			FROM experiments
			WHERE proposal_id = $1::uuid
		`
		if params.BacklogItemID != nil && *params.BacklogItemID != "" {
			query += `
			  AND backlog_item_id IS NOT DISTINCT FROM $2::uuid
			`
			queryArgs = append(queryArgs, *params.BacklogItemID)
		}
		query += `
			ORDER BY updated_at DESC
			LIMIT 1
		`
		err := tx.QueryRow(ctx, query, queryArgs...).Scan(
			&experiment.ID,
			&experiment.ProposalID,
			&experiment.ThreadID,
			&experiment.BacklogItemID,
			&experiment.ParentExperimentID,
			&experiment.ExperimentKind,
			&experiment.Name,
			&experiment.Objective,
			&experiment.TemplateName,
			&experiment.Status,
			&experiment.BudgetCents,
			&experiment.WorkspacePath,
			&experiment.WorkspaceGitRoot,
			&experiment.SpecJSON,
		)
		switch {
		case err == nil:
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("lookup existing experiment: %w", err)
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO experiments (
				proposal_id,
				thread_id,
				backlog_item_id,
				parent_experiment_id,
				experiment_kind,
				name,
				objective,
				template_name,
				spec,
				status,
				budget_cents
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9, $10, $11
			)
			RETURNING
				id::text,
				proposal_id::text,
				thread_id::text,
				CASE WHEN backlog_item_id IS NULL THEN NULL ELSE backlog_item_id::text END,
				CASE WHEN parent_experiment_id IS NULL THEN NULL ELSE parent_experiment_id::text END,
				experiment_kind,
				name,
				objective,
				template_name,
				status,
				budget_cents,
				workspace_path,
				workspace_git_root,
				spec
		`,
			params.ProposalID,
			params.ThreadID,
			nullableStringPtr(params.BacklogItemID),
			nullableStringPtr(params.ParentExperimentID),
			defaultExperimentKind(params.ExperimentKind),
			params.Name,
			params.Objective,
			params.TemplateName,
			params.SpecJSON,
			params.Status,
			params.BudgetCents,
		).Scan(
			&experiment.ID,
			&experiment.ProposalID,
			&experiment.ThreadID,
			&experiment.BacklogItemID,
			&experiment.ParentExperimentID,
			&experiment.ExperimentKind,
			&experiment.Name,
			&experiment.Objective,
			&experiment.TemplateName,
			&experiment.Status,
			&experiment.BudgetCents,
			&experiment.WorkspacePath,
			&experiment.WorkspaceGitRoot,
			&experiment.SpecJSON,
		)
		if err != nil {
			return fmt.Errorf("insert experiment: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE proposals
			SET status = 'scheduled',
				updated_at = NOW()
			WHERE id = $1::uuid
			  AND status = 'approved'
		`, params.ProposalID); err != nil {
			return fmt.Errorf("update proposal status: %w", err)
		}

		created = true
		return nil
	})
	if err != nil {
		return Experiment{}, false, err
	}

	if created {
		s.publishLiveUpdate(
			"experiment_created",
			[]string{live.TopicExperiments, live.TopicProposals, live.TopicThreads, live.TopicControlPlane},
			live.Ref{Kind: live.RefExperiment, ID: strings.TrimSpace(experiment.ID)},
			live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(experiment.ProposalID)},
			live.Ref{Kind: live.RefThread, ID: strings.TrimSpace(experiment.ThreadID)},
		)
	}
	return experiment, created, nil
}

func (s *Store) CreateExperimentRun(ctx context.Context, params CreateExperimentRunParams) (ExperimentRun, error) {
	if s.db == nil {
		return ExperimentRun{}, fmt.Errorf("database not configured")
	}

	var run ExperimentRun
	err := s.db.QueryRow(ctx, `
		INSERT INTO experiment_runs (
			experiment_id,
			parent_run_id,
			provider_name,
			provider_run_id,
			status,
			code_ref,
			dataset_refs,
			environment_ref,
			seed,
			config,
			workspace_uri,
			failure_summary,
			failure_class,
			failure_stage,
			retryable,
			recommended_operator_action,
			cost_source,
			provider_metadata
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18
		)
		RETURNING
			id::text,
			experiment_id::text,
			CASE WHEN parent_run_id IS NULL THEN NULL ELSE parent_run_id::text END,
			provider_name,
			COALESCE(provider_run_id, ''),
			status,
			workspace_uri,
			git_sha,
			iteration,
			failure_summary,
			failure_class,
			failure_stage,
			retryable,
			recommended_operator_action,
			cost_source
	`,
		params.ExperimentID,
		nullableStringPtr(params.ParentRunID),
		params.ProviderName,
		nullableString(params.ProviderRunID),
		params.RunStatus,
		params.CodeRef,
		params.DatasetRefsJSON,
		params.EnvironmentRef,
		params.Seed,
		params.RunConfigJSON,
		params.WorkspaceURI,
		params.FailureSummary,
		params.FailureClass,
		params.FailureStage,
		params.Retryable,
		params.RecommendedOperatorAction,
		params.CostSource,
		coalesceJSON(params.ProviderMetadataJSON, json.RawMessage(`{}`)),
	).Scan(
		&run.ID,
		&run.ExperimentID,
		&run.ParentRunID,
		&run.ProviderName,
		&run.ProviderRunID,
		&run.Status,
		&run.WorkspaceURI,
		&run.GitSHA,
		&run.Iteration,
		&run.FailureSummary,
		&run.FailureClass,
		&run.FailureStage,
		&run.Retryable,
		&run.RecommendedOperatorAction,
		&run.CostSource,
	)
	if err != nil {
		return ExperimentRun{}, fmt.Errorf("create experiment run: %w", err)
	}

	s.publishLiveUpdate("experiment_run_created", []string{live.TopicExperiments, live.TopicControlPlane}, live.Ref{Kind: live.RefExperiment, ID: strings.TrimSpace(run.ExperimentID)})
	return run, nil
}

func (s *Store) UpdateExperimentRunLaunch(ctx context.Context, params UpdateExperimentRunLaunchParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE experiment_runs
			SET provider_run_id = $3,
				status = $4,
				code_ref = $5,
				dataset_refs = $6,
				environment_ref = $7,
				seed = $8,
				config = $9,
				workspace_uri = $10,
				failure_class = $11,
				failure_stage = $12,
				retryable = $13,
				recommended_operator_action = $14,
				cost_source = $15,
				provider_metadata = $16,
				updated_at = NOW()
			WHERE id = $1::uuid
			  AND experiment_id = $2::uuid
		`,
			params.RunID,
			params.ExperimentID,
			nullableString(params.ProviderRunID),
			params.Status,
			params.CodeRef,
			params.DatasetRefsJSON,
			params.EnvironmentRef,
			params.Seed,
			params.RunConfigJSON,
			params.WorkspaceURI,
			params.FailureClass,
			params.FailureStage,
			params.Retryable,
			params.RecommendedOperatorAction,
			params.CostSource,
			coalesceJSON(params.ProviderMetadataJSON, json.RawMessage(`{}`)),
		); err != nil {
			return fmt.Errorf("update experiment run launch: %w", err)
		}

		if err := syncExperimentStatusToLatestRun(ctx, tx, params.ExperimentID); err != nil {
			return fmt.Errorf("update experiment launch status: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	s.publishLiveUpdate("experiment_run_launched", []string{live.TopicExperiments, live.TopicControlPlane}, live.Ref{Kind: live.RefExperiment, ID: strings.TrimSpace(params.ExperimentID)})
	return nil
}

func (s *Store) ListEngineerSyncCandidates(ctx context.Context, limit int) ([]EngineerSyncCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			e.id::text,
			e.name,
			e.proposal_id::text,
			e.thread_id::text,
			er.id::text,
			CASE WHEN er.parent_run_id IS NULL THEN NULL ELSE er.parent_run_id::text END,
			er.provider_name,
			COALESCE(er.provider_run_id, ''),
			er.status,
			er.workspace_uri,
			CASE WHEN er.git_sha IS NULL THEN NULL ELSE er.git_sha END,
			er.iteration,
			er.provider_metadata
		FROM experiment_runs er
		JOIN experiments e ON e.id = er.experiment_id
		WHERE er.status IN ('queued', 'starting', 'running')
		  AND er.provider_run_id IS NOT NULL
		  AND er.provider_run_id <> ''
		ORDER BY er.updated_at ASC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list engineer sync candidates: %w", err)
	}
	defer rows.Close()

	out := make([]EngineerSyncCandidate, 0)
	for rows.Next() {
		var candidate EngineerSyncCandidate
		if err := rows.Scan(
			&candidate.ExperimentID,
			&candidate.ExperimentName,
			&candidate.ProposalID,
			&candidate.ThreadID,
			&candidate.RunID,
			&candidate.ParentRunID,
			&candidate.ProviderName,
			&candidate.ProviderRunID,
			&candidate.Status,
			&candidate.WorkspaceURI,
			&candidate.GitSHA,
			&candidate.Iteration,
			&candidate.ProviderMetadataJSON,
		); err != nil {
			return nil, fmt.Errorf("scan engineer sync candidate: %w", err)
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate engineer sync candidates: %w", err)
	}

	return out, nil
}

func (s *Store) ApplyExperimentRunSync(ctx context.Context, params ApplyExperimentRunSyncParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE experiment_runs
			SET status = $2,
				metrics = $3,
				cost_cents = $4,
				cost_source = COALESCE(NULLIF($5, ''), cost_source),
				cost_observed_at = COALESCE($6, cost_observed_at),
				started_at = COALESCE($7, started_at),
				finished_at = $8,
				provider_observed_state = COALESCE(NULLIF($9, ''), provider_observed_state),
				provider_observed_at = COALESCE($10, provider_observed_at),
				provider_exit_code = $11,
				provider_reconcile_attempts = COALESCE($12, provider_reconcile_attempts),
				provider_last_error = $13,
				failure_summary = $14,
				failure_class = $15,
				failure_stage = $16,
				retryable = $17,
				recommended_operator_action = $18,
				provider_metadata = $19,
				updated_at = NOW()
			WHERE id = $1::uuid
			  AND experiment_id = $20::uuid
		`,
			params.RunID,
			params.Status,
			coalesceJSON(params.MetricsJSON, json.RawMessage(`{}`)),
			params.CostCents,
			params.CostSource,
			params.CostObservedAt,
			params.StartedAt,
			params.FinishedAt,
			params.ProviderObservedState,
			params.ProviderObservedAt,
			params.ProviderExitCode,
			params.ProviderReconcileAttempts,
			params.ProviderLastError,
			params.FailureSummary,
			params.FailureClass,
			params.FailureStage,
			params.Retryable,
			params.RecommendedOperatorAction,
			coalesceJSON(params.ProviderMetadataJSON, json.RawMessage(`{}`)),
			params.ExperimentID,
		); err != nil {
			return fmt.Errorf("update experiment run: %w", err)
		}

		if err := syncExperimentStatusToLatestRun(ctx, tx, params.ExperimentID); err != nil {
			return fmt.Errorf("update experiment status: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	s.publishLiveUpdate("experiment_run_synced", []string{live.TopicExperiments, live.TopicControlPlane}, live.Ref{Kind: live.RefExperiment, ID: strings.TrimSpace(params.ExperimentID)})
	return nil
}

func (s *Store) GetProviderRunState(ctx context.Context, providerName, providerRunID string) (providerstate.RunState, error) {
	if s.db == nil {
		return providerstate.RunState{}, fmt.Errorf("database not configured")
	}

	var state providerstate.RunState
	var metadataJSON json.RawMessage
	err := s.db.QueryRow(ctx, `
		SELECT
			experiment_id::text,
			id::text,
			provider_name,
			COALESCE(provider_run_id, ''),
			status,
			workspace_uri,
			started_at,
			finished_at,
			cost_cents,
			cost_source,
			cost_observed_at,
			provider_observed_state,
			provider_observed_at,
			provider_exit_code,
			provider_reconcile_attempts,
			provider_last_error,
			provider_metadata
		FROM experiment_runs
		WHERE provider_name = $1
		  AND provider_run_id = $2
		ORDER BY updated_at DESC
		LIMIT 1
	`, providerName, providerRunID).Scan(
		&state.ExperimentID,
		&state.RunID,
		&state.ProviderName,
		&state.ProviderRunID,
		&state.Status,
		&state.WorkspaceURI,
		&state.StartedAt,
		&state.FinishedAt,
		&state.CostCents,
		&state.CostSource,
		&state.CostObservedAt,
		&state.ProviderObservedState,
		&state.ProviderObservedAt,
		&state.ProviderExitCode,
		&state.ProviderReconcileAttempts,
		&state.ProviderLastError,
		&metadataJSON,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return providerstate.RunState{}, fmt.Errorf("provider run %q/%q not found: %w", providerName, providerRunID, providerstate.ErrRunNotFound)
		}
		return providerstate.RunState{}, fmt.Errorf("get provider run state: %w", err)
	}

	state.ProviderMetadata = jsonObjectMap(metadataJSON)
	return state, nil
}

func (s *Store) RecordProviderRunState(ctx context.Context, params providerstate.RunStateUpdate) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	metadataJSON, err := json.Marshal(params.ProviderMetadata)
	if err != nil {
		return fmt.Errorf("marshal provider metadata update: %w", err)
	}
	if len(params.ProviderMetadata) == 0 {
		metadataJSON = []byte(`{}`)
	}

	_, err = s.db.Exec(ctx, `
		UPDATE experiment_runs
		SET provider_observed_state = COALESCE(NULLIF($3, ''), provider_observed_state),
			provider_observed_at = COALESCE($4, provider_observed_at),
			provider_exit_code = COALESCE($5, provider_exit_code),
			provider_reconcile_attempts = COALESCE($6, provider_reconcile_attempts),
			provider_last_error = $7,
			cost_cents = COALESCE($8, cost_cents),
			cost_source = COALESCE(NULLIF($9, ''), cost_source),
			cost_observed_at = COALESCE($10, cost_observed_at),
			provider_metadata = provider_metadata || $11::jsonb,
			updated_at = NOW()
		WHERE provider_name = $1
		  AND provider_run_id = $2
	`, params.ProviderName,
		params.ProviderRunID,
		params.ProviderObservedState,
		params.ProviderObservedAt,
		params.ProviderExitCode,
		params.ProviderReconcileAttempts,
		params.ProviderLastError,
		params.CostCents,
		params.CostSource,
		params.CostObservedAt,
		metadataJSON,
	)
	if err != nil {
		return fmt.Errorf("record provider run state: %w", err)
	}
	return nil
}

func jsonObjectMap(value json.RawMessage) map[string]any {
	if len(value) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(value, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func (s *Store) SetExperimentWorkspace(ctx context.Context, experimentID, workspacePath, workspaceGitRoot string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE experiments
		SET workspace_path = $2,
			workspace_git_root = $3,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, experimentID, nullableString(strings.TrimSpace(workspacePath)), nullableString(strings.TrimSpace(workspaceGitRoot)))
	if err != nil {
		return fmt.Errorf("set experiment workspace: %w", err)
	}

	s.publishLiveUpdate("experiment_workspace_updated", []string{live.TopicExperiments, live.TopicControlPlane}, live.Ref{Kind: live.RefExperiment, ID: strings.TrimSpace(experimentID)})
	return nil
}

func (s *Store) SetExperimentRunGitMetadata(ctx context.Context, runID, gitSHA string, iteration int) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE experiment_runs
		SET git_sha = $2,
			iteration = $3,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, runID, nullableString(strings.TrimSpace(gitSHA)), nullableInt(iteration))
	if err != nil {
		return fmt.Errorf("set experiment run git metadata: %w", err)
	}

	return nil
}

func (s *Store) GetExperimentDetail(ctx context.Context, experimentID string) (ExperimentDetail, error) {
	if s.db == nil {
		return ExperimentDetail{}, fmt.Errorf("database not configured")
	}

	var detail ExperimentDetail
	var latestRunStatus *string
	err := s.db.QueryRow(ctx, `
		SELECT
			e.id::text,
			e.proposal_id::text,
			e.thread_id::text,
			CASE WHEN e.backlog_item_id IS NULL THEN NULL ELSE e.backlog_item_id::text END,
			CASE WHEN e.parent_experiment_id IS NULL THEN NULL ELSE e.parent_experiment_id::text END,
			e.experiment_kind,
			e.name,
			e.objective,
			e.template_name,
			e.status,
			e.budget_cents,
			e.workspace_path,
			e.workspace_git_root,
			e.spec,
			latest_run.status
		FROM experiments e
		LEFT JOIN LATERAL (
			SELECT status
			FROM experiment_runs er
			WHERE er.experiment_id = e.id
			ORDER BY er.created_at DESC, er.updated_at DESC
			LIMIT 1
		) latest_run ON TRUE
		WHERE e.id = $1::uuid
	`, experimentID).Scan(
		&detail.Experiment.ID,
		&detail.Experiment.ProposalID,
		&detail.Experiment.ThreadID,
		&detail.Experiment.BacklogItemID,
		&detail.Experiment.ParentExperimentID,
		&detail.Experiment.ExperimentKind,
		&detail.Experiment.Name,
		&detail.Experiment.Objective,
		&detail.Experiment.TemplateName,
		&detail.Experiment.Status,
		&detail.Experiment.BudgetCents,
		&detail.Experiment.WorkspacePath,
		&detail.Experiment.WorkspaceGitRoot,
		&detail.Experiment.SpecJSON,
		&latestRunStatus,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ExperimentDetail{}, ErrExperimentNotFound
		}
		return ExperimentDetail{}, fmt.Errorf("get experiment detail: %w", err)
	}
	detail.Experiment.Status = effectiveExperimentStatus(detail.Experiment.Status, latestRunStatus)

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			CASE WHEN parent_run_id IS NULL THEN NULL ELSE parent_run_id::text END,
			provider_name,
			COALESCE(provider_run_id, ''),
			status,
			code_ref,
			environment_ref,
			workspace_uri,
			git_sha,
			iteration,
			failure_summary,
			failure_class,
			failure_stage,
			retryable,
			recommended_operator_action,
			cost_cents,
			cost_source,
			cost_observed_at,
			provider_observed_state,
			provider_observed_at,
			provider_exit_code,
			provider_reconcile_attempts,
			provider_last_error,
			seed,
			metrics,
			provider_metadata,
			started_at,
			finished_at,
			created_at,
			updated_at
		FROM experiment_runs
		WHERE experiment_id = $1::uuid
		ORDER BY created_at DESC
	`, experimentID)
	if err != nil {
		return ExperimentDetail{}, fmt.Errorf("query experiment runs: %w", err)
	}
	defer rows.Close()

	detail.Runs = make([]ExperimentRunDetail, 0)
	for rows.Next() {
		var run ExperimentRunDetail
		if err := rows.Scan(
			&run.ID,
			&run.ParentRunID,
			&run.ProviderName,
			&run.ProviderRunID,
			&run.Status,
			&run.CodeRef,
			&run.EnvironmentRef,
			&run.WorkspaceURI,
			&run.GitSHA,
			&run.Iteration,
			&run.FailureSummary,
			&run.FailureClass,
			&run.FailureStage,
			&run.Retryable,
			&run.RecommendedOperatorAction,
			&run.CostCents,
			&run.CostSource,
			&run.CostObservedAt,
			&run.ProviderObservedState,
			&run.ProviderObservedAt,
			&run.ProviderExitCode,
			&run.ProviderReconcileAttempts,
			&run.ProviderLastError,
			&run.Seed,
			&run.MetricsJSON,
			&run.ProviderMetadata,
			&run.StartedAt,
			&run.FinishedAt,
			&run.CreatedAt,
			&run.UpdatedAt,
		); err != nil {
			return ExperimentDetail{}, fmt.Errorf("scan experiment run detail: %w", err)
		}
		detail.Runs = append(detail.Runs, run)
	}

	if err := rows.Err(); err != nil {
		return ExperimentDetail{}, fmt.Errorf("iterate experiment runs: %w", err)
	}

	return detail, nil
}
