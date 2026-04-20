package research

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type EngineerToolCall struct {
	ID                string          `json:"id"`
	IterationID       string          `json:"iteration_id"`
	OpencodeMessageID string          `json:"opencode_message_id"`
	OpencodePartID    string          `json:"opencode_part_id"`
	ToolName          string          `json:"tool_name"`
	ToolSource        string          `json:"tool_source"`
	Status            string          `json:"status"`
	InputJSON         json.RawMessage `json:"input_json"`
	OutputTruncated   string          `json:"output_truncated"`
	OutputBytesTotal  int64           `json:"output_bytes_total"`
	ErrorMessage      string          `json:"error_message"`
	DurationMS        int             `json:"duration_ms"`
	StartedAt         time.Time       `json:"started_at"`
	FinishedAt        *time.Time      `json:"finished_at,omitempty"`
}

type UpsertEngineerToolCallParams struct {
	IterationID       string
	OpencodeMessageID string
	OpencodePartID    string
	ToolName          string
	ToolSource        string
	Status            string
	InputJSON         json.RawMessage
	OutputTruncated   string
	OutputBytesTotal  int64
	ErrorMessage      string
	DurationMS        int
	StartedAt         *time.Time
	FinishedAt        *time.Time
}

type AddEngineerIterationUsageParams struct {
	ID        string
	TokensIn  int64
	TokensOut int64
	CostCents int64
	TurnCount int
}

func defaultEngineerToolSource(value string) string {
	switch strings.TrimSpace(value) {
	case "mcp_autolab", "mcp_other":
		return strings.TrimSpace(value)
	default:
		return "builtin"
	}
}

func defaultEngineerToolStatus(value string) string {
	switch strings.TrimSpace(value) {
	case "pending", "running", "completed", "error":
		return strings.TrimSpace(value)
	default:
		return "pending"
	}
}

func isEngineerToolTerminal(status string) bool {
	switch strings.TrimSpace(status) {
	case "completed", "error":
		return true
	default:
		return false
	}
}

func (s *Store) AddEngineerIterationUsage(ctx context.Context, params AddEngineerIterationUsageParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE engineer_iterations
		SET tokens_in = tokens_in + $2,
			tokens_out = tokens_out + $3,
			cost_cents = cost_cents + $4,
			turn_count = turn_count + $5,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, params.ID, params.TokensIn, params.TokensOut, params.CostCents, params.TurnCount)
	if err != nil {
		return fmt.Errorf("add engineer iteration usage: %w", err)
	}

	return nil
}

func (s *Store) IncrementEngineerIterationToolCallCount(ctx context.Context, iterationID string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE engineer_iterations
		SET tool_call_count = tool_call_count + 1,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, iterationID)
	if err != nil {
		return fmt.Errorf("increment engineer iteration tool call count: %w", err)
	}

	return nil
}

