package research

import (
	"context"
	"errors"
	"fmt"
	"time"

	"encoding/json"
	"github.com/jackc/pgx/v5"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

type ScoutCandidate struct {
	ID              string
	Kind            string
	Source          string
	Title           string
	Summary         string
	CanonicalURL    string
	Domain          string
	Tags            []string
	HasPDFArtifact  bool
	PDFStorageURI   string
	HasFullText     bool
	FullTextSnippet string
	Observations    []ResearchItemObservation
}

type ArchitectCandidate struct {
	ResearchItemID      string
	Source              string
	Title               string
	Summary             string
	CanonicalURL        string
	Domain              string
	Tags                []string
	ScoutKey            string
	ScoutRecommendation string
	TasteVersion        string
	TasteScore          float64
	TasteConfidence     float64
	HasPDFArtifact      bool
	PDFStorageURI       string
	HasFullText         bool
	FullTextSnippet     string
}

type ScoutFinding struct {
	ID             string    `json:"id"`
	ResearchItemID string    `json:"research_item_id"`
	ScoutKey       string    `json:"scout_key"`
	ScoutLabel     string    `json:"scout_label"`
	Recommendation string    `json:"recommendation"`
	RelevanceScore float64   `json:"relevance_score"`
	NoveltyScore   float64   `json:"novelty_score"`
	UrgencyScore   float64   `json:"urgency_score"`
	Confidence     float64   `json:"confidence"`
	Rationale      string    `json:"rationale"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type ListScoutCandidatesParams struct {
	Limit      int
	Source     string
	TopicShard string
}


type ListScoutFindingsParams struct {
	Limit      int
	Source     string
	TopicShard string
}


type UpsertScoutFindingParams struct {
	ResearchItemID string
	ScoutKey       string
	ScoutLabel     string
	Recommendation string
	RelevanceScore float64
	NoveltyScore   float64
	UrgencyScore   float64
	Confidence     float64
	Rationale      string
	SignalsJSON    json.RawMessage
}

type Thread struct {
	ID     string
	Slug   string
	Title  string
	Status string
}

type EnsureThreadForResearchItemParams struct {
	ResearchItemID string
	Slug           string
	Title          string
	Goal           string
	Priority       int
	Domain         string
	OwnerKind      string
	OwnerRef       string
	MetadataJSON   json.RawMessage
}

func (s *Store) ListScoutCandidates(ctx context.Context, params ListScoutCandidatesParams) ([]ScoutCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 25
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
		WHERE (
			ri.status = 'ingested'
			OR NOT EXISTS (
				SELECT 1
				FROM taste_scores ts
				WHERE ts.target_kind = 'research_item'
				  AND ts.target_id = ri.id
			)
		)
		  AND (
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
		ORDER BY ri.created_at DESC
		LIMIT $3
	`, params.Source, params.TopicShard, params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list scout candidates: %w", err)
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
			return nil, fmt.Errorf("scan scout candidate: %w", err)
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
		return nil, fmt.Errorf("iterate scout candidates: %w", err)
	}

	observationsByItem, err := s.loadObservationsByResearchItem(ctx, itemIDs, params.Source, params.TopicShard)
	if err != nil {
		return nil, err
	}
	for index := range out {
		out[index].Observations = observationsByItem[out[index].ID]
	}

	return out, nil
}

