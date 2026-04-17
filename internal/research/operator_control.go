package research

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

type CreateAuditEventParams struct {
	ActorKind   string
	ActorRef    string
	EventType   string
	TargetKind  string
	TargetID    *string
	PayloadJSON json.RawMessage
}

type AuditEvent struct {
	ID          string          `json:"id"`
	ActorKind   string          `json:"actor_kind"`
	ActorRef    string          `json:"actor_ref"`
	EventType   string          `json:"event_type"`
	TargetKind  string          `json:"target_kind"`
	TargetID    *string         `json:"target_id,omitempty"`
	PayloadJSON json.RawMessage `json:"payload"`
	CreatedAt   time.Time       `json:"created_at"`
}

type ListAuditEventsParams struct {
	Limit      int
	Cursor     string
	ActorKind  string
	EventType  string
	TargetKind string
	TargetID   string
}

type ListPromptVersionsParams struct {
	Limit  int
	Cursor string
	Role   string
	Status string
	Name   string
}

type LLMRunRecord struct {
	ID                   string          `json:"id"`
	WorkflowRunID        *string         `json:"workflow_run_id,omitempty"`
	PromptVersionID      *string         `json:"prompt_version_id,omitempty"`
	ModelProvider        string          `json:"model_provider"`
	ModelName            string          `json:"model_name"`
	InputTokens          int             `json:"input_tokens"`
	OutputTokens         int             `json:"output_tokens"`
	LatencyMS            int             `json:"latency_ms"`
	Status               string          `json:"status"`
	Error                string          `json:"error,omitempty"`
	RequestPayloadJSON   json.RawMessage `json:"request_payload,omitempty"`
	ResponsePayloadJSON  json.RawMessage `json:"response_payload,omitempty"`
	StructuredOutputJSON json.RawMessage `json:"structured_output,omitempty"`
	CreatedAt            time.Time       `json:"created_at"`
	PromptName           string          `json:"prompt_name,omitempty"`
	PromptRole           string          `json:"prompt_role,omitempty"`
	PromptVersion        string          `json:"prompt_version,omitempty"`
	WorkflowKind         string          `json:"workflow_kind,omitempty"`
	WorkflowStatus       string          `json:"workflow_status,omitempty"`
	WorkflowTargetKind   string          `json:"workflow_target_kind,omitempty"`
	WorkflowTargetID     *string         `json:"workflow_target_id,omitempty"`
}

type ListLLMRunsParams struct {
	Limit         int
	Cursor        string
	ModelProvider string
	ModelName     string
	Status        string
	PromptRole    string
	WorkflowKind  string
}

type ArtifactRecord struct {
	ID           string          `json:"id"`
	OwnerKind    string          `json:"owner_kind"`
	OwnerID      string          `json:"owner_id"`
	ArtifactKind string          `json:"artifact_kind"`
	ContentType  string          `json:"content_type"`
	Checksum     string          `json:"checksum"`
	SizeBytes    int64           `json:"size_bytes"`
	MetadataJSON json.RawMessage `json:"metadata"`
	CreatedAt    time.Time       `json:"created_at"`
	StorageURI   string          `json:"-"`
}

type ListArtifactsParams struct {
	Limit        int
	Cursor       string
	OwnerKind    string
	OwnerID      string
	ArtifactKind string
}

type WorkflowRunOperatorRecord struct {
	WorkflowRun
	TargetLabel                 string   `json:"target_label"`
	LinkedDiscoveryTaskID       *string  `json:"linked_discovery_task_id,omitempty"`
	LinkedDiscoveryTaskKind     string   `json:"linked_discovery_task_kind,omitempty"`
	LinkedDiscoveryDirectionKey string   `json:"linked_discovery_direction_key,omitempty"`
	LinkedLLMRunIDs             []string `json:"linked_llm_run_ids,omitempty"`
	LinkedExperimentIDs         []string `json:"linked_experiment_ids,omitempty"`
	LinkedExperimentRunIDs      []string `json:"linked_experiment_run_ids,omitempty"`
	Summary                     string   `json:"summary"`
}

type ListWorkflowRunOperatorParams struct {
	Limit        int
	Cursor       string
	WorkflowKind string
	Status       string
	TargetKind   string
	TargetID     string
	FailureClass string
}

type ControlPlaneOverview struct {
	GeneratedAt time.Time                       `json:"generated_at"`
	Inbox       ControlPlaneInboxOverview       `json:"inbox"`
	Discovery   ControlPlaneDiscoveryOverview   `json:"discovery"`
	Scout       ControlPlaneScoutOverview       `json:"scout"`
	Governance  ControlPlaneGovernanceOverview  `json:"governance"`
	Experiments ControlPlaneExperimentsOverview `json:"experiments"`
	Cost        ControlPlaneCostOverview        `json:"cost"`
	Manifests   ControlPlaneManifestOverview    `json:"manifests"`
	Taste       ControlPlaneTasteOverview       `json:"taste"`
	Failures    ControlPlaneFailureOverview     `json:"failures"`
}