func (s *Store) UpsertEngineerToolCall(ctx context.Context, params UpsertEngineerToolCallParams) (EngineerToolCall, bool, error) {
	if s.db == nil {
		return EngineerToolCall{}, false, fmt.Errorf("database not configured")
	}

	startedAt := params.StartedAt
	if startedAt == nil {
		now := time.Now().UTC()
		startedAt = &now
	}

	terminalTransition := false
	var out EngineerToolCall
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var priorStatus string
		err := tx.QueryRow(ctx, `
			SELECT status
			FROM engineer_tool_calls
			WHERE iteration_id = $1::uuid
			  AND opencode_message_id = $2
			  AND opencode_part_id = $3
			FOR UPDATE
		`, params.IterationID, strings.TrimSpace(params.OpencodeMessageID), strings.TrimSpace(params.OpencodePartID)).Scan(&priorStatus)
		if err != nil && err != pgx.ErrNoRows {
			return fmt.Errorf("lookup engineer tool call: %w", err)
		}
		terminalTransition = err == pgx.ErrNoRows && isEngineerToolTerminal(params.Status)
		if err == nil && !isEngineerToolTerminal(priorStatus) && isEngineerToolTerminal(params.Status) {
			terminalTransition = true
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO engineer_tool_calls (
				iteration_id,
				opencode_message_id,
				opencode_part_id,
				tool_name,
				tool_source,
				status,
				input_json,
				output_truncated,
				output_bytes_total,
				error_message,
				duration_ms,
				started_at,
				finished_at
			) VALUES (
				$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
			)
			ON CONFLICT (iteration_id, opencode_message_id, opencode_part_id)
			DO UPDATE SET
				tool_name = EXCLUDED.tool_name,
				tool_source = EXCLUDED.tool_source,
				status = EXCLUDED.status,
				input_json = EXCLUDED.input_json,
				output_truncated = EXCLUDED.output_truncated,
				output_bytes_total = EXCLUDED.output_bytes_total,
				error_message = EXCLUDED.error_message,
				duration_ms = EXCLUDED.duration_ms,
				started_at = LEAST(engineer_tool_calls.started_at, EXCLUDED.started_at),
				finished_at = CASE
					WHEN EXCLUDED.finished_at IS NULL THEN engineer_tool_calls.finished_at
					ELSE EXCLUDED.finished_at
				END
			RETURNING
				id::text,
				iteration_id::text,
				opencode_message_id,
				opencode_part_id,
				tool_name,
				tool_source,
				status,
				input_json,
				output_truncated,
				output_bytes_total,
				error_message,
				duration_ms,
				started_at,
				finished_at
		`,
			params.IterationID,
			strings.TrimSpace(params.OpencodeMessageID),
			strings.TrimSpace(params.OpencodePartID),
			strings.TrimSpace(params.ToolName),
			defaultEngineerToolSource(params.ToolSource),
			defaultEngineerToolStatus(params.Status),
			coalesceJSON(params.InputJSON, json.RawMessage(`{}`)),
			params.OutputTruncated,
			params.OutputBytesTotal,
			strings.TrimSpace(params.ErrorMessage),
			params.DurationMS,
			startedAt,
			params.FinishedAt,
		).Scan(
			&out.ID,
			&out.IterationID,
			&out.OpencodeMessageID,
			&out.OpencodePartID,
			&out.ToolName,
			&out.ToolSource,
			&out.Status,
			&out.InputJSON,
			&out.OutputTruncated,
			&out.OutputBytesTotal,
			&out.ErrorMessage,
			&out.DurationMS,
			&out.StartedAt,
			&out.FinishedAt,
		)
		if err != nil {
			return fmt.Errorf("upsert engineer tool call: %w", err)
		}

		return nil
	})
	if err != nil {
		return EngineerToolCall{}, false, err
	}

	return out, terminalTransition, nil
}

func (s *Store) ListEngineerToolCallsByIteration(ctx context.Context, iterationID string, limit int) ([]EngineerToolCall, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 100
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			iteration_id::text,
			opencode_message_id,
			opencode_part_id,
			tool_name,
			tool_source,
			status,
			input_json,
			output_truncated,
			output_bytes_total,
			error_message,
			duration_ms,
			started_at,
			finished_at
		FROM engineer_tool_calls
		WHERE iteration_id = $1::uuid
		ORDER BY started_at ASC, opencode_message_id ASC, opencode_part_id ASC
		LIMIT $2
	`, iterationID, limit)
	if err != nil {
		return nil, fmt.Errorf("list engineer tool calls by iteration: %w", err)
	}
	defer rows.Close()

	out := make([]EngineerToolCall, 0)
	for rows.Next() {
		var call EngineerToolCall
		if err := rows.Scan(
			&call.ID,
			&call.IterationID,
			&call.OpencodeMessageID,
			&call.OpencodePartID,
			&call.ToolName,
			&call.ToolSource,
			&call.Status,
			&call.InputJSON,
			&call.OutputTruncated,
			&call.OutputBytesTotal,
			&call.ErrorMessage,
			&call.DurationMS,
			&call.StartedAt,
			&call.FinishedAt,
		); err != nil {
			return nil, fmt.Errorf("scan engineer tool call: %w", err)
		}
		out = append(out, call)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate engineer tool calls: %w", err)
	}

	return out, nil
}
