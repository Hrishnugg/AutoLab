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
)

type Proposal struct {
	ID                   string
	ThreadID             string
	SourceResearchItemID string
	Title                string
	Status               string
	CurrentManifestID    *string
	ParentProposalID     *string
	SupersedesProposalID *string
	BacklogItemID        *string
	RevisionNumber       int
	RevisionReason       string
	SuccessCriteriaJSON  json.RawMessage
}

type ProposalReviewCandidate struct {
	ProposalID           string
	ThreadID             string
	SourceResearchItemID string
	ProposalTitle        string
	ProposalSummary      string
	Hypothesis           string
	Status               string
	ComputeEstimateJSON  json.RawMessage
	RiskAssessmentJSON   json.RawMessage
	SourceTitle          string
	CanonicalURL         string
	Domain               string
	ScoutKey             string
	TasteScore           float64
	TasteConfidence      float64
	HasPDFArtifact       bool
	PDFStorageURI        string
	HasFullText          bool
	FullTextSnippet      string
}

type ProposalReview struct {
	ID             string    `json:"id"`
	ProposalID     string    `json:"proposal_id"`
	ReviewerRole   string    `json:"reviewer_role"`
	ModelProvider  string    `json:"model_provider"`
	ModelName      string    `json:"model_name"`
	PrimaryAxis    string    `json:"primary_axis"`
	Recommendation string    `json:"recommendation"`
	CreatedAt      time.Time `json:"created_at"`
}

type ListProposalReviewsParams struct {
	Limit      int
	ProposalID string
}

type EngineerDispatchCandidate struct {
	ProposalID          string
	ThreadID            string
	ProposalTitle       string
	ProposalSummary     string
	Hypothesis          string
	ExecutionPlanJSON   json.RawMessage
	EvaluationPlanJSON  json.RawMessage
	ComputeEstimateJSON json.RawMessage
	RiskAssessmentJSON  json.RawMessage
	ApprovedBy          string
	BacklogItemID       *string
	BacklogTitle        string
	BacklogObjective    string
	BacklogKind         string
	SourceExperimentID  *string
}

type CreateProposalParams struct {
	ThreadID             string
	SourceResearchItemID string
	ParentProposalID     *string
	SupersedesProposalID *string
	BacklogItemID        *string
	RevisionNumber       int
	RevisionReason       string
	SkipActiveLookup     bool
	Title                string
	Summary              string
	Hypothesis           string
	ExecutionPlanJSON    json.RawMessage
	BaselinesJSON        json.RawMessage
	EvaluationPlanJSON   json.RawMessage
	ComputeEstimateJSON  json.RawMessage
	RiskAssessmentJSON   json.RawMessage
	Status               string
	CreatedBy            string
}

type UpsertProposalReviewParams struct {
	ProposalID            string
	ReviewerRole          string
	ModelProvider         string
	ModelName             string
	PrimaryAxis           string
	ScoresJSON            json.RawMessage
	Recommendation        string
	ReasoningJSON         json.RawMessage
	DisagreementFlagsJSON json.RawMessage
	LLMRunID              *string
}

