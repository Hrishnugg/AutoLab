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

type UpsertCouncilEscalationParams struct {
	ProposalID          string
	Route               string
	Status              string
	ReasonsJSON         json.RawMessage
	Summary             string
	EvidenceJSON        json.RawMessage
	CurrentRound        int
	FinalRecommendation string
	ResolvedBy          string
}

type CouncilEscalation struct {
	ID                  string          `json:"id"`
	ProposalID          string          `json:"proposal_id"`
	Route               string          `json:"route"`
	Status              string          `json:"status"`
	ReasonsJSON         json.RawMessage `json:"reasons"`
	Summary             string          `json:"summary"`
	EvidenceJSON        json.RawMessage `json:"evidence"`
	CurrentRound        int             `json:"current_round"`
	FinalRecommendation string          `json:"final_recommendation"`
	ResolvedBy          string          `json:"resolved_by"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
}

type ListCouncilEscalationsParams struct {
	Limit      int
	ProposalID string
	Status     string
}

type ResolveCouncilEscalationParams struct {
	EscalationID string
	Decision     string
	Summary      string
	EvidenceJSON json.RawMessage
	ResolvedBy   string
}

func (s *Store) UpsertCouncilEscalation(ctx context.Context, params UpsertCouncilEscalationParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	if params.Status == "" {
		params.Status = "pending"
	}
	if params.CurrentRound < 0 {
		params.CurrentRound = 0
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO council_escalations (
			proposal_id,
			route,
			status,
			reasons,
			summary,
			evidence,
			current_round,
			final_recommendation,
			resolved_by
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9
		)
		ON CONFLICT (proposal_id, status)
		DO UPDATE SET
			route = EXCLUDED.route,
			reasons = EXCLUDED.reasons,
			summary = EXCLUDED.summary,
			evidence = EXCLUDED.evidence,
			current_round = EXCLUDED.current_round,
			final_recommendation = EXCLUDED.final_recommendation,
			resolved_by = EXCLUDED.resolved_by,
			updated_at = NOW()
	`, params.ProposalID, params.Route, params.Status, coalesceJSON(params.ReasonsJSON, json.RawMessage(`[]`)), params.Summary, coalesceJSON(params.EvidenceJSON, json.RawMessage(`{}`)), params.CurrentRound, params.FinalRecommendation, params.ResolvedBy)
	if err != nil {
		return fmt.Errorf("upsert council escalation: %w", err)
	}

	s.publishLiveUpdate("council_escalation_updated", []string{live.TopicCouncil, live.TopicProposals, live.TopicControlPlane}, live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(params.ProposalID)})
	return nil
}

func (s *Store) ListCouncilEscalations(ctx context.Context, params ListCouncilEscalationsParams) ([]CouncilEscalation, error) {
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
			route,
			status,
			reasons,
			summary,
			evidence,
			current_round,
			final_recommendation,
			resolved_by,
			created_at,
			updated_at
		FROM council_escalations
		WHERE ($1 = '' OR proposal_id = $1::uuid)
		  AND ($2 = '' OR status = $2)
		ORDER BY updated_at DESC, created_at DESC
		LIMIT $3
	`, params.ProposalID, params.Status, params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list council escalations: %w", err)
	}
	defer rows.Close()

	out := make([]CouncilEscalation, 0)
	for rows.Next() {
		var item CouncilEscalation
		if err := rows.Scan(
			&item.ID,
			&item.ProposalID,
			&item.Route,
			&item.Status,
			&item.ReasonsJSON,
			&item.Summary,
			&item.EvidenceJSON,
			&item.CurrentRound,
			&item.FinalRecommendation,
			&item.ResolvedBy,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan council escalation: %w", err)
		}
		out = append(out, item)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate council escalations: %w", err)
	}

	return out, nil
}

func (s *Store) ResolveCouncilEscalationByHuman(ctx context.Context, params ResolveCouncilEscalationParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	params.Decision = strings.ToLower(strings.TrimSpace(params.Decision))
	if params.ResolvedBy == "" {
		params.ResolvedBy = "human"
	}

	var proposalID string
	if err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT proposal_id::text
			FROM council_escalations
			WHERE id = $1::uuid
		`, params.EscalationID).Scan(&proposalID)
		if err != nil {
			return fmt.Errorf("lookup council escalation proposal: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE council_escalations
			SET status = 'resolved',
				summary = COALESCE(NULLIF($2, ''), summary),
				evidence = CASE
					WHEN $3::jsonb = '{}'::jsonb THEN evidence
					ELSE $3::jsonb
				END,
				final_recommendation = $4,
				resolved_by = $5,
				updated_at = NOW()
			WHERE id = $1::uuid
		`, params.EscalationID, params.Summary, coalesceJSON(params.EvidenceJSON, json.RawMessage(`{}`)), params.Decision, params.ResolvedBy); err != nil {
			return fmt.Errorf("update council escalation resolution: %w", err)
		}

		switch params.Decision {
		case "approve":
			if _, err := tx.Exec(ctx, `
				UPDATE proposals
				SET status = 'approved',
					approved_by = $2,
					updated_at = NOW()
				WHERE id = $1::uuid
			`, proposalID, params.ResolvedBy); err != nil {
				return fmt.Errorf("approve proposal from council gate: %w", err)
			}
		case "reject":
			if _, err := tx.Exec(ctx, `
				UPDATE proposals
				SET status = 'rejected',
					updated_at = NOW()
				WHERE id = $1::uuid
			`, proposalID); err != nil {
				return fmt.Errorf("reject proposal from council gate: %w", err)
			}
		default:
			if _, err := tx.Exec(ctx, `
				UPDATE proposals
				SET status = 'revision_requested',
					updated_at = NOW()
				WHERE id = $1::uuid
			`, proposalID); err != nil {
				return fmt.Errorf("revise proposal from council gate: %w", err)
			}
		}

		return nil
	}); err != nil {
		return err
	}

	if strings.TrimSpace(proposalID) != "" {
		s.publishLiveUpdate("council_escalation_resolved", []string{live.TopicCouncil, live.TopicProposals, live.TopicControlPlane}, live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(proposalID)})
	}
	return nil
}
