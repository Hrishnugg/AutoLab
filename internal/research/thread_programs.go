package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type ThreadProgramPlan struct {
	ID                   string          `json:"id"`
	ThreadID             string          `json:"thread_id"`
	Revision             int             `json:"revision"`
	Summary              string          `json:"summary"`
	ObjectivesJSON       json.RawMessage `json:"objectives"`
	MilestonesJSON       json.RawMessage `json:"milestones"`
	ContinueCriteriaJSON json.RawMessage `json:"continue_criteria"`
	StopCriteriaJSON     json.RawMessage `json:"stop_criteria"`
	TriggerKind          string          `json:"trigger_kind"`
	Status               string          `json:"status"`
	LLMRunID             *string         `json:"llm_run_id,omitempty"`
	MetadataJSON         json.RawMessage `json:"metadata"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

type ThreadBacklogItem struct {
	ID                 string          `json:"id"`
	ThreadID           string          `json:"thread_id"`
	PlanID             string          `json:"plan_id"`
	ParentBacklogID    *string         `json:"parent_backlog_item_id,omitempty"`
	Kind               string          `json:"kind"`
	Title              string          `json:"title"`
	Objective          string          `json:"objective"`
	Rationale          string          `json:"rationale"`
	Priority           int             `json:"priority"`
	Status             string          `json:"status"`
	DependsOnJSON      json.RawMessage `json:"depends_on"`
	ProposalID         *string         `json:"proposal_id,omitempty"`
	ExperimentID       *string         `json:"experiment_id,omitempty"`
	SourceProposalID   *string         `json:"source_proposal_id,omitempty"`
	SourceExperimentID *string         `json:"source_experiment_id,omitempty"`
	SourceReportID     *string         `json:"source_report_id,omitempty"`
	MetadataJSON       json.RawMessage `json:"metadata"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

type ThreadProgramState struct {
	Plan  ThreadProgramPlan   `json:"plan"`
	Items []ThreadBacklogItem `json:"items"`
}

type CreateThreadProgramPlanParams struct {
	ThreadID             string
	Summary              string
	ObjectivesJSON       json.RawMessage
	MilestonesJSON       json.RawMessage
	ContinueCriteriaJSON json.RawMessage
	StopCriteriaJSON     json.RawMessage
	TriggerKind          string
	LLMRunID             *string
	MetadataJSON         json.RawMessage
	BacklogItems         []CreateThreadBacklogItemParams
}

type CreateThreadBacklogItemParams struct {
	ParentBacklogID    *string
	Kind               string
	Title              string
	Objective          string
	Rationale          string
	Priority           int
	Status             string
	DependsOnJSON      json.RawMessage
	ProposalID         *string
	ExperimentID       *string
	SourceProposalID   *string
	SourceExperimentID *string
	SourceReportID     *string
	MetadataJSON       json.RawMessage
}

type ListThreadBacklogItemsParams struct {
	ThreadID string
	Status   string
	Kind     string
	Limit    int
}

type UpdateThreadBacklogItemParams struct {
	ID           string
	Status       string
	ProposalID   *string
	ExperimentID *string
}

type ThreadPlanningProposal struct {
	ID                   string          `json:"id"`
	ThreadID             string          `json:"thread_id"`
	SourceResearchItemID *string         `json:"source_research_item_id,omitempty"`
	Title                string          `json:"title"`
	Summary              string          `json:"summary"`
	Hypothesis           string          `json:"hypothesis"`
	Status               string          `json:"status"`
	ParentProposalID     *string         `json:"parent_proposal_id,omitempty"`
	SupersedesProposalID *string         `json:"supersedes_proposal_id,omitempty"`
	BacklogItemID        *string         `json:"backlog_item_id,omitempty"`
	RevisionNumber       int             `json:"revision_number"`
	RevisionReason       string          `json:"revision_reason"`
	ExecutionPlanJSON    json.RawMessage `json:"execution_plan"`
	EvaluationPlanJSON   json.RawMessage `json:"evaluation_plan"`
	ComputeEstimateJSON  json.RawMessage `json:"compute_estimate"`
	RiskAssessmentJSON   json.RawMessage `json:"risk_assessment"`
	SuccessCriteriaJSON  json.RawMessage `json:"success_criteria_json"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

type ProposalLineageNode struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	Status         string    `json:"status"`
	RevisionNumber int       `json:"revision_number"`
	RevisionReason string    `json:"revision_reason"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	BacklogItemID  *string   `json:"backlog_item_id,omitempty"`
}

type ProposalDetail struct {
	Proposal          ThreadPlanningProposal `json:"proposal"`
	CurrentManifestID *string                `json:"current_manifest_id,omitempty"`
	BacklogItem       *ThreadBacklogItem     `json:"backlog_item,omitempty"`
	Parent            *ProposalLineageNode   `json:"parent,omitempty"`
	Supersedes        *ProposalLineageNode   `json:"supersedes,omitempty"`
	ChildRevisions    []ProposalLineageNode  `json:"child_revisions"`
	Experiments       []Experiment           `json:"experiments"`
	LatestReport      *Report                `json:"latest_report,omitempty"`
}

type ThreadDetail struct {
	Thread                     ManifestThreadCore         `json:"thread"`
	Allocation                 *ThreadAllocation          `json:"allocation,omitempty"`
	ActiveProgram              *ThreadProgramState        `json:"active_program,omitempty"`
	ProgramRevisionCount       int                        `json:"program_revision_count"`
	LatestProposal             *ProposalLineageNode       `json:"latest_proposal,omitempty"`
	LatestExperiment           *ManifestExperimentSummary `json:"latest_experiment,omitempty"`
	LatestReport               *Report                    `json:"latest_report,omitempty"`
	BacklogStatusCounts        map[string]int             `json:"backlog_status_counts"`
	ActiveRevisionRequestCount int                        `json:"active_revision_request_count"`
}

func (s *Store) CreateThreadProgramPlan(ctx context.Context, params CreateThreadProgramPlanParams) (ThreadProgramPlan, []ThreadBacklogItem, error) {
	if s.db == nil {
		return ThreadProgramPlan{}, nil, fmt.Errorf("database not configured")
	}

	var plan ThreadProgramPlan
	items := make([]ThreadBacklogItem, 0, len(params.BacklogItems))
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var nextRevision int
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(MAX(revision), 0) + 1
			FROM thread_program_plans
			WHERE thread_id = $1::uuid
		`, params.ThreadID).Scan(&nextRevision); err != nil {
			return fmt.Errorf("next thread program revision: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE thread_program_plans
			SET status = 'superseded',
				updated_at = NOW()
			WHERE thread_id = $1::uuid
			  AND status = 'active'
		`, params.ThreadID); err != nil {
			return fmt.Errorf("supersede active thread program: %w", err)
		}

		if err := tx.QueryRow(ctx, `
			INSERT INTO thread_program_plans (
				thread_id,
				revision,
				summary,
				objectives,
				milestones,
				continue_criteria,
				stop_criteria,
				trigger_kind,
				status,
				llm_run_id,
				metadata
			) VALUES (
				$1::uuid, $2, $3, $4, $5, $6, $7, $8, 'active', $9::uuid, $10
			)
			RETURNING
				id::text,
				thread_id::text,
				revision,
				summary,
				objectives,
				milestones,
				continue_criteria,
				stop_criteria,
				trigger_kind,
				status,
				CASE WHEN llm_run_id IS NULL THEN NULL ELSE llm_run_id::text END,
				metadata,
				created_at,
				updated_at
		`,
			params.ThreadID,
			nextRevision,
			params.Summary,
			coalesceJSON(params.ObjectivesJSON, json.RawMessage(`[]`)),
			coalesceJSON(params.MilestonesJSON, json.RawMessage(`[]`)),
			coalesceJSON(params.ContinueCriteriaJSON, json.RawMessage(`[]`)),
			coalesceJSON(params.StopCriteriaJSON, json.RawMessage(`[]`)),
			defaultThreadProgramTrigger(params.TriggerKind),
			nullableStringPtr(params.LLMRunID),
			coalesceJSON(params.MetadataJSON, json.RawMessage(`{}`)),
		).Scan(
			&plan.ID,
			&plan.ThreadID,
			&plan.Revision,
			&plan.Summary,
			&plan.ObjectivesJSON,
			&plan.MilestonesJSON,
			&plan.ContinueCriteriaJSON,
			&plan.StopCriteriaJSON,
			&plan.TriggerKind,
			&plan.Status,
			&plan.LLMRunID,
			&plan.MetadataJSON,
			&plan.CreatedAt,
			&plan.UpdatedAt,
		); err != nil {
			return fmt.Errorf("insert thread program plan: %w", err)
		}

		for _, item := range params.BacklogItems {
			var created ThreadBacklogItem
			if err := tx.QueryRow(ctx, `
				INSERT INTO thread_backlog_items (
					thread_id,
					plan_id,
					parent_backlog_item_id,
					kind,
					title,
					objective,
					rationale,
					priority,
					status,
					depends_on,
					proposal_id,
					experiment_id,
					source_proposal_id,
					source_experiment_id,
					source_report_id,
					metadata
				) VALUES (
					$1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10,
					$11::uuid, $12::uuid, $13::uuid, $14::uuid, $15::uuid, $16
				)
				RETURNING
					id::text,
					thread_id::text,
					plan_id::text,
					CASE WHEN parent_backlog_item_id IS NULL THEN NULL ELSE parent_backlog_item_id::text END,
					kind,
					title,
					objective,
					rationale,
					priority,
					status,
					depends_on,
					CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
					CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
					CASE WHEN source_proposal_id IS NULL THEN NULL ELSE source_proposal_id::text END,
					CASE WHEN source_experiment_id IS NULL THEN NULL ELSE source_experiment_id::text END,
					CASE WHEN source_report_id IS NULL THEN NULL ELSE source_report_id::text END,
					metadata,
					created_at,
					updated_at
			`,
				params.ThreadID,
				plan.ID,
				nullableStringPtr(item.ParentBacklogID),
				defaultBacklogKind(item.Kind),
				item.Title,
				item.Objective,
				item.Rationale,
				defaultBacklogPriority(item.Priority),
				defaultBacklogStatus(item.Status),
				coalesceJSON(item.DependsOnJSON, json.RawMessage(`[]`)),
				nullableStringPtr(item.ProposalID),
				nullableStringPtr(item.ExperimentID),
				nullableStringPtr(item.SourceProposalID),
				nullableStringPtr(item.SourceExperimentID),
				nullableStringPtr(item.SourceReportID),
				coalesceJSON(item.MetadataJSON, json.RawMessage(`{}`)),
			).Scan(
				&created.ID,
				&created.ThreadID,
				&created.PlanID,
				&created.ParentBacklogID,
				&created.Kind,
				&created.Title,
				&created.Objective,
				&created.Rationale,
				&created.Priority,
				&created.Status,
				&created.DependsOnJSON,
				&created.ProposalID,
				&created.ExperimentID,
				&created.SourceProposalID,
				&created.SourceExperimentID,
				&created.SourceReportID,
				&created.MetadataJSON,
				&created.CreatedAt,
				&created.UpdatedAt,
			); err != nil {
				return fmt.Errorf("insert thread backlog item: %w", err)
			}
			items = append(items, created)
		}

		return nil
	})
	if err != nil {
		return ThreadProgramPlan{}, nil, err
	}

	return plan, items, nil
}

