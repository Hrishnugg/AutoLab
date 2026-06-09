package research

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"encoding/json"

	"github.com/Hrishnugg/AutoLab/internal/live"
	"github.com/jackc/pgx/v5"
)

type ChroniclerCandidate struct {
	ExperimentID            string
	ThreadID                string
	ProposalID              string
	ExperimentName          string
	ExperimentStatus        string
	ProposalTitle           string
	ProposalSummary         string
	Hypothesis              string
	RunID                   string
	ParentRunID             *string
	ProviderName            string
	ProviderRunID           string
	RunStatus               string
	FailureSummary          string
	FailureClass            string
	FailureStage            string
	Retryable               bool
	RecommendedAction       string
	MetricsJSON             json.RawMessage
	CostCents               int64
	CostSource              string
	GitSHA                  *string
	Iteration               *int
	WorkspaceURI            string
	ProviderMetadataJSON    json.RawMessage
	RunConfigJSON           json.RawMessage
	SourceRunKind           string
	CriticReviewID          *string
	CriticVerdict           string
	CriticConfidence        *float64
	CriticReviewedGitSHA    string
	CriticFeedbackJSON      json.RawMessage
	CriticFlaggedIssuesJSON json.RawMessage
	EngineerSessionID       *string
}

type Report struct {
	ID                       string          `json:"id"`
	ThreadID                 string          `json:"thread_id"`
	ProposalID               *string         `json:"proposal_id"`
	ExperimentID             *string         `json:"experiment_id"`
	Title                    string          `json:"title"`
	Summary                  string          `json:"summary"`
	RecommendedNextStepsJSON json.RawMessage `json:"recommended_next_steps,omitempty"`
	Status                   string          `json:"status"`
	StorageURI               string          `json:"storage_uri"`
	CreatedAt                time.Time       `json:"created_at"`
	UpdatedAt                time.Time       `json:"updated_at"`
}

type ListReportsParams struct {
	Limit        int
	Status       string
	ThreadID     string
	ProposalID   string
	ExperimentID string
}

type CreateReportParams struct {
	ThreadID                 string
	ProposalID               *string
	ExperimentID             *string
	Title                    string
	Summary                  string
	ConclusionsJSON          json.RawMessage
	OpenQuestionsJSON        json.RawMessage
	RecommendedNextStepsJSON json.RawMessage
	StorageURI               string
	Status                   string
}

