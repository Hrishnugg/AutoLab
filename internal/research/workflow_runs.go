package research

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

type WorkflowRun struct {
	ID                        string          `json:"id"`
	WorkflowKind              string          `json:"workflow_kind"`
	TargetKind                string          `json:"target_kind"`
	TargetID                  *string         `json:"target_id,omitempty"`
	Status                    string          `json:"status"`
	Attempt                   int             `json:"attempt"`
	ScheduledFor              time.Time       `json:"scheduled_for"`
	InputPayloadJSON          json.RawMessage `json:"input_payload,omitempty"`
	OutputPayloadJSON         json.RawMessage `json:"output_payload,omitempty"`
	Error                     string          `json:"error,omitempty"`
	FailureClass              string          `json:"failure_class,omitempty"`
	FailureStage              string          `json:"failure_stage,omitempty"`
	Retryable                 bool            `json:"retryable"`
	RecommendedOperatorAction string          `json:"recommended_operator_action,omitempty"`
	StartedAt                 *time.Time      `json:"started_at,omitempty"`
	FinishedAt                *time.Time      `json:"finished_at,omitempty"`
	CreatedAt                 time.Time       `json:"created_at"`
}

type CreateWorkflowRunParams struct {
	WorkflowKind     string
	TargetKind       string
	TargetID         *string
	ScheduledFor     *time.Time
	InputPayloadJSON json.RawMessage
}

type CreateUniqueWorkflowRunParams struct {
	WorkflowKind     string
	TargetKind       string
	TargetID         *string
	ScheduledFor     *time.Time
	InputPayloadJSON json.RawMessage
}

type CompleteWorkflowRunParams struct {
	ID                        string
	Status                    string
	OutputPayloadJSON         json.RawMessage
	Error                     string
	FailureClass              string
	FailureStage              string
	Retryable                 bool
	RecommendedOperatorAction string
}

func (s *Store) CreateWorkflowRun(ctx context.Context, params CreateWorkflowRunParams) (WorkflowRun, error) {
	if s.db == nil {
		return WorkflowRun{}, fmt.Errorf("database not configured")
	}

	if params.TargetKind == "" {
		params.TargetKind = "system"
	}

	var run WorkflowRun
	err := s.db.QueryRow(ctx, `
		INSERT INTO workflow_runs (
			workflow_kind,
			target_kind,
			target_id,
			scheduled_for,
			input_payload
		) VALUES (
			$1, $2, $3::uuid, COALESCE($4, NOW()), $5
		)
		RETURNING
			id::text,
			workflow_kind,
			target_kind,
			CASE WHEN target_id IS NULL THEN NULL ELSE target_id::text END,
			status,
			attempt,
			scheduled_for,
			input_payload,
			output_payload,
			COALESCE(error, ''),
			failure_class,
			failure_stage,
			retryable,
			recommended_operator_action,
			started_at,
			finished_at,
			created_at
	`,
		params.WorkflowKind,
		params.TargetKind,
		nullableStringPtr(params.TargetID),
		params.ScheduledFor,
		coalesceJSON(params.InputPayloadJSON, json.RawMessage(`{}`)),
	).Scan(
		&run.ID,
		&run.WorkflowKind,
		&run.TargetKind,
		&run.TargetID,
		&run.Status,
		&run.Attempt,
		&run.ScheduledFor,
		&run.InputPayloadJSON,
		&run.OutputPayloadJSON,
		&run.Error,
		&run.FailureClass,
		&run.FailureStage,
		&run.Retryable,
		&run.RecommendedOperatorAction,
		&run.StartedAt,
		&run.FinishedAt,
		&run.CreatedAt,
	)
	if err != nil {
		return WorkflowRun{}, fmt.Errorf("create workflow run: %w", err)
	}

	s.publishLiveUpdate("job_queued", workflowLiveTopics(run), workflowLiveRefs(run)...)
	return run, nil
}