func (s *Store) GetActiveThreadProgramState(ctx context.Context, threadID string) (ThreadProgramState, bool, error) {
	plan, ok, err := s.GetActiveThreadProgramPlan(ctx, threadID)
	if err != nil || !ok {
		return ThreadProgramState{}, ok, err
	}
	items, err := s.ListThreadBacklogItemsByPlan(ctx, plan.ID)
	if err != nil {
		return ThreadProgramState{}, false, err
	}
	return ThreadProgramState{Plan: plan, Items: items}, true, nil
}

func (s *Store) GetActiveThreadProgramPlan(ctx context.Context, threadID string) (ThreadProgramPlan, bool, error) {
	if s.db == nil {
		return ThreadProgramPlan{}, false, fmt.Errorf("database not configured")
	}
	var plan ThreadProgramPlan
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			thread_id::text,
			revision,
			summary,
			objectives,
			milestones,
			continue_criteria,
			stop_criteria,
			trigger_kind,
			status,
			CASE WHEN llm_run_id IS NULL THEN NULL ELSE llm_run_id::text END,
			metadata,
			created_at,
			updated_at
		FROM thread_program_plans
		WHERE thread_id = $1::uuid
		  AND status = 'active'
		ORDER BY revision DESC
		LIMIT 1
	`, threadID).Scan(
		&plan.ID,
		&plan.ThreadID,
		&plan.Revision,
		&plan.Summary,
		&plan.ObjectivesJSON,
		&plan.MilestonesJSON,
		&plan.ContinueCriteriaJSON,
		&plan.StopCriteriaJSON,
		&plan.TriggerKind,
		&plan.Status,
		&plan.LLMRunID,
		&plan.MetadataJSON,
		&plan.CreatedAt,
		&plan.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ThreadProgramPlan{}, false, nil
		}
		return ThreadProgramPlan{}, false, fmt.Errorf("get active thread program: %w", err)
	}
	return plan, true, nil
}

func (s *Store) ListThreadProgramPlans(ctx context.Context, threadID string, limit int) ([]ThreadProgramPlan, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			thread_id::text,
			revision,
			summary,
			objectives,
			milestones,
			continue_criteria,
			stop_criteria,
			trigger_kind,
			status,
			CASE WHEN llm_run_id IS NULL THEN NULL ELSE llm_run_id::text END,
			metadata,
			created_at,
			updated_at
		FROM thread_program_plans
		WHERE thread_id = $1::uuid
		ORDER BY revision DESC, created_at DESC
		LIMIT $2
	`, threadID, limit)
	if err != nil {
		return nil, fmt.Errorf("list thread program plans: %w", err)
	}
	defer rows.Close()

	out := make([]ThreadProgramPlan, 0)
	for rows.Next() {
		var item ThreadProgramPlan
		if err := rows.Scan(
			&item.ID,
			&item.ThreadID,
			&item.Revision,
			&item.Summary,
			&item.ObjectivesJSON,
			&item.MilestonesJSON,
			&item.ContinueCriteriaJSON,
			&item.StopCriteriaJSON,
			&item.TriggerKind,
			&item.Status,
			&item.LLMRunID,
			&item.MetadataJSON,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan thread program plan: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate thread program plans: %w", err)
	}
	return out, nil
}