// ControlPlaneScoutOverview reports scout throughput on the dashboard.
//
// ResearchItemsTriaged is defined as research_items with any status other
// than 'ingested' (i.e. anything scout has made a decision on: triaged,
// threaded, or archived). We deliberately keep the broader definition so
// the "% triaged" metric does not shrink as items move to threaded/archived
// over time. If a narrower "currently in triage queue" count is needed,
// add a separate ResearchItemsInTriage (status = 'triaged' exactly) field.
type ControlPlaneScoutOverview struct {
	ResearchItemsTotal   int `json:"research_items_total"`
	ResearchItemsTriaged int `json:"research_items_triaged"`
}

type ControlPlaneInboxOverview struct {
	UnderReviewProposals      int `json:"under_review_proposals"`
	CouncilRequiredProposals  int `json:"council_required_proposals"`
	PendingCouncilEscalations int `json:"pending_council_escalations"`
}

type ControlPlaneDiscoveryOverview struct {
	ActiveDirectionWatches int `json:"active_direction_watches"`
	QueuedTasks            int `json:"queued_tasks"`
	RunningTasks           int `json:"running_tasks"`
	FailedTasks            int `json:"failed_tasks"`
}

type ControlPlaneGovernanceOverview struct {
	PendingStrategicSessions   int `json:"pending_strategic_sessions"`
	HumanGateStrategicSessions int `json:"human_gate_strategic_sessions"`
	PendingCouncilEscalations  int `json:"pending_council_escalations"`
}

type ControlPlaneExperimentsOverview struct {
	ActiveRuns          int `json:"active_runs"`
	FailedRuns24h       int `json:"failed_runs_24h"`
	RetryableFailedRuns int `json:"retryable_failed_runs"`
}

type ControlPlaneCostOverview struct {
	TotalRunCostCents  int64 `json:"total_run_cost_cents"`
	Last7dRunCostCents int64 `json:"last_7d_run_cost_cents"`
}

type ControlPlaneManifestOverview struct {
	PublishedCount       int `json:"published_count"`
	PublishedGlobalCount int `json:"published_global_count"`
	PublishedThreadCount int `json:"published_thread_count"`
}

type ControlPlaneTasteOverview struct {
	ComparisonRuns            int `json:"comparison_runs"`
	BacktestRuns              int `json:"backtest_runs"`
	ConvergenceEvents         int `json:"convergence_events"`
	InternalConsistencyEvents int `json:"internal_consistency_events"`
}

type ControlPlaneFailureOverview struct {
	FailedWorkflowRuns       int        `json:"failed_workflow_runs"`
	FailedExperimentRuns     int        `json:"failed_experiment_runs"`
	ClassifiedExperimentRuns int        `json:"classified_experiment_runs"`
	LatestAuditEventAt       *time.Time `json:"latest_audit_event_at,omitempty"`
}

func (s *Store) CreateAuditEvent(ctx context.Context, params CreateAuditEventParams) (AuditEvent, error) {
	if s.db == nil {
		return AuditEvent{}, fmt.Errorf("database not configured")
	}

	actorKind := strings.TrimSpace(params.ActorKind)
	if actorKind == "" {
		actorKind = "human"
	}

	var event AuditEvent
	err := s.db.QueryRow(ctx, `
		INSERT INTO audit_events (
			actor_kind,
			actor_ref,
			event_type,
			target_kind,
			target_id,
			payload
		) VALUES (
			$1, $2, $3, $4, $5::uuid, $6
		)
		RETURNING
			id::text,
			actor_kind,
			actor_ref,
			event_type,
			target_kind,
			CASE WHEN target_id IS NULL THEN NULL ELSE target_id::text END,
			payload,
			created_at
	`,
		actorKind,
		strings.TrimSpace(params.ActorRef),
		strings.TrimSpace(params.EventType),
		strings.TrimSpace(params.TargetKind),
		nullableStringPtr(params.TargetID),
		coalesceJSON(params.PayloadJSON, json.RawMessage(`{}`)),
	).Scan(
		&event.ID,
		&event.ActorKind,
		&event.ActorRef,
		&event.EventType,
		&event.TargetKind,
		&event.TargetID,
		&event.PayloadJSON,
		&event.CreatedAt,
	)
	if err != nil {
		return AuditEvent{}, fmt.Errorf("create audit event: %w", err)
	}

	refs := make([]live.Ref, 0, 1)
	if event.TargetKind == live.RefJob && event.TargetID != nil && strings.TrimSpace(*event.TargetID) != "" {
		refs = append(refs, live.Ref{Kind: live.RefJob, ID: strings.TrimSpace(*event.TargetID)})
	}
	switch event.TargetKind {
	case "proposal":
		if event.TargetID != nil && strings.TrimSpace(*event.TargetID) != "" {
			refs = append(refs, live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(*event.TargetID)})
		}
	case "thread":
		if event.TargetID != nil && strings.TrimSpace(*event.TargetID) != "" {
			refs = append(refs, live.Ref{Kind: live.RefThread, ID: strings.TrimSpace(*event.TargetID)})
		}
	case "experiment":
		if event.TargetID != nil && strings.TrimSpace(*event.TargetID) != "" {
			refs = append(refs, live.Ref{Kind: live.RefExperiment, ID: strings.TrimSpace(*event.TargetID)})
		}
	case "manifest":
		if event.TargetID != nil && strings.TrimSpace(*event.TargetID) != "" {
			refs = append(refs, live.Ref{Kind: live.RefManifest, ID: strings.TrimSpace(*event.TargetID)})
		}
	}
	s.publishLiveUpdate("audit_event_created", []string{live.TopicAudit, live.TopicControlPlane}, refs...)
	return event, nil
}

