package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	db *pgxpool.Pool
}

var ErrResearchItemNotFound = errors.New("research item not found")

type ResearchItem struct {
	ID           string
	Source       string
	ExternalID   string
	Title        string
	Summary      string
	CanonicalURL string
	MetadataJSON json.RawMessage
}

type TasteScoreVersion struct {
	ID     string
	Name   string
	Status string
}

type ScoutCandidate struct {
	ID             string
	Source         string
	Title          string
	Summary        string
	Domain         string
	Tags           []string
	HasPDFArtifact bool
	HasFullText    bool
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

type UpsertTasteScoreParams struct {
	TargetKind        string
	TargetID          string
	VersionID         string
	NoveltyScore      float64
	BridgingScore     float64
	TractabilityScore float64
	ImpactScore       float64
	CommunityScore    float64
	StrategicFitScore float64
	FinalScore        float64
	Confidence        float64
	ExplanationJSON   json.RawMessage
	SignalsJSON       json.RawMessage
}

type UpsertArtifactParams struct {
	OwnerKind    string
	OwnerID      string
	ArtifactKind string
	StorageURI   string
	ContentType  string
	Checksum     string
	SizeBytes    int64
	MetadataJSON json.RawMessage
}

type UpsertResearchItemParams struct {
	Kind         string
	Source       string
	ExternalID   string
	Title        string
	Summary      string
	CanonicalURL string
	PublishedAt  *time.Time
	Status       string
	Domain       string
	Subdomain    string
	AuthorsJSON  json.RawMessage
	TagsJSON     json.RawMessage
	MetadataJSON json.RawMessage
}

type UpsertSourceDocumentParams struct {
	ContentType   string
	StorageURI    string
	Checksum      string
	TokenCount    int
	ExtractedText string
	MetadataJSON  json.RawMessage
}

func NewStore(db *pgxpool.Pool) *Store {
	return &Store{db: db}
}

func (s *Store) GetResearchItem(ctx context.Context, researchItemID string) (ResearchItem, error) {
	if s.db == nil {
		return ResearchItem{}, fmt.Errorf("database not configured")
	}

	var item ResearchItem
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			source,
			external_id,
			title,
			summary,
			canonical_url,
			metadata
		FROM research_items
		WHERE id = $1::uuid
	`, researchItemID).Scan(
		&item.ID,
		&item.Source,
		&item.ExternalID,
		&item.Title,
		&item.Summary,
		&item.CanonicalURL,
		&item.MetadataJSON,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ResearchItem{}, ErrResearchItemNotFound
		}
		return ResearchItem{}, fmt.Errorf("get research item: %w", err)
	}

	return item, nil
}

func (s *Store) UpsertResearchItemWithDocument(
	ctx context.Context,
	item UpsertResearchItemParams,
	document UpsertSourceDocumentParams,
) (string, error) {
	if s.db == nil {
		return "", fmt.Errorf("database not configured")
	}

	var researchItemID string

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		itemID, err := s.upsertResearchItem(ctx, tx, item)
		if err != nil {
			return err
		}

		if err := s.upsertSourceDocument(ctx, tx, itemID, document); err != nil {
			return err
		}

		researchItemID = itemID
		return nil
	})
	if err != nil {
		return "", err
	}

	return researchItemID, nil
}

func (s *Store) UpsertSourceDocument(
	ctx context.Context,
	researchItemID string,
	params UpsertSourceDocumentParams,
) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		return s.upsertSourceDocument(ctx, tx, researchItemID, params)
	})
}

func (s *Store) UpsertArtifact(ctx context.Context, params UpsertArtifactParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO artifacts (
			owner_kind,
			owner_id,
			artifact_kind,
			storage_uri,
			content_type,
			checksum,
			size_bytes,
			metadata
		) VALUES (
			$1, $2::uuid, $3, $4, $5, $6, $7, $8
		)
		ON CONFLICT (owner_kind, owner_id, artifact_kind)
		DO UPDATE SET
			storage_uri = EXCLUDED.storage_uri,
			content_type = EXCLUDED.content_type,
			checksum = EXCLUDED.checksum,
			size_bytes = EXCLUDED.size_bytes,
			metadata = EXCLUDED.metadata
	`,
		params.OwnerKind,
		params.OwnerID,
		params.ArtifactKind,
		params.StorageURI,
		params.ContentType,
		params.Checksum,
		params.SizeBytes,
		params.MetadataJSON,
	)
	if err != nil {
		return fmt.Errorf("upsert artifact: %w", err)
	}

	return nil
}

func (s *Store) EnsureTasteScoreVersion(ctx context.Context, name, description string, weightsJSON, normalizationJSON json.RawMessage) (TasteScoreVersion, error) {
	if s.db == nil {
		return TasteScoreVersion{}, fmt.Errorf("database not configured")
	}

	var version TasteScoreVersion
	err := s.db.QueryRow(ctx, `
		INSERT INTO taste_score_versions (
			name,
			description,
			weights,
			normalization,
			status
		) VALUES (
			$1, $2, $3, $4, 'active'
		)
		ON CONFLICT (name)
		DO UPDATE SET
			description = EXCLUDED.description,
			weights = EXCLUDED.weights,
			normalization = EXCLUDED.normalization,
			status = 'active'
		RETURNING id::text, name, status
	`, name, description, weightsJSON, normalizationJSON).Scan(
		&version.ID,
		&version.Name,
		&version.Status,
	)
	if err != nil {
		return TasteScoreVersion{}, fmt.Errorf("ensure taste score version: %w", err)
	}

	return version, nil
}