func (s *Store) ListThreadBacklogItemsByPlan(ctx context.Context, planID string) ([]ThreadBacklogItem, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			thread_id::text,
			plan_id::text,
			CASE WHEN parent_backlog_item_id IS NULL THEN NULL ELSE parent_backlog_item_id::text END,
			kind,
			title,
			objective,
			rationale,
			priority,
			status,
			depends_on,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
			CASE WHEN source_proposal_id IS NULL THEN NULL ELSE source_proposal_id::text END,
			CASE WHEN source_experiment_id IS NULL THEN NULL ELSE source_experiment_id::text END,
			CASE WHEN source_report_id IS NULL THEN NULL ELSE source_report_id::text END,
			metadata,
			created_at,
			updated_at
		FROM thread_backlog_items
		WHERE plan_id = $1::uuid
		ORDER BY priority DESC, created_at ASC
	`, planID)
	if err != nil {
		return nil, fmt.Errorf("list thread backlog items by plan: %w", err)
	}
	defer rows.Close()
	return scanThreadBacklogItems(rows)
}

func (s *Store) ListThreadBacklogItems(ctx context.Context, params ListThreadBacklogItemsParams) ([]ThreadBacklogItem, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 100
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			thread_id::text,
			plan_id::text,
			CASE WHEN parent_backlog_item_id IS NULL THEN NULL ELSE parent_backlog_item_id::text END,
			kind,
			title,
			objective,
			rationale,
			priority,
			status,
			depends_on,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
			CASE WHEN source_proposal_id IS NULL THEN NULL ELSE source_proposal_id::text END,
			CASE WHEN source_experiment_id IS NULL THEN NULL ELSE source_experiment_id::text END,
			CASE WHEN source_report_id IS NULL THEN NULL ELSE source_report_id::text END,
			metadata,
			created_at,
			updated_at
		FROM thread_backlog_items
		WHERE thread_id = $1::uuid
		  AND ($2 = '' OR status = $2)
		  AND ($3 = '' OR kind = $3)
		ORDER BY priority DESC, created_at DESC
		LIMIT $4
	`, params.ThreadID, strings.TrimSpace(params.Status), strings.TrimSpace(params.Kind), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list thread backlog items: %w", err)
	}
	defer rows.Close()
	return scanThreadBacklogItems(rows)
}

