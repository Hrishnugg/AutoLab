package research

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

type StrategicCouncilSession struct {
	ID                     string          `json:"id"`
	SessionKind            string          `json:"session_kind"`
	ScopeKind              string          `json:"scope_kind"`
	ScopeRef               *string         `json:"scope_ref,omitempty"`
	TriggerKind            string          `json:"trigger_kind"`
	Status                 string          `json:"status"`
	CurrentRound           int             `json:"current_round"`
	Summary                string          `json:"summary"`
	EvidenceJSON           json.RawMessage `json:"evidence"`
	FinalRecommendation    string          `json:"final_recommendation"`
	ResolvedBy             string          `json:"resolved_by"`
	AutoAppliedActionsJSON json.RawMessage `json:"auto_applied_actions"`
	HumanGateActionsJSON   json.RawMessage `json:"human_gate_actions"`
	CreatedAt              time.Time       `json:"created_at"`
	UpdatedAt              time.Time       `json:"updated_at"`
	FinishedAt             *time.Time      `json:"finished_at,omitempty"`
}

type StrategicCouncilVote struct {
	ID                    string          `json:"id"`
	SessionID             string          `json:"session_id"`
	Round                 int             `json:"round"`
	SeatRole              string          `json:"seat_role"`
	ModelProvider         string          `json:"model_provider"`
	ModelName             string          `json:"model_name"`
	PrimaryAxis           string          `json:"primary_axis"`
	AxisScoresJSON        json.RawMessage `json:"axis_scores"`
	Recommendation        string          `json:"recommendation"`
	Confidence            float64         `json:"confidence"`
	ReasoningJSON         json.RawMessage `json:"reasoning"`
	HardVeto              bool            `json:"hard_veto"`
	CrossAxisTensionsJSON json.RawMessage `json:"cross_axis_tensions"`
	ActionProposalJSON    json.RawMessage `json:"action_proposal"`
	LLMRunID              *string         `json:"llm_run_id,omitempty"`
	CreatedAt             time.Time       `json:"created_at"`
}

type ThreadAllocation struct {
	ThreadID                string    `json:"thread_id"`
	PortfolioTier           string    `json:"portfolio_tier"`
	QueuePriority           int       `json:"queue_priority"`
	DispatchPolicy          string    `json:"dispatch_policy"`
	TargetBudgetCents       int64     `json:"target_budget_cents"`
	MaxParallelExperiments  int       `json:"max_parallel_experiments"`
	DecisionSourceSessionID *string   `json:"decision_source_session_id,omitempty"`
	Rationale               string    `json:"rationale"`
	SourceKind              string    `json:"source_kind"`
	OverrideID              *string   `json:"override_id,omitempty"`
	OverrideCreatedBy       string    `json:"override_created_by,omitempty"`
	OverrideUpdatedBy       string    `json:"override_updated_by,omitempty"`
	CreatedAt               time.Time `json:"created_at"`
	UpdatedAt               time.Time `json:"updated_at"`
}

type ThreadAllocationRecord struct {
	ThreadAllocation
	ThreadSlug   string `json:"thread_slug"`
	ThreadTitle  string `json:"thread_title"`
	ThreadStatus string `json:"thread_status"`
}

