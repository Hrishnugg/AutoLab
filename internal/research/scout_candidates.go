package research

import (
	"context"
	"encoding/json"
	"fmt"
)

func (s *Store) ListScoutCandidatesByIDs(ctx context.Context, ids []string, source string, topicShard string) ([]ScoutCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if len(ids) == 0 {
		return []ScoutCandidate{}, nil
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			ri.id::text,
			ri.kind,
			ri.source,
			ri.title,
			ri.summary,
			ri.canonical_url,
			ri.domain,
			ri.tags,
			COALESCE(pdf.storage_uri, '') AS pdf_storage_uri,
			(pdf.storage_uri IS NOT NULL) AS has_pdf_artifact,
			(ft.extracted_text IS NOT NULL) AS has_full_text,
			LEFT(COALESCE(ft.extracted_text, ''), 12000) AS full_text_snippet
		FROM research_items ri
		LEFT JOIN LATERAL (
			SELECT storage_uri
			FROM artifacts a
			WHERE a.owner_kind = 'research_item'
			  AND a.owner_id = ri.id
			  AND a.artifact_kind = 'source_pdf'
			ORDER BY a.created_at DESC
			LIMIT 1
		) pdf ON TRUE
		LEFT JOIN LATERAL (
			SELECT extracted_text
			FROM source_documents sd
			WHERE sd.research_item_id = ri.id
			  AND sd.content_type = 'full_text'
			ORDER BY sd.created_at DESC
			LIMIT 1
		) ft ON TRUE
		WHERE ri.id::text = ANY($1::text[])
		ORDER BY ri.created_at DESC
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("list scout candidates by ids: %w", err)
	}
	defer rows.Close()

	out := make([]ScoutCandidate, 0, len(ids))
	itemIDs := make([]string, 0, len(ids))
	for rows.Next() {
		var candidate ScoutCandidate
		var tagsJSON []byte
		if err := rows.Scan(
			&candidate.ID,
			&candidate.Kind,
			&candidate.Source,
			&candidate.Title,
			&candidate.Summary,
			&candidate.CanonicalURL,
			&candidate.Domain,
			&tagsJSON,
			&candidate.PDFStorageURI,
			&candidate.HasPDFArtifact,
			&candidate.HasFullText,
			&candidate.FullTextSnippet,
		); err != nil {
			return nil, fmt.Errorf("scan scout candidate by ids: %w", err)
		}
		if len(tagsJSON) > 0 {
			if err := json.Unmarshal(tagsJSON, &candidate.Tags); err != nil {
				return nil, fmt.Errorf("unmarshal scout candidate tags: %w", err)
			}
		}
		out = append(out, candidate)
		itemIDs = append(itemIDs, candidate.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate scout candidates by ids: %w", err)
	}

	observationsByItem, err := s.loadObservationsByResearchItem(ctx, itemIDs, source, topicShard)
	if err != nil {
		return nil, err
	}
	for index := range out {
		out[index].Observations = observationsByItem[out[index].ID]
	}

	return out, nil
}

func (s *Store) ListMergeCandidates(ctx context.Context, params ListScoutCandidatesParams) ([]ScoutCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 25
	}
	source := params.Source
	topicShard := params.TopicShard

	rows, err := s.db.Query(ctx, `
		SELECT
			ri.id::text,
			ri.kind,
			ri.source,
			ri.title,
			ri.summary,
			ri.canonical_url,
			ri.domain,
			ri.tags,
			COALESCE(pdf.storage_uri, '') AS pdf_storage_uri,
			(pdf.storage_uri IS NOT NULL) AS has_pdf_artifact,
			(ft.extracted_text IS NOT NULL) AS has_full_text,
			LEFT(COALESCE(ft.extracted_text, ''), 12000) AS full_text_snippet
		FROM research_items ri
		LEFT JOIN LATERAL (
			SELECT storage_uri
			FROM artifacts a
			WHERE a.owner_kind = 'research_item'
			  AND a.owner_id = ri.id
			  AND a.artifact_kind = 'source_pdf'
			ORDER BY a.created_at DESC
			LIMIT 1
		) pdf ON TRUE
		LEFT JOIN LATERAL (
			SELECT extracted_text
			FROM source_documents sd
			WHERE sd.research_item_id = ri.id
			  AND sd.content_type = 'full_text'
			ORDER BY sd.created_at DESC
			LIMIT 1
		) ft ON TRUE
		WHERE (
			$1 = ''
			OR EXISTS (
				SELECT 1
				FROM research_item_observations rio
				WHERE rio.research_item_id = ri.id
				  AND rio.source = $1
			)
		)
		  AND (
			$2 = ''
			OR EXISTS (
				SELECT 1
				FROM research_item_observations rio
				WHERE rio.research_item_id = ri.id
				  AND rio.topic_shard = $2
			)
		  )
		ORDER BY ri.updated_at DESC, ri.created_at DESC
		LIMIT $3
	`, source, topicShard, params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list merge candidates: %w", err)
	}
	defer rows.Close()

	out := make([]ScoutCandidate, 0)
	itemIDs := make([]string, 0)
	for rows.Next() {
		var candidate ScoutCandidate
		var tagsJSON []byte
		if err := rows.Scan(
			&candidate.ID,
			&candidate.Kind,
			&candidate.Source,
			&candidate.Title,
			&candidate.Summary,
			&candidate.CanonicalURL,
			&candidate.Domain,
			&tagsJSON,
			&candidate.PDFStorageURI,
			&candidate.HasPDFArtifact,
			&candidate.HasFullText,
			&candidate.FullTextSnippet,
		); err != nil {
			return nil, fmt.Errorf("scan merge candidate: %w", err)
		}
		if len(tagsJSON) > 0 {
			if err := json.Unmarshal(tagsJSON, &candidate.Tags); err != nil {
				return nil, fmt.Errorf("unmarshal merge candidate tags: %w", err)
			}
		}
		out = append(out, candidate)
		itemIDs = append(itemIDs, candidate.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate merge candidates: %w", err)
	}

	observationsByItem, err := s.loadObservationsByResearchItem(ctx, itemIDs, source, topicShard)
	if err != nil {
		return nil, err
	}
	for index := range out {
		out[index].Observations = observationsByItem[out[index].ID]
	}

	return out, nil
}
