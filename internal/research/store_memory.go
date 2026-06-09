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

type MemoryEmbeddingIdentity struct {
	Provider   string
	Model      string
	Dimensions int
	Version    string
}

func (i MemoryEmbeddingIdentity) Validate() error {
	if strings.TrimSpace(i.Provider) == "" {
		return fmt.Errorf("memory embedding provider is required")
	}
	if strings.TrimSpace(i.Model) == "" {
		return fmt.Errorf("memory embedding model is required")
	}
	if i.Dimensions <= 0 {
		return fmt.Errorf("memory embedding dimensions must be positive")
	}
	if strings.TrimSpace(i.Version) == "" {
		return fmt.Errorf("memory embedding version is required")
	}
	return nil
}

type MemoryEmbedCandidateParams struct {
	Limit    int
	Identity MemoryEmbeddingIdentity
}

type MemorySearchParams struct {
	VectorLiteral string
	Limit         int
	Identity      MemoryEmbeddingIdentity
}

type MemoryEmbedCandidate struct {
	SourceDocumentID string
	ResearchItemID   string
	ResearchTitle    string
	ContentType      string
	ExtractedText    string
	Checksum         string
}

type MemoryChunkInput struct {
	ChunkIndex             int
	Content                string
	VectorLiteral          string
	MetadataJSON           json.RawMessage
	EmbeddingProvider      string
	EmbeddingModel         string
	EmbeddingDimensions    int
	EmbeddingVersion       string
	SourceDocumentChecksum string
}

type MemorySearchHit struct {
	ResearchItemID   string  `json:"research_item_id"`
	SourceDocumentID string  `json:"source_document_id"`
	ResearchTitle    string  `json:"research_title"`
	ContentType      string  `json:"content_type"`
	ChunkIndex       int     `json:"chunk_index"`
	Content          string  `json:"content"`
	Score            float64 `json:"score"`
}

type ReportSearchHit struct {
	ReportID      string  `json:"report_id"`
	ThreadID      string  `json:"thread_id"`
	Title         string  `json:"title"`
	Summary       string  `json:"summary"`
	StorageURI    string  `json:"storage_uri"`
	MatchStrength float64 `json:"match_strength"`
}

type ThreadSummary struct {
	ID    string
	Slug  string
	Title string
}

func (s *Store) ListMemoryEmbedCandidates(ctx context.Context, params MemoryEmbedCandidateParams) ([]MemoryEmbedCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 50
	}
	if err := params.Identity.Validate(); err != nil {
		return nil, err
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			sd.id::text,
			sd.research_item_id::text,
			ri.title,
			sd.content_type,
			sd.extracted_text,
			sd.checksum
		FROM source_documents sd
		JOIN research_items ri ON ri.id = sd.research_item_id
		WHERE sd.content_type IN ('abstract', 'full_text')
		  AND sd.extracted_text <> ''
		  AND NOT EXISTS (
			SELECT 1
			FROM memory_chunks mc
			WHERE mc.source_document_id = sd.id
			  AND mc.embedding_provider = $2
			  AND mc.embedding_model = $3
			  AND mc.embedding_dimensions = $4
			  AND mc.embedding_version = $5
			  AND mc.source_document_checksum = sd.checksum
		  )
		ORDER BY sd.created_at ASC
		LIMIT $1
	`,
		params.Limit,
		params.Identity.Provider,
		params.Identity.Model,
		params.Identity.Dimensions,
		params.Identity.Version,
	)
	if err != nil {
		return nil, fmt.Errorf("list memory embed candidates: %w", err)
	}
	defer rows.Close()

	out := make([]MemoryEmbedCandidate, 0)
	for rows.Next() {
		var candidate MemoryEmbedCandidate
		if err := rows.Scan(
			&candidate.SourceDocumentID,
			&candidate.ResearchItemID,
			&candidate.ResearchTitle,
			&candidate.ContentType,
			&candidate.ExtractedText,
			&candidate.Checksum,
		); err != nil {
			return nil, fmt.Errorf("scan memory embed candidate: %w", err)
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate memory embed candidates: %w", err)
	}

	return out, nil
}

func (s *Store) ReplaceMemoryChunks(ctx context.Context, sourceDocumentID, researchItemID string, chunks []MemoryChunkInput) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	if err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			DELETE FROM memory_chunks
			WHERE source_document_id = $1::uuid
		`, sourceDocumentID); err != nil {
			return fmt.Errorf("delete existing memory chunks: %w", err)
		}

		for _, chunk := range chunks {
			if _, err := tx.Exec(ctx, `
				INSERT INTO memory_chunks (
					source_document_id,
					research_item_id,
					chunk_index,
					content,
					embedding,
					metadata,
					embedding_provider,
					embedding_model,
					embedding_dimensions,
					embedding_version,
					source_document_checksum,
					embedded_at
				) VALUES (
					$1::uuid, $2::uuid, $3, $4, $5::vector, $6, $7, $8, $9, $10, $11, NOW()
				)
			`,
				sourceDocumentID,
				researchItemID,
				chunk.ChunkIndex,
				chunk.Content,
				chunk.VectorLiteral,
				chunk.MetadataJSON,
				chunk.EmbeddingProvider,
				chunk.EmbeddingModel,
				chunk.EmbeddingDimensions,
				chunk.EmbeddingVersion,
				chunk.SourceDocumentChecksum,
			); err != nil {
				return fmt.Errorf("insert memory chunk %d: %w", chunk.ChunkIndex, err)
			}
		}

		return nil
	}); err != nil {
		return err
	}

	s.publishLiveUpdate("memory_chunks_replaced", []string{live.TopicMemory, live.TopicResearch})
	return nil
}

