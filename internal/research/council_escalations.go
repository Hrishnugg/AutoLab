package research

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

type UpsertCouncilEscalationParams struct {
	ProposalID   string
	Route        string
	Status       string
	ReasonsJSON  json.RawMessage
	Summary      string
	EvidenceJSON json.RawMessage
}

type CouncilEscalation struct {
	ID           string          `json:"id"`
	ProposalID   string          `json:"proposal_id"`
	Route        string          `json:"route"`
	Status       string          `json:"status"`
	ReasonsJSON  json.RawMessage `json:"reasons"`
	Summary      string          `json:"summary"`
	EvidenceJSON json.RawMessage `json:"evidence"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

func (s *Store) UpsertCouncilEscalation(ctx context.Context, params UpsertCouncilEscalationParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	if params.Status == "" {
		params.Status = "pending"
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO council_escalations (
			proposal_id,
			route,
			status,
			reasons,
			summary,
			evidence
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6
		)
		ON CONFLICT (proposal_id, status)
		DO UPDATE SET
			route = EXCLUDED.route,
			reasons = EXCLUDED.reasons,
			summary = EXCLUDED.summary,
			evidence = EXCLUDED.evidence,
			updated_at = NOW()
	`, params.ProposalID, params.Route, params.Status, coalesceJSON(params.ReasonsJSON, json.RawMessage(`[]`)), params.Summary, coalesceJSON(params.EvidenceJSON, json.RawMessage(`{}`)))
	if err != nil {
		return fmt.Errorf("upsert council escalation: %w", err)
	}

	return nil
}

func (s *Store) ListCouncilEscalations(ctx context.Context, limit int) ([]CouncilEscalation, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 20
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
			created_at,
			updated_at
		FROM council_escalations
		ORDER BY updated_at DESC, created_at DESC
		LIMIT $1
	`, limit)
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
