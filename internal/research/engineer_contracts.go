package research

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type EngineerSession struct {
	ID                string          `json:"id"`
	ExperimentID      string          `json:"experiment_id"`
	OpencodeVersion   string          `json:"opencode_version"`
	OpencodeSessionID *string         `json:"opencode_session_id,omitempty"`
	Status            string          `json:"status"`
	TerminalReason    string          `json:"terminal_reason,omitempty"`
	IterationCount    int             `json:"iteration_count"`
	TotalTokensIn     int64           `json:"total_tokens_in"`
	TotalTokensOut    int64           `json:"total_tokens_out"`
	TotalCostCents    int64           `json:"total_cost_cents"`
	DiskBytesPeak     int64           `json:"disk_bytes_peak"`
	MetadataJSON      json.RawMessage `json:"metadata"`
	StartedAt         time.Time       `json:"started_at"`
	EndedAt           *time.Time      `json:"ended_at,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type EngineerSessionOperatorSummary struct {
	EngineerSession
	ExperimentName        string  `json:"experiment_name"`
	ExperimentStatus      string  `json:"experiment_status"`
	WorkspacePath         *string `json:"workspace_path,omitempty"`
	WorkspaceGitRoot      *string `json:"workspace_git_root,omitempty"`
	LatestIterationID     *string `json:"latest_iteration_id,omitempty"`
	LatestIterationNumber *int    `json:"latest_iteration_number,omitempty"`
	LatestIterationStatus *string `json:"latest_iteration_status,omitempty"`
	LatestCriticVerdict   *string `json:"latest_critic_verdict,omitempty"`
}

type ListEngineerSessionSummariesParams struct {
	Status string
	Limit  int
}

type CreateEngineerSessionParams struct {
	ExperimentID    string
	OpencodeVersion string
	Status          string
	MetadataJSON    json.RawMessage
}

type AddEngineerSessionUsageParams struct {
	ID        string
	TokensIn  int64
	TokensOut int64
	CostCents int64
}

type TerminateEngineerSessionParams struct {
	ID             string
	Status         string
	TerminalReason string
	EndedAt        *time.Time
}

type EngineerIteration struct {
	ID              string          `json:"id"`
	SessionID       string          `json:"session_id"`
	WorkflowRunID   *string         `json:"workflow_run_id,omitempty"`
	IterationNumber int             `json:"iteration_number"`
	Status          string          `json:"status"`
	Mode            string          `json:"mode"`
	ReadyGitSHA     *string         `json:"ready_git_sha,omitempty"`
	ReadyGitTag     *string         `json:"ready_git_tag,omitempty"`
	Scratchpad      string          `json:"scratchpad"`
	CriticVerdict   string          `json:"critic_verdict,omitempty"`
	TokensIn        int64           `json:"tokens_in"`
	TokensOut       int64           `json:"tokens_out"`
	CostCents       int64           `json:"cost_cents"`
	TurnCount       int             `json:"turn_count"`
	ToolCallCount   int             `json:"tool_call_count"`
	MetadataJSON    json.RawMessage `json:"metadata"`
	StartedAt       time.Time       `json:"started_at"`
	ReadyAt         *time.Time      `json:"ready_at,omitempty"`
	EndedAt         *time.Time      `json:"ended_at,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type CreateEngineerIterationParams struct {
	SessionID       string
	WorkflowRunID   *string
	IterationNumber int
	Status          string
	Mode            string
	Scratchpad      string
	CriticVerdict   string
	MetadataJSON    json.RawMessage
}

type MarkEngineerIterationReadyParams struct {
	ID          string
	ReadyGitSHA string
	ReadyGitTag string
	Scratchpad  string
	ReadyAt     *time.Time
}