type PortfolioPolicy struct {
	ID                 string          `json:"id"`
	Version            int             `json:"version"`
	Active             bool            `json:"active"`
	MoonshotTargetPct  int             `json:"moonshot_target_pct"`
	CoreTargetPct      int             `json:"core_target_pct"`
	MicroTargetPct     int             `json:"micro_target_pct"`
	MinActiveMoonshots int             `json:"min_active_moonshots"`
	TierDefaultsJSON   json.RawMessage `json:"tier_defaults"`
	Rationale          string          `json:"rationale"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

type StrategicThreadCandidate struct {
	ThreadID              string             `json:"thread_id"`
	Slug                  string             `json:"slug"`
	Title                 string             `json:"title"`
	Goal                  string             `json:"goal"`
	Status                string             `json:"status"`
	Domain                string             `json:"domain"`
	Priority              int                `json:"priority"`
	CurrentManifestID     *string            `json:"current_manifest_id,omitempty"`
	ManifestPayloadJSON   json.RawMessage    `json:"manifest_payload"`
	MetadataJSON          json.RawMessage    `json:"metadata"`
	ProposalCount         int                `json:"proposal_count"`
	ApprovedProposalCount int                `json:"approved_proposal_count"`
	ActiveExperimentCount int                `json:"active_experiment_count"`
	SucceededRunCount     int                `json:"succeeded_run_count"`
	FailedRunCount        int                `json:"failed_run_count"`
	LatestReportSummary   string             `json:"latest_report_summary"`
	LatestReportCreatedAt *time.Time         `json:"latest_report_created_at,omitempty"`
	Allocation            ThreadAllocation   `json:"allocation"`
	TasteRollup           *ThreadTasteRollup `json:"taste_rollup,omitempty"`
}

type CreateStrategicCouncilSessionParams struct {
	SessionKind            string
	ScopeKind              string
	ScopeRef               *string
	TriggerKind            string
	Status                 string
	Summary                string
	EvidenceJSON           json.RawMessage
	CurrentRound           int
	FinalRecommendation    string
	ResolvedBy             string
	AutoAppliedActionsJSON json.RawMessage
	HumanGateActionsJSON   json.RawMessage
}

type UpdateStrategicCouncilSessionParams struct {
	ID                     string
	Status                 string
	Summary                string
	EvidenceJSON           json.RawMessage
	CurrentRound           int
	FinalRecommendation    string
	ResolvedBy             string
	AutoAppliedActionsJSON json.RawMessage
	HumanGateActionsJSON   json.RawMessage
	Finished               bool
}

type UpsertStrategicCouncilVoteParams struct {
	SessionID             string
	Round                 int
	SeatRole              string
	ModelProvider         string
	ModelName             string
	PrimaryAxis           string
	AxisScoresJSON        json.RawMessage
	Recommendation        string
	Confidence            float64
	ReasoningJSON         json.RawMessage
	HardVeto              bool
	CrossAxisTensionsJSON json.RawMessage
	ActionProposalJSON    json.RawMessage
	LLMRunID              *string
}

type UpsertThreadAllocationParams struct {
	ThreadID                string
	PortfolioTier           string
	QueuePriority           int
	DispatchPolicy          string
	TargetBudgetCents       int64
	MaxParallelExperiments  int
	DecisionSourceSessionID *string
	Rationale               string
}

type UpsertPortfolioPolicyParams struct {
	MoonshotTargetPct  int
	CoreTargetPct      int
	MicroTargetPct     int
	MinActiveMoonshots int
	TierDefaultsJSON   json.RawMessage
	Rationale          string
}

type UpsertThreadAllocationOverrideParams struct {
	ThreadID               string
	PortfolioTier          string
	QueuePriority          int
	DispatchPolicy         string
	TargetBudgetCents      int64
	MaxParallelExperiments int
	Rationale              string
	CreatedBy              string
	UpdatedBy              string
}

type ListStrategicCouncilSessionsParams struct {
	Limit       int
	SessionKind string
	Status      string
	ScopeKind   string
	ScopeRef    string
}

type ListStrategicCouncilVotesParams struct {
	Limit     int
	SessionID string
	Round     int
}

type ListStrategicThreadCandidatesParams struct {
	Limit    int
	ThreadID string
}

type ResolveStrategicCouncilSessionParams struct {
	SessionID  string
	Decision   string
	Summary    string
	ResolvedBy string
}

func (s *Store) CreateStrategicCouncilSession(ctx context.Context, params CreateStrategicCouncilSessionParams) (StrategicCouncilSession, error) {
	if s.db == nil {
		return StrategicCouncilSession{}, fmt.Errorf("database not configured")
	}
	if strings.TrimSpace(params.Status) == "" {
		params.Status = "pending"
	}
	var session StrategicCouncilSession
	err := s.db.QueryRow(ctx, `
		INSERT INTO strategic_council_sessions (
			session_kind,
			scope_kind,
			scope_ref,
			trigger_kind,
			status,
			current_round,
			summary,
			evidence,
			final_recommendation,
			resolved_by,
			auto_applied_actions,
			human_gate_actions
		) VALUES (
			$1, $2, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12
		)
		RETURNING
			id::text,
			session_kind,
			scope_kind,
			CASE WHEN scope_ref IS NULL THEN NULL ELSE scope_ref::text END,
			trigger_kind,
			status,
			current_round,
			summary,
			evidence,
			final_recommendation,
			resolved_by,
			auto_applied_actions,
			human_gate_actions,
			created_at,
			updated_at,
			finished_at
	`, params.SessionKind, params.ScopeKind, nullableStringPtr(params.ScopeRef), params.TriggerKind, params.Status, params.CurrentRound, params.Summary, coalesceJSON(params.EvidenceJSON, json.RawMessage(`{}`)), params.FinalRecommendation, params.ResolvedBy, coalesceJSON(params.AutoAppliedActionsJSON, json.RawMessage(`{}`)), coalesceJSON(params.HumanGateActionsJSON, json.RawMessage(`{}`))).Scan(
		&session.ID,
		&session.SessionKind,
		&session.ScopeKind,
		&session.ScopeRef,
		&session.TriggerKind,
		&session.Status,
		&session.CurrentRound,
		&session.Summary,
		&session.EvidenceJSON,
		&session.FinalRecommendation,
		&session.ResolvedBy,
		&session.AutoAppliedActionsJSON,
		&session.HumanGateActionsJSON,
		&session.CreatedAt,
		&session.UpdatedAt,
		&session.FinishedAt,
	)
	if err != nil {
		return StrategicCouncilSession{}, fmt.Errorf("create strategic council session: %w", err)
	}
	s.publishLiveUpdate("strategic_session_created", []string{live.TopicCouncil, live.TopicAllocations, live.TopicControlPlane}, targetLiveRefs(session.ScopeKind, session.ScopeRef)...)
	return session, nil
}

func (s *Store) UpdateStrategicCouncilSession(ctx context.Context, params UpdateStrategicCouncilSessionParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE strategic_council_sessions
		SET status = $2,
			current_round = $3,
			summary = $4,
			evidence = $5,
			final_recommendation = $6,
			resolved_by = $7,
			auto_applied_actions = $8,
			human_gate_actions = $9,
			finished_at = CASE WHEN $10 THEN NOW() ELSE finished_at END,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, params.ID, params.Status, params.CurrentRound, params.Summary, coalesceJSON(params.EvidenceJSON, json.RawMessage(`{}`)), params.FinalRecommendation, params.ResolvedBy, coalesceJSON(params.AutoAppliedActionsJSON, json.RawMessage(`{}`)), coalesceJSON(params.HumanGateActionsJSON, json.RawMessage(`{}`)), params.Finished)
	if err != nil {
		return fmt.Errorf("update strategic council session: %w", err)
	}
	s.publishLiveUpdate("strategic_session_updated", []string{live.TopicCouncil, live.TopicAllocations, live.TopicControlPlane})
	return nil
}

func (s *Store) GetStrategicCouncilSession(ctx context.Context, id string) (StrategicCouncilSession, bool, error) {
	if s.db == nil {
		return StrategicCouncilSession{}, false, fmt.Errorf("database not configured")
	}
	var session StrategicCouncilSession
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			session_kind,
			scope_kind,
			CASE WHEN scope_ref IS NULL THEN NULL ELSE scope_ref::text END,
			trigger_kind,
			status,
			current_round,
			summary,
			evidence,
			final_recommendation,
			resolved_by,
			auto_applied_actions,
			human_gate_actions,
			created_at,
			updated_at,
			finished_at
		FROM strategic_council_sessions
		WHERE id = $1::uuid
	`, id).Scan(
		&session.ID,
		&session.SessionKind,
		&session.ScopeKind,
		&session.ScopeRef,
		&session.TriggerKind,
		&session.Status,
		&session.CurrentRound,
		&session.Summary,
		&session.EvidenceJSON,
		&session.FinalRecommendation,
		&session.ResolvedBy,
		&session.AutoAppliedActionsJSON,
		&session.HumanGateActionsJSON,
		&session.CreatedAt,
		&session.UpdatedAt,
		&session.FinishedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return StrategicCouncilSession{}, false, nil
		}
		return StrategicCouncilSession{}, false, fmt.Errorf("get strategic council session: %w", err)
	}
	return session, true, nil
}