func (s *Store) ListChroniclerCandidates(ctx context.Context, limit int) ([]ChroniclerCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			e.id::text,
			e.thread_id::text,
			e.proposal_id::text,
			e.name,
			e.status,
			COALESCE(p.title, '') AS proposal_title,
			COALESCE(p.summary, '') AS proposal_summary,
			COALESCE(p.hypothesis, '') AS hypothesis,
			er.id::text,
			CASE WHEN er.parent_run_id IS NULL THEN NULL ELSE er.parent_run_id::text END,
			er.provider_name,
			COALESCE(er.provider_run_id, ''),
			er.status,
			COALESCE(er.failure_summary, ''),
			COALESCE(er.failure_class, ''),
			COALESCE(er.failure_stage, ''),
			er.retryable,
			COALESCE(er.recommended_operator_action, ''),
			er.metrics,
			er.cost_cents,
			er.cost_source,
			CASE WHEN er.git_sha IS NULL THEN NULL ELSE er.git_sha END,
			er.iteration,
			er.workspace_uri,
			er.provider_metadata,
			er.config,
			CASE
				WHEN lower(COALESCE(er.provider_metadata->>'reviewed_workspace', 'false')) = 'true'
					AND er.parent_run_id IS NOT NULL
					AND er.iteration IS NOT NULL
					THEN 'engineer2_reviewed_full_run'
				ELSE 'provider_run'
			END AS source_run_kind,
			final_review.id,
			COALESCE(final_review.verdict, ''),
			final_review.confidence,
			COALESCE(final_review.reviewed_git_sha, ''),
			COALESCE(final_review.feedback_json, '{}'::jsonb),
			COALESCE(final_review.flagged_issues, '[]'::jsonb),
			final_review.engineer_session_id
		FROM experiments e
		JOIN LATERAL (
			SELECT
				id,
				parent_run_id,
				provider_name,
				provider_run_id,
				status,
				failure_summary,
				failure_class,
				failure_stage,
				retryable,
				recommended_operator_action,
				metrics,
				cost_cents,
				cost_source,
				git_sha,
				iteration,
				workspace_uri,
				provider_metadata,
				config,
				updated_at
			FROM experiment_runs er
			WHERE er.experiment_id = e.id
			  AND er.status IN ('succeeded', 'failed', 'timed_out', 'cancelled')
			  AND er.provider_name <> 'engineer2'
			ORDER BY
				CASE
					WHEN lower(COALESCE(er.provider_metadata->>'reviewed_workspace', 'false')) = 'true'
						AND er.parent_run_id IS NOT NULL
						AND er.iteration IS NOT NULL
						THEN 0
					ELSE 1
				END,
				er.updated_at DESC
			LIMIT 1
		) er ON TRUE
		LEFT JOIN LATERAL (
			SELECT
				cr.id::text AS id,
				cr.verdict,
				cr.confidence,
				cr.reviewed_git_sha,
				cr.feedback_json,
				cr.flagged_issues,
				ei.session_id::text AS engineer_session_id
			FROM workflow_runs wr
			JOIN critic_reviews cr ON cr.workflow_run_id = wr.id
			JOIN engineer_iterations ei ON ei.id = cr.iteration_id
			WHERE wr.workflow_kind = 'critic_review'
			  AND wr.target_kind = 'experiment_run'
			  AND wr.target_id = er.id
			  AND cr.review_stage = 'post_run'
			ORDER BY cr.created_at DESC
			LIMIT 1
		) final_review ON TRUE
		LEFT JOIN proposals p ON p.id = e.proposal_id
		WHERE e.status IN ('succeeded', 'failed', 'cancelled')
		  AND NOT EXISTS (
			SELECT 1
			FROM reports r
			WHERE r.experiment_id = e.id
			  AND r.status IN ('draft', 'published')
		  )
		ORDER BY e.updated_at ASC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list chronicler candidates: %w", err)
	}
	defer rows.Close()

	out := make([]ChroniclerCandidate, 0)
	for rows.Next() {
		var candidate ChroniclerCandidate
		if err := rows.Scan(
			&candidate.ExperimentID,
			&candidate.ThreadID,
			&candidate.ProposalID,
			&candidate.ExperimentName,
			&candidate.ExperimentStatus,
			&candidate.ProposalTitle,
			&candidate.ProposalSummary,
			&candidate.Hypothesis,
			&candidate.RunID,
			&candidate.ParentRunID,
			&candidate.ProviderName,
			&candidate.ProviderRunID,
			&candidate.RunStatus,
			&candidate.FailureSummary,
			&candidate.FailureClass,
			&candidate.FailureStage,
			&candidate.Retryable,
			&candidate.RecommendedAction,
			&candidate.MetricsJSON,
			&candidate.CostCents,
			&candidate.CostSource,
			&candidate.GitSHA,
			&candidate.Iteration,
			&candidate.WorkspaceURI,
			&candidate.ProviderMetadataJSON,
			&candidate.RunConfigJSON,
			&candidate.SourceRunKind,
			&candidate.CriticReviewID,
			&candidate.CriticVerdict,
			&candidate.CriticConfidence,
			&candidate.CriticReviewedGitSHA,
			&candidate.CriticFeedbackJSON,
			&candidate.CriticFlaggedIssuesJSON,
			&candidate.EngineerSessionID,
		); err != nil {
			return nil, fmt.Errorf("scan chronicler candidate: %w", err)
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate chronicler candidates: %w", err)
	}

	return out, nil
}

func (s *Store) CreateReport(ctx context.Context, params CreateReportParams) (Report, bool, error) {
	if s.db == nil {
		return Report{}, false, fmt.Errorf("database not configured")
	}

	var report Report
	created := false

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if params.ExperimentID != nil && *params.ExperimentID != "" {
			err := tx.QueryRow(ctx, `
				SELECT
					id::text,
					thread_id::text,
					CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
					CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
					title,
					summary,
					recommended_next_steps,
					status,
					storage_uri,
					created_at,
					updated_at
				FROM reports
				WHERE experiment_id = $1::uuid
				  AND status IN ('draft', 'published')
				ORDER BY updated_at DESC
				LIMIT 1
			`, *params.ExperimentID).Scan(
				&report.ID,
				&report.ThreadID,
				&report.ProposalID,
				&report.ExperimentID,
				&report.Title,
				&report.Summary,
				&report.RecommendedNextStepsJSON,
				&report.Status,
				&report.StorageURI,
				&report.CreatedAt,
				&report.UpdatedAt,
			)
			switch {
			case err == nil:
				return nil
			case !errors.Is(err, pgx.ErrNoRows):
				return fmt.Errorf("lookup existing report: %w", err)
			}
		}

		err := tx.QueryRow(ctx, `
			INSERT INTO reports (
				thread_id,
				proposal_id,
				experiment_id,
				title,
				summary,
				conclusions,
				open_questions,
				recommended_next_steps,
				storage_uri,
				status
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10
			)
			RETURNING
				id::text,
				thread_id::text,
				CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
				CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
				title,
				summary,
				recommended_next_steps,
				status,
				storage_uri,
				created_at,
				updated_at
		`,
			params.ThreadID,
			nullableStringPtr(params.ProposalID),
			nullableStringPtr(params.ExperimentID),
			params.Title,
			params.Summary,
			params.ConclusionsJSON,
			params.OpenQuestionsJSON,
			coalesceJSON(params.RecommendedNextStepsJSON, json.RawMessage(`[]`)),
			params.StorageURI,
			params.Status,
		).Scan(
			&report.ID,
			&report.ThreadID,
			&report.ProposalID,
			&report.ExperimentID,
			&report.Title,
			&report.Summary,
			&report.RecommendedNextStepsJSON,
			&report.Status,
			&report.StorageURI,
			&report.CreatedAt,
			&report.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert report: %w", err)
		}

		created = true
		return nil
	})
	if err != nil {
		return Report{}, false, err
	}

	return report, created, nil
}