type CriticReview struct {
	ID                string          `json:"id"`
	IterationID       string          `json:"iteration_id"`
	WorkflowRunID     *string         `json:"workflow_run_id,omitempty"`
	ReviewedGitSHA    string          `json:"reviewed_git_sha"`
	ReviewStage       string          `json:"review_stage"`
	Verdict           string          `json:"verdict"`
	FeedbackJSON      json.RawMessage `json:"feedback"`
	Confidence        float64         `json:"confidence"`
	FlaggedIssuesJSON json.RawMessage `json:"flagged_issues"`
	LLMRunID          *string         `json:"llm_run_id,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
}

type CreateCriticReviewParams struct {
	IterationID       string
	WorkflowRunID     *string
	ReviewedGitSHA    string
	ReviewStage       string
	Verdict           string
	FeedbackJSON      json.RawMessage
	Confidence        float64
	FlaggedIssuesJSON json.RawMessage
	LLMRunID          *string
}

func defaultEngineerSessionStatus(value string) string {
	trimmed := strings.TrimSpace(value)
	switch trimmed {
	case "":
		return "running"
	case "completed", "blocked", "budget_exceeded", "timeout", "killed":
		return trimmed
	default:
		return trimmed
	}
}

func normalizeEngineerSessionListLimit(limit int) int {
	if limit <= 0 {
		return 50
	}
	if limit > 100 {
		return 100
	}
	return limit
}

func defaultEngineerIterationStatus(value string) string {
	trimmed := strings.TrimSpace(value)
	switch trimmed {
	case "":
		return "authoring"
	case "ready_for_review", "reviewed", "resumed", "terminal":
		return trimmed
	default:
		return trimmed
	}
}

func defaultEngineerIterationMode(value string) string {
	trimmed := strings.TrimSpace(value)
	switch trimmed {
	case "":
		return "plan"
	case "build":
		return "build"
	default:
		return trimmed
	}
}

func defaultCriticReviewStage(value string) string {
	trimmed := strings.TrimSpace(value)
	switch trimmed {
	case "":
		return "pre_launch"
	case "post_run":
		return "post_run"
	default:
		return trimmed
	}
}

func (s *Store) CreateEngineerSession(ctx context.Context, params CreateEngineerSessionParams) (EngineerSession, error) {
	if s.db == nil {
		return EngineerSession{}, fmt.Errorf("database not configured")
	}

	var session EngineerSession
	err := s.db.QueryRow(ctx, `
		INSERT INTO engineer_sessions (
			experiment_id,
			opencode_version,
			status,
			metadata
		) VALUES (
			$1::uuid, $2, $3, $4
		)
		RETURNING
			id::text,
			experiment_id::text,
			opencode_version,
			opencode_session_id,
			status,
			terminal_reason,
			iteration_count,
			total_tokens_in,
			total_tokens_out,
			total_cost_cents,
			disk_bytes_peak,
			metadata,
			started_at,
			ended_at,
			created_at,
			updated_at
	`, params.ExperimentID, strings.TrimSpace(params.OpencodeVersion), defaultEngineerSessionStatus(params.Status), coalesceJSON(params.MetadataJSON, json.RawMessage(`{}`))).Scan(
		&session.ID,
		&session.ExperimentID,
		&session.OpencodeVersion,
		&session.OpencodeSessionID,
		&session.Status,
		&session.TerminalReason,
		&session.IterationCount,
		&session.TotalTokensIn,
		&session.TotalTokensOut,
		&session.TotalCostCents,
		&session.DiskBytesPeak,
		&session.MetadataJSON,
		&session.StartedAt,
		&session.EndedAt,
		&session.CreatedAt,
		&session.UpdatedAt,
	)
	if err != nil {
		return EngineerSession{}, fmt.Errorf("create engineer session: %w", err)
	}

	return session, nil
}

func (s *Store) GetEngineerSession(ctx context.Context, sessionID string) (EngineerSession, bool, error) {
	if s.db == nil {
		return EngineerSession{}, false, fmt.Errorf("database not configured")
	}

	var session EngineerSession
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			experiment_id::text,
			opencode_version,
			opencode_session_id,
			status,
			terminal_reason,
			iteration_count,
			total_tokens_in,
			total_tokens_out,
			total_cost_cents,
			disk_bytes_peak,
			metadata,
			started_at,
			ended_at,
			created_at,
			updated_at
		FROM engineer_sessions
		WHERE id = $1::uuid
	`, sessionID).Scan(
		&session.ID,
		&session.ExperimentID,
		&session.OpencodeVersion,
		&session.OpencodeSessionID,
		&session.Status,
		&session.TerminalReason,
		&session.IterationCount,
		&session.TotalTokensIn,
		&session.TotalTokensOut,
		&session.TotalCostCents,
		&session.DiskBytesPeak,
		&session.MetadataJSON,
		&session.StartedAt,
		&session.EndedAt,
		&session.CreatedAt,
		&session.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return EngineerSession{}, false, nil
		}
		return EngineerSession{}, false, fmt.Errorf("get engineer session: %w", err)
	}

	return session, true, nil
}

