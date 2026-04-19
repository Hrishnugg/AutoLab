package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type WorkspaceSeedContext struct {
	ProposalID           string            `json:"proposal_id"`
	ThreadID             string            `json:"thread_id"`
	ExperimentID         string            `json:"experiment_id,omitempty"`
	ParentExperimentID   string            `json:"parent_experiment_id,omitempty"`
	SourceResearchItemID string            `json:"source_research_item_id,omitempty"`
	ProposalTitle        string            `json:"proposal_title"`
	ProposalSummary      string            `json:"proposal_summary"`
	Hypothesis           string            `json:"hypothesis"`
	SuccessCriteriaJSON  json.RawMessage   `json:"success_criteria_json"`
	SourceTitle          string            `json:"source_title,omitempty"`
	CanonicalURL         string            `json:"canonical_url,omitempty"`
	SourceMetadataJSON   json.RawMessage   `json:"source_metadata_json,omitempty"`
	ObservationMetadata  []json.RawMessage `json:"observation_metadata,omitempty"`
	SourcePDFStorageURI  string            `json:"source_pdf_storage_uri,omitempty"`
	FullText             string            `json:"full_text,omitempty"`
}

func (s *Store) GetWorkspaceSeedContext(ctx context.Context, proposalID string) (WorkspaceSeedContext, bool, error) {
	if s.db == nil {
		return WorkspaceSeedContext{}, false, fmt.Errorf("database not configured")
	}

	var seed WorkspaceSeedContext
	err := s.db.QueryRow(ctx, `
		SELECT
			p.id::text,
			p.thread_id::text,
			COALESCE(exp.id::text, '') AS experiment_id,
			COALESCE(exp.parent_experiment_id::text, '') AS parent_experiment_id,
			COALESCE(p.source_research_item_id::text, '') AS source_research_item_id,
			p.title,
			p.summary,
			p.hypothesis,
			p.success_criteria_json,
			COALESCE(ri.title, '') AS source_title,
			COALESCE(ri.canonical_url, '') AS canonical_url,
			COALESCE(ri.metadata, '{}'::jsonb) AS source_metadata,
			COALESCE(pdf.storage_uri, '') AS pdf_storage_uri,
			COALESCE(ft.extracted_text, '') AS full_text
		FROM proposals p
		LEFT JOIN LATERAL (
			SELECT id, parent_experiment_id
			FROM experiments e
			WHERE e.proposal_id = p.id
			ORDER BY e.updated_at DESC, e.created_at DESC
			LIMIT 1
		) exp ON TRUE
		LEFT JOIN research_items ri ON ri.id = p.source_research_item_id
		LEFT JOIN artifacts pdf
			ON pdf.owner_kind = 'research_item'
		   AND pdf.owner_id = p.source_research_item_id
		   AND pdf.artifact_kind = 'source_pdf'
		LEFT JOIN source_documents ft
			ON ft.research_item_id = p.source_research_item_id
		   AND ft.content_type = 'full_text'
		WHERE p.id = $1::uuid
	`, proposalID).Scan(
		&seed.ProposalID,
		&seed.ThreadID,
		&seed.ExperimentID,
		&seed.ParentExperimentID,
		&seed.SourceResearchItemID,
		&seed.ProposalTitle,
		&seed.ProposalSummary,
		&seed.Hypothesis,
		&seed.SuccessCriteriaJSON,
		&seed.SourceTitle,
		&seed.CanonicalURL,
		&seed.SourceMetadataJSON,
		&seed.SourcePDFStorageURI,
		&seed.FullText,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return WorkspaceSeedContext{}, false, nil
		}
		return WorkspaceSeedContext{}, false, fmt.Errorf("get workspace seed context: %w", err)
	}

	if seed.SourceResearchItemID != "" {
		rows, err := s.db.Query(ctx, `
			SELECT metadata
			FROM research_item_observations
			WHERE research_item_id = $1::uuid
			ORDER BY updated_at DESC, created_at DESC
		`, seed.SourceResearchItemID)
		if err != nil {
			return WorkspaceSeedContext{}, false, fmt.Errorf("list workspace observation metadata: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var metadata json.RawMessage
			if err := rows.Scan(&metadata); err != nil {
				return WorkspaceSeedContext{}, false, fmt.Errorf("scan workspace observation metadata: %w", err)
			}
			seed.ObservationMetadata = append(seed.ObservationMetadata, metadata)
		}
		if err := rows.Err(); err != nil {
			return WorkspaceSeedContext{}, false, fmt.Errorf("iterate workspace observation metadata: %w", err)
		}
	}

	return seed, true, nil
}