func (s *Store) ListStrategicCouncilSessions(ctx context.Context, params ListStrategicCouncilSessionsParams) ([]StrategicCouncilSession, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			session_kind,
			scope_kind,
			CASE WHEN scope_ref IS NULL THEN NULL ELSE scope_ref::text END,
			trigger_kind,
			status,
			current_round,
			summary,
			evidence,
			final_recommendation,
			resolved_by,
			auto_applied_actions,
			human_gate_actions,
			created_at,
			updated_at,
			finished_at
		FROM strategic_council_sessions
		WHERE ($1 = '' OR session_kind = $1)
		  AND ($2 = '' OR status = $2)
		  AND ($3 = '' OR scope_kind = $3)
		  AND ($4 = '' OR scope_ref = $4::uuid)
		ORDER BY updated_at DESC, created_at DESC
		LIMIT $5
	`, params.SessionKind, params.Status, params.ScopeKind, params.ScopeRef, params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list strategic council sessions: %w", err)
	}
	defer rows.Close()

	out := make([]StrategicCouncilSession, 0)
	for rows.Next() {
		var item StrategicCouncilSession
		if err := rows.Scan(
			&item.ID,
			&item.SessionKind,
			&item.ScopeKind,
			&item.ScopeRef,
			&item.TriggerKind,
			&item.Status,
			&item.CurrentRound,
			&item.Summary,
			&item.EvidenceJSON,
			&item.FinalRecommendation,
			&item.ResolvedBy,
			&item.AutoAppliedActionsJSON,
			&item.HumanGateActionsJSON,
			&item.CreatedAt,
			&item.UpdatedAt,
			&item.FinishedAt,
		); err != nil {
			return nil, fmt.Errorf("scan strategic council session: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate strategic council sessions: %w", err)
	}
	return out, nil
}

func (s *Store) UpsertStrategicCouncilVote(ctx context.Context, params UpsertStrategicCouncilVoteParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO strategic_council_votes (
			session_id,
			round,
			seat_role,
			model_provider,
			model_name,
			primary_axis,
			axis_scores,
			recommendation,
			confidence,
			reasoning,
			hard_veto,
			cross_axis_tensions,
			action_proposal,
			llm_run_id
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14::uuid
		)
		ON CONFLICT (session_id, round, seat_role, model_provider, model_name)
		DO UPDATE SET
			primary_axis = EXCLUDED.primary_axis,
			axis_scores = EXCLUDED.axis_scores,
			recommendation = EXCLUDED.recommendation,
			confidence = EXCLUDED.confidence,
			reasoning = EXCLUDED.reasoning,
			hard_veto = EXCLUDED.hard_veto,
			cross_axis_tensions = EXCLUDED.cross_axis_tensions,
			action_proposal = EXCLUDED.action_proposal,
			llm_run_id = EXCLUDED.llm_run_id,
			updated_at = NOW()
	`, params.SessionID, params.Round, params.SeatRole, params.ModelProvider, params.ModelName, params.PrimaryAxis, coalesceJSON(params.AxisScoresJSON, json.RawMessage(`{}`)), params.Recommendation, params.Confidence, coalesceJSON(params.ReasoningJSON, json.RawMessage(`{}`)), params.HardVeto, coalesceJSON(params.CrossAxisTensionsJSON, json.RawMessage(`[]`)), coalesceJSON(params.ActionProposalJSON, json.RawMessage(`{}`)), nullableStringPtr(params.LLMRunID))
	if err != nil {
		return fmt.Errorf("upsert strategic council vote: %w", err)
	}
	s.publishLiveUpdate("strategic_vote_updated", []string{live.TopicCouncil, live.TopicControlPlane})
	return nil
}