func (s *Store) GetEngineerSessionByExperiment(ctx context.Context, experimentID string) (EngineerSession, bool, error) {
	if s.db == nil {
		return EngineerSession{}, false, fmt.Errorf("database not configured")
	}

	var session EngineerSession
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			experiment_id::text,
			opencode_version,
			opencode_session_id,
			status,
			terminal_reason,
			iteration_count,
			total_tokens_in,
			total_tokens_out,
			total_cost_cents,
			disk_bytes_peak,
			metadata,
			started_at,
			ended_at,
			created_at,
			updated_at
		FROM engineer_sessions
		WHERE experiment_id = $1::uuid
	`, experimentID).Scan(
		&session.ID,
		&session.ExperimentID,
		&session.OpencodeVersion,
		&session.OpencodeSessionID,
		&session.Status,
		&session.TerminalReason,
		&session.IterationCount,
		&session.TotalTokensIn,
		&session.TotalTokensOut,
		&session.TotalCostCents,
		&session.DiskBytesPeak,
		&session.MetadataJSON,
		&session.StartedAt,
		&session.EndedAt,
		&session.CreatedAt,
		&session.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return EngineerSession{}, false, nil
		}
		return EngineerSession{}, false, fmt.Errorf("get engineer session by experiment: %w", err)
	}

	return session, true, nil
}

func (s *Store) ListEngineerSessions(ctx context.Context, limit int) ([]EngineerSession, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 50
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			experiment_id::text,
			opencode_version,
			opencode_session_id,
			status,
			terminal_reason,
			iteration_count,
			total_tokens_in,
			total_tokens_out,
			total_cost_cents,
			disk_bytes_peak,
			metadata,
			started_at,
			ended_at,
			created_at,
			updated_at
		FROM engineer_sessions
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list engineer sessions: %w", err)
	}
	defer rows.Close()

	out := make([]EngineerSession, 0)
	for rows.Next() {
		var session EngineerSession
		if err := rows.Scan(
			&session.ID,
			&session.ExperimentID,
			&session.OpencodeVersion,
			&session.OpencodeSessionID,
			&session.Status,
			&session.TerminalReason,
			&session.IterationCount,
			&session.TotalTokensIn,
			&session.TotalTokensOut,
			&session.TotalCostCents,
			&session.DiskBytesPeak,
			&session.MetadataJSON,
			&session.StartedAt,
			&session.EndedAt,
			&session.CreatedAt,
			&session.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan engineer session: %w", err)
		}
		out = append(out, session)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate engineer sessions: %w", err)
	}

	return out, nil
}

type engineerSessionSummaryScanner interface {
	Scan(dest ...any) error
}

const engineerSessionSummarySelectSQL = `
	SELECT
		es.id::text,
		es.experiment_id::text,
		es.opencode_version,
		es.opencode_session_id,
		es.status,
		es.terminal_reason,
		es.iteration_count,
		es.total_tokens_in,
		es.total_tokens_out,
		es.total_cost_cents,
		es.disk_bytes_peak,
		es.metadata,
		es.started_at,
		es.ended_at,
		es.created_at,
		es.updated_at,
		e.name,
		e.status,
		e.workspace_path,
		e.workspace_git_root,
		latest.id::text,
		latest.iteration_number,
		latest.status,
		NULLIF(latest.critic_verdict, '')
	FROM engineer_sessions es
	JOIN experiments e ON e.id = es.experiment_id
	LEFT JOIN LATERAL (
		SELECT
			id,
			iteration_number,
			status,
			critic_verdict
		FROM engineer_iterations
		WHERE session_id = es.id
		ORDER BY iteration_number DESC, created_at DESC
		LIMIT 1
	) latest ON TRUE
`

func scanEngineerSessionOperatorSummary(row engineerSessionSummaryScanner) (EngineerSessionOperatorSummary, error) {
	var summary EngineerSessionOperatorSummary
	var latestIterationID sql.NullString
	var latestIterationNumber sql.NullInt64
	var latestIterationStatus sql.NullString
	var latestCriticVerdict sql.NullString

	if err := row.Scan(
		&summary.ID,
		&summary.ExperimentID,
		&summary.OpencodeVersion,
		&summary.OpencodeSessionID,
		&summary.Status,
		&summary.TerminalReason,
		&summary.IterationCount,
		&summary.TotalTokensIn,
		&summary.TotalTokensOut,
		&summary.TotalCostCents,
		&summary.DiskBytesPeak,
		&summary.MetadataJSON,
		&summary.StartedAt,
		&summary.EndedAt,
		&summary.CreatedAt,
		&summary.UpdatedAt,
		&summary.ExperimentName,
		&summary.ExperimentStatus,
		&summary.WorkspacePath,
		&summary.WorkspaceGitRoot,
		&latestIterationID,
		&latestIterationNumber,
		&latestIterationStatus,
		&latestCriticVerdict,
	); err != nil {
		return EngineerSessionOperatorSummary{}, err
	}

	if latestIterationID.Valid {
		value := latestIterationID.String
		summary.LatestIterationID = &value
	}
	if latestIterationNumber.Valid {
		value := int(latestIterationNumber.Int64)
		summary.LatestIterationNumber = &value
	}
	if latestIterationStatus.Valid {
		value := latestIterationStatus.String
		summary.LatestIterationStatus = &value
	}
	if latestCriticVerdict.Valid {
		value := latestCriticVerdict.String
		summary.LatestCriticVerdict = &value
	}

	return summary, nil
}

func (s *Store) ListEngineerSessionSummaries(ctx context.Context, params ListEngineerSessionSummariesParams) ([]EngineerSessionOperatorSummary, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	status := strings.TrimSpace(params.Status)
	rows, err := s.db.Query(ctx, engineerSessionSummarySelectSQL+`
		WHERE ($1 = '' OR es.status = $1)
		ORDER BY es.created_at DESC
		LIMIT $2
	`, status, normalizeEngineerSessionListLimit(params.Limit))
	if err != nil {
		return nil, fmt.Errorf("list engineer session summaries: %w", err)
	}
	defer rows.Close()

	out := make([]EngineerSessionOperatorSummary, 0)
	for rows.Next() {
		summary, err := scanEngineerSessionOperatorSummary(rows)
		if err != nil {
			return nil, fmt.Errorf("scan engineer session summary: %w", err)
		}
		out = append(out, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate engineer session summaries: %w", err)
	}

	return out, nil
}

func (s *Store) GetEngineerSessionSummary(ctx context.Context, sessionID string) (EngineerSessionOperatorSummary, bool, error) {
	if s.db == nil {
		return EngineerSessionOperatorSummary{}, false, fmt.Errorf("database not configured")
	}

	summary, err := scanEngineerSessionOperatorSummary(s.db.QueryRow(ctx, engineerSessionSummarySelectSQL+`
		WHERE es.id = $1::uuid
	`, sessionID))
	if err != nil {
		if err == pgx.ErrNoRows {
			return EngineerSessionOperatorSummary{}, false, nil
		}
		return EngineerSessionOperatorSummary{}, false, fmt.Errorf("get engineer session summary: %w", err)
	}

	return summary, true, nil
}

func (s *Store) SetEngineerSessionOpenCodeSessionID(ctx context.Context, sessionID, opencodeSessionID string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE engineer_sessions
		SET opencode_session_id = $2,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, sessionID, nullableString(strings.TrimSpace(opencodeSessionID)))
	if err != nil {
		return fmt.Errorf("set engineer session opencode session id: %w", err)
	}

	return nil
}

func (s *Store) SetEngineerSessionMCPTokenHash(ctx context.Context, sessionID, tokenSHA256 string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	tag, err := s.db.Exec(ctx, `
		UPDATE engineer_sessions
		SET mcp_token_sha256 = $2,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, sessionID, strings.TrimSpace(tokenSHA256))
	if err != nil {
		return fmt.Errorf("set engineer session mcp token hash: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("engineer session %s not found", sessionID)
	}

	return nil
}