func (s *Store) CreateProposal(ctx context.Context, params CreateProposalParams) (Proposal, bool, error) {
	if s.db == nil {
		return Proposal{}, false, fmt.Errorf("database not configured")
	}

	proposal := Proposal{}
	created := false

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var err error
		if !params.SkipActiveLookup {
			err := tx.QueryRow(ctx, `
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
					revision_reason,
					success_criteria_json
				FROM proposals
				WHERE source_research_item_id = $1::uuid
				  AND status IN ('draft', 'under_review', 'revision_requested', 'council_required', 'human_gate_required', 'approved', 'scheduled')
				ORDER BY updated_at DESC
				LIMIT 1
			`, params.SourceResearchItemID).Scan(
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
				&proposal.SuccessCriteriaJSON,
			)
			switch {
			case err == nil:
				return nil
			case !errors.Is(err, pgx.ErrNoRows):
				return fmt.Errorf("lookup existing proposal: %w", err)
			}
		}

		revisionNumber := params.RevisionNumber
		if revisionNumber <= 0 {
			revisionNumber = 1
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO proposals (
				thread_id,
				source_research_item_id,
				parent_proposal_id,
				supersedes_proposal_id,
				backlog_item_id,
				revision_number,
				revision_reason,
				title,
				summary,
				hypothesis,
				execution_plan,
				baselines,
				evaluation_plan,
				compute_estimate,
				risk_assessment,
				status,
				created_by
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17
			)
			RETURNING
				id::text,
				thread_id::text,
				source_research_item_id::text,
				title,
				status,
				CASE WHEN current_manifest_id IS NULL THEN NULL ELSE current_manifest_id::text END,
				CASE WHEN parent_proposal_id IS NULL THEN NULL ELSE parent_proposal_id::text END,
				CASE WHEN supersedes_proposal_id IS NULL THEN NULL ELSE supersedes_proposal_id::text END,
				CASE WHEN backlog_item_id IS NULL THEN NULL ELSE backlog_item_id::text END,
				revision_number,
				revision_reason,
				success_criteria_json
		`,
			params.ThreadID,
			params.SourceResearchItemID,
			nullableStringPtr(params.ParentProposalID),
			nullableStringPtr(params.SupersedesProposalID),
			nullableStringPtr(params.BacklogItemID),
			revisionNumber,
			params.RevisionReason,
			params.Title,
			params.Summary,
			params.Hypothesis,
			params.ExecutionPlanJSON,
			params.BaselinesJSON,
			params.EvaluationPlanJSON,
			params.ComputeEstimateJSON,
			params.RiskAssessmentJSON,
			params.Status,
			params.CreatedBy,
		).Scan(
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
			&proposal.SuccessCriteriaJSON,
		)
		if err != nil {
			return fmt.Errorf("insert proposal: %w", err)
		}

		created = true
		return nil
	})
	if err != nil {
		return Proposal{}, false, err
	}

	return proposal, created, nil
}

func (s *Store) SetProposalSuccessCriteria(ctx context.Context, proposalID string, payload json.RawMessage) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	if len(payload) == 0 {
		payload = json.RawMessage(`{"human_readable":[],"criteria":[]}`)
	}

	_, err := s.db.Exec(ctx, `
		UPDATE proposals
		SET success_criteria_json = $2,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, proposalID, payload)
	if err != nil {
		return fmt.Errorf("set proposal success criteria: %w", err)
	}

	s.publishLiveUpdate("proposal_success_criteria_updated", []string{live.TopicProposals, live.TopicControlPlane}, live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(proposalID)})
	return nil
}

