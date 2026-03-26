package research

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

type CouncilCandidate struct {
	EscalationID           string
	ProposalID             string
	ThreadID               string
	SourceResearchItemID   string
	ProposalTitle          string
	ProposalSummary        string
	Hypothesis             string
	Status                 string
	ComputeEstimateJSON    json.RawMessage
	RiskAssessmentJSON     json.RawMessage
	SourceTitle            string
	CanonicalURL           string
	Domain                 string
	ScoutKey               string
	TasteScore             float64
	TasteConfidence        float64
	PDFStorageURI          string
	HasPDFArtifact         bool
	HasFullText            bool
	FullTextSnippet        string
	EscalationRoute        string
	EscalationSummary      string
	EscalationReasonsJSON  json.RawMessage
	EscalationEvidenceJSON json.RawMessage
	PriorReviewsJSON       json.RawMessage
	CurrentRound           int
	FinalRecommendation    string
	ResolvedBy             string
}

type UpsertCouncilVoteParams struct {
	EscalationID   string
	ProposalID     string
	Round          int
	CouncilRole    string
	ModelProvider  string
	ModelName      string
	Recommendation string
	Confidence     float64
	Summary        string
	ReasoningJSON  json.RawMessage
	ScoresJSON     json.RawMessage
	LLMRunID       *string
}

type CouncilVote struct {
	ID             string          `json:"id"`
	EscalationID   string          `json:"escalation_id"`
	ProposalID     string          `json:"proposal_id"`
	Round          int             `json:"round"`
	CouncilRole    string          `json:"council_role"`
	ModelProvider  string          `json:"model_provider"`
	ModelName      string          `json:"model_name"`
	Recommendation string          `json:"recommendation"`
	Confidence     float64         `json:"confidence"`
	Summary        string          `json:"summary"`
	ReasoningJSON  json.RawMessage `json:"reasoning"`
	ScoresJSON     json.RawMessage `json:"scores"`
	LLMRunID       *string         `json:"llm_run_id,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
}

type ListCouncilVotesParams struct {
	Limit      int
	ProposalID string
	Status     string
}

func (s *Store) ListCouncilCandidates(ctx context.Context, limit int) ([]CouncilCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 10
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			ce.id::text,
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
			LEFT(COALESCE(ft.extracted_text, ''), 12000) AS full_text_snippet,
			ce.route,
			ce.summary,
			ce.reasons,
			ce.evidence,
			ce.current_round,
			ce.final_recommendation,
			ce.resolved_by,
			COALESCE(prior.reviews, '[]'::jsonb) AS prior_reviews
		FROM council_escalations ce
		JOIN proposals p ON p.id = ce.proposal_id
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
		LEFT JOIN LATERAL (
			SELECT jsonb_agg(jsonb_build_object(
				'reviewer_role', pr.reviewer_role,
				'primary_axis', pr.primary_axis,
				'model_provider', pr.model_provider,
				'model_name', pr.model_name,
				'recommendation', pr.recommendation
			) ORDER BY pr.created_at DESC) AS reviews
			FROM proposal_reviews pr
			WHERE pr.proposal_id = p.id
		) prior ON TRUE
		WHERE ce.status IN ('pending', 'under_review')
		  AND p.status = 'council_required'
		ORDER BY ce.updated_at DESC, ce.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list council candidates: %w", err)
	}
	defer rows.Close()

	out := make([]CouncilCandidate, 0)
	for rows.Next() {
		var candidate CouncilCandidate
		if err := rows.Scan(
			&candidate.EscalationID,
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
			&candidate.EscalationRoute,
			&candidate.EscalationSummary,
			&candidate.EscalationReasonsJSON,
			&candidate.EscalationEvidenceJSON,
			&candidate.CurrentRound,
			&candidate.FinalRecommendation,
			&candidate.ResolvedBy,
			&candidate.PriorReviewsJSON,
		); err != nil {
			return nil, fmt.Errorf("scan council candidate: %w", err)
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate council candidates: %w", err)
	}

	return out, nil
}

func (s *Store) UpsertCouncilVote(ctx context.Context, params UpsertCouncilVoteParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO council_votes (
			escalation_id,
			proposal_id,
			round,
			council_role,
			model_provider,
			model_name,
			recommendation,
			confidence,
			summary,
			reasoning,
			scores,
			llm_run_id
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::uuid
		)
		ON CONFLICT (escalation_id, round, council_role, model_provider, model_name)
		DO UPDATE SET
			recommendation = EXCLUDED.recommendation,
			confidence = EXCLUDED.confidence,
			summary = EXCLUDED.summary,
			reasoning = EXCLUDED.reasoning,
			scores = EXCLUDED.scores,
			llm_run_id = EXCLUDED.llm_run_id,
			updated_at = NOW()
	`, params.EscalationID, params.ProposalID, params.Round, params.CouncilRole, params.ModelProvider, params.ModelName, params.Recommendation, params.Confidence, params.Summary, coalesceJSON(params.ReasoningJSON, json.RawMessage(`{}`)), coalesceJSON(params.ScoresJSON, json.RawMessage(`{}`)), nullableStringPtr(params.LLMRunID))
	if err != nil {
		return fmt.Errorf("upsert council vote: %w", err)
	}

	return nil
}