func (s *Store) GetWorkflowRun(ctx context.Context, id string) (WorkflowRun, bool, error) {
	if s.db == nil {
		return WorkflowRun{}, false, fmt.Errorf("database not configured")
	}

	var run WorkflowRun
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			workflow_kind,
			target_kind,
			CASE WHEN target_id IS NULL THEN NULL ELSE target_id::text END,
			status,
			attempt,
			scheduled_for,
			input_payload,
			output_payload,
			COALESCE(error, ''),
			failure_class,
			failure_stage,
			retryable,
			recommended_operator_action,
			started_at,
			finished_at,
			created_at
		FROM workflow_runs
		WHERE id = $1::uuid
	`, id).Scan(
		&run.ID,
		&run.WorkflowKind,
		&run.TargetKind,
		&run.TargetID,
		&run.Status,
		&run.Attempt,
		&run.ScheduledFor,
		&run.InputPayloadJSON,
		&run.OutputPayloadJSON,
		&run.Error,
		&run.FailureClass,
		&run.FailureStage,
		&run.Retryable,
		&run.RecommendedOperatorAction,
		&run.StartedAt,
		&run.FinishedAt,
		&run.CreatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return WorkflowRun{}, false, nil
		}
		return WorkflowRun{}, false, fmt.Errorf("get workflow run: %w", err)
	}

	return run, true, nil
}

func (s *Store) CreateUniqueWorkflowRun(ctx context.Context, params CreateUniqueWorkflowRunParams) (WorkflowRun, bool, error) {
	if s.db == nil {
		return WorkflowRun{}, false, fmt.Errorf("database not configured")
	}

	if params.TargetKind == "" {
		params.TargetKind = "system"
	}

	var run WorkflowRun
	created := false
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT
				id::text,
				workflow_kind,
				target_kind,
				CASE WHEN target_id IS NULL THEN NULL ELSE target_id::text END,
				status,
				attempt,
				scheduled_for,
				input_payload,
				output_payload,
				COALESCE(error, ''),
				failure_class,
				failure_stage,
				retryable,
				recommended_operator_action,
				started_at,
				finished_at,
				created_at
			FROM workflow_runs
			WHERE workflow_kind = $1
			  AND target_kind = $2
			  AND target_id IS NOT DISTINCT FROM $3::uuid
			  AND status IN ('queued', 'running')
			ORDER BY created_at DESC
			LIMIT 1
			FOR UPDATE
		`, params.WorkflowKind, params.TargetKind, nullableStringPtr(params.TargetID)).Scan(
			&run.ID,
			&run.WorkflowKind,
			&run.TargetKind,
			&run.TargetID,
			&run.Status,
			&run.Attempt,
			&run.ScheduledFor,
			&run.InputPayloadJSON,
			&run.OutputPayloadJSON,
			&run.Error,
			&run.FailureClass,
			&run.FailureStage,
			&run.Retryable,
			&run.RecommendedOperatorAction,
			&run.StartedAt,
			&run.FinishedAt,
			&run.CreatedAt,
		)
		switch {
		case err == nil:
			return nil
		case err != pgx.ErrNoRows:
			return fmt.Errorf("lookup unique workflow run: %w", err)
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO workflow_runs (
				workflow_kind,
				target_kind,
				target_id,
				scheduled_for,
				input_payload
			) VALUES (
				$1, $2, $3::uuid, COALESCE($4, NOW()), $5
			)
			RETURNING
				id::text,
				workflow_kind,
				target_kind,
				CASE WHEN target_id IS NULL THEN NULL ELSE target_id::text END,
				status,
				attempt,
				scheduled_for,
				input_payload,
				output_payload,
				COALESCE(error, ''),
				failure_class,
				failure_stage,
				retryable,
				recommended_operator_action,
				started_at,
				finished_at,
				created_at
		`,
			params.WorkflowKind,
			params.TargetKind,
			nullableStringPtr(params.TargetID),
			params.ScheduledFor,
			coalesceJSON(params.InputPayloadJSON, json.RawMessage(`{}`)),
		).Scan(
			&run.ID,
			&run.WorkflowKind,
			&run.TargetKind,
			&run.TargetID,
			&run.Status,
			&run.Attempt,
			&run.ScheduledFor,
			&run.InputPayloadJSON,
			&run.OutputPayloadJSON,
			&run.Error,
			&run.FailureClass,
			&run.FailureStage,
			&run.Retryable,
			&run.RecommendedOperatorAction,
			&run.StartedAt,
			&run.FinishedAt,
			&run.CreatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert unique workflow run: %w", err)
		}
		created = true
		return nil
	})
	if err != nil {
		return WorkflowRun{}, false, err
	}

	if created {
		s.publishLiveUpdate("job_queued", workflowLiveTopics(run), workflowLiveRefs(run)...)
	}
	return run, created, nil
}

func (s *Store) ListWorkflowRuns(ctx context.Context, limit int) ([]WorkflowRun, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 20
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			workflow_kind,
			target_kind,
			CASE WHEN target_id IS NULL THEN NULL ELSE target_id::text END,
			status,
			attempt,
			scheduled_for,
			input_payload,
			output_payload,
			COALESCE(error, ''),
			failure_class,
			failure_stage,
			retryable,
			recommended_operator_action,
			started_at,
			finished_at,
			created_at
		FROM workflow_runs
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list workflow runs: %w", err)
	}
	defer rows.Close()

	out := make([]WorkflowRun, 0)
	for rows.Next() {
		var run WorkflowRun
		if err := rows.Scan(
			&run.ID,
			&run.WorkflowKind,
			&run.TargetKind,
			&run.TargetID,
			&run.Status,
			&run.Attempt,
			&run.ScheduledFor,
			&run.InputPayloadJSON,
			&run.OutputPayloadJSON,
			&run.Error,
			&run.FailureClass,
			&run.FailureStage,
			&run.Retryable,
			&run.RecommendedOperatorAction,
			&run.StartedAt,
			&run.FinishedAt,
			&run.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan workflow run: %w", err)
		}
		out = append(out, run)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate workflow runs: %w", err)
	}

	return out, nil
}

func (s *Store) ClaimNextWorkflowRun(ctx context.Context, workflowKinds []string) (WorkflowRun, bool, error) {
	if s.db == nil {
		return WorkflowRun{}, false, fmt.Errorf("database not configured")
	}
	if len(workflowKinds) == 0 {
		return WorkflowRun{}, false, nil
	}

	var run WorkflowRun
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			WITH candidate AS (
				SELECT id
				FROM workflow_runs
				WHERE status = 'queued'
				  AND workflow_kind = ANY($1)
				  AND scheduled_for <= NOW()
				ORDER BY scheduled_for ASC, created_at ASC
				FOR UPDATE SKIP LOCKED
				LIMIT 1
			)
			UPDATE workflow_runs wr
			SET status = 'running',
				attempt = wr.attempt + 1,
				started_at = COALESCE(wr.started_at, NOW())
			FROM candidate
			WHERE wr.id = candidate.id
			RETURNING
				wr.id::text,
				wr.workflow_kind,
				wr.target_kind,
				CASE WHEN wr.target_id IS NULL THEN NULL ELSE wr.target_id::text END,
				wr.status,
				wr.attempt,
				wr.scheduled_for,
				wr.input_payload,
				wr.output_payload,
				COALESCE(wr.error, ''),
				wr.failure_class,
				wr.failure_stage,
				wr.retryable,
				wr.recommended_operator_action,
				wr.started_at,
				wr.finished_at,
				wr.created_at
		`, workflowKinds)
		if err := row.Scan(
			&run.ID,
			&run.WorkflowKind,
			&run.TargetKind,
			&run.TargetID,
			&run.Status,
			&run.Attempt,
			&run.ScheduledFor,
			&run.InputPayloadJSON,
			&run.OutputPayloadJSON,
			&run.Error,
			&run.FailureClass,
			&run.FailureStage,
			&run.Retryable,
			&run.RecommendedOperatorAction,
			&run.StartedAt,
			&run.FinishedAt,
			&run.CreatedAt,
		); err != nil {
			if err == pgx.ErrNoRows {
				return nil
			}
			return fmt.Errorf("claim workflow run: %w", err)
		}
		return nil
	})
	if err != nil {
		return WorkflowRun{}, false, err
	}

	if run.ID == "" {
		return WorkflowRun{}, false, nil
	}
	s.publishLiveUpdate("job_status_changed", workflowLiveTopics(run), workflowLiveRefs(run)...)
	return run, true, nil
}