func (s *Store) ListProposalReviewCandidates(ctx context.Context, limit int) ([]ProposalReviewCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			p.id::text,
			p.thread_id::text,
			COALESCE(p.source_research_item_id::text, ''),
			p.title,
			p.summary,
			p.hypothesis,
			p.status,
			p.compute_estimate,
			p.risk_assessment,
			COALESCE(ri.title, '') AS source_title,
			COALESCE(ri.canonical_url, '') AS canonical_url,
			COALESCE(ri.domain, '') AS domain,
			COALESCE(sf.scout_key, '') AS scout_key,
			COALESCE(ts.final_score, 0) AS taste_score,
			COALESCE(ts.confidence, 0) AS taste_confidence,
			COALESCE(pdf.storage_uri, '') AS pdf_storage_uri,
			(pdf.storage_uri IS NOT NULL) AS has_pdf_artifact,
			(ft.extracted_text IS NOT NULL) AS has_full_text,
			LEFT(COALESCE(ft.extracted_text, ''), 12000) AS full_text_snippet
		FROM proposals p
		LEFT JOIN research_items ri ON ri.id = p.source_research_item_id
		LEFT JOIN LATERAL (
			SELECT storage_uri
			FROM artifacts a
			WHERE a.owner_kind = 'research_item'
			  AND a.owner_id = p.source_research_item_id
			  AND a.artifact_kind = 'source_pdf'
			ORDER BY a.created_at DESC
			LIMIT 1
		) pdf ON TRUE
		LEFT JOIN LATERAL (
			SELECT extracted_text
			FROM source_documents sd
			WHERE sd.research_item_id = p.source_research_item_id
			  AND sd.content_type = 'full_text'
			ORDER BY sd.created_at DESC
			LIMIT 1
		) ft ON TRUE
		LEFT JOIN LATERAL (
			SELECT scout_key
			FROM scout_findings sf
			WHERE sf.research_item_id = p.source_research_item_id
			ORDER BY sf.updated_at DESC
			LIMIT 1
		) sf ON TRUE
		LEFT JOIN LATERAL (
			SELECT final_score, confidence
			FROM taste_scores ts
			WHERE ts.target_kind = 'research_item'
			  AND ts.target_id = p.source_research_item_id
			ORDER BY ts.scored_at DESC
			LIMIT 1
		) ts ON TRUE
		WHERE p.status = 'draft'
		  AND NOT EXISTS (
			SELECT 1
			FROM proposal_reviews pr
			WHERE pr.proposal_id = p.id
		  )
		ORDER BY
			COALESCE(ts.final_score, 0) DESC,
			p.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list proposal review candidates: %w", err)
	}
	defer rows.Close()

	out := make([]ProposalReviewCandidate, 0)
	for rows.Next() {
		var candidate ProposalReviewCandidate
		if err := rows.Scan(
			&candidate.ProposalID,
			&candidate.ThreadID,
			&candidate.SourceResearchItemID,
			&candidate.ProposalTitle,
			&candidate.ProposalSummary,
			&candidate.Hypothesis,
			&candidate.Status,
			&candidate.ComputeEstimateJSON,
			&candidate.RiskAssessmentJSON,
			&candidate.SourceTitle,
			&candidate.CanonicalURL,
			&candidate.Domain,
			&candidate.ScoutKey,
			&candidate.TasteScore,
			&candidate.TasteConfidence,
			&candidate.PDFStorageURI,
			&candidate.HasPDFArtifact,
			&candidate.HasFullText,
			&candidate.FullTextSnippet,
		); err != nil {
			return nil, fmt.Errorf("scan proposal review candidate: %w", err)
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate proposal review candidates: %w", err)
	}

	return out, nil
}

func (s *Store) UpsertProposalReview(ctx context.Context, params UpsertProposalReviewParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		WITH upserted AS (
			INSERT INTO proposal_reviews (
				proposal_id,
				reviewer_role,
				model_provider,
				model_name,
				primary_axis,
				scores,
				recommendation,
				reasoning,
				disagreement_flags,
				llm_run_id
			) VALUES (
				$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10::uuid
			)
			ON CONFLICT (proposal_id, reviewer_role, model_provider, model_name)
			DO UPDATE SET
				primary_axis = EXCLUDED.primary_axis,
				scores = EXCLUDED.scores,
				recommendation = EXCLUDED.recommendation,
				reasoning = EXCLUDED.reasoning,
				disagreement_flags = EXCLUDED.disagreement_flags,
				llm_run_id = EXCLUDED.llm_run_id
			RETURNING proposal_id
		)
		UPDATE proposals
		SET status = 'under_review',
			updated_at = NOW()
		WHERE id IN (SELECT proposal_id FROM upserted)
		  AND status = 'draft'
	`, params.ProposalID, params.ReviewerRole, params.ModelProvider, params.ModelName, params.PrimaryAxis, params.ScoresJSON, params.Recommendation, params.ReasoningJSON, params.DisagreementFlagsJSON, nullableStringPtr(params.LLMRunID))
	if err != nil {
		return fmt.Errorf("upsert proposal review: %w", err)
	}

	s.publishLiveUpdate("proposal_review_updated", []string{live.TopicProposals, live.TopicCouncil, live.TopicControlPlane}, live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(params.ProposalID)})
	return nil
}

func (s *Store) UpdateProposalStatus(ctx context.Context, proposalID, status string, approvedBy *string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE proposals
		SET status = $2,
			approved_by = CASE
				WHEN $2 = 'approved' THEN COALESCE($3, approved_by, 'human')
				ELSE approved_by
			END,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, proposalID, status, approvedBy)
	if err != nil {
		return fmt.Errorf("update proposal status: %w", err)
	}

	s.publishLiveUpdate("proposal_status_changed", []string{live.TopicProposals, live.TopicCouncil, live.TopicControlPlane}, live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(proposalID)})
	return nil
}

func (s *Store) ListProposalReviews(ctx context.Context, params ListProposalReviewsParams) ([]ProposalReview, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			proposal_id::text,
			reviewer_role,
			model_provider,
			model_name,
			primary_axis,
			recommendation,
			created_at
		FROM proposal_reviews
		WHERE ($1 = '' OR proposal_id = $1::uuid)
		ORDER BY created_at DESC
		LIMIT $2
	`, strings.TrimSpace(params.ProposalID), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list proposal reviews: %w", err)
	}
	defer rows.Close()

	out := make([]ProposalReview, 0)
	for rows.Next() {
		var review ProposalReview
		if err := rows.Scan(
			&review.ID,
			&review.ProposalID,
			&review.ReviewerRole,
			&review.ModelProvider,
			&review.ModelName,
			&review.PrimaryAxis,
			&review.Recommendation,
			&review.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan proposal review: %w", err)
		}
		out = append(out, review)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate proposal reviews: %w", err)
	}

	return out, nil
}