func (s *Store) IncrementEngineerSessionIterationCount(ctx context.Context, sessionID string) (int, error) {
	if s.db == nil {
		return 0, fmt.Errorf("database not configured")
	}

	var count int
	err := s.db.QueryRow(ctx, `
		UPDATE engineer_sessions
		SET iteration_count = iteration_count + 1,
			updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING iteration_count
	`, sessionID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("increment engineer session iteration count: %w", err)
	}

	return count, nil
}

func (s *Store) AddEngineerSessionUsage(ctx context.Context, params AddEngineerSessionUsageParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE engineer_sessions
		SET total_tokens_in = total_tokens_in + $2,
			total_tokens_out = total_tokens_out + $3,
			total_cost_cents = total_cost_cents + $4,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, params.ID, params.TokensIn, params.TokensOut, params.CostCents)
	if err != nil {
		return fmt.Errorf("add engineer session usage: %w", err)
	}

	return nil
}

func (s *Store) UpdateEngineerSessionDiskPeak(ctx context.Context, sessionID string, diskBytesPeak int64) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE engineer_sessions
		SET disk_bytes_peak = GREATEST(disk_bytes_peak, $2),
			updated_at = NOW()
		WHERE id = $1::uuid
	`, sessionID, diskBytesPeak)
	if err != nil {
		return fmt.Errorf("update engineer session disk peak: %w", err)
	}

	return nil
}

func (s *Store) TerminateEngineerSession(ctx context.Context, params TerminateEngineerSessionParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	endedAt := params.EndedAt
	if endedAt == nil {
		now := time.Now().UTC()
		endedAt = &now
	}

	_, err := s.db.Exec(ctx, `
		UPDATE engineer_sessions
		SET status = $2,
			terminal_reason = $3,
			ended_at = $4,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, params.ID, defaultEngineerSessionStatus(params.Status), strings.TrimSpace(params.TerminalReason), endedAt)
	if err != nil {
		return fmt.Errorf("terminate engineer session: %w", err)
	}

	return nil
}