func (s *Store) CompleteWorkflowRun(ctx context.Context, params CompleteWorkflowRunParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE workflow_runs
		SET status = $2,
			output_payload = $3,
			error = NULLIF($4, ''),
			failure_class = $5,
			failure_stage = $6,
			retryable = $7,
			recommended_operator_action = $8,
			finished_at = NOW()
		WHERE id = $1::uuid
	`,
		params.ID,
		params.Status,
		coalesceJSON(params.OutputPayloadJSON, json.RawMessage(`{}`)),
		params.Error,
		params.FailureClass,
		params.FailureStage,
		params.Retryable,
		params.RecommendedOperatorAction,
	)
	if err != nil {
		return fmt.Errorf("complete workflow run: %w", err)
	}

	if run, ok, getErr := s.GetWorkflowRun(ctx, params.ID); getErr == nil && ok {
		s.publishLiveUpdate("job_status_changed", workflowLiveTopics(run), workflowLiveRefs(run)...)
	}
	return nil
}

func (s *Store) StartWorkflowRun(ctx context.Context, id string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE workflow_runs
		SET status = 'running',
			attempt = attempt + 1,
			started_at = COALESCE(started_at, NOW())
		WHERE id = $1::uuid
	`, id)
	if err != nil {
		return fmt.Errorf("start workflow run: %w", err)
	}

	if run, ok, getErr := s.GetWorkflowRun(ctx, id); getErr == nil && ok {
		s.publishLiveUpdate("job_status_changed", workflowLiveTopics(run), workflowLiveRefs(run)...)
	}
	return nil
}