func (s *Store) ListCouncilVotes(ctx context.Context, params ListCouncilVotesParams) ([]CouncilVote, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			cv.id::text,
			cv.escalation_id::text,
			cv.proposal_id::text,
			cv.round,
			cv.council_role,
			cv.model_provider,
			cv.model_name,
			cv.recommendation,
			cv.confidence,
			cv.summary,
			cv.reasoning,
			cv.scores,
			CASE WHEN cv.llm_run_id IS NULL THEN NULL ELSE cv.llm_run_id::text END,
			cv.created_at
		FROM council_votes cv
		JOIN council_escalations ce ON ce.id = cv.escalation_id
		WHERE ($1 = '' OR cv.proposal_id = $1::uuid)
		  AND ($2 = '' OR ce.status = $2)
		ORDER BY cv.created_at DESC
		LIMIT $3
	`, params.ProposalID, params.Status, params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list council votes: %w", err)
	}
	defer rows.Close()

	out := make([]CouncilVote, 0)
	for rows.Next() {
		var item CouncilVote
		if err := rows.Scan(
			&item.ID,
			&item.EscalationID,
			&item.ProposalID,
			&item.Round,
			&item.CouncilRole,
			&item.ModelProvider,
			&item.ModelName,
			&item.Recommendation,
			&item.Confidence,
			&item.Summary,
			&item.ReasoningJSON,
			&item.ScoresJSON,
			&item.LLMRunID,
			&item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan council vote: %w", err)
		}
		out = append(out, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate council votes: %w", err)
	}

	return out, nil
}

type UpdateCouncilEscalationStatusParams struct {
	EscalationID        string
	Status              string
	Summary             string
	EvidenceJSON        json.RawMessage
	CurrentRound        *int
	FinalRecommendation string
	ResolvedBy          string
}

func (s *Store) UpdateCouncilEscalationStatus(ctx context.Context, params UpdateCouncilEscalationStatusParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE council_escalations
		SET status = $2,
			summary = COALESCE(NULLIF($3, ''), summary),
			evidence = CASE
				WHEN $4::jsonb = '{}'::jsonb THEN evidence
				ELSE $4::jsonb
			END,
			current_round = CASE
				WHEN $5::int IS NULL THEN current_round
				ELSE $5::int
			END,
			final_recommendation = CASE
				WHEN $6 = '' THEN final_recommendation
				ELSE $6
			END,
			resolved_by = CASE
				WHEN $7 = '' THEN resolved_by
				ELSE $7
			END,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, params.EscalationID, params.Status, params.Summary, coalesceJSON(params.EvidenceJSON, json.RawMessage(`{}`)), params.CurrentRound, params.FinalRecommendation, params.ResolvedBy)
	if err != nil {
		return fmt.Errorf("update council escalation status: %w", err)
	}

	return nil
}