func (s *Store) UpsertTasteScore(ctx context.Context, params UpsertTasteScoreParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO taste_scores (
			target_kind,
			target_id,
			version_id,
			novelty_score,
			bridging_score,
			tractability_score,
			impact_score,
			community_score,
			strategic_fit_score,
			final_score,
			confidence,
			explanation,
			signals
		) VALUES (
			$1, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
		)
		ON CONFLICT (target_kind, target_id, version_id)
		DO UPDATE SET
			novelty_score = EXCLUDED.novelty_score,
			bridging_score = EXCLUDED.bridging_score,
			tractability_score = EXCLUDED.tractability_score,
			impact_score = EXCLUDED.impact_score,
			community_score = EXCLUDED.community_score,
			strategic_fit_score = EXCLUDED.strategic_fit_score,
			final_score = EXCLUDED.final_score,
			confidence = EXCLUDED.confidence,
			explanation = EXCLUDED.explanation,
			signals = EXCLUDED.signals,
			scored_at = NOW()
	`,
		params.TargetKind,
		params.TargetID,
		params.VersionID,
		params.NoveltyScore,
		params.BridgingScore,
		params.TractabilityScore,
		params.ImpactScore,
		params.CommunityScore,
		params.StrategicFitScore,
		params.FinalScore,
		params.Confidence,
		params.ExplanationJSON,
		params.SignalsJSON,
	)
	if err != nil {
		return fmt.Errorf("upsert taste score: %w", err)
	}

	return nil
}

func (s *Store) ListScoutCandidates(ctx context.Context, limit int) ([]ScoutCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			ri.id::text,
			ri.source,
			ri.title,
			ri.summary,
			ri.domain,
			ri.tags,
			EXISTS (
				SELECT 1 FROM artifacts a
				WHERE a.owner_kind = 'research_item'
				  AND a.owner_id = ri.id
				  AND a.artifact_kind = 'source_pdf'
			) AS has_pdf_artifact,
			EXISTS (
				SELECT 1 FROM source_documents sd
				WHERE sd.research_item_id = ri.id
				  AND sd.content_type = 'full_text'
			) AS has_full_text
		FROM research_items ri
		WHERE ri.status = 'ingested'
		   OR NOT EXISTS (
				SELECT 1
				FROM taste_scores ts
				WHERE ts.target_kind = 'research_item'
				  AND ts.target_id = ri.id
		   )
		ORDER BY ri.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list scout candidates: %w", err)
	}
	defer rows.Close()

	out := make([]ScoutCandidate, 0)
	for rows.Next() {
		var candidate ScoutCandidate
		var tagsJSON []byte
		if err := rows.Scan(
			&candidate.ID,
			&candidate.Source,
			&candidate.Title,
			&candidate.Summary,
			&candidate.Domain,
			&tagsJSON,
			&candidate.HasPDFArtifact,
			&candidate.HasFullText,
		); err != nil {
			return nil, fmt.Errorf("scan scout candidate: %w", err)
		}
		if len(tagsJSON) > 0 {
			if err := json.Unmarshal(tagsJSON, &candidate.Tags); err != nil {
				return nil, fmt.Errorf("unmarshal scout candidate tags: %w", err)
			}
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate scout candidates: %w", err)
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

	return nil
}

func (s *Store) ListScoutFindings(ctx context.Context, limit int) ([]ScoutFinding, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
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
		ORDER BY updated_at DESC
		LIMIT $1
	`, limit)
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

func (s *Store) upsertResearchItem(ctx context.Context, tx pgx.Tx, params UpsertResearchItemParams) (string, error) {
	var id string

	err := tx.QueryRow(ctx, `
		INSERT INTO research_items (
			kind,
			source,
			external_id,
			title,
			summary,
			canonical_url,
			published_at,
			status,
			domain,
			subdomain,
			authors,
			tags,
			metadata
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
		)
		ON CONFLICT (source, external_id)
		DO UPDATE SET
			kind = EXCLUDED.kind,
			title = EXCLUDED.title,
			summary = EXCLUDED.summary,
			canonical_url = EXCLUDED.canonical_url,
			published_at = EXCLUDED.published_at,
			status = research_items.status,
			domain = EXCLUDED.domain,
			subdomain = EXCLUDED.subdomain,
			authors = EXCLUDED.authors,
			tags = EXCLUDED.tags,
			metadata = EXCLUDED.metadata
		RETURNING id::text
	`,
		params.Kind,
		params.Source,
		params.ExternalID,
		params.Title,
		params.Summary,
		params.CanonicalURL,
		params.PublishedAt,
		params.Status,
		params.Domain,
		params.Subdomain,
		params.AuthorsJSON,
		params.TagsJSON,
		params.MetadataJSON,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("upsert research item: %w", err)
	}

	return id, nil
}

func (s *Store) upsertSourceDocument(
	ctx context.Context,
	tx pgx.Tx,
	researchItemID string,
	params UpsertSourceDocumentParams,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO source_documents (
			research_item_id,
			content_type,
			storage_uri,
			checksum,
			token_count,
			extracted_text,
			metadata
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7
		)
		ON CONFLICT (research_item_id, content_type)
		DO UPDATE SET
			storage_uri = EXCLUDED.storage_uri,
			checksum = EXCLUDED.checksum,
			token_count = EXCLUDED.token_count,
			extracted_text = EXCLUDED.extracted_text,
			metadata = EXCLUDED.metadata
	`,
		researchItemID,
		params.ContentType,
		params.StorageURI,
		params.Checksum,
		params.TokenCount,
		params.ExtractedText,
		params.MetadataJSON,
	)
	if err != nil {
		return fmt.Errorf("upsert source document: %w", err)
	}

	return nil
}