func (s *Store) UpdateThreadBacklogItem(ctx context.Context, params UpdateThreadBacklogItemParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE thread_backlog_items
		SET status = CASE
				WHEN $2 = '' THEN status
				ELSE $2
			END,
			proposal_id = COALESCE($3::uuid, proposal_id),
			experiment_id = COALESCE($4::uuid, experiment_id),
			updated_at = NOW()
		WHERE id = $1::uuid
	`, params.ID, strings.TrimSpace(params.Status), nullableStringPtr(params.ProposalID), nullableStringPtr(params.ExperimentID))
	if err != nil {
		return fmt.Errorf("update thread backlog item: %w", err)
	}
	return nil
}

func (s *Store) ListThreadPlanningProposals(ctx context.Context, threadID string, limit int) ([]ThreadPlanningProposal, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			thread_id::text,
			CASE WHEN source_research_item_id IS NULL THEN NULL ELSE source_research_item_id::text END,
			title,
			summary,
			hypothesis,
			status,
			CASE WHEN parent_proposal_id IS NULL THEN NULL ELSE parent_proposal_id::text END,
			CASE WHEN supersedes_proposal_id IS NULL THEN NULL ELSE supersedes_proposal_id::text END,
			CASE WHEN backlog_item_id IS NULL THEN NULL ELSE backlog_item_id::text END,
			revision_number,
			revision_reason,
			execution_plan,
			evaluation_plan,
			compute_estimate,
			risk_assessment,
			success_criteria_json,
			created_at,
			updated_at
		FROM proposals
		WHERE thread_id = $1::uuid
		ORDER BY revision_number DESC, updated_at DESC, created_at DESC
		LIMIT $2
	`, threadID, limit)
	if err != nil {
		return nil, fmt.Errorf("list thread planning proposals: %w", err)
	}
	defer rows.Close()

	out := make([]ThreadPlanningProposal, 0)
	for rows.Next() {
		var item ThreadPlanningProposal
		if err := rows.Scan(
			&item.ID,
			&item.ThreadID,
			&item.SourceResearchItemID,
			&item.Title,
			&item.Summary,
			&item.Hypothesis,
			&item.Status,
			&item.ParentProposalID,
			&item.SupersedesProposalID,
			&item.BacklogItemID,
			&item.RevisionNumber,
			&item.RevisionReason,
			&item.ExecutionPlanJSON,
			&item.EvaluationPlanJSON,
			&item.ComputeEstimateJSON,
			&item.RiskAssessmentJSON,
			&item.SuccessCriteriaJSON,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan thread planning proposal: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate thread planning proposals: %w", err)
	}
	return out, nil
}