func (s *Store) ListAuditEvents(ctx context.Context, params ListAuditEventsParams) ([]AuditEvent, string, error) {
	if s.db == nil {
		return nil, "", fmt.Errorf("database not configured")
	}

	limit := normalizeOperatorLimit(params.Limit)
	clauses := []string{"1=1"}
	args := make([]any, 0)

	if value := strings.TrimSpace(params.ActorKind); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("actor_kind = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.EventType); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("event_type = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.TargetKind); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("target_kind = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.TargetID); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("target_id = $%d::uuid", len(args)))
	}
	if cursorClause, err := appendCreatedCursorClause(params.Cursor, "created_at", "id", &args); err != nil {
		return nil, "", fmt.Errorf("decode audit event cursor: %w", err)
	} else if cursorClause != "" {
		clauses = append(clauses, cursorClause)
	}

	query := fmt.Sprintf(`
		SELECT
			id::text,
			actor_kind,
			actor_ref,
			event_type,
			target_kind,
			CASE WHEN target_id IS NULL THEN NULL ELSE target_id::text END,
			payload,
			created_at
		FROM audit_events
		WHERE %s
		ORDER BY created_at DESC, id DESC
		LIMIT $%d
	`, strings.Join(clauses, " AND "), len(args)+1)
	args = append(args, limit+1)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list audit events: %w", err)
	}
	defer rows.Close()

	items := make([]AuditEvent, 0, limit+1)
	for rows.Next() {
		var item AuditEvent
		if err := rows.Scan(
			&item.ID,
			&item.ActorKind,
			&item.ActorRef,
			&item.EventType,
			&item.TargetKind,
			&item.TargetID,
			&item.PayloadJSON,
			&item.CreatedAt,
		); err != nil {
			return nil, "", fmt.Errorf("scan audit event: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("iterate audit events: %w", err)
	}

	return trimAuditEventPage(items, limit)
}

func (s *Store) ListPromptVersions(ctx context.Context, params ListPromptVersionsParams) ([]PromptVersion, string, error) {
	if s.db == nil {
		return nil, "", fmt.Errorf("database not configured")
	}

	limit := normalizeOperatorLimit(params.Limit)
	clauses := []string{"1=1"}
	args := make([]any, 0)

	if value := strings.TrimSpace(params.Role); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("role = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.Status); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("status = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.Name); value != "" {
		args = append(args, "%"+value+"%")
		clauses = append(clauses, fmt.Sprintf("name ILIKE $%d", len(args)))
	}
	if cursorClause, err := appendCreatedCursorClause(params.Cursor, "created_at", "id", &args); err != nil {
		return nil, "", fmt.Errorf("decode prompt version cursor: %w", err)
	} else if cursorClause != "" {
		clauses = append(clauses, cursorClause)
	}

	query := fmt.Sprintf(`
		SELECT
			id::text,
			name,
			role,
			version,
			status,
			template,
			output_schema,
			created_at
		FROM prompt_versions
		WHERE %s
		ORDER BY created_at DESC, id DESC
		LIMIT $%d
	`, strings.Join(clauses, " AND "), len(args)+1)
	args = append(args, limit+1)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list prompt versions: %w", err)
	}
	defer rows.Close()

	items := make([]PromptVersion, 0, limit+1)
	for rows.Next() {
		var item PromptVersion
		if err := rows.Scan(
			&item.ID,
			&item.Name,
			&item.Role,
			&item.Version,
			&item.Status,
			&item.Template,
			&item.OutputSchemaJSON,
			&item.CreatedAt,
		); err != nil {
			return nil, "", fmt.Errorf("scan prompt version: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("iterate prompt versions: %w", err)
	}

	if len(items) <= limit {
		return items, "", nil
	}
	nextCursor := encodeCreatedCursor(items[limit].CreatedAt, items[limit].ID)
	return items[:limit], nextCursor, nil
}

func (s *Store) ListLLMRuns(ctx context.Context, params ListLLMRunsParams) ([]LLMRunRecord, string, error) {
	if s.db == nil {
		return nil, "", fmt.Errorf("database not configured")
	}

	limit := normalizeOperatorLimit(params.Limit)
	clauses := []string{"1=1"}
	args := make([]any, 0)

	if value := strings.TrimSpace(params.ModelProvider); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("lr.model_provider = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.ModelName); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("lr.model_name = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.Status); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("lr.status = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.PromptRole); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("COALESCE(pv.role, '') = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.WorkflowKind); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("COALESCE(wr.workflow_kind, '') = $%d", len(args)))
	}
	if cursorClause, err := appendCreatedCursorClause(params.Cursor, "lr.created_at", "lr.id", &args); err != nil {
		return nil, "", fmt.Errorf("decode llm run cursor: %w", err)
	} else if cursorClause != "" {
		clauses = append(clauses, cursorClause)
	}

	query := fmt.Sprintf(`
		SELECT
			lr.id::text,
			CASE WHEN lr.workflow_run_id IS NULL THEN NULL ELSE lr.workflow_run_id::text END,
			CASE WHEN lr.prompt_version_id IS NULL THEN NULL ELSE lr.prompt_version_id::text END,
			lr.model_provider,
			lr.model_name,
			lr.input_tokens,
			lr.output_tokens,
			lr.latency_ms,
			lr.status,
			COALESCE(lr.error, ''),
			lr.created_at,
			COALESCE(pv.name, ''),
			COALESCE(pv.role, ''),
			COALESCE(pv.version, ''),
			COALESCE(wr.workflow_kind, ''),
			COALESCE(wr.status, ''),
			COALESCE(wr.target_kind, ''),
			CASE WHEN wr.target_id IS NULL THEN NULL ELSE wr.target_id::text END
		FROM llm_runs lr
		LEFT JOIN prompt_versions pv ON pv.id = lr.prompt_version_id
		LEFT JOIN workflow_runs wr ON wr.id = lr.workflow_run_id
		WHERE %s
		ORDER BY lr.created_at DESC, lr.id DESC
		LIMIT $%d
	`, strings.Join(clauses, " AND "), len(args)+1)
	args = append(args, limit+1)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list llm runs: %w", err)
	}
	defer rows.Close()

	items := make([]LLMRunRecord, 0, limit+1)
	for rows.Next() {
		var item LLMRunRecord
		if err := rows.Scan(
			&item.ID,
			&item.WorkflowRunID,
			&item.PromptVersionID,
			&item.ModelProvider,
			&item.ModelName,
			&item.InputTokens,
			&item.OutputTokens,
			&item.LatencyMS,
			&item.Status,
			&item.Error,
			&item.CreatedAt,
			&item.PromptName,
			&item.PromptRole,
			&item.PromptVersion,
			&item.WorkflowKind,
			&item.WorkflowStatus,
			&item.WorkflowTargetKind,
			&item.WorkflowTargetID,
		); err != nil {
			return nil, "", fmt.Errorf("scan llm run: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("iterate llm runs: %w", err)
	}

	if len(items) <= limit {
		return items, "", nil
	}
	nextCursor := encodeCreatedCursor(items[limit].CreatedAt, items[limit].ID)
	return items[:limit], nextCursor, nil
}

func (s *Store) GetLLMRun(ctx context.Context, id string) (LLMRunRecord, bool, error) {
	if s.db == nil {
		return LLMRunRecord{}, false, fmt.Errorf("database not configured")
	}

	var item LLMRunRecord
	err := s.db.QueryRow(ctx, `
		SELECT
			lr.id::text,
			CASE WHEN lr.workflow_run_id IS NULL THEN NULL ELSE lr.workflow_run_id::text END,
			CASE WHEN lr.prompt_version_id IS NULL THEN NULL ELSE lr.prompt_version_id::text END,
			lr.model_provider,
			lr.model_name,
			lr.input_tokens,
			lr.output_tokens,
			lr.latency_ms,
			lr.status,
			COALESCE(lr.error, ''),
			lr.request_payload,
			lr.response_payload,
			lr.structured_output,
			lr.created_at,
			COALESCE(pv.name, ''),
			COALESCE(pv.role, ''),
			COALESCE(pv.version, ''),
			COALESCE(wr.workflow_kind, ''),
			COALESCE(wr.status, ''),
			COALESCE(wr.target_kind, ''),
			CASE WHEN wr.target_id IS NULL THEN NULL ELSE wr.target_id::text END
		FROM llm_runs lr
		LEFT JOIN prompt_versions pv ON pv.id = lr.prompt_version_id
		LEFT JOIN workflow_runs wr ON wr.id = lr.workflow_run_id
		WHERE lr.id = $1::uuid
	`, id).Scan(
		&item.ID,
		&item.WorkflowRunID,
		&item.PromptVersionID,
		&item.ModelProvider,
		&item.ModelName,
		&item.InputTokens,
		&item.OutputTokens,
		&item.LatencyMS,
		&item.Status,
		&item.Error,
		&item.RequestPayloadJSON,
		&item.ResponsePayloadJSON,
		&item.StructuredOutputJSON,
		&item.CreatedAt,
		&item.PromptName,
		&item.PromptRole,
		&item.PromptVersion,
		&item.WorkflowKind,
		&item.WorkflowStatus,
		&item.WorkflowTargetKind,
		&item.WorkflowTargetID,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return LLMRunRecord{}, false, nil
		}
		return LLMRunRecord{}, false, fmt.Errorf("get llm run: %w", err)
	}

	return item, true, nil
}