func (s *Store) ListStrategicCouncilVotes(ctx context.Context, params ListStrategicCouncilVotesParams) ([]StrategicCouncilVote, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 100
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			session_id::text,
			round,
			seat_role,
			model_provider,
			model_name,
			primary_axis,
			axis_scores,
			recommendation,
			confidence,
			reasoning,
			hard_veto,
			cross_axis_tensions,
			action_proposal,
			CASE WHEN llm_run_id IS NULL THEN NULL ELSE llm_run_id::text END,
			created_at
		FROM strategic_council_votes
		WHERE ($1 = '' OR session_id = $1::uuid)
		  AND ($2 = 0 OR round = $2)
		ORDER BY created_at DESC
		LIMIT $3
	`, params.SessionID, params.Round, params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list strategic council votes: %w", err)
	}
	defer rows.Close()

	out := make([]StrategicCouncilVote, 0)
	for rows.Next() {
		var item StrategicCouncilVote
		if err := rows.Scan(
			&item.ID,
			&item.SessionID,
			&item.Round,
			&item.SeatRole,
			&item.ModelProvider,
			&item.ModelName,
			&item.PrimaryAxis,
			&item.AxisScoresJSON,
			&item.Recommendation,
			&item.Confidence,
			&item.ReasoningJSON,
			&item.HardVeto,
			&item.CrossAxisTensionsJSON,
			&item.ActionProposalJSON,
			&item.LLMRunID,
			&item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan strategic council vote: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate strategic council votes: %w", err)
	}
	return out, nil
}

func (s *Store) UpsertThreadAllocation(ctx context.Context, params UpsertThreadAllocationParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO thread_allocations (
			thread_id,
			portfolio_tier,
			queue_priority,
			dispatch_policy,
			target_budget_cents,
			max_parallel_experiments,
			decision_source_session_id,
			rationale
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7::uuid, $8
		)
		ON CONFLICT (thread_id)
		DO UPDATE SET
			portfolio_tier = EXCLUDED.portfolio_tier,
			queue_priority = EXCLUDED.queue_priority,
			dispatch_policy = EXCLUDED.dispatch_policy,
			target_budget_cents = EXCLUDED.target_budget_cents,
			max_parallel_experiments = EXCLUDED.max_parallel_experiments,
			decision_source_session_id = EXCLUDED.decision_source_session_id,
			rationale = EXCLUDED.rationale,
			updated_at = NOW()
	`, params.ThreadID, params.PortfolioTier, params.QueuePriority, params.DispatchPolicy, params.TargetBudgetCents, params.MaxParallelExperiments, nullableStringPtr(params.DecisionSourceSessionID), params.Rationale)
	if err != nil {
		return fmt.Errorf("upsert thread allocation: %w", err)
	}
	return nil
}