func (s *Store) ListArchitectCandidates(ctx context.Context, limit int) ([]ArchitectCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			ri.id::text,
			ri.source,
			ri.title,
			ri.summary,
			ri.canonical_url,
			ri.domain,
			ri.tags,
			sf.scout_key,
			sf.recommendation,
			COALESCE(ts.version_name, '') AS taste_version,
			COALESCE(ts.final_score, 0) AS taste_score,
			COALESCE(ts.confidence, 0) AS taste_confidence,
			COALESCE(pdf.storage_uri, '') AS pdf_storage_uri,
			(pdf.storage_uri IS NOT NULL) AS has_pdf_artifact,
			(ft.extracted_text IS NOT NULL) AS has_full_text,
			LEFT(COALESCE(ft.extracted_text, ''), 12000) AS full_text_snippet
		FROM research_items ri
		JOIN LATERAL (
			SELECT scout_key, recommendation
			FROM scout_findings sf
			WHERE sf.research_item_id = ri.id
			  AND sf.scout_key = 'merged__all'
			ORDER BY sf.updated_at DESC
			LIMIT 1
		) sf ON TRUE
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
		LEFT JOIN LATERAL (
			SELECT tsv.name AS version_name, ts.final_score, ts.confidence
			FROM taste_scores ts
			JOIN taste_score_versions tsv ON tsv.id = ts.version_id
			WHERE ts.target_kind = 'research_item'
			  AND ts.target_id = ri.id
			ORDER BY ts.scored_at DESC
			LIMIT 1
		) ts ON TRUE
		WHERE sf.recommendation = 'propose'
		  AND NOT EXISTS (
			SELECT 1
			FROM proposals p
			WHERE p.source_research_item_id = ri.id
			  AND p.status IN ('draft', 'under_review', 'revision_requested', 'council_required', 'human_gate_required', 'approved', 'scheduled')
		  )
		ORDER BY
			COALESCE(ts.final_score, 0) DESC,
			ri.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list architect candidates: %w", err)
	}
	defer rows.Close()

	out := make([]ArchitectCandidate, 0)
	for rows.Next() {
		var candidate ArchitectCandidate
		var tagsJSON []byte
		if err := rows.Scan(
			&candidate.ResearchItemID,
			&candidate.Source,
			&candidate.Title,
			&candidate.Summary,
			&candidate.CanonicalURL,
			&candidate.Domain,
			&tagsJSON,
			&candidate.ScoutKey,
			&candidate.ScoutRecommendation,
			&candidate.TasteVersion,
			&candidate.TasteScore,
			&candidate.TasteConfidence,
			&candidate.PDFStorageURI,
			&candidate.HasPDFArtifact,
			&candidate.HasFullText,
			&candidate.FullTextSnippet,
		); err != nil {
			return nil, fmt.Errorf("scan architect candidate: %w", err)
		}
		if len(tagsJSON) > 0 {
			if err := json.Unmarshal(tagsJSON, &candidate.Tags); err != nil {
				return nil, fmt.Errorf("unmarshal architect candidate tags: %w", err)
			}
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate architect candidates: %w", err)
	}

	return out, nil
}

func (s *Store) UpsertScoutFinding(ctx context.Context, params UpsertScoutFindingParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		WITH upserted AS (
			INSERT INTO scout_findings (
				research_item_id,
				scout_key,
				scout_label,
				recommendation,
				relevance_score,
				novelty_score,
				urgency_score,
				confidence,
				rationale,
				signals
			) VALUES (
				$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10
			)
			ON CONFLICT (research_item_id, scout_key)
			DO UPDATE SET
				scout_label = EXCLUDED.scout_label,
				recommendation = EXCLUDED.recommendation,
				relevance_score = EXCLUDED.relevance_score,
				novelty_score = EXCLUDED.novelty_score,
				urgency_score = EXCLUDED.urgency_score,
				confidence = EXCLUDED.confidence,
				rationale = EXCLUDED.rationale,
				signals = EXCLUDED.signals
			RETURNING research_item_id
		)
		UPDATE research_items
		SET status = 'triaged'
		WHERE id IN (SELECT research_item_id FROM upserted)
	`,
		params.ResearchItemID,
		params.ScoutKey,
		params.ScoutLabel,
		params.Recommendation,
		params.RelevanceScore,
		params.NoveltyScore,
		params.UrgencyScore,
		params.Confidence,
		params.Rationale,
		params.SignalsJSON,
	)
	if err != nil {
		return fmt.Errorf("upsert scout finding: %w", err)
	}

	s.publishLiveUpdate("scout_finding_updated", []string{live.TopicResearch, live.TopicDiscovery, live.TopicControlPlane})
	return nil
}

func (s *Store) ListScoutFindings(ctx context.Context, params ListScoutFindingsParams) ([]ScoutFinding, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 25
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			research_item_id::text,
			scout_key,
			scout_label,
			recommendation,
			relevance_score,
			novelty_score,
			urgency_score,
			confidence,
			rationale,
			created_at,
			updated_at
		FROM scout_findings
		WHERE (
			$1 = ''
			OR COALESCE(signals->>'source', '') = $1
		)
		  AND (
			$2 = ''
			OR COALESCE(signals->>'topic_shard', '') = $2
		)
		ORDER BY updated_at DESC
		LIMIT $3
	`, params.Source, params.TopicShard, params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list scout findings: %w", err)
	}
	defer rows.Close()

	out := make([]ScoutFinding, 0)
	for rows.Next() {
		var finding ScoutFinding
		if err := rows.Scan(
			&finding.ID,
			&finding.ResearchItemID,
			&finding.ScoutKey,
			&finding.ScoutLabel,
			&finding.Recommendation,
			&finding.RelevanceScore,
			&finding.NoveltyScore,
			&finding.UrgencyScore,
			&finding.Confidence,
			&finding.Rationale,
			&finding.CreatedAt,
			&finding.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan scout finding: %w", err)
		}
		out = append(out, finding)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate scout findings: %w", err)
	}

	return out, nil
}