func (s *Store) ListArtifacts(ctx context.Context, params ListArtifactsParams) ([]ArtifactRecord, string, error) {
	if s.db == nil {
		return nil, "", fmt.Errorf("database not configured")
	}

	limit := normalizeOperatorLimit(params.Limit)
	clauses := []string{"1=1"}
	args := make([]any, 0)

	if value := strings.TrimSpace(params.OwnerKind); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("owner_kind = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.OwnerID); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("owner_id = $%d::uuid", len(args)))
	}
	if value := strings.TrimSpace(params.ArtifactKind); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("artifact_kind = $%d", len(args)))
	}
	if cursorClause, err := appendCreatedCursorClause(params.Cursor, "created_at", "id", &args); err != nil {
		return nil, "", fmt.Errorf("decode artifact cursor: %w", err)
	} else if cursorClause != "" {
		clauses = append(clauses, cursorClause)
	}

	query := fmt.Sprintf(`
		SELECT
			id::text,
			owner_kind,
			owner_id::text,
			artifact_kind,
			storage_uri,
			content_type,
			checksum,
			size_bytes,
			metadata,
			created_at
		FROM artifacts
		WHERE %s
		ORDER BY created_at DESC, id DESC
		LIMIT $%d
	`, strings.Join(clauses, " AND "), len(args)+1)
	args = append(args, limit+1)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list artifacts: %w", err)
	}
	defer rows.Close()

	items := make([]ArtifactRecord, 0, limit+1)
	for rows.Next() {
		var item ArtifactRecord
		if err := rows.Scan(
			&item.ID,
			&item.OwnerKind,
			&item.OwnerID,
			&item.ArtifactKind,
			&item.StorageURI,
			&item.ContentType,
			&item.Checksum,
			&item.SizeBytes,
			&item.MetadataJSON,
			&item.CreatedAt,
		); err != nil {
			return nil, "", fmt.Errorf("scan artifact: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("iterate artifacts: %w", err)
	}

	if len(items) <= limit {
		return items, "", nil
	}
	nextCursor := encodeCreatedCursor(items[limit].CreatedAt, items[limit].ID)
	return items[:limit], nextCursor, nil
}

func (s *Store) GetArtifact(ctx context.Context, id string) (ArtifactRecord, bool, error) {
	if s.db == nil {
		return ArtifactRecord{}, false, fmt.Errorf("database not configured")
	}

	var item ArtifactRecord
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			owner_kind,
			owner_id::text,
			artifact_kind,
			storage_uri,
			content_type,
			checksum,
			size_bytes,
			metadata,
			created_at
		FROM artifacts
		WHERE id = $1::uuid
	`, id).Scan(
		&item.ID,
		&item.OwnerKind,
		&item.OwnerID,
		&item.ArtifactKind,
		&item.StorageURI,
		&item.ContentType,
		&item.Checksum,
		&item.SizeBytes,
		&item.MetadataJSON,
		&item.CreatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return ArtifactRecord{}, false, nil
		}
		return ArtifactRecord{}, false, fmt.Errorf("get artifact: %w", err)
	}

	return item, true, nil
}

func (s *Store) ListWorkflowRunOperatorRecords(ctx context.Context, params ListWorkflowRunOperatorParams) ([]WorkflowRunOperatorRecord, string, error) {
	if s.db == nil {
		return nil, "", fmt.Errorf("database not configured")
	}

	limit := normalizeOperatorLimit(params.Limit)
	clauses := []string{"1=1"}
	args := make([]any, 0)

	if value := strings.TrimSpace(params.WorkflowKind); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("wr.workflow_kind = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.Status); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("wr.status = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.TargetKind); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("wr.target_kind = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.TargetID); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("wr.target_id = $%d::uuid", len(args)))
	}
	if value := strings.TrimSpace(params.FailureClass); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("wr.failure_class = $%d", len(args)))
	}
	if cursorClause, err := appendCreatedCursorClause(params.Cursor, "wr.created_at", "wr.id", &args); err != nil {
		return nil, "", fmt.Errorf("decode workflow run cursor: %w", err)
	} else if cursorClause != "" {
		clauses = append(clauses, cursorClause)
	}

	query := fmt.Sprintf(`
		SELECT
			wr.id::text,
			wr.workflow_kind,
			wr.target_kind,
			CASE WHEN wr.target_id IS NULL THEN NULL ELSE wr.target_id::text END,
			wr.status,
			wr.attempt,
			wr.scheduled_for,
			wr.input_payload,
			wr.output_payload,
			COALESCE(wr.error, ''),
			wr.failure_class,
			wr.failure_stage,
			wr.retryable,
			wr.recommended_operator_action,
			wr.started_at,
			wr.finished_at,
			wr.created_at,
			CASE
				WHEN wr.target_kind = 'thread' THEN COALESCE((SELECT title FROM research_threads t WHERE t.id = wr.target_id), '')
				WHEN wr.target_kind = 'proposal' THEN COALESCE((SELECT title FROM proposals p WHERE p.id = wr.target_id), '')
				WHEN wr.target_kind = 'experiment' THEN COALESCE((SELECT name FROM experiments e WHERE e.id = wr.target_id), '')
				WHEN wr.target_kind = 'discovery_task' THEN COALESCE((SELECT task_kind FROM discovery_tasks dt2 WHERE dt2.id = wr.target_id), '')
				ELSE ''
			END AS target_label,
			CASE WHEN dt.id IS NULL THEN NULL ELSE dt.id::text END,
			COALESCE(dt.task_kind, ''),
			COALESCE(dt.direction_key, ''),
			COALESCE(llm.llm_run_ids, '[]'::jsonb)
		FROM workflow_runs wr
		LEFT JOIN discovery_tasks dt
		  ON wr.target_kind = 'discovery_task'
		 AND wr.target_id = dt.id
		LEFT JOIN LATERAL (
			SELECT COALESCE(jsonb_agg(lr.id::text ORDER BY lr.created_at DESC), '[]'::jsonb) AS llm_run_ids
			FROM llm_runs lr
			WHERE lr.workflow_run_id = wr.id
		) llm ON TRUE
		WHERE %s
		ORDER BY wr.created_at DESC, wr.id DESC
		LIMIT $%d
	`, strings.Join(clauses, " AND "), len(args)+1)
	args = append(args, limit+1)

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list workflow run records: %w", err)
	}
	defer rows.Close()

	items := make([]WorkflowRunOperatorRecord, 0, limit+1)
	for rows.Next() {
		item, err := scanWorkflowRunOperatorRecord(rows)
		if err != nil {
			return nil, "", err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("iterate workflow run records: %w", err)
	}

	if len(items) <= limit {
		return items, "", nil
	}
	nextCursor := encodeCreatedCursor(items[limit].CreatedAt, items[limit].ID)
	return items[:limit], nextCursor, nil
}

func (s *Store) GetWorkflowRunOperatorRecord(ctx context.Context, id string) (WorkflowRunOperatorRecord, bool, error) {
	if s.db == nil {
		return WorkflowRunOperatorRecord{}, false, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			wr.id::text,
			wr.workflow_kind,
			wr.target_kind,
			CASE WHEN wr.target_id IS NULL THEN NULL ELSE wr.target_id::text END,
			wr.status,
			wr.attempt,
			wr.scheduled_for,
			wr.input_payload,
			wr.output_payload,
			COALESCE(wr.error, ''),
			wr.failure_class,
			wr.failure_stage,
			wr.retryable,
			wr.recommended_operator_action,
			wr.started_at,
			wr.finished_at,
			wr.created_at,
			CASE
				WHEN wr.target_kind = 'thread' THEN COALESCE((SELECT title FROM research_threads t WHERE t.id = wr.target_id), '')
				WHEN wr.target_kind = 'proposal' THEN COALESCE((SELECT title FROM proposals p WHERE p.id = wr.target_id), '')
				WHEN wr.target_kind = 'experiment' THEN COALESCE((SELECT name FROM experiments e WHERE e.id = wr.target_id), '')
				WHEN wr.target_kind = 'discovery_task' THEN COALESCE((SELECT task_kind FROM discovery_tasks dt2 WHERE dt2.id = wr.target_id), '')
				ELSE ''
			END AS target_label,
			CASE WHEN dt.id IS NULL THEN NULL ELSE dt.id::text END,
			COALESCE(dt.task_kind, ''),
			COALESCE(dt.direction_key, ''),
			COALESCE(llm.llm_run_ids, '[]'::jsonb)
		FROM workflow_runs wr
		LEFT JOIN discovery_tasks dt
		  ON wr.target_kind = 'discovery_task'
		 AND wr.target_id = dt.id
		LEFT JOIN LATERAL (
			SELECT COALESCE(jsonb_agg(lr.id::text ORDER BY lr.created_at DESC), '[]'::jsonb) AS llm_run_ids
			FROM llm_runs lr
			WHERE lr.workflow_run_id = wr.id
		) llm ON TRUE
		WHERE wr.id = $1::uuid
	`, id)
	if err != nil {
		return WorkflowRunOperatorRecord{}, false, fmt.Errorf("query workflow run record: %w", err)
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return WorkflowRunOperatorRecord{}, false, fmt.Errorf("iterate workflow run record: %w", err)
		}
		return WorkflowRunOperatorRecord{}, false, nil
	}

	item, err := scanWorkflowRunOperatorRecord(rows)
	if err != nil {
		return WorkflowRunOperatorRecord{}, false, err
	}
	return item, true, nil
}