func (s *Store) GetThreadAllocation(ctx context.Context, threadID string) (ThreadAllocation, bool, error) {
	if s.db == nil {
		return ThreadAllocation{}, false, fmt.Errorf("database not configured")
	}
	var item ThreadAllocation
	err := s.db.QueryRow(ctx, `
		SELECT
			thread_id::text,
			portfolio_tier,
			queue_priority,
			dispatch_policy,
			target_budget_cents,
			max_parallel_experiments,
			CASE WHEN decision_source_session_id IS NULL THEN NULL ELSE decision_source_session_id::text END,
			rationale,
			created_at,
			updated_at,
			source_kind,
			CASE WHEN override_id IS NULL THEN NULL ELSE override_id::text END,
			COALESCE(override_created_by, ''),
			COALESCE(override_updated_by, '')
		FROM effective_thread_allocations
		WHERE thread_id = $1::uuid
	`, threadID).Scan(
		&item.ThreadID,
		&item.PortfolioTier,
		&item.QueuePriority,
		&item.DispatchPolicy,
		&item.TargetBudgetCents,
		&item.MaxParallelExperiments,
		&item.DecisionSourceSessionID,
		&item.Rationale,
		&item.CreatedAt,
		&item.UpdatedAt,
		&item.SourceKind,
		&item.OverrideID,
		&item.OverrideCreatedBy,
		&item.OverrideUpdatedBy,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return ThreadAllocation{}, false, nil
		}
		return ThreadAllocation{}, false, fmt.Errorf("get thread allocation: %w", err)
	}
	return item, true, nil
}

func (s *Store) ListThreadAllocations(ctx context.Context, limit int) ([]ThreadAllocationRecord, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			ta.thread_id::text,
			ta.portfolio_tier,
			ta.queue_priority,
			ta.dispatch_policy,
			ta.target_budget_cents,
			ta.max_parallel_experiments,
			CASE WHEN ta.decision_source_session_id IS NULL THEN NULL ELSE ta.decision_source_session_id::text END,
			ta.rationale,
			ta.created_at,
			ta.updated_at,
			ta.source_kind,
			CASE WHEN ta.override_id IS NULL THEN NULL ELSE ta.override_id::text END,
			COALESCE(ta.override_created_by, ''),
			COALESCE(ta.override_updated_by, ''),
			t.slug,
			t.title,
			t.status
		FROM effective_thread_allocations ta
		JOIN research_threads t ON t.id = ta.thread_id
		ORDER BY ta.queue_priority DESC, ta.updated_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list thread allocations: %w", err)
	}
	defer rows.Close()

	out := make([]ThreadAllocationRecord, 0)
	for rows.Next() {
		var item ThreadAllocationRecord
		if err := rows.Scan(
			&item.ThreadID,
			&item.PortfolioTier,
			&item.QueuePriority,
			&item.DispatchPolicy,
			&item.TargetBudgetCents,
			&item.MaxParallelExperiments,
			&item.DecisionSourceSessionID,
			&item.Rationale,
			&item.CreatedAt,
			&item.UpdatedAt,
			&item.SourceKind,
			&item.OverrideID,
			&item.OverrideCreatedBy,
			&item.OverrideUpdatedBy,
			&item.ThreadSlug,
			&item.ThreadTitle,
			&item.ThreadStatus,
		); err != nil {
			return nil, fmt.Errorf("scan thread allocation: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate thread allocations: %w", err)
	}
	return out, nil
}

func (s *Store) UpsertThreadAllocationOverride(ctx context.Context, params UpsertThreadAllocationOverrideParams) (ThreadAllocation, error) {
	if s.db == nil {
		return ThreadAllocation{}, fmt.Errorf("database not configured")
	}

	createdBy := strings.TrimSpace(params.CreatedBy)
	if createdBy == "" {
		createdBy = "human"
	}
	updatedBy := strings.TrimSpace(params.UpdatedBy)
	if updatedBy == "" {
		updatedBy = createdBy
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO thread_allocation_overrides (
			thread_id,
			portfolio_tier,
			queue_priority,
			dispatch_policy,
			target_budget_cents,
			max_parallel_experiments,
			rationale,
			created_by,
			updated_by
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9
		)
		ON CONFLICT (thread_id)
		DO UPDATE SET
			portfolio_tier = EXCLUDED.portfolio_tier,
			queue_priority = EXCLUDED.queue_priority,
			dispatch_policy = EXCLUDED.dispatch_policy,
			target_budget_cents = EXCLUDED.target_budget_cents,
			max_parallel_experiments = EXCLUDED.max_parallel_experiments,
			rationale = EXCLUDED.rationale,
			updated_by = EXCLUDED.updated_by,
			updated_at = NOW()
	`,
		params.ThreadID,
		params.PortfolioTier,
		params.QueuePriority,
		params.DispatchPolicy,
		params.TargetBudgetCents,
		params.MaxParallelExperiments,
		params.Rationale,
		createdBy,
		updatedBy,
	)
	if err != nil {
		return ThreadAllocation{}, fmt.Errorf("upsert thread allocation override: %w", err)
	}

	allocation, ok, err := s.GetThreadAllocation(ctx, params.ThreadID)
	if err != nil {
		return ThreadAllocation{}, err
	}
	if !ok {
		return ThreadAllocation{}, fmt.Errorf("thread allocation override not visible after upsert")
	}

	s.publishLiveUpdate("thread_allocation_override_updated", []string{live.TopicAllocations, live.TopicThreads, live.TopicCouncil, live.TopicControlPlane}, live.Ref{Kind: live.RefThread, ID: strings.TrimSpace(params.ThreadID)})
	return allocation, nil
}

func (s *Store) DeleteThreadAllocationOverride(ctx context.Context, threadID string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	if _, err := s.db.Exec(ctx, `
		DELETE FROM thread_allocation_overrides
		WHERE thread_id = $1::uuid
	`, threadID); err != nil {
		return fmt.Errorf("delete thread allocation override: %w", err)
	}

	s.publishLiveUpdate("thread_allocation_override_cleared", []string{live.TopicAllocations, live.TopicThreads, live.TopicCouncil, live.TopicControlPlane}, live.Ref{Kind: live.RefThread, ID: strings.TrimSpace(threadID)})
	return nil
}

func (s *Store) GetActivePortfolioPolicy(ctx context.Context) (PortfolioPolicy, bool, error) {
	if s.db == nil {
		return PortfolioPolicy{}, false, fmt.Errorf("database not configured")
	}
	var policy PortfolioPolicy
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			version,
			active,
			moonshot_target_pct,
			core_target_pct,
			micro_target_pct,
			min_active_moonshots,
			tier_defaults,
			rationale,
			created_at,
			updated_at
		FROM portfolio_policies
		WHERE active = TRUE
		ORDER BY created_at DESC
		LIMIT 1
	`).Scan(
		&policy.ID,
		&policy.Version,
		&policy.Active,
		&policy.MoonshotTargetPct,
		&policy.CoreTargetPct,
		&policy.MicroTargetPct,
		&policy.MinActiveMoonshots,
		&policy.TierDefaultsJSON,
		&policy.Rationale,
		&policy.CreatedAt,
		&policy.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return PortfolioPolicy{}, false, nil
		}
		return PortfolioPolicy{}, false, fmt.Errorf("get active portfolio policy: %w", err)
	}
	return policy, true, nil
}