func (s *Store) CreateEngineerIteration(ctx context.Context, params CreateEngineerIterationParams) (EngineerIteration, error) {
	if s.db == nil {
		return EngineerIteration{}, fmt.Errorf("database not configured")
	}

	var iteration EngineerIteration
	err := s.db.QueryRow(ctx, `
		INSERT INTO engineer_iterations (
			session_id,
			workflow_run_id,
			iteration_number,
			status,
			mode,
			scratchpad,
			critic_verdict,
			metadata
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8
		)
		RETURNING
			id::text,
			session_id::text,
			CASE WHEN workflow_run_id IS NULL THEN NULL ELSE workflow_run_id::text END,
			iteration_number,
			status,
			mode,
			ready_git_sha,
			ready_git_tag,
			scratchpad,
			critic_verdict,
			tokens_in,
			tokens_out,
			cost_cents,
			turn_count,
			tool_call_count,
			metadata,
			started_at,
			ready_at,
			ended_at,
			created_at,
			updated_at
	`, params.SessionID, nullableStringPtr(params.WorkflowRunID), params.IterationNumber, defaultEngineerIterationStatus(params.Status), defaultEngineerIterationMode(params.Mode), params.Scratchpad, strings.TrimSpace(params.CriticVerdict), coalesceJSON(params.MetadataJSON, json.RawMessage(`{}`))).Scan(
		&iteration.ID,
		&iteration.SessionID,
		&iteration.WorkflowRunID,
		&iteration.IterationNumber,
		&iteration.Status,
		&iteration.Mode,
		&iteration.ReadyGitSHA,
		&iteration.ReadyGitTag,
		&iteration.Scratchpad,
		&iteration.CriticVerdict,
		&iteration.TokensIn,
		&iteration.TokensOut,
		&iteration.CostCents,
		&iteration.TurnCount,
		&iteration.ToolCallCount,
		&iteration.MetadataJSON,
		&iteration.StartedAt,
		&iteration.ReadyAt,
		&iteration.EndedAt,
		&iteration.CreatedAt,
		&iteration.UpdatedAt,
	)
	if err != nil {
		return EngineerIteration{}, fmt.Errorf("create engineer iteration: %w", err)
	}

	return iteration, nil
}