func (s *Store) RequeueWorkflowRun(ctx context.Context, id string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE workflow_runs
		SET status = 'queued',
			started_at = NULL,
			finished_at = NULL,
			error = NULL,
			failure_class = '',
			failure_stage = '',
			retryable = FALSE,
			recommended_operator_action = '',
			output_payload = '{}'::jsonb
		WHERE id = $1::uuid
	`, id)
	if err != nil {
		return fmt.Errorf("requeue workflow run: %w", err)
	}

	if run, ok, getErr := s.GetWorkflowRun(ctx, id); getErr == nil && ok {
		s.publishLiveUpdate("job_requeued", workflowLiveTopics(run), workflowLiveRefs(run)...)
	}
	return nil
}

func (s *Store) RequeueRunningWorkflowRuns(ctx context.Context, workflowKinds []string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	if len(workflowKinds) == 0 {
		return nil
	}

	_, err := s.db.Exec(ctx, `
		UPDATE workflow_runs
		SET status = 'queued',
			started_at = NULL,
			finished_at = NULL,
			error = NULL,
			failure_class = '',
			failure_stage = '',
			retryable = FALSE,
			recommended_operator_action = ''
		WHERE status = 'running'
		  AND workflow_kind = ANY($1)
	`, workflowKinds)
	if err != nil {
		return fmt.Errorf("requeue workflow runs: %w", err)
	}

	s.publishLiveUpdate("job_requeued", []string{live.TopicJobs, live.TopicControlPlane})
	return nil
}
