package research

import (
	"context"
	"fmt"
	"strings"
	"time"

	"encoding/json"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

type DiscoveryEntry struct {
	ID              string    `json:"id"`
	ThreadID        *string   `json:"thread_id"`
	ProposalID      *string   `json:"proposal_id"`
	ExperimentRunID *string   `json:"experiment_run_id"`
	SourceWorkflow  string    `json:"source_workflow"`
	EntryType       string    `json:"entry_type"`
	Title           string    `json:"title"`
	Body            string    `json:"body"`
	CreatedAt       time.Time `json:"created_at"`
}

type ListDiscoveryEntriesParams struct {
	Limit           int
	SourceWorkflow  string
	EntryType       string
	ThreadID        string
	ProposalID      string
	ExperimentRunID string
}

type InsertDiscoveryEntryParams struct {
	ThreadID        *string
	ProposalID      *string
	ExperimentRunID *string
	SourceWorkflow  string
	EntryType       string
	Title           string
	Body            string
	PayloadJSON     json.RawMessage
}

func (s *Store) InsertDiscoveryEntry(ctx context.Context, params InsertDiscoveryEntryParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO discovery_entries (
			thread_id,
			proposal_id,
			experiment_run_id,
			source_workflow,
			entry_type,
			title,
			body,
			payload
		) VALUES (
			$1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8
		)
	`,
		nullableStringPtr(params.ThreadID),
		nullableStringPtr(params.ProposalID),
		nullableStringPtr(params.ExperimentRunID),
		params.SourceWorkflow,
		params.EntryType,
		params.Title,
		params.Body,
		params.PayloadJSON,
	)
	if err != nil {
		return fmt.Errorf("insert discovery entry: %w", err)
	}

	refs := make([]live.Ref, 0, 2)
	if params.ThreadID != nil && strings.TrimSpace(*params.ThreadID) != "" {
		refs = append(refs, live.Ref{Kind: live.RefThread, ID: strings.TrimSpace(*params.ThreadID)})
	}
	if params.ProposalID != nil && strings.TrimSpace(*params.ProposalID) != "" {
		refs = append(refs, live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(*params.ProposalID)})
	}
	s.publishLiveUpdate("discovery_entry_created", []string{live.TopicDiscovery, live.TopicResearch, live.TopicControlPlane}, refs...)
	return nil
}

func (s *Store) ListDiscoveryEntries(ctx context.Context, params ListDiscoveryEntriesParams) ([]DiscoveryEntry, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	limit := params.Limit
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}

	clauses := []string{"1=1"}
	args := make([]any, 0, 6)
	if value := strings.TrimSpace(params.SourceWorkflow); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("source_workflow = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.EntryType); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("entry_type = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.ThreadID); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("thread_id = $%d::uuid", len(args)))
	}
	if value := strings.TrimSpace(params.ProposalID); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("proposal_id = $%d::uuid", len(args)))
	}
	if value := strings.TrimSpace(params.ExperimentRunID); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("experiment_run_id = $%d::uuid", len(args)))
	}

	args = append(args, limit)
	rows, err := s.db.Query(ctx, fmt.Sprintf(`
		SELECT
			id::text,
			CASE WHEN thread_id IS NULL THEN NULL ELSE thread_id::text END,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			CASE WHEN experiment_run_id IS NULL THEN NULL ELSE experiment_run_id::text END,
			source_workflow,
			entry_type,
			title,
			body,
			created_at
		FROM discovery_entries
		WHERE %s
		ORDER BY created_at DESC
		LIMIT $%d
	`, strings.Join(clauses, " AND "), len(args)), args...)
	if err != nil {
		return nil, fmt.Errorf("list discovery entries: %w", err)
	}
	defer rows.Close()

	out := make([]DiscoveryEntry, 0)
	for rows.Next() {
		var entry DiscoveryEntry
		if err := rows.Scan(
			&entry.ID,
			&entry.ThreadID,
			&entry.ProposalID,
			&entry.ExperimentRunID,
			&entry.SourceWorkflow,
			&entry.EntryType,
			&entry.Title,
			&entry.Body,
			&entry.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan discovery entry: %w", err)
		}
		out = append(out, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate discovery entries: %w", err)
	}

	return out, nil
}
