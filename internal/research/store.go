package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

type Store struct {
	db   *pgxpool.Pool
	live *live.Broker
}

var ErrResearchItemNotFound = errors.New("research item not found")
var ErrExperimentNotFound = errors.New("experiment not found")

func NewStore(db *pgxpool.Pool) *Store {
	return &Store{db: db}
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullableStringPtr(value *string) any {
	if value == nil || *value == "" {
		return nil
	}
	return *value
}

func nullableInt(value int) any {
	if value <= 0 {
		return nil
	}
	return value
}

func syncExperimentStatusToLatestRun(ctx context.Context, tx pgx.Tx, experimentID string) error {
	var latestRunStatus *string
	if err := tx.QueryRow(ctx, `
		SELECT status
		FROM experiment_runs
		WHERE experiment_id = $1::uuid
		ORDER BY created_at DESC, updated_at DESC
		LIMIT 1
	`, experimentID).Scan(&latestRunStatus); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("lookup latest experiment run status: %w", err)
	}

	nextStatus := effectiveExperimentStatus("queued", latestRunStatus)
	if _, err := tx.Exec(ctx, `
		UPDATE experiments
		SET status = $2,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, experimentID, nextStatus); err != nil {
		return fmt.Errorf("update experiment status: %w", err)
	}

	return nil
}

func effectiveExperimentStatus(fallback string, latestRunStatus *string) string {
	if latestRunStatus == nil {
		return fallback
	}
	return translateExperimentStatus(*latestRunStatus)
}

func defaultExperimentKind(value string) string {
	switch strings.TrimSpace(value) {
	case "ablation", "follow_up", "rerun":
		return strings.TrimSpace(value)
	default:
		return "primary"
	}
}

func coalesceJSON(value json.RawMessage, fallback json.RawMessage) json.RawMessage {
	if len(value) == 0 {
		return fallback
	}
	return value
}

func translateExperimentStatus(status string) string {
	switch status {
	case "starting", "running":
		return "running"
	case "queued":
		return "queued"
	case "succeeded":
		return "succeeded"
	case "failed", "timed_out":
		return "failed"
	case "cancelled":
		return "cancelled"
	default:
		return "queued"
	}
}

func (s *Store) upsertResearchItem(ctx context.Context, tx pgx.Tx, params UpsertResearchItemParams) (string, error) {
	var id string
	if params.CanonicalKey == "" {
		params.CanonicalKey = fmt.Sprintf("source:%s:%s", params.Source, params.ExternalID)
	}

	err := tx.QueryRow(ctx, `
		SELECT id::text
		FROM research_items
		WHERE source = $1
		  AND external_id = $2
		LIMIT 1
	`, params.Source, params.ExternalID).Scan(&id)
	if err == nil {
		_, err = tx.Exec(ctx, `
			UPDATE research_items
			SET
				kind = $2,
				canonical_key = $3,
				title = $4,
				summary = $5,
				canonical_url = $6,
				published_at = $7,
				domain = $8,
				subdomain = $9,
				authors = $10,
				tags = $11,
				metadata = research_items.metadata || $12
			WHERE id = $1::uuid
		`,
			id,
			params.Kind,
			params.CanonicalKey,
			params.Title,
			params.Summary,
			params.CanonicalURL,
			params.PublishedAt,
			params.Domain,
			params.Subdomain,
			params.AuthorsJSON,
			params.TagsJSON,
			params.MetadataJSON,
		)
		if err != nil {
			return "", fmt.Errorf("update research item by source/external id: %w", err)
		}
		return id, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("lookup research item by source/external id: %w", err)
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO research_items (
			kind,
			source,
			external_id,
			canonical_key,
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
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
		)
		ON CONFLICT (kind, canonical_key)
		WHERE canonical_key <> ''
		DO UPDATE SET
			title = EXCLUDED.title,
			summary = EXCLUDED.summary,
			canonical_url = EXCLUDED.canonical_url,
			published_at = EXCLUDED.published_at,
			status = research_items.status,
			domain = EXCLUDED.domain,
			subdomain = EXCLUDED.subdomain,
			authors = EXCLUDED.authors,
			tags = EXCLUDED.tags,
			metadata = research_items.metadata || EXCLUDED.metadata
		RETURNING id::text
	`,
		params.Kind,
		params.Source,
		params.ExternalID,
		params.CanonicalKey,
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

func (s *Store) upsertResearchObservation(
	ctx context.Context,
	tx pgx.Tx,
	researchItemID string,
	params UpsertResearchObservationParams,
) error {
	params.RunMode = normalizeObservationRunMode(params.RunMode)

	_, err := tx.Exec(ctx, `
		INSERT INTO research_item_observations (
			research_item_id,
			source,
			external_id,
			kind,
			canonical_key,
			query,
			topic_shard,
			run_mode,
			auth_profile,
			allowlist_profile,
			rank_within_source,
			title,
			summary,
			canonical_url,
			published_at,
			authors,
			tags,
			metadata
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18
		)
		ON CONFLICT (source, external_id, topic_shard)
		DO UPDATE SET
			research_item_id = EXCLUDED.research_item_id,
			kind = EXCLUDED.kind,
			canonical_key = EXCLUDED.canonical_key,
			query = EXCLUDED.query,
			topic_shard = EXCLUDED.topic_shard,
			run_mode = EXCLUDED.run_mode,
			auth_profile = EXCLUDED.auth_profile,
			allowlist_profile = EXCLUDED.allowlist_profile,
			rank_within_source = EXCLUDED.rank_within_source,
			title = EXCLUDED.title,
			summary = EXCLUDED.summary,
			canonical_url = EXCLUDED.canonical_url,
			published_at = EXCLUDED.published_at,
			authors = EXCLUDED.authors,
			tags = EXCLUDED.tags,
			metadata = EXCLUDED.metadata,
			last_seen_at = NOW()
	`,
		researchItemID,
		params.Source,
		params.ExternalID,
		params.Kind,
		params.CanonicalKey,
		params.Query,
		params.TopicShard,
		params.RunMode,
		params.AuthProfile,
		params.AllowlistProfile,
		params.RankWithinSource,
		params.Title,
		params.Summary,
		params.CanonicalURL,
		params.PublishedAt,
		params.AuthorsJSON,
		params.TagsJSON,
		params.MetadataJSON,
	)
	if err != nil {
		return fmt.Errorf("upsert research observation: %w", err)
	}

	return nil
}

func normalizeObservationRunMode(runMode string) string {
	switch strings.ToLower(strings.TrimSpace(runMode)) {
	case "interactive_web":
		return "interactive_web"
	default:
		return "api"
	}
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