func (s *Store) ListEngineerIterationsBySession(ctx context.Context, sessionID string) ([]EngineerIteration, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			session_id::text,
			CASE WHEN workflow_run_id IS NULL THEN NULL ELSE workflow_run_id::text END,
			iteration_number,
			status,
			mode,
			ready_git_sha,
			ready_git_tag,
			scratchpad,
			critic_verdict,
			tokens_in,
			tokens_out,
			cost_cents,
			turn_count,
			tool_call_count,
			metadata,
			started_at,
			ready_at,
			ended_at,
			created_at,
			updated_at
		FROM engineer_iterations
		WHERE session_id = $1::uuid
		ORDER BY iteration_number ASC, created_at ASC
	`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list engineer iterations: %w", err)
	}
	defer rows.Close()

	out := make([]EngineerIteration, 0)
	for rows.Next() {
		var iteration EngineerIteration
		if err := rows.Scan(
			&iteration.ID,
			&iteration.SessionID,
			&iteration.WorkflowRunID,
			&iteration.IterationNumber,
			&iteration.Status,
			&iteration.Mode,
			&iteration.ReadyGitSHA,
			&iteration.ReadyGitTag,
			&iteration.Scratchpad,
			&iteration.CriticVerdict,
			&iteration.TokensIn,
			&iteration.TokensOut,
			&iteration.CostCents,
			&iteration.TurnCount,
			&iteration.ToolCallCount,
			&iteration.MetadataJSON,
			&iteration.StartedAt,
			&iteration.ReadyAt,
			&iteration.EndedAt,
			&iteration.CreatedAt,
			&iteration.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan engineer iteration: %w", err)
		}
		out = append(out, iteration)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate engineer iterations: %w", err)
	}

	return out, nil
}

func (s *Store) MarkEngineerIterationReady(ctx context.Context, params MarkEngineerIterationReadyParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	readyAt := params.ReadyAt
	if readyAt == nil {
		now := time.Now().UTC()
		readyAt = &now
	}

	_, err := s.db.Exec(ctx, `
		UPDATE engineer_iterations
		SET status = 'ready_for_review',
			ready_git_sha = $2,
			ready_git_tag = $3,
			scratchpad = CASE
				WHEN $4 <> '' THEN $4
				ELSE scratchpad
			END,
			ready_at = $5,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, params.ID, nullableString(strings.TrimSpace(params.ReadyGitSHA)), nullableString(strings.TrimSpace(params.ReadyGitTag)), strings.TrimSpace(params.Scratchpad), readyAt)
	if err != nil {
		return fmt.Errorf("mark engineer iteration ready: %w", err)
	}

	return nil
}