func (s *Store) SearchMemoryChunks(ctx context.Context, params MemorySearchParams) ([]MemorySearchHit, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 5
	}
	if err := params.Identity.Validate(); err != nil {
		return nil, err
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			mc.research_item_id::text,
			mc.source_document_id::text,
			ri.title,
			sd.content_type,
			mc.chunk_index,
			mc.content,
			1 - (mc.embedding <=> $1::vector) AS score
		FROM memory_chunks mc
		JOIN research_items ri ON ri.id = mc.research_item_id
		JOIN source_documents sd ON sd.id = mc.source_document_id
		WHERE mc.embedding_provider = $2
		  AND mc.embedding_model = $3
		  AND mc.embedding_dimensions = $4
		  AND mc.embedding_version = $5
		  AND mc.source_document_checksum = sd.checksum
		ORDER BY mc.embedding <=> $1::vector
		LIMIT $6
	`,
		params.VectorLiteral,
		params.Identity.Provider,
		params.Identity.Model,
		params.Identity.Dimensions,
		params.Identity.Version,
		params.Limit,
	)
	if err != nil {
		return nil, fmt.Errorf("search memory chunks: %w", err)
	}
	defer rows.Close()

	out := make([]MemorySearchHit, 0)
	for rows.Next() {
		var hit MemorySearchHit
		if err := rows.Scan(
			&hit.ResearchItemID,
			&hit.SourceDocumentID,
			&hit.ResearchTitle,
			&hit.ContentType,
			&hit.ChunkIndex,
			&hit.Content,
			&hit.Score,
		); err != nil {
			return nil, fmt.Errorf("scan memory search hit: %w", err)
		}
		out = append(out, hit)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate memory search hits: %w", err)
	}

	return out, nil
}

func (s *Store) SearchReports(ctx context.Context, query string, limit int) ([]ReportSearchHit, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		WITH ranked_reports AS (
			SELECT
				id::text,
				thread_id::text,
				title,
				summary,
				storage_uri,
				updated_at,
				ts_rank(
					to_tsvector('simple', regexp_replace(lower(title || ' ' || summary), '[^a-z0-9]+', ' ', 'g')),
					plainto_tsquery('simple', $1)
				) AS match_strength
			FROM reports
			WHERE status = 'published'
			  AND to_tsvector('simple', regexp_replace(lower(title || ' ' || summary), '[^a-z0-9]+', ' ', 'g'))
				@@ plainto_tsquery('simple', $1)
		)
		SELECT
			id::text,
			thread_id::text,
			title,
			summary,
			storage_uri,
			updated_at,
			match_strength
		FROM ranked_reports
		ORDER BY match_strength DESC, updated_at DESC
		LIMIT $2
	`, query, limit)
	if err != nil {
		return nil, fmt.Errorf("search reports: %w", err)
	}
	defer rows.Close()

	out := make([]ReportSearchHit, 0)
	for rows.Next() {
		var hit ReportSearchHit
		var updatedAt time.Time
		if err := rows.Scan(
			&hit.ReportID,
			&hit.ThreadID,
			&hit.Title,
			&hit.Summary,
			&hit.StorageURI,
			&updatedAt,
			&hit.MatchStrength,
		); err != nil {
			return nil, fmt.Errorf("scan report search hit: %w", err)
		}
		out = append(out, hit)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate report search hits: %w", err)
	}

	return out, nil
}

func (s *Store) ListActiveThreads(ctx context.Context, limit int) ([]ThreadSummary, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			slug,
			title
		FROM research_threads
		WHERE status IN ('active', 'paused', 'stalled')
		ORDER BY updated_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list active threads: %w", err)
	}
	defer rows.Close()

	out := make([]ThreadSummary, 0)
	for rows.Next() {
		var thread ThreadSummary
		if err := rows.Scan(&thread.ID, &thread.Slug, &thread.Title); err != nil {
			return nil, fmt.Errorf("scan thread summary: %w", err)
		}
		out = append(out, thread)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active threads: %w", err)
	}

	return out, nil
}