func (s *Store) EnsureThreadForResearchItem(ctx context.Context, params EnsureThreadForResearchItemParams) (Thread, bool, error) {
	if s.db == nil {
		return Thread{}, false, fmt.Errorf("database not configured")
	}

	var thread Thread
	var created bool

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT
				rt.id::text,
				rt.slug,
				rt.title,
				rt.status
			FROM research_threads rt
			JOIN thread_items ti ON ti.thread_id = rt.id
			WHERE ti.research_item_id = $1::uuid
			  AND ti.relationship = 'seed'
			ORDER BY rt.created_at DESC
			LIMIT 1
		`, params.ResearchItemID).Scan(
			&thread.ID,
			&thread.Slug,
			&thread.Title,
			&thread.Status,
		)
		switch {
		case err == nil:
			if _, err := tx.Exec(ctx, `
				UPDATE research_items
				SET status = 'threaded'
				WHERE id = $1::uuid
				  AND status <> 'archived'
			`, params.ResearchItemID); err != nil {
				return fmt.Errorf("update research item status: %w", err)
			}
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("lookup existing thread: %w", err)
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO research_threads (
				slug,
				title,
				goal,
				status,
				priority,
				domain,
				owner_kind,
				owner_ref,
				metadata
			) VALUES (
				$1, $2, $3, 'active', $4, $5, $6, $7, $8
			)
			RETURNING id::text, slug, title, status
		`,
			params.Slug,
			params.Title,
			params.Goal,
			params.Priority,
			params.Domain,
			params.OwnerKind,
			params.OwnerRef,
			params.MetadataJSON,
		).Scan(
			&thread.ID,
			&thread.Slug,
			&thread.Title,
			&thread.Status,
		)
		if err != nil {
			return fmt.Errorf("insert research thread: %w", err)
		}

		created = true

		if _, err := tx.Exec(ctx, `
			INSERT INTO thread_items (
				thread_id,
				research_item_id,
				relationship
			) VALUES (
				$1::uuid, $2::uuid, 'seed'
			)
			ON CONFLICT DO NOTHING
		`, thread.ID, params.ResearchItemID); err != nil {
			return fmt.Errorf("insert thread item: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE research_items
			SET status = 'threaded'
			WHERE id = $1::uuid
			  AND status <> 'archived'
		`, params.ResearchItemID); err != nil {
			return fmt.Errorf("update research item status: %w", err)
		}

		return nil
	})
	if err != nil {
		return Thread{}, false, err
	}

	return thread, created, nil
}
