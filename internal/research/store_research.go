package research

import (
	"context"
	"errors"
	"fmt"
	"time"

	"encoding/json"
	"github.com/jackc/pgx/v5"
)

type ResearchItem struct {
	ID           string
	Source       string
	ExternalID   string
	Title        string
	Summary      string
	CanonicalURL string
	MetadataJSON json.RawMessage
}

type UpsertResearchItemParams struct {
	Kind         string
	Source       string
	ExternalID   string
	CanonicalKey string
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

type ResearchItemObservation struct {
	ID               string          `json:"id"`
	ResearchItemID   string          `json:"research_item_id"`
	Source           string          `json:"source"`
	ExternalID       string          `json:"external_id"`
	Kind             string          `json:"kind"`
	CanonicalKey     string          `json:"canonical_key"`
	Query            string          `json:"query"`
	TopicShard       string          `json:"topic_shard"`
	RunMode          string          `json:"run_mode"`
	AuthProfile      string          `json:"auth_profile"`
	AllowlistProfile string          `json:"allowlist_profile"`
	RankWithinSource int             `json:"rank_within_source"`
	Title            string          `json:"title"`
	Summary          string          `json:"summary"`
	CanonicalURL     string          `json:"canonical_url"`
	PublishedAt      *time.Time      `json:"published_at,omitempty"`
	Authors          []string        `json:"authors"`
	Tags             []string        `json:"tags"`
	MetadataJSON     json.RawMessage `json:"metadata"`
}


type UpsertResearchObservationParams struct {
	Source           string
	ExternalID       string
	Kind             string
	CanonicalKey     string
	Query            string
	TopicShard       string
	RunMode          string
	AuthProfile      string
	AllowlistProfile string
	RankWithinSource int
	Title            string
	Summary          string
	CanonicalURL     string
	PublishedAt      *time.Time
	AuthorsJSON      json.RawMessage
	TagsJSON         json.RawMessage
	MetadataJSON     json.RawMessage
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
	observation := UpsertResearchObservationParams{
		Source:       item.Source,
		ExternalID:   item.ExternalID,
		Kind:         item.Kind,
		CanonicalKey: item.CanonicalKey,
		Title:        item.Title,
		Summary:      item.Summary,
		CanonicalURL: item.CanonicalURL,
		PublishedAt:  item.PublishedAt,
		AuthorsJSON:  item.AuthorsJSON,
		TagsJSON:     item.TagsJSON,
		MetadataJSON: item.MetadataJSON,
	}
	return s.UpsertObservedResearchItemWithDocument(ctx, item, document, observation)
}

func (s *Store) UpsertObservedResearchItemWithDocument(
	ctx context.Context,
	item UpsertResearchItemParams,
	document UpsertSourceDocumentParams,
	observation UpsertResearchObservationParams,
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
		if err := s.upsertResearchObservation(ctx, tx, itemID, observation); err != nil {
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

func (s *Store) loadObservationsByResearchItem(ctx context.Context, researchItemIDs []string, source string, topicShard string) (map[string][]ResearchItemObservation, error) {
	if len(researchItemIDs) == 0 {
		return map[string][]ResearchItemObservation{}, nil
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			research_item_id::text,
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
		FROM research_item_observations
		WHERE research_item_id::text = ANY($1::text[])
		  AND ($2 = '' OR source = $2)
		  AND ($3 = '' OR topic_shard = $3)
		ORDER BY research_item_id, source, topic_shard, rank_within_source ASC, updated_at DESC
	`, researchItemIDs, source, topicShard)
	if err != nil {
		return nil, fmt.Errorf("load research item observations: %w", err)
	}
	defer rows.Close()

	out := make(map[string][]ResearchItemObservation, len(researchItemIDs))
	for rows.Next() {
		var observation ResearchItemObservation
		var authorsJSON []byte
		var tagsJSON []byte
		if err := rows.Scan(
			&observation.ID,
			&observation.ResearchItemID,
			&observation.Source,
			&observation.ExternalID,
			&observation.Kind,
			&observation.CanonicalKey,
			&observation.Query,
			&observation.TopicShard,
			&observation.RunMode,
			&observation.AuthProfile,
			&observation.AllowlistProfile,
			&observation.RankWithinSource,
			&observation.Title,
			&observation.Summary,
			&observation.CanonicalURL,
			&observation.PublishedAt,
			&authorsJSON,
			&tagsJSON,
			&observation.MetadataJSON,
		); err != nil {
			return nil, fmt.Errorf("scan research item observation: %w", err)
		}
		if len(authorsJSON) > 0 {
			if err := json.Unmarshal(authorsJSON, &observation.Authors); err != nil {
				return nil, fmt.Errorf("unmarshal observation authors: %w", err)
			}
		}
		if len(tagsJSON) > 0 {
			if err := json.Unmarshal(tagsJSON, &observation.Tags); err != nil {
				return nil, fmt.Errorf("unmarshal observation tags: %w", err)
			}
		}
		out[observation.ResearchItemID] = append(out[observation.ResearchItemID], observation)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate research item observations: %w", err)
	}

	return out, nil
}
