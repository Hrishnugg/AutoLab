package research

import (
	"context"
	"fmt"
	"time"

	"encoding/json"
	"github.com/jackc/pgx/v5"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

type Manifest struct {
	ID          string          `json:"id"`
	Scope       string          `json:"scope"`
	ThreadID    *string         `json:"thread_id"`
	ProposalID  *string         `json:"proposal_id"`
	Version     int             `json:"version"`
	Status      string          `json:"status"`
	Summary     string          `json:"summary"`
	StorageURI  string          `json:"storage_uri"`
	PayloadJSON json.RawMessage `json:"payload"`
	CreatedAt   time.Time       `json:"created_at"`
}

type CreateManifestParams struct {
	Scope          string
	ThreadID       *string
	ProposalID     *string
	Version        int
	Status         string
	Summary        string
	StorageURI     string
	PayloadJSON    json.RawMessage
	SourceRefsJSON json.RawMessage
	MetadataJSON   json.RawMessage
}

func (s *Store) NextManifestVersion(ctx context.Context, scope string, threadID, proposalID *string) (int, error) {
	if s.db == nil {
		return 0, fmt.Errorf("database not configured")
	}

	var nextVersion int
	err := s.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(version), 0) + 1
		FROM manifests
		WHERE scope = $1
		  AND thread_id IS NOT DISTINCT FROM $2::uuid
		  AND proposal_id IS NOT DISTINCT FROM $3::uuid
	`, scope, nullableStringPtr(threadID), nullableStringPtr(proposalID)).Scan(&nextVersion)
	if err != nil {
		return 0, fmt.Errorf("next manifest version: %w", err)
	}

	return nextVersion, nil
}

func (s *Store) CreateManifest(ctx context.Context, params CreateManifestParams) (Manifest, error) {
	if s.db == nil {
		return Manifest{}, fmt.Errorf("database not configured")
	}

	var manifest Manifest
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO manifests (
				thread_id,
				proposal_id,
				scope,
				version,
				status,
				summary,
				storage_uri,
				payload,
				source_refs,
				metadata
			) VALUES (
				$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10
			)
			RETURNING
				id::text,
				scope,
				CASE WHEN thread_id IS NULL THEN NULL ELSE thread_id::text END,
				CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
				version,
				status,
				summary,
				storage_uri,
				payload,
				created_at
		`,
			nullableStringPtr(params.ThreadID),
			nullableStringPtr(params.ProposalID),
			params.Scope,
			params.Version,
			params.Status,
			params.Summary,
			params.StorageURI,
			coalesceJSON(params.PayloadJSON, json.RawMessage(`{}`)),
			params.SourceRefsJSON,
			params.MetadataJSON,
		).Scan(
			&manifest.ID,
			&manifest.Scope,
			&manifest.ThreadID,
			&manifest.ProposalID,
			&manifest.Version,
			&manifest.Status,
			&manifest.Summary,
			&manifest.StorageURI,
			&manifest.PayloadJSON,
			&manifest.CreatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert manifest: %w", err)
		}

		if params.Scope == "thread" && params.ThreadID != nil && *params.ThreadID != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE research_threads
				SET current_manifest_id = $2::uuid,
					updated_at = NOW()
				WHERE id = $1::uuid
			`, *params.ThreadID, manifest.ID); err != nil {
				return fmt.Errorf("update thread current manifest: %w", err)
			}
		}
		if params.Scope == "proposal" && params.ProposalID != nil && *params.ProposalID != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE proposals
				SET current_manifest_id = $2::uuid,
					updated_at = NOW()
				WHERE id = $1::uuid
			`, *params.ProposalID, manifest.ID); err != nil {
				return fmt.Errorf("update proposal current manifest: %w", err)
			}
		}

		return nil
	})
	if err != nil {
		return Manifest{}, err
	}

	s.publishLiveUpdate("manifest_published", []string{live.TopicManifests, live.TopicControlPlane}, manifestLiveRefs(manifest)...)
	return manifest, nil
}