func (s *Store) ListRevisionRequestedProposals(ctx context.Context, threadID string, limit int) ([]ThreadPlanningProposal, error) {
	items, err := s.ListThreadPlanningProposals(ctx, threadID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]ThreadPlanningProposal, 0)
	for _, item := range items {
		if item.Status == "revision_requested" {
			out = append(out, item)
		}
	}
	return out, nil
}

func (s *Store) GetPlanningProposal(ctx context.Context, proposalID string) (ThreadPlanningProposal, bool, error) {
	if s.db == nil {
		return ThreadPlanningProposal{}, false, fmt.Errorf("database not configured")
	}
	var item ThreadPlanningProposal
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			thread_id::text,
			CASE WHEN source_research_item_id IS NULL THEN NULL ELSE source_research_item_id::text END,
			title,
			summary,
			hypothesis,
			status,
			CASE WHEN parent_proposal_id IS NULL THEN NULL ELSE parent_proposal_id::text END,
			CASE WHEN supersedes_proposal_id IS NULL THEN NULL ELSE supersedes_proposal_id::text END,
			CASE WHEN backlog_item_id IS NULL THEN NULL ELSE backlog_item_id::text END,
			revision_number,
			revision_reason,
			execution_plan,
			evaluation_plan,
			compute_estimate,
			risk_assessment,
			success_criteria_json,
			created_at,
			updated_at
		FROM proposals
		WHERE id = $1::uuid
	`, proposalID).Scan(
		&item.ID,
		&item.ThreadID,
		&item.SourceResearchItemID,
		&item.Title,
		&item.Summary,
		&item.Hypothesis,
		&item.Status,
		&item.ParentProposalID,
		&item.SupersedesProposalID,
		&item.BacklogItemID,
		&item.RevisionNumber,
		&item.RevisionReason,
		&item.ExecutionPlanJSON,
		&item.EvaluationPlanJSON,
		&item.ComputeEstimateJSON,
		&item.RiskAssessmentJSON,
		&item.SuccessCriteriaJSON,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ThreadPlanningProposal{}, false, nil
		}
		return ThreadPlanningProposal{}, false, fmt.Errorf("get planning proposal: %w", err)
	}
	return item, true, nil
}

func (s *Store) GetThreadDetail(ctx context.Context, threadID string) (ThreadDetail, error) {
	if s.db == nil {
		return ThreadDetail{}, fmt.Errorf("database not configured")
	}

	thread, err := s.getThreadCore(ctx, threadID)
	if err != nil {
		return ThreadDetail{}, err
	}

	detail := ThreadDetail{
		Thread:              thread,
		BacklogStatusCounts: map[string]int{},
	}

	if allocation, ok, err := s.GetThreadAllocation(ctx, threadID); err != nil {
		return ThreadDetail{}, err
	} else if ok {
		detail.Allocation = &allocation
	}

	if program, ok, err := s.GetActiveThreadProgramState(ctx, threadID); err != nil {
		return ThreadDetail{}, err
	} else if ok {
		detail.ActiveProgram = &program
	}

	plans, err := s.ListThreadProgramPlans(ctx, threadID, 100)
	if err != nil {
		return ThreadDetail{}, err
	}
	detail.ProgramRevisionCount = len(plans)

	backlogItems, err := s.ListThreadBacklogItems(ctx, ListThreadBacklogItemsParams{ThreadID: threadID, Limit: 500})
	if err != nil {
		return ThreadDetail{}, err
	}
	for _, item := range backlogItems {
		detail.BacklogStatusCounts[item.Status]++
	}

	proposals, err := s.ListThreadPlanningProposals(ctx, threadID, 50)
	if err != nil {
		return ThreadDetail{}, err
	}
	if len(proposals) > 0 {
		detail.LatestProposal = &ProposalLineageNode{
			ID:             proposals[0].ID,
			Title:          proposals[0].Title,
			Status:         proposals[0].Status,
			RevisionNumber: proposals[0].RevisionNumber,
			RevisionReason: proposals[0].RevisionReason,
			CreatedAt:      proposals[0].CreatedAt,
			UpdatedAt:      proposals[0].UpdatedAt,
			BacklogItemID:  proposals[0].BacklogItemID,
		}
	}
	for _, proposal := range proposals {
		if proposal.Status == "revision_requested" {
			detail.ActiveRevisionRequestCount++
		}
	}

	if latestExperiment, err := s.getLatestExperimentForThread(ctx, threadID); err != nil {
		return ThreadDetail{}, err
	} else {
		detail.LatestExperiment = latestExperiment
	}

	reports, err := s.listReportsForThread(ctx, threadID, 1)
	if err != nil {
		return ThreadDetail{}, err
	}
	if len(reports) > 0 {
		report := reports[0]
		detail.LatestReport = &report
	}

	return detail, nil
}

func (s *Store) GetProposalDetail(ctx context.Context, proposalID string) (ProposalDetail, error) {
	if s.db == nil {
		return ProposalDetail{}, fmt.Errorf("database not configured")
	}

	proposal, ok, err := s.GetPlanningProposal(ctx, proposalID)
	if err != nil {
		return ProposalDetail{}, err
	}
	if !ok {
		return ProposalDetail{}, pgx.ErrNoRows
	}

	detail := ProposalDetail{
		Proposal:       proposal,
		ChildRevisions: make([]ProposalLineageNode, 0),
		Experiments:    make([]Experiment, 0),
	}

	if err := s.db.QueryRow(ctx, `
		SELECT CASE WHEN current_manifest_id IS NULL THEN NULL ELSE current_manifest_id::text END
		FROM proposals
		WHERE id = $1::uuid
	`, proposalID).Scan(&detail.CurrentManifestID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return ProposalDetail{}, fmt.Errorf("get proposal manifest pointer: %w", err)
	}

	if proposal.BacklogItemID != nil && *proposal.BacklogItemID != "" {
		item, ok, err := s.getThreadBacklogItem(ctx, *proposal.BacklogItemID)
		if err != nil {
			return ProposalDetail{}, err
		}
		if ok {
			detail.BacklogItem = &item
		}
	}

	if proposal.ParentProposalID != nil && *proposal.ParentProposalID != "" {
		node, ok, err := s.getProposalLineageNode(ctx, *proposal.ParentProposalID)
		if err != nil {
			return ProposalDetail{}, err
		}
		if ok {
			detail.Parent = &node
		}
	}

	if proposal.SupersedesProposalID != nil && *proposal.SupersedesProposalID != "" {
		node, ok, err := s.getProposalLineageNode(ctx, *proposal.SupersedesProposalID)
		if err != nil {
			return ProposalDetail{}, err
		}
		if ok {
			detail.Supersedes = &node
		}
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			title,
			status,
			revision_number,
			revision_reason,
			created_at,
			updated_at,
			CASE WHEN backlog_item_id IS NULL THEN NULL ELSE backlog_item_id::text END
		FROM proposals
		WHERE parent_proposal_id = $1::uuid
		ORDER BY revision_number ASC, created_at ASC
	`, proposalID)
	if err != nil {
		return ProposalDetail{}, fmt.Errorf("list child proposal revisions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var node ProposalLineageNode
		if err := rows.Scan(
			&node.ID,
			&node.Title,
			&node.Status,
			&node.RevisionNumber,
			&node.RevisionReason,
			&node.CreatedAt,
			&node.UpdatedAt,
			&node.BacklogItemID,
		); err != nil {
			return ProposalDetail{}, fmt.Errorf("scan child proposal revision: %w", err)
		}
		detail.ChildRevisions = append(detail.ChildRevisions, node)
	}
	if err := rows.Err(); err != nil {
		return ProposalDetail{}, fmt.Errorf("iterate child proposal revisions: %w", err)
	}

	experimentRows, err := s.db.Query(ctx, `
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
		ORDER BY updated_at DESC, created_at DESC
	`, proposalID)
	if err != nil {
		return ProposalDetail{}, fmt.Errorf("list proposal experiments: %w", err)
	}
	defer experimentRows.Close()
	for experimentRows.Next() {
		var experiment Experiment
		if err := experimentRows.Scan(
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
		); err != nil {
			return ProposalDetail{}, fmt.Errorf("scan proposal experiment: %w", err)
		}
		detail.Experiments = append(detail.Experiments, experiment)
	}
	if err := experimentRows.Err(); err != nil {
		return ProposalDetail{}, fmt.Errorf("iterate proposal experiments: %w", err)
	}

	reports, err := s.listReportsForProposal(ctx, proposalID, 1)
	if err != nil {
		return ProposalDetail{}, err
	}
	if len(reports) > 0 {
		report := reports[0]
		detail.LatestReport = &report
	}

	return detail, nil
}