func (s *Store) TerminateEngineerIteration(ctx context.Context, iterationID string, endedAt *time.Time) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	if endedAt == nil {
		now := time.Now().UTC()
		endedAt = &now
	}

	_, err := s.db.Exec(ctx, `
		UPDATE engineer_iterations
		SET status = 'terminal',
			ended_at = $2,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, iterationID, endedAt)
	if err != nil {
		return fmt.Errorf("terminate engineer iteration: %w", err)
	}

	return nil
}

func (s *Store) SetEngineerIterationCriticVerdict(ctx context.Context, iterationID, verdict string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE engineer_iterations
		SET critic_verdict = $2,
			status = CASE
				WHEN status = 'ready_for_review' THEN 'reviewed'
				ELSE status
			END,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, iterationID, strings.TrimSpace(verdict))
	if err != nil {
		return fmt.Errorf("set engineer iteration critic verdict: %w", err)
	}

	return nil
}

func (s *Store) CreateCriticReview(ctx context.Context, params CreateCriticReviewParams) (CriticReview, error) {
	if s.db == nil {
		return CriticReview{}, fmt.Errorf("database not configured")
	}

	var review CriticReview
	err := s.db.QueryRow(ctx, `
		INSERT INTO critic_reviews (
			iteration_id,
			workflow_run_id,
			reviewed_git_sha,
			review_stage,
			verdict,
			feedback_json,
			confidence,
			flagged_issues,
			llm_run_id
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9::uuid
		)
		RETURNING
			id::text,
			iteration_id::text,
			CASE WHEN workflow_run_id IS NULL THEN NULL ELSE workflow_run_id::text END,
			reviewed_git_sha,
			review_stage,
			verdict,
			feedback_json,
			confidence,
			flagged_issues,
			CASE WHEN llm_run_id IS NULL THEN NULL ELSE llm_run_id::text END,
			created_at
	`, params.IterationID, nullableStringPtr(params.WorkflowRunID), strings.TrimSpace(params.ReviewedGitSHA), defaultCriticReviewStage(params.ReviewStage), strings.TrimSpace(params.Verdict), coalesceJSON(params.FeedbackJSON, json.RawMessage(`{}`)), params.Confidence, coalesceJSON(params.FlaggedIssuesJSON, json.RawMessage(`[]`)), nullableStringPtr(params.LLMRunID)).Scan(
		&review.ID,
		&review.IterationID,
		&review.WorkflowRunID,
		&review.ReviewedGitSHA,
		&review.ReviewStage,
		&review.Verdict,
		&review.FeedbackJSON,
		&review.Confidence,
		&review.FlaggedIssuesJSON,
		&review.LLMRunID,
		&review.CreatedAt,
	)
	if err != nil {
		return CriticReview{}, fmt.Errorf("create critic review: %w", err)
	}

	return review, nil
}

func (s *Store) ListCriticReviewsByIteration(ctx context.Context, iterationID string) ([]CriticReview, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			iteration_id::text,
			CASE WHEN workflow_run_id IS NULL THEN NULL ELSE workflow_run_id::text END,
			reviewed_git_sha,
			review_stage,
			verdict,
			feedback_json,
			confidence,
			flagged_issues,
			CASE WHEN llm_run_id IS NULL THEN NULL ELSE llm_run_id::text END,
			created_at
		FROM critic_reviews
		WHERE iteration_id = $1::uuid
		ORDER BY created_at ASC
	`, iterationID)
	if err != nil {
		return nil, fmt.Errorf("list critic reviews: %w", err)
	}
	defer rows.Close()

	out := make([]CriticReview, 0)
	for rows.Next() {
		var review CriticReview
		if err := rows.Scan(
			&review.ID,
			&review.IterationID,
			&review.WorkflowRunID,
			&review.ReviewedGitSHA,
			&review.ReviewStage,
			&review.Verdict,
			&review.FeedbackJSON,
			&review.Confidence,
			&review.FlaggedIssuesJSON,
			&review.LLMRunID,
			&review.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan critic review: %w", err)
		}
		out = append(out, review)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate critic reviews: %w", err)
	}

	return out, nil
}