func (s *Store) ListEngineerDispatchCandidates(ctx context.Context, limit int) ([]EngineerDispatchCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			p.id::text,
			p.thread_id::text,
			p.title,
			p.summary,
			p.hypothesis,
			p.execution_plan,
			p.evaluation_plan,
			p.compute_estimate,
			p.risk_assessment,
			COALESCE(p.approved_by, '') AS approved_by,
			CASE WHEN p.backlog_item_id IS NULL THEN NULL ELSE p.backlog_item_id::text END,
			COALESCE(tbi.title, ''),
			COALESCE(tbi.objective, ''),
			COALESCE(tbi.kind, 'primary'),
			CASE WHEN tbi.source_experiment_id IS NULL THEN NULL ELSE tbi.source_experiment_id::text END
		FROM proposals p
		JOIN research_threads t ON t.id = p.thread_id
		LEFT JOIN effective_thread_allocations ta ON ta.thread_id = p.thread_id
		LEFT JOIN thread_backlog_items tbi ON tbi.id = p.backlog_item_id
		LEFT JOIN LATERAL (
			SELECT COUNT(*) AS active_runs
			FROM experiments e
			LEFT JOIN LATERAL (
				SELECT status
				FROM experiment_runs er
				WHERE er.experiment_id = e.id
				ORDER BY er.created_at DESC, er.updated_at DESC
				LIMIT 1
			) latest_run ON TRUE
			WHERE e.thread_id = p.thread_id
			  AND COALESCE(latest_run.status, e.status) IN ('queued', 'starting', 'running')
		) active ON TRUE
		WHERE p.status IN ('approved', 'scheduled')
		  AND COALESCE(ta.dispatch_policy, 'eligible') = 'eligible'
		  AND COALESCE(active.active_runs, 0) < COALESCE(ta.max_parallel_experiments, 1)
		ORDER BY COALESCE(ta.queue_priority, t.priority) DESC, p.updated_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list engineer dispatch candidates: %w", err)
	}
	defer rows.Close()

	out := make([]EngineerDispatchCandidate, 0)
	for rows.Next() {
		var candidate EngineerDispatchCandidate
		if err := rows.Scan(
			&candidate.ProposalID,
			&candidate.ThreadID,
			&candidate.ProposalTitle,
			&candidate.ProposalSummary,
			&candidate.Hypothesis,
			&candidate.ExecutionPlanJSON,
			&candidate.EvaluationPlanJSON,
			&candidate.ComputeEstimateJSON,
			&candidate.RiskAssessmentJSON,
			&candidate.ApprovedBy,
			&candidate.BacklogItemID,
			&candidate.BacklogTitle,
			&candidate.BacklogObjective,
			&candidate.BacklogKind,
			&candidate.SourceExperimentID,
		); err != nil {
			return nil, fmt.Errorf("scan engineer dispatch candidate: %w", err)
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate engineer dispatch candidates: %w", err)
	}

	return out, nil
}