func (s *Store) FindActiveChildProposal(ctx context.Context, parentProposalID string) (Proposal, bool, error) {
	if s.db == nil {
		return Proposal{}, false, fmt.Errorf("database not configured")
	}
	var proposal Proposal
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			thread_id::text,
			COALESCE(source_research_item_id::text, ''),
			title,
			status,
			CASE WHEN current_manifest_id IS NULL THEN NULL ELSE current_manifest_id::text END,
			CASE WHEN parent_proposal_id IS NULL THEN NULL ELSE parent_proposal_id::text END,
			CASE WHEN supersedes_proposal_id IS NULL THEN NULL ELSE supersedes_proposal_id::text END,
			CASE WHEN backlog_item_id IS NULL THEN NULL ELSE backlog_item_id::text END,
			revision_number,
			revision_reason
		FROM proposals
		WHERE parent_proposal_id = $1::uuid
		  AND status IN ('draft', 'under_review', 'revision_requested', 'council_required', 'human_gate_required', 'approved', 'scheduled')
		ORDER BY revision_number DESC, updated_at DESC
		LIMIT 1
	`, parentProposalID).Scan(
		&proposal.ID,
		&proposal.ThreadID,
		&proposal.SourceResearchItemID,
		&proposal.Title,
		&proposal.Status,
		&proposal.CurrentManifestID,
		&proposal.ParentProposalID,
		&proposal.SupersedesProposalID,
		&proposal.BacklogItemID,
		&proposal.RevisionNumber,
		&proposal.RevisionReason,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Proposal{}, false, nil
		}
		return Proposal{}, false, fmt.Errorf("find active child proposal: %w", err)
	}
	return proposal, true, nil
}

func (s *Store) ListThreadDiscoveryEntries(ctx context.Context, threadID string, limit int) ([]DiscoveryEntry, error) {
	return s.listDiscoveriesForThread(ctx, threadID, limit)
}

func (s *Store) getThreadBacklogItem(ctx context.Context, backlogItemID string) (ThreadBacklogItem, bool, error) {
	if s.db == nil {
		return ThreadBacklogItem{}, false, fmt.Errorf("database not configured")
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			thread_id::text,
			plan_id::text,
			CASE WHEN parent_backlog_item_id IS NULL THEN NULL ELSE parent_backlog_item_id::text END,
			kind,
			title,
			objective,
			rationale,
			priority,
			status,
			depends_on,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
			CASE WHEN source_proposal_id IS NULL THEN NULL ELSE source_proposal_id::text END,
			CASE WHEN source_experiment_id IS NULL THEN NULL ELSE source_experiment_id::text END,
			CASE WHEN source_report_id IS NULL THEN NULL ELSE source_report_id::text END,
			metadata,
			created_at,
			updated_at
		FROM thread_backlog_items
		WHERE id = $1::uuid
	`, backlogItemID)
	if err != nil {
		return ThreadBacklogItem{}, false, fmt.Errorf("get thread backlog item: %w", err)
	}
	defer rows.Close()
	items, err := scanThreadBacklogItems(rows)
	if err != nil {
		return ThreadBacklogItem{}, false, err
	}
	if len(items) == 0 {
		return ThreadBacklogItem{}, false, nil
	}
	return items[0], true, nil
}

