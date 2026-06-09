package research

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// HashEngineerMCPToken returns the hex sha256 of a session MCP bearer token.
// Shared by the engineer2 dispatcher (write side) and the MCP server (verify side).
func HashEngineerMCPToken(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

type EngineerSessionContext struct {
	SessionID            string            `json:"session_id"`
	ExperimentID         string            `json:"experiment_id"`
	ProposalID           string            `json:"proposal_id"`
	ThreadID             string            `json:"thread_id"`
	WorkspacePath        *string           `json:"workspace_path,omitempty"`
	WorkspaceGitRoot     *string           `json:"workspace_git_root,omitempty"`
	SourceResearchItemID string            `json:"source_research_item_id,omitempty"`
	ProposalTitle        string            `json:"proposal_title"`
	ProposalSummary      string            `json:"proposal_summary"`
	Hypothesis           string            `json:"hypothesis"`
	ExecutionPlanJSON    json.RawMessage   `json:"execution_plan"`
	EvaluationPlanJSON   json.RawMessage   `json:"evaluation_plan"`
	RiskAssessmentJSON   json.RawMessage   `json:"risk_assessment"`
	SuccessCriteriaJSON  json.RawMessage   `json:"success_criteria_json"`
	SourceTitle          string            `json:"source_title,omitempty"`
	CanonicalURL         string            `json:"canonical_url,omitempty"`
	SourceMetadataJSON   json.RawMessage   `json:"source_metadata_json,omitempty"`
	ObservationMetadata  []json.RawMessage `json:"observation_metadata,omitempty"`
	// MCPTokenSHA256 is the stored hash of the session's MCP bearer token.
	// json:"-" keeps it out of MCP tool responses.
	MCPTokenSHA256 string `json:"-"`
}

type PriorExperimentRunSummary struct {
	ID         string     `json:"id"`
	Status     string     `json:"status"`
	GitSHA     *string    `json:"git_sha,omitempty"`
	Iteration  *int       `json:"iteration,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

type PriorExperimentReportSummary struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Summary    string    `json:"summary"`
	Status     string    `json:"status"`
	StorageURI string    `json:"storage_uri"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type PriorExperimentSummary struct {
	ID                 string                        `json:"id"`
	ProposalID         string                        `json:"proposal_id"`
	ThreadID           string                        `json:"thread_id"`
	ParentExperimentID *string                       `json:"parent_experiment_id,omitempty"`
	ExperimentKind     string                        `json:"experiment_kind"`
	Name               string                        `json:"name"`
	Objective          string                        `json:"objective"`
	Status             string                        `json:"status"`
	WorkspacePath      *string                       `json:"workspace_path,omitempty"`
	WorkspaceGitRoot   *string                       `json:"workspace_git_root,omitempty"`
	UpdatedAt          time.Time                     `json:"updated_at"`
	LatestRun          *PriorExperimentRunSummary    `json:"latest_run,omitempty"`
	LatestReport       *PriorExperimentReportSummary `json:"latest_report,omitempty"`
}

type SessionCriticReview struct {
	IterationNumber int          `json:"iteration_number"`
	Review          CriticReview `json:"review"`
}

func (s *Store) GetEngineerSessionContext(ctx context.Context, sessionID string) (EngineerSessionContext, bool, error) {
	if s.db == nil {
		return EngineerSessionContext{}, false, fmt.Errorf("database not configured")
	}

	var item EngineerSessionContext
	err := s.db.QueryRow(ctx, `
		SELECT
			es.id::text,
			COALESCE(es.mcp_token_sha256, '') AS mcp_token_sha256,
			e.id::text,
			e.proposal_id::text,
			e.thread_id::text,
			e.workspace_path,
			e.workspace_git_root,
			COALESCE(p.source_research_item_id::text, '') AS source_research_item_id,
			p.title,
			p.summary,
			p.hypothesis,
			p.execution_plan,
			p.evaluation_plan,
			p.risk_assessment,
			p.success_criteria_json,
			COALESCE(ri.title, '') AS source_title,
			COALESCE(ri.canonical_url, '') AS canonical_url,
			COALESCE(ri.metadata, '{}'::jsonb) AS source_metadata
		FROM engineer_sessions es
		JOIN experiments e ON e.id = es.experiment_id
		JOIN proposals p ON p.id = e.proposal_id
		LEFT JOIN research_items ri ON ri.id = p.source_research_item_id
		WHERE es.id = $1::uuid
	`, sessionID).Scan(
		&item.SessionID,
		&item.MCPTokenSHA256,
		&item.ExperimentID,
		&item.ProposalID,
		&item.ThreadID,
		&item.WorkspacePath,
		&item.WorkspaceGitRoot,
		&item.SourceResearchItemID,
		&item.ProposalTitle,
		&item.ProposalSummary,
		&item.Hypothesis,
		&item.ExecutionPlanJSON,
		&item.EvaluationPlanJSON,
		&item.RiskAssessmentJSON,
		&item.SuccessCriteriaJSON,
		&item.SourceTitle,
		&item.CanonicalURL,
		&item.SourceMetadataJSON,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return EngineerSessionContext{}, false, nil
		}
		return EngineerSessionContext{}, false, fmt.Errorf("get engineer session context: %w", err)
	}

	if item.SourceResearchItemID != "" {
		rows, err := s.db.Query(ctx, `
			SELECT metadata
			FROM research_item_observations
			WHERE research_item_id = $1::uuid
			ORDER BY updated_at DESC, created_at DESC
		`, item.SourceResearchItemID)
		if err != nil {
			return EngineerSessionContext{}, false, fmt.Errorf("list engineer session observation metadata: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var metadata json.RawMessage
			if err := rows.Scan(&metadata); err != nil {
				return EngineerSessionContext{}, false, fmt.Errorf("scan engineer session observation metadata: %w", err)
			}
			item.ObservationMetadata = append(item.ObservationMetadata, metadata)
		}
		if err := rows.Err(); err != nil {
			return EngineerSessionContext{}, false, fmt.Errorf("iterate engineer session observation metadata: %w", err)
		}
	}

	return item, true, nil
}

func (s *Store) ListPriorExperimentsForThread(ctx context.Context, threadID, excludeExperimentID string, limit int) ([]PriorExperimentSummary, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	if limit <= 0 {
		limit = 10
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			e.id::text,
			e.proposal_id::text,
			e.thread_id::text,
			CASE WHEN e.parent_experiment_id IS NULL THEN NULL ELSE e.parent_experiment_id::text END,
			e.experiment_kind,
			e.name,
			e.objective,
			e.status,
			e.workspace_path,
			e.workspace_git_root,
			e.updated_at,
			CASE WHEN latest_run.id IS NULL THEN NULL ELSE latest_run.id::text END,
			latest_run.status,
			latest_run.git_sha,
			latest_run.iteration,
			latest_run.created_at,
			latest_run.updated_at,
			latest_run.finished_at,
			CASE WHEN latest_report.id IS NULL THEN NULL ELSE latest_report.id::text END,
			COALESCE(latest_report.title, ''),
			COALESCE(latest_report.summary, ''),
			COALESCE(latest_report.status, ''),
			COALESCE(latest_report.storage_uri, ''),
			latest_report.created_at,
			latest_report.updated_at
		FROM experiments e
		LEFT JOIN LATERAL (
			SELECT id, status, git_sha, iteration, created_at, updated_at, finished_at
			FROM experiment_runs er
			WHERE er.experiment_id = e.id
			ORDER BY er.created_at DESC, er.updated_at DESC
			LIMIT 1
		) latest_run ON TRUE
		LEFT JOIN LATERAL (
			SELECT id, title, summary, status, storage_uri, created_at, updated_at
			FROM reports r
			WHERE r.experiment_id = e.id
			ORDER BY r.updated_at DESC, r.created_at DESC
			LIMIT 1
		) latest_report ON TRUE
		WHERE e.thread_id = $1::uuid
		  AND ($2::uuid IS NULL OR e.id <> $2::uuid)
		ORDER BY e.updated_at DESC, e.created_at DESC
		LIMIT $3
	`, threadID, nullableString(excludeExperimentID), limit)
	if err != nil {
		return nil, fmt.Errorf("list prior experiments for thread: %w", err)
	}
	defer rows.Close()

	out := make([]PriorExperimentSummary, 0)
	for rows.Next() {
		var item PriorExperimentSummary
		var latestRunID *string
		var latestRunStatus *string
		var latestRunGitSHA *string
		var latestRunIteration *int
		var latestRunCreatedAt *time.Time
		var latestRunUpdatedAt *time.Time
		var latestRunFinishedAt *time.Time
		var latestReportID *string
		var latestReportTitle string
		var latestReportSummary string
		var latestReportStatus string
		var latestReportStorageURI string
		var latestReportCreatedAt *time.Time
		var latestReportUpdatedAt *time.Time

		if err := rows.Scan(
			&item.ID,
			&item.ProposalID,
			&item.ThreadID,
			&item.ParentExperimentID,
			&item.ExperimentKind,
			&item.Name,
			&item.Objective,
			&item.Status,
			&item.WorkspacePath,
			&item.WorkspaceGitRoot,
			&item.UpdatedAt,
			&latestRunID,
			&latestRunStatus,
			&latestRunGitSHA,
			&latestRunIteration,
			&latestRunCreatedAt,
			&latestRunUpdatedAt,
			&latestRunFinishedAt,
			&latestReportID,
			&latestReportTitle,
			&latestReportSummary,
			&latestReportStatus,
			&latestReportStorageURI,
			&latestReportCreatedAt,
			&latestReportUpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan prior experiment summary: %w", err)
		}

		item.Status = effectiveExperimentStatus(item.Status, latestRunStatus)
		if latestRunID != nil && latestRunCreatedAt != nil && latestRunUpdatedAt != nil {
			item.LatestRun = &PriorExperimentRunSummary{
				ID:         *latestRunID,
				Status:     valueOrEmpty(latestRunStatus),
				GitSHA:     latestRunGitSHA,
				Iteration:  latestRunIteration,
				CreatedAt:  *latestRunCreatedAt,
				UpdatedAt:  *latestRunUpdatedAt,
				FinishedAt: latestRunFinishedAt,
			}
		}
		if latestReportID != nil && latestReportCreatedAt != nil && latestReportUpdatedAt != nil {
			item.LatestReport = &PriorExperimentReportSummary{
				ID:         *latestReportID,
				Title:      latestReportTitle,
				Summary:    latestReportSummary,
				Status:     latestReportStatus,
				StorageURI: latestReportStorageURI,
				CreatedAt:  *latestReportCreatedAt,
				UpdatedAt:  *latestReportUpdatedAt,
			}
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate prior experiment summaries: %w", err)
	}

	return out, nil
}

func (s *Store) GetLatestCriticReviewForSession(ctx context.Context, sessionID string) (SessionCriticReview, bool, error) {
	if s.db == nil {
		return SessionCriticReview{}, false, fmt.Errorf("database not configured")
	}

	var item SessionCriticReview
	err := s.db.QueryRow(ctx, `
		SELECT
			ei.iteration_number,
			cr.id::text,
			cr.iteration_id::text,
			CASE WHEN cr.workflow_run_id IS NULL THEN NULL ELSE cr.workflow_run_id::text END,
			cr.reviewed_git_sha,
			cr.review_stage,
			cr.verdict,
			cr.feedback_json,
			cr.confidence,
			cr.flagged_issues,
			CASE WHEN cr.llm_run_id IS NULL THEN NULL ELSE cr.llm_run_id::text END,
			cr.created_at
		FROM critic_reviews cr
		JOIN engineer_iterations ei ON ei.id = cr.iteration_id
		WHERE ei.session_id = $1::uuid
		ORDER BY cr.created_at DESC
		LIMIT 1
	`, sessionID).Scan(
		&item.IterationNumber,
		&item.Review.ID,
		&item.Review.IterationID,
		&item.Review.WorkflowRunID,
		&item.Review.ReviewedGitSHA,
		&item.Review.ReviewStage,
		&item.Review.Verdict,
		&item.Review.FeedbackJSON,
		&item.Review.Confidence,
		&item.Review.FlaggedIssuesJSON,
		&item.Review.LLMRunID,
		&item.Review.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SessionCriticReview{}, false, nil
		}
		return SessionCriticReview{}, false, fmt.Errorf("get latest critic review for session: %w", err)
	}

	return item, true, nil
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