func (s *Store) PublishReport(ctx context.Context, reportID string) (Report, error) {
	if s.db == nil {
		return Report{}, fmt.Errorf("database not configured")
	}

	var report Report
	err := s.db.QueryRow(ctx, `
		UPDATE reports
		SET status = 'published',
			updated_at = NOW()
		WHERE id = $1::uuid
		  AND status IN ('draft', 'published')
		RETURNING
			id::text,
			thread_id::text,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
			title,
			summary,
			recommended_next_steps,
			status,
			storage_uri,
			created_at,
			updated_at
	`, reportID).Scan(
		&report.ID,
		&report.ThreadID,
		&report.ProposalID,
		&report.ExperimentID,
		&report.Title,
		&report.Summary,
		&report.RecommendedNextStepsJSON,
		&report.Status,
		&report.StorageURI,
		&report.CreatedAt,
		&report.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Report{}, fmt.Errorf("report %q not found or not publishable", reportID)
		}
		return Report{}, fmt.Errorf("publish report: %w", err)
	}

	refs := []live.Ref{{Kind: live.RefThread, ID: report.ThreadID}}
	if report.ProposalID != nil && strings.TrimSpace(*report.ProposalID) != "" {
		refs = append(refs, live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(*report.ProposalID)})
	}
	if report.ExperimentID != nil && strings.TrimSpace(*report.ExperimentID) != "" {
		refs = append(refs, live.Ref{Kind: live.RefExperiment, ID: strings.TrimSpace(*report.ExperimentID)})
	}
	s.publishLiveUpdate("report_published", []string{live.TopicReports, live.TopicThreads, live.TopicControlPlane}, refs...)
	return report, nil
}

func (s *Store) ListReports(ctx context.Context, params ListReportsParams) ([]Report, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	limit := params.Limit
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	clauses := []string{"1=1"}
	args := make([]any, 0, 5)
	if value := strings.TrimSpace(params.Status); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("status = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.ThreadID); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("thread_id = $%d::uuid", len(args)))
	}
	if value := strings.TrimSpace(params.ProposalID); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("proposal_id = $%d::uuid", len(args)))
	}
	if value := strings.TrimSpace(params.ExperimentID); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("experiment_id = $%d::uuid", len(args)))
	}

	args = append(args, limit)
	rows, err := s.db.Query(ctx, fmt.Sprintf(`
		SELECT
			id::text,
			thread_id::text,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
			title,
			summary,
			recommended_next_steps,
			status,
			storage_uri,
			created_at,
			updated_at
		FROM reports
		WHERE %s
		ORDER BY updated_at DESC
		LIMIT $%d
	`, strings.Join(clauses, " AND "), len(args)), args...)
	if err != nil {
		return nil, fmt.Errorf("list reports: %w", err)
	}
	defer rows.Close()

	out := make([]Report, 0)
	for rows.Next() {
		var report Report
		if err := rows.Scan(
			&report.ID,
			&report.ThreadID,
			&report.ProposalID,
			&report.ExperimentID,
			&report.Title,
			&report.Summary,
			&report.RecommendedNextStepsJSON,
			&report.Status,
			&report.StorageURI,
			&report.CreatedAt,
			&report.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan report: %w", err)
		}
		out = append(out, report)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reports: %w", err)
	}

	return out, nil
}

func (s *Store) ListPublishedReports(ctx context.Context, limit int) ([]Report, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			thread_id::text,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
			title,
			summary,
			recommended_next_steps,
			status,
			storage_uri,
			created_at,
			updated_at
		FROM reports
		WHERE status = 'published'
		ORDER BY updated_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list published reports: %w", err)
	}
	defer rows.Close()

	out := make([]Report, 0)
	for rows.Next() {
		var report Report
		if err := rows.Scan(
			&report.ID,
			&report.ThreadID,
			&report.ProposalID,
			&report.ExperimentID,
			&report.Title,
			&report.Summary,
			&report.RecommendedNextStepsJSON,
			&report.Status,
			&report.StorageURI,
			&report.CreatedAt,
			&report.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan published report: %w", err)
		}
		out = append(out, report)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate published reports: %w", err)
	}

	return out, nil
}