func (s *Store) getProposalLineageNode(ctx context.Context, proposalID string) (ProposalLineageNode, bool, error) {
	if s.db == nil {
		return ProposalLineageNode{}, false, fmt.Errorf("database not configured")
	}
	var node ProposalLineageNode
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			title,
			status,
			revision_number,
			revision_reason,
			created_at,
			updated_at,
			CASE WHEN backlog_item_id IS NULL THEN NULL ELSE backlog_item_id::text END
		FROM proposals
		WHERE id = $1::uuid
	`, proposalID).Scan(
		&node.ID,
		&node.Title,
		&node.Status,
		&node.RevisionNumber,
		&node.RevisionReason,
		&node.CreatedAt,
		&node.UpdatedAt,
		&node.BacklogItemID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ProposalLineageNode{}, false, nil
		}
		return ProposalLineageNode{}, false, fmt.Errorf("get proposal lineage node: %w", err)
	}
	return node, true, nil
}

func scanThreadBacklogItems(rows pgx.Rows) ([]ThreadBacklogItem, error) {
	out := make([]ThreadBacklogItem, 0)
	for rows.Next() {
		var item ThreadBacklogItem
		if err := rows.Scan(
			&item.ID,
			&item.ThreadID,
			&item.PlanID,
			&item.ParentBacklogID,
			&item.Kind,
			&item.Title,
			&item.Objective,
			&item.Rationale,
			&item.Priority,
			&item.Status,
			&item.DependsOnJSON,
			&item.ProposalID,
			&item.ExperimentID,
			&item.SourceProposalID,
			&item.SourceExperimentID,
			&item.SourceReportID,
			&item.MetadataJSON,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan thread backlog item: %w", err)
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate thread backlog items: %w", err)
	}
	return out, nil
}

func defaultThreadProgramTrigger(value string) string {
	switch strings.TrimSpace(value) {
	case "background", "thread_created", "revision_requested", "experiment_transition", "report_published", "human_override":
		return strings.TrimSpace(value)
	default:
		return "manual"
	}
}

func defaultBacklogKind(value string) string {
	switch strings.TrimSpace(value) {
	case "proposal", "ablation", "follow_up", "milestone", "investigation", "rerun":
		return strings.TrimSpace(value)
	default:
		return "proposal"
	}
}

func defaultBacklogStatus(value string) string {
	switch strings.TrimSpace(value) {
	case "ready", "blocked", "in_progress", "done", "cancelled":
		return strings.TrimSpace(value)
	default:
		return "planned"
	}
}

func defaultBacklogPriority(value int) int {
	if value <= 0 {
		return 50
	}
	return value
}