func (s *Store) UpsertPortfolioPolicy(ctx context.Context, params UpsertPortfolioPolicyParams) (PortfolioPolicy, error) {
	if s.db == nil {
		return PortfolioPolicy{}, fmt.Errorf("database not configured")
	}
	var policy PortfolioPolicy
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE portfolio_policies SET active = FALSE WHERE active = TRUE`); err != nil {
			return fmt.Errorf("deactivate active portfolio policy: %w", err)
		}

		err := tx.QueryRow(ctx, `
			WITH next_version AS (
				SELECT COALESCE(MAX(version), 0) + 1 AS version
				FROM portfolio_policies
			)
			INSERT INTO portfolio_policies (
				version,
				active,
				moonshot_target_pct,
				core_target_pct,
				micro_target_pct,
				min_active_moonshots,
				tier_defaults,
				rationale
			)
			SELECT
				version,
				TRUE,
				$1,
				$2,
				$3,
				$4,
				$5,
				$6
			FROM next_version
			RETURNING
				id::text,
				version,
				active,
				moonshot_target_pct,
				core_target_pct,
				micro_target_pct,
				min_active_moonshots,
				tier_defaults,
				rationale,
				created_at,
				updated_at
		`, params.MoonshotTargetPct, params.CoreTargetPct, params.MicroTargetPct, params.MinActiveMoonshots, coalesceJSON(params.TierDefaultsJSON, json.RawMessage(`{}`)), params.Rationale).Scan(
			&policy.ID,
			&policy.Version,
			&policy.Active,
			&policy.MoonshotTargetPct,
			&policy.CoreTargetPct,
			&policy.MicroTargetPct,
			&policy.MinActiveMoonshots,
			&policy.TierDefaultsJSON,
			&policy.Rationale,
			&policy.CreatedAt,
			&policy.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert portfolio policy: %w", err)
		}
		return nil
	})
	if err != nil {
		return PortfolioPolicy{}, err
	}
	s.publishLiveUpdate("portfolio_policy_updated", []string{live.TopicAllocations, live.TopicCouncil, live.TopicControlPlane})
	return policy, nil
}

func (s *Store) ListStrategicThreadCandidates(ctx context.Context, params ListStrategicThreadCandidatesParams) ([]StrategicThreadCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 25
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			t.id::text,
			t.slug,
			t.title,
			COALESCE(t.goal, ''),
			t.status,
			COALESCE(t.domain, ''),
			t.priority,
			CASE WHEN t.current_manifest_id IS NULL THEN NULL ELSE t.current_manifest_id::text END,
			COALESCE(m.payload, '{}'::jsonb),
			COALESCE(t.metadata, '{}'::jsonb),
			COALESCE(stats.proposal_count, 0),
			COALESCE(stats.approved_proposal_count, 0),
			COALESCE(stats.active_experiment_count, 0),
			COALESCE(stats.succeeded_run_count, 0),
			COALESCE(stats.failed_run_count, 0),
			COALESCE(stats.latest_report_summary, ''),
			stats.latest_report_created_at,
			COALESCE(ta.portfolio_tier, 'core'),
			COALESCE(ta.queue_priority, t.priority),
			COALESCE(ta.dispatch_policy, 'eligible'),
			COALESCE(ta.target_budget_cents, 0),
			COALESCE(ta.max_parallel_experiments, 1),
			CASE WHEN ta.decision_source_session_id IS NULL THEN NULL ELSE ta.decision_source_session_id::text END,
			COALESCE(ta.rationale, ''),
			COALESCE(ta.source_kind, 'default'),
			CASE WHEN ta.override_id IS NULL THEN NULL ELSE ta.override_id::text END,
			COALESCE(ta.override_created_by, ''),
			COALESCE(ta.override_updated_by, ''),
			CASE WHEN ttr.thread_id IS NULL THEN NULL ELSE ttr.version_id::text END,
			CASE WHEN ttr.thread_id IS NULL THEN NULL ELSE tsv.name END,
			CASE WHEN ttr.comparison_run_id IS NULL THEN NULL ELSE ttr.comparison_run_id::text END,
			COALESCE(ttr.quality_score, 0),
			COALESCE(ttr.calibration_confidence, 0),
			COALESCE(ttr.outcome_momentum, 0),
			COALESCE(ttr.evidence_breadth, 0),
			COALESCE(ttr.allocation_hint, '{}'::jsonb),
			COALESCE(ttr.payload, '{}'::jsonb),
			ttr.created_at,
			ttr.updated_at
		FROM research_threads t
		LEFT JOIN manifests m ON m.id = t.current_manifest_id
		LEFT JOIN LATERAL (
			SELECT
				COUNT(*) AS proposal_count,
				COUNT(*) FILTER (WHERE p.status IN ('approved', 'scheduled')) AS approved_proposal_count,
				COUNT(DISTINCT e.id) FILTER (WHERE e.status IN ('queued', 'starting', 'running')) AS active_experiment_count,
				COUNT(DISTINCT er.id) FILTER (WHERE er.status = 'succeeded') AS succeeded_run_count,
				COUNT(DISTINCT er.id) FILTER (WHERE er.status IN ('failed', 'timed_out', 'cancelled')) AS failed_run_count,
				COALESCE((ARRAY_AGG(r.summary ORDER BY r.created_at DESC))[1], '') AS latest_report_summary,
				MAX(r.created_at) AS latest_report_created_at
			FROM proposals p
			LEFT JOIN experiments e ON e.proposal_id = p.id
			LEFT JOIN experiment_runs er ON er.experiment_id = e.id
			LEFT JOIN reports r ON r.thread_id = t.id AND r.status = 'published'
			WHERE p.thread_id = t.id
		) stats ON TRUE
		LEFT JOIN effective_thread_allocations ta ON ta.thread_id = t.id
		LEFT JOIN taste_thread_rollups ttr ON ttr.thread_id = t.id
		LEFT JOIN taste_score_versions tsv ON tsv.id = ttr.version_id
		WHERE t.status IN ('active', 'paused', 'stalled')
		  AND ($1 = '' OR t.id = $1::uuid)
		ORDER BY COALESCE(ta.queue_priority, t.priority) DESC, t.updated_at DESC
		LIMIT $2
	`, params.ThreadID, params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list strategic thread candidates: %w", err)
	}
	defer rows.Close()

	out := make([]StrategicThreadCandidate, 0)
	for rows.Next() {
		var item StrategicThreadCandidate
		var rollupVersionID *string
		var rollupVersionName *string
		var rollupComparisonRunID *string
		var rollupQualityScore float64
		var rollupCalibrationConfidence float64
		var rollupOutcomeMomentum float64
		var rollupEvidenceBreadth float64
		var rollupAllocationHint json.RawMessage
		var rollupPayload json.RawMessage
		var rollupCreatedAt *time.Time
		var rollupUpdatedAt *time.Time
		if err := rows.Scan(
			&item.ThreadID,
			&item.Slug,
			&item.Title,
			&item.Goal,
			&item.Status,
			&item.Domain,
			&item.Priority,
			&item.CurrentManifestID,
			&item.ManifestPayloadJSON,
			&item.MetadataJSON,
			&item.ProposalCount,
			&item.ApprovedProposalCount,
			&item.ActiveExperimentCount,
			&item.SucceededRunCount,
			&item.FailedRunCount,
			&item.LatestReportSummary,
			&item.LatestReportCreatedAt,
			&item.Allocation.PortfolioTier,
			&item.Allocation.QueuePriority,
			&item.Allocation.DispatchPolicy,
			&item.Allocation.TargetBudgetCents,
			&item.Allocation.MaxParallelExperiments,
			&item.Allocation.DecisionSourceSessionID,
			&item.Allocation.Rationale,
			&item.Allocation.SourceKind,
			&item.Allocation.OverrideID,
			&item.Allocation.OverrideCreatedBy,
			&item.Allocation.OverrideUpdatedBy,
			&rollupVersionID,
			&rollupVersionName,
			&rollupComparisonRunID,
			&rollupQualityScore,
			&rollupCalibrationConfidence,
			&rollupOutcomeMomentum,
			&rollupEvidenceBreadth,
			&rollupAllocationHint,
			&rollupPayload,
			&rollupCreatedAt,
			&rollupUpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan strategic thread candidate: %w", err)
		}
		item.Allocation.ThreadID = item.ThreadID
		if rollupVersionID != nil {
			rollupVersionNameValue := ""
			if rollupVersionName != nil {
				rollupVersionNameValue = strings.TrimSpace(*rollupVersionName)
			}
			rollup := &ThreadTasteRollup{
				ThreadID:              item.ThreadID,
				ThreadSlug:            item.Slug,
				ThreadTitle:           item.Title,
				ThreadStatus:          item.Status,
				VersionID:             *rollupVersionID,
				VersionName:           rollupVersionNameValue,
				ComparisonRunID:       rollupComparisonRunID,
				QualityScore:          rollupQualityScore,
				CalibrationConfidence: rollupCalibrationConfidence,
				OutcomeMomentum:       rollupOutcomeMomentum,
				EvidenceBreadth:       rollupEvidenceBreadth,
				AllocationHintJSON:    rollupAllocationHint,
				PayloadJSON:           rollupPayload,
			}
			if rollupCreatedAt != nil {
				rollup.CreatedAt = *rollupCreatedAt
			}
			if rollupUpdatedAt != nil {
				rollup.UpdatedAt = *rollupUpdatedAt
			}
			item.TasteRollup = rollup
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate strategic thread candidates: %w", err)
	}
	return out, nil
}