func (s *Store) GetControlPlaneOverview(ctx context.Context) (ControlPlaneOverview, error) {
	if s.db == nil {
		return ControlPlaneOverview{}, fmt.Errorf("database not configured")
	}

	var overview ControlPlaneOverview
	overview.GeneratedAt = time.Now().UTC()
	err := s.db.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM proposals WHERE status = 'under_review'),
			(SELECT COUNT(*) FROM proposals WHERE status = 'council_required'),
			(SELECT COUNT(*) FROM council_escalations WHERE status = 'pending'),
			(SELECT COUNT(*) FROM discovery_direction_watches WHERE status = 'active'),
			(SELECT COUNT(*) FROM discovery_tasks WHERE status = 'queued'),
			(SELECT COUNT(*) FROM discovery_tasks WHERE status = 'running'),
			(SELECT COUNT(*) FROM discovery_tasks WHERE status = 'failed'),
			(SELECT COUNT(*) FROM research_items),
			(SELECT COUNT(*) FROM research_items WHERE status <> 'ingested'),
			(SELECT COUNT(*) FROM strategic_council_sessions WHERE status IN ('pending', 'under_review', 'blocked_configuration')),
			(SELECT COUNT(*) FROM strategic_council_sessions WHERE status = 'human_gate_required'),
			(SELECT COUNT(*) FROM experiment_runs WHERE status IN ('queued', 'starting', 'running')),
			(SELECT COUNT(*) FROM experiment_runs WHERE status IN ('failed', 'timed_out') AND updated_at >= NOW() - INTERVAL '24 hours'),
			(SELECT COUNT(*) FROM experiment_runs WHERE retryable = TRUE AND status IN ('failed', 'timed_out')),
			(SELECT COALESCE(SUM(cost_cents), 0) FROM experiment_runs),
			(SELECT COALESCE(SUM(cost_cents), 0) FROM experiment_runs WHERE created_at >= NOW() - INTERVAL '7 days'),
			(SELECT COUNT(*) FROM manifests WHERE status = 'published'),
			(SELECT COUNT(*) FROM manifests WHERE status = 'published' AND scope = 'global'),
			(SELECT COUNT(*) FROM manifests WHERE status = 'published' AND scope = 'thread'),
			(SELECT COUNT(*) FROM taste_comparison_runs),
			(SELECT COUNT(*) FROM taste_backtest_runs),
			(SELECT COUNT(*) FROM taste_convergence_events),
			(SELECT COUNT(*) FROM taste_internal_consistency_events),
			(SELECT COUNT(*) FROM workflow_runs WHERE status = 'failed'),
			(SELECT COUNT(*) FROM experiment_runs WHERE status IN ('failed', 'timed_out', 'cancelled')),
			(SELECT COUNT(*) FROM experiment_runs WHERE failure_class <> '' AND status IN ('failed', 'timed_out', 'cancelled')),
			(SELECT MAX(created_at) FROM audit_events)
	`).Scan(
		&overview.Inbox.UnderReviewProposals,
		&overview.Inbox.CouncilRequiredProposals,
		&overview.Inbox.PendingCouncilEscalations,
		&overview.Discovery.ActiveDirectionWatches,
		&overview.Discovery.QueuedTasks,
		&overview.Discovery.RunningTasks,
		&overview.Discovery.FailedTasks,
		&overview.Scout.ResearchItemsTotal,
		&overview.Scout.ResearchItemsTriaged,
		&overview.Governance.PendingStrategicSessions,
		&overview.Governance.HumanGateStrategicSessions,
		&overview.Experiments.ActiveRuns,
		&overview.Experiments.FailedRuns24h,
		&overview.Experiments.RetryableFailedRuns,
		&overview.Cost.TotalRunCostCents,
		&overview.Cost.Last7dRunCostCents,
		&overview.Manifests.PublishedCount,
		&overview.Manifests.PublishedGlobalCount,
		&overview.Manifests.PublishedThreadCount,
		&overview.Taste.ComparisonRuns,
		&overview.Taste.BacktestRuns,
		&overview.Taste.ConvergenceEvents,
		&overview.Taste.InternalConsistencyEvents,
		&overview.Failures.FailedWorkflowRuns,
		&overview.Failures.FailedExperimentRuns,
		&overview.Failures.ClassifiedExperimentRuns,
		&overview.Failures.LatestAuditEventAt,
	)
	if err != nil {
		return ControlPlaneOverview{}, fmt.Errorf("get control plane overview: %w", err)
	}

	overview.Governance.PendingCouncilEscalations = overview.Inbox.PendingCouncilEscalations
	return overview, nil
}

func scanWorkflowRunOperatorRecord(scanner interface {
	Scan(dest ...any) error
}) (WorkflowRunOperatorRecord, error) {
	var item WorkflowRunOperatorRecord
	var llmRunIDsJSON json.RawMessage
	if err := scanner.Scan(
		&item.ID,
		&item.WorkflowKind,
		&item.TargetKind,
		&item.TargetID,
		&item.Status,
		&item.Attempt,
		&item.ScheduledFor,
		&item.InputPayloadJSON,
		&item.OutputPayloadJSON,
		&item.Error,
		&item.FailureClass,
		&item.FailureStage,
		&item.Retryable,
		&item.RecommendedOperatorAction,
		&item.StartedAt,
		&item.FinishedAt,
		&item.CreatedAt,
		&item.TargetLabel,
		&item.LinkedDiscoveryTaskID,
		&item.LinkedDiscoveryTaskKind,
		&item.LinkedDiscoveryDirectionKey,
		&llmRunIDsJSON,
	); err != nil {
		return WorkflowRunOperatorRecord{}, fmt.Errorf("scan workflow run operator record: %w", err)
	}

	item.LinkedLLMRunIDs = decodeStringSlice(llmRunIDsJSON)
	item.LinkedExperimentIDs = extractStringSlice(item.OutputPayloadJSON, "experiment_ids")
	item.LinkedExperimentRunIDs = extractStringSlice(item.OutputPayloadJSON, "run_ids")
	item.Summary = summarizeWorkflowRun(item.WorkflowRun)
	return item, nil
}

func trimAuditEventPage(items []AuditEvent, limit int) ([]AuditEvent, string, error) {
	if len(items) <= limit {
		return items, "", nil
	}
	nextCursor := encodeCreatedCursor(items[limit].CreatedAt, items[limit].ID)
	return items[:limit], nextCursor, nil
}

func summarizeWorkflowRun(run WorkflowRun) string {
	if text := strings.TrimSpace(run.Error); text != "" {
		return text
	}
	if run.FailureClass != "" || run.FailureStage != "" {
		parts := make([]string, 0, 2)
		if run.FailureClass != "" {
			parts = append(parts, run.FailureClass)
		}
		if run.FailureStage != "" {
			parts = append(parts, run.FailureStage)
		}
		if len(parts) > 0 {
			return strings.Join(parts, " / ")
		}
	}
	switch run.Status {
	case "succeeded":
		return "completed successfully"
	case "failed":
		return "failed"
	case "cancelled":
		return "cancelled"
	default:
		return run.Status
	}
}

func extractStringSlice(raw json.RawMessage, field string) []string {
	if len(raw) == 0 {
		return nil
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil
	}
	value, ok := payload[field]
	if !ok {
		return nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			continue
		}
		text = strings.TrimSpace(text)
		if text != "" {
			out = append(out, text)
		}
	}
	return out
}

func decodeStringSlice(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var items []string
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}
	return items
}

func normalizeOperatorLimit(limit int) int {
	if limit <= 0 {
		return 25
	}
	if limit > 100 {
		return 100
	}
	return limit
}

func appendCreatedCursorClause(cursor, createdColumn, idColumn string, args *[]any) (string, error) {
	cursor = strings.TrimSpace(cursor)
	if cursor == "" {
		return "", nil
	}

	createdAt, id, err := decodeCreatedCursor(cursor)
	if err != nil {
		return "", err
	}
	*args = append(*args, createdAt.UTC(), strings.TrimSpace(id))
	return fmt.Sprintf("(%s, %s::text) < ($%d, $%d)", createdColumn, idColumn, len(*args)-1, len(*args)), nil
}

func encodeCreatedCursor(createdAt time.Time, id string) string {
	payload := createdAt.UTC().Format(time.RFC3339Nano) + "|" + strings.TrimSpace(id)
	return base64.RawURLEncoding.EncodeToString([]byte(payload))
}

func decodeCreatedCursor(cursor string) (time.Time, string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(cursor))
	if err != nil {
		return time.Time{}, "", fmt.Errorf("decode cursor: %w", err)
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, "", fmt.Errorf("decode cursor: invalid payload")
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, "", fmt.Errorf("decode cursor time: %w", err)
	}
	id := strings.TrimSpace(parts[1])
	if id == "" {
		return time.Time{}, "", fmt.Errorf("decode cursor: missing id")
	}
	return createdAt, id, nil
}