func (s *Store) ResolveStrategicCouncilSessionByHuman(ctx context.Context, params ResolveStrategicCouncilSessionParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	decision := strings.ToLower(strings.TrimSpace(params.Decision))
	if params.ResolvedBy == "" {
		params.ResolvedBy = "human"
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var scopeKind string
		var scopeRef *string
		var humanGateActions json.RawMessage
		err := tx.QueryRow(ctx, `
			SELECT
				scope_kind,
				CASE WHEN scope_ref IS NULL THEN NULL ELSE scope_ref::text END,
				human_gate_actions
			FROM strategic_council_sessions
			WHERE id = $1::uuid
		`, params.SessionID).Scan(&scopeKind, &scopeRef, &humanGateActions)
		if err != nil {
			return fmt.Errorf("lookup strategic session: %w", err)
		}

		if decision == "apply" && scopeKind == "thread" && scopeRef != nil {
			var actions map[string]any
			if err := json.Unmarshal(humanGateActions, &actions); err == nil {
				if lifecycle := strings.TrimSpace(stringValue(actions["lifecycle_action"])); lifecycle != "" {
					if _, err := tx.Exec(ctx, `
						UPDATE research_threads
						SET status = $2,
							updated_at = NOW()
						WHERE id = $1::uuid
					`, *scopeRef, lifecycle); err != nil {
						return fmt.Errorf("apply human strategic lifecycle action: %w", err)
					}
				}
			}
		}

		status := "dismissed"
		if decision == "apply" {
			status = "resolved"
		}
		if _, err := tx.Exec(ctx, `
			UPDATE strategic_council_sessions
			SET status = $2,
				summary = COALESCE(NULLIF($3, ''), summary),
				resolved_by = $4,
				finished_at = NOW(),
				updated_at = NOW()
			WHERE id = $1::uuid
		`, params.SessionID, status, params.Summary, params.ResolvedBy); err != nil {
			return fmt.Errorf("update strategic council session resolution: %w", err)
		}
		return nil
	})
}

func (s *Store) ResearchItemThreadAllocationHint(ctx context.Context, researchItemID string) (dispatchPolicy string, queuePriority int, found bool, err error) {
	if s.db == nil {
		return "", 0, false, fmt.Errorf("database not configured")
	}
	var hasHold int
	err = s.db.QueryRow(ctx, `
		SELECT
			COALESCE(MAX(CASE WHEN ta.dispatch_policy = 'hold' THEN 1 ELSE 0 END), 0) AS has_hold,
			COALESCE(MAX(ta.queue_priority), 0) AS queue_priority
		FROM proposals p
		JOIN effective_thread_allocations ta ON ta.thread_id = p.thread_id
		WHERE p.source_research_item_id = $1::uuid
	`, researchItemID).Scan(&hasHold, &queuePriority)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", 0, false, nil
		}
		return "", 0, false, fmt.Errorf("query research item allocation hint: %w", err)
	}
	if hasHold == 0 && queuePriority == 0 {
		return "", 0, false, nil
	}
	dispatchPolicy = "eligible"
	if hasHold > 0 {
		dispatchPolicy = "hold"
	}
	return dispatchPolicy, queuePriority, true, nil
}

func stringValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	default:
		return ""
	}
}
