package research

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type DiscoveryBatch struct {
	ID              string          `json:"id"`
	TriggerKind     string          `json:"trigger_kind"`
	Status          string          `json:"status"`
	RootFiltersJSON json.RawMessage `json:"root_filters"`
	SummaryJSON     json.RawMessage `json:"summary"`
	LatestError     string          `json:"latest_error"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
	FinishedAt      *time.Time      `json:"finished_at,omitempty"`
}

type DiscoveryTask struct {
	ID                string          `json:"id"`
	BatchID           string          `json:"batch_id"`
	ParentTaskID      *string         `json:"parent_task_id,omitempty"`
	TaskKind          string          `json:"task_kind"`
	Status            string          `json:"status"`
	Priority          int             `json:"priority"`
	Source            string          `json:"source"`
	TopicShard        string          `json:"topic_shard"`
	Query             string          `json:"query"`
	TargetKind        string          `json:"target_kind"`
	TargetID          *string         `json:"target_id,omitempty"`
	DirectionKey      string          `json:"direction_key"`
	ScheduledFor      time.Time       `json:"scheduled_for"`
	Attempt           int             `json:"attempt"`
	InputPayloadJSON  json.RawMessage `json:"input_payload"`
	ResultPayloadJSON json.RawMessage `json:"result_payload"`
	Error             string          `json:"error"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
	StartedAt         *time.Time      `json:"started_at,omitempty"`
	FinishedAt        *time.Time      `json:"finished_at,omitempty"`
}

type ScoutEvidence struct {
	ID                string          `json:"id"`
	ResearchItemID    string          `json:"research_item_id"`
	ObservationID     *string         `json:"observation_id,omitempty"`
	DiscoveryTaskID   string          `json:"discovery_task_id"`
	Source            string          `json:"source"`
	TopicShard        string          `json:"topic_shard"`
	ScoutKey          string          `json:"scout_key"`
	ScoutLabel        string          `json:"scout_label"`
	Recommendation    string          `json:"recommendation"`
	RelevanceScore    float64         `json:"relevance_score"`
	NoveltyScore      float64         `json:"novelty_score"`
	UrgencyScore      float64         `json:"urgency_score"`
	BridgingScore     float64         `json:"bridging_score"`
	TractabilityScore float64         `json:"tractability_score"`
	ImpactScore       float64         `json:"impact_score"`
	CommunityScore    float64         `json:"community_score"`
	StrategicFitScore float64         `json:"strategic_fit_score"`
	FinalScore        float64         `json:"final_score"`
	Confidence        float64         `json:"confidence"`
	Rationale         string          `json:"rationale"`
	SignalsJSON       json.RawMessage `json:"signals"`
	ExplanationJSON   json.RawMessage `json:"explanation"`
	ModelProvider     string          `json:"model_provider"`
	ModelName         string          `json:"model_name"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type DiscoveryDirectionWatch struct {
	DirectionKey            string          `json:"direction_key"`
	TopicShard              string          `json:"topic_shard"`
	DirectionSummary        string          `json:"direction_summary"`
	Status                  string          `json:"status"`
	LeadResearchItemID      *string         `json:"lead_research_item_id,omitempty"`
	LeadSource              string          `json:"lead_source"`
	StrongestRecommendation string          `json:"strongest_recommendation"`
	StrongestScore          float64         `json:"strongest_score"`
	StrongestConfidence     float64         `json:"strongest_confidence"`
	PredictedHorizonDays    int             `json:"predicted_horizon_days"`
	MergedCount             int             `json:"merged_count"`
	SupportSourcesJSON      json.RawMessage `json:"support_sources"`
	AgendaSourcesJSON       json.RawMessage `json:"agenda_sources"`
	LastMergedAt            time.Time       `json:"last_merged_at"`
	LastScheduledAt         *time.Time      `json:"last_scheduled_at,omitempty"`
	NextScheduledFor        *time.Time      `json:"next_scheduled_for,omitempty"`
	MetadataJSON            json.RawMessage `json:"metadata"`
	CreatedAt               time.Time       `json:"created_at"`
	UpdatedAt               time.Time       `json:"updated_at"`
}

type DiscoveryDirectionTaskSummary struct {
	TotalTasks          int        `json:"total_tasks"`
	QueuedTasks         int        `json:"queued_tasks"`
	RunningTasks        int        `json:"running_tasks"`
	SucceededTasks      int        `json:"succeeded_tasks"`
	FailedTasks         int        `json:"failed_tasks"`
	PartialTasks        int        `json:"partial_tasks"`
	SourceScanTasks     int        `json:"source_scan_tasks"`
	ActiveSourceScans   int        `json:"active_source_scans"`
	LatestTaskCreatedAt *time.Time `json:"latest_task_created_at,omitempty"`
	NextQueuedFor       *time.Time `json:"next_queued_for,omitempty"`
}

type DiscoveryDirectionDetail struct {
	Watch       DiscoveryDirectionWatch       `json:"watch"`
	TaskSummary DiscoveryDirectionTaskSummary `json:"task_summary"`
	RecentTasks []DiscoveryTask               `json:"recent_tasks"`
}

type CreateDiscoveryBatchParams struct {
	TriggerKind     string
	RootFiltersJSON json.RawMessage
}

type CreateDiscoveryTaskParams struct {
	BatchID          string
	ParentTaskID     *string
	TaskKind         string
	Priority         int
	Source           string
	TopicShard       string
	Query            string
	TargetKind       string
	TargetID         *string
	DirectionKey     string
	ScheduledFor     *time.Time
	InputPayloadJSON json.RawMessage
}

type UpdateDiscoveryBatchParams struct {
	ID          string
	Status      string
	SummaryJSON json.RawMessage
	LatestError string
	Finished    bool
}

type CompleteDiscoveryTaskParams struct {
	ID                string
	Status            string
	ResultPayloadJSON json.RawMessage
	Error             string
}

type ListDiscoveryTasksParams struct {
	Limit        int
	BatchID      string
	Status       string
	TaskKind     string
	TargetKind   string
	TargetID     string
	DirectionKey string
}

type ListScoutEvidenceParams struct {
	Limit           int
	ResearchItemID  string
	DiscoveryTaskID string
	Source          string
	TopicShard      string
}

type CreateScoutEvidenceParams struct {
	ResearchItemID    string
	ObservationID     *string
	DiscoveryTaskID   string
	Source            string
	TopicShard        string
	ScoutKey          string
	ScoutLabel        string
	Recommendation    string
	RelevanceScore    float64
	NoveltyScore      float64
	UrgencyScore      float64
	BridgingScore     float64
	TractabilityScore float64
	ImpactScore       float64
	CommunityScore    float64
	StrategicFitScore float64
	FinalScore        float64
	Confidence        float64
	Rationale         string
	SignalsJSON       json.RawMessage
	ExplanationJSON   json.RawMessage
	ModelProvider     string
	ModelName         string
}

type UpsertDiscoveryDirectionWatchParams struct {
	DirectionKey            string
	TopicShard              string
	DirectionSummary        string
	Status                  string
	LeadResearchItemID      *string
	LeadSource              string
	StrongestRecommendation string
	StrongestScore          float64
	StrongestConfidence     float64
	PredictedHorizonDays    int
	MergedCount             int
	SupportSourcesJSON      json.RawMessage
	AgendaSourcesJSON       json.RawMessage
	LastMergedAt            time.Time
	LastScheduledAt         *time.Time
	NextScheduledFor        *time.Time
	MetadataJSON            json.RawMessage
}

type ListDiscoveryDirectionWatchesParams struct {
	Limit        int
	Status       string
	TopicShard   string
	DirectionKey string
}

type UpdateDiscoveryDirectionWatchStatusParams struct {
	DirectionKey string
	Status       string
}

func (s *Store) CreateDiscoveryBatch(ctx context.Context, params CreateDiscoveryBatchParams) (DiscoveryBatch, error) {
	if s.db == nil {
		return DiscoveryBatch{}, fmt.Errorf("database not configured")
	}

	var batch DiscoveryBatch
	err := s.db.QueryRow(ctx, `
		INSERT INTO discovery_batches (
			trigger_kind,
			root_filters
		) VALUES (
			$1, $2
		)
		RETURNING
			id::text,
			trigger_kind,
			status,
			root_filters,
			summary,
			latest_error,
			created_at,
			updated_at,
			finished_at
	`,
		strings.TrimSpace(params.TriggerKind),
		coalesceJSON(params.RootFiltersJSON, json.RawMessage(`{}`)),
	).Scan(
		&batch.ID,
		&batch.TriggerKind,
		&batch.Status,
		&batch.RootFiltersJSON,
		&batch.SummaryJSON,
		&batch.LatestError,
		&batch.CreatedAt,
		&batch.UpdatedAt,
		&batch.FinishedAt,
	)
	if err != nil {
		return DiscoveryBatch{}, fmt.Errorf("create discovery batch: %w", err)
	}

	return batch, nil
}

func (s *Store) GetDiscoveryBatch(ctx context.Context, id string) (DiscoveryBatch, bool, error) {
	if s.db == nil {
		return DiscoveryBatch{}, false, fmt.Errorf("database not configured")
	}

	var batch DiscoveryBatch
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			trigger_kind,
			status,
			root_filters,
			summary,
			latest_error,
			created_at,
			updated_at,
			finished_at
		FROM discovery_batches
		WHERE id = $1::uuid
	`, id).Scan(
		&batch.ID,
		&batch.TriggerKind,
		&batch.Status,
		&batch.RootFiltersJSON,
		&batch.SummaryJSON,
		&batch.LatestError,
		&batch.CreatedAt,
		&batch.UpdatedAt,
		&batch.FinishedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return DiscoveryBatch{}, false, nil
		}
		return DiscoveryBatch{}, false, fmt.Errorf("get discovery batch: %w", err)
	}

	return batch, true, nil
}

func (s *Store) UpdateDiscoveryBatch(ctx context.Context, params UpdateDiscoveryBatchParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE discovery_batches
		SET status = $2,
			summary = $3,
			latest_error = $4,
			finished_at = CASE WHEN $5 THEN NOW() ELSE NULL END
		WHERE id = $1::uuid
	`, params.ID, strings.TrimSpace(params.Status), coalesceJSON(params.SummaryJSON, json.RawMessage(`{}`)), strings.TrimSpace(params.LatestError), params.Finished)
	if err != nil {
		return fmt.Errorf("update discovery batch: %w", err)
	}
	return nil
}

func (s *Store) CreateDiscoveryTaskWithWorkflow(ctx context.Context, params CreateDiscoveryTaskParams) (DiscoveryTask, error) {
	if s.db == nil {
		return DiscoveryTask{}, fmt.Errorf("database not configured")
	}

	if params.Priority <= 0 {
		params.Priority = 100
	}

	var task DiscoveryTask
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO discovery_tasks (
				batch_id,
				parent_task_id,
				task_kind,
				priority,
				source,
				topic_shard,
				query,
				target_kind,
				target_id,
				direction_key,
				scheduled_for,
				input_payload
			) VALUES (
				$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9::uuid, $10, COALESCE($11, NOW()), $12
			)
			RETURNING
				id::text,
				batch_id::text,
				CASE WHEN parent_task_id IS NULL THEN NULL ELSE parent_task_id::text END,
				task_kind,
				status,
				priority,
				source,
				topic_shard,
				query,
				target_kind,
				CASE WHEN target_id IS NULL THEN NULL ELSE target_id::text END,
				direction_key,
				scheduled_for,
				attempt,
				input_payload,
				result_payload,
				error,
				created_at,
				updated_at,
				started_at,
				finished_at
		`,
			params.BatchID,
			nullableStringPtr(params.ParentTaskID),
			strings.TrimSpace(params.TaskKind),
			params.Priority,
			strings.TrimSpace(params.Source),
			strings.TrimSpace(params.TopicShard),
			strings.TrimSpace(params.Query),
			strings.TrimSpace(params.TargetKind),
			nullableStringPtr(params.TargetID),
			strings.TrimSpace(params.DirectionKey),
			params.ScheduledFor,
			coalesceJSON(params.InputPayloadJSON, json.RawMessage(`{}`)),
		).Scan(
			&task.ID,
			&task.BatchID,
			&task.ParentTaskID,
			&task.TaskKind,
			&task.Status,
			&task.Priority,
			&task.Source,
			&task.TopicShard,
			&task.Query,
			&task.TargetKind,
			&task.TargetID,
			&task.DirectionKey,
			&task.ScheduledFor,
			&task.Attempt,
			&task.InputPayloadJSON,
			&task.ResultPayloadJSON,
			&task.Error,
			&task.CreatedAt,
			&task.UpdatedAt,
			&task.StartedAt,
			&task.FinishedAt,
		)
		if err != nil {
			return fmt.Errorf("insert discovery task: %w", err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO workflow_runs (
				workflow_kind,
				target_kind,
				target_id,
				scheduled_for,
				input_payload
			) VALUES (
				$1, 'discovery_task', $2::uuid, $3, $4
			)
		`,
			workflowKindForDiscoveryTask(task.TaskKind),
			task.ID,
			task.ScheduledFor,
			coalesceJSON(task.InputPayloadJSON, json.RawMessage(`{}`)),
		)
		if err != nil {
			return fmt.Errorf("create discovery task workflow run: %w", err)
		}

		return nil
	})
	if err != nil {
		return DiscoveryTask{}, err
	}

	if err := s.RefreshDiscoveryBatchSummary(ctx, task.BatchID); err != nil {
		return DiscoveryTask{}, err
	}

	return task, nil
}

func workflowKindForDiscoveryTask(taskKind string) string {
	switch strings.TrimSpace(taskKind) {
	case "source_scan":
		return "scout_source_scan"
	case "corroborate":
		return "scout_corroborate"
	case "hydrate_paper":
		return "scout_hydrate"
	default:
		return "scout_merge"
	}
}

func (s *Store) GetDiscoveryTask(ctx context.Context, id string) (DiscoveryTask, bool, error) {
	if s.db == nil {
		return DiscoveryTask{}, false, fmt.Errorf("database not configured")
	}

	var task DiscoveryTask
	err := s.db.QueryRow(ctx, `
		SELECT
			id::text,
			batch_id::text,
			CASE WHEN parent_task_id IS NULL THEN NULL ELSE parent_task_id::text END,
			task_kind,
			status,
			priority,
			source,
			topic_shard,
			query,
			target_kind,
			CASE WHEN target_id IS NULL THEN NULL ELSE target_id::text END,
			direction_key,
			scheduled_for,
			attempt,
			input_payload,
			result_payload,
			error,
			created_at,
			updated_at,
			started_at,
			finished_at
		FROM discovery_tasks
		WHERE id = $1::uuid
	`, id).Scan(
		&task.ID,
		&task.BatchID,
		&task.ParentTaskID,
		&task.TaskKind,
		&task.Status,
		&task.Priority,
		&task.Source,
		&task.TopicShard,
		&task.Query,
		&task.TargetKind,
		&task.TargetID,
		&task.DirectionKey,
		&task.ScheduledFor,
		&task.Attempt,
		&task.InputPayloadJSON,
		&task.ResultPayloadJSON,
		&task.Error,
		&task.CreatedAt,
		&task.UpdatedAt,
		&task.StartedAt,
		&task.FinishedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return DiscoveryTask{}, false, nil
		}
		return DiscoveryTask{}, false, fmt.Errorf("get discovery task: %w", err)
	}

	return task, true, nil
}

func (s *Store) GetDiscoveryTaskForWorkflowRun(ctx context.Context, workflowRunID string) (DiscoveryTask, bool, error) {
	if s.db == nil {
		return DiscoveryTask{}, false, fmt.Errorf("database not configured")
	}

	var task DiscoveryTask
	err := s.db.QueryRow(ctx, `
		SELECT
			dt.id::text,
			dt.batch_id::text,
			CASE WHEN dt.parent_task_id IS NULL THEN NULL ELSE dt.parent_task_id::text END,
			dt.task_kind,
			dt.status,
			dt.priority,
			dt.source,
			dt.topic_shard,
			dt.query,
			dt.target_kind,
			CASE WHEN dt.target_id IS NULL THEN NULL ELSE dt.target_id::text END,
			dt.direction_key,
			dt.scheduled_for,
			dt.attempt,
			dt.input_payload,
			dt.result_payload,
			dt.error,
			dt.created_at,
			dt.updated_at,
			dt.started_at,
			dt.finished_at
		FROM workflow_runs wr
		JOIN discovery_tasks dt
		  ON wr.target_kind = 'discovery_task'
		 AND wr.target_id = dt.id
		WHERE wr.id = $1::uuid
	`, workflowRunID).Scan(
		&task.ID,
		&task.BatchID,
		&task.ParentTaskID,
		&task.TaskKind,
		&task.Status,
		&task.Priority,
		&task.Source,
		&task.TopicShard,
		&task.Query,
		&task.TargetKind,
		&task.TargetID,
		&task.DirectionKey,
		&task.ScheduledFor,
		&task.Attempt,
		&task.InputPayloadJSON,
		&task.ResultPayloadJSON,
		&task.Error,
		&task.CreatedAt,
		&task.UpdatedAt,
		&task.StartedAt,
		&task.FinishedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return DiscoveryTask{}, false, nil
		}
		return DiscoveryTask{}, false, fmt.Errorf("get discovery task for workflow run: %w", err)
	}

	return task, true, nil
}

func (s *Store) MarkDiscoveryTaskRunning(ctx context.Context, id string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE discovery_tasks
		SET status = 'running',
			attempt = attempt + 1,
			started_at = COALESCE(started_at, NOW()),
			error = ''
		WHERE id = $1::uuid
	`, id)
	if err != nil {
		return fmt.Errorf("mark discovery task running: %w", err)
	}

	return nil
}

func (s *Store) CompleteDiscoveryTask(ctx context.Context, params CompleteDiscoveryTaskParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	var batchID string
	err := s.db.QueryRow(ctx, `
		UPDATE discovery_tasks
		SET status = $2,
			result_payload = $3,
			error = NULLIF($4, ''),
			finished_at = NOW()
		WHERE id = $1::uuid
		RETURNING batch_id::text
	`,
		params.ID,
		strings.TrimSpace(params.Status),
		coalesceJSON(params.ResultPayloadJSON, json.RawMessage(`{}`)),
		params.Error,
	).Scan(&batchID)
	if err != nil {
		return fmt.Errorf("complete discovery task: %w", err)
	}

	return s.RefreshDiscoveryBatchSummary(ctx, batchID)
}

func (s *Store) RequeueRunningDiscoveryTasks(ctx context.Context, taskKinds []string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	if len(taskKinds) == 0 {
		return nil
	}

	_, err := s.db.Exec(ctx, `
		UPDATE discovery_tasks
		SET status = 'queued',
			error = ''
		WHERE status = 'running'
		  AND task_kind = ANY($1)
	`, taskKinds)
	if err != nil {
		return fmt.Errorf("requeue running discovery tasks: %w", err)
	}

	return nil
}

func (s *Store) RefreshDiscoveryBatchSummary(ctx context.Context, batchID string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT task_kind, status, COALESCE(error, ''), parent_task_id IS NULL
		FROM discovery_tasks
		WHERE batch_id = $1::uuid
	`, batchID)
	if err != nil {
		return fmt.Errorf("query discovery batch tasks: %w", err)
	}
	defer rows.Close()

	total := 0
	rootTasks := 0
	statusCounts := map[string]int{}
	taskKindCounts := map[string]int{}
	latestError := ""
	for rows.Next() {
		var taskKind string
		var status string
		var errorText string
		var isRoot bool
		if err := rows.Scan(&taskKind, &status, &errorText, &isRoot); err != nil {
			return fmt.Errorf("scan discovery batch task: %w", err)
		}
		total++
		if isRoot {
			rootTasks++
		}
		statusCounts[status]++
		taskKindCounts[taskKind]++
		if strings.TrimSpace(errorText) != "" {
			latestError = strings.TrimSpace(errorText)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate discovery batch tasks: %w", err)
	}

	status := "queued"
	switch {
	case total == 0:
		status = "queued"
	case statusCounts["running"] > 0:
		status = "running"
	case statusCounts["queued"] > 0 && total != statusCounts["queued"]:
		status = "running"
	case statusCounts["queued"] == total:
		status = "queued"
	case statusCounts["failed"] == total:
		status = "failed"
	case statusCounts["cancelled"] == total:
		status = "cancelled"
	case statusCounts["failed"] > 0 || statusCounts["partial"] > 0 || statusCounts["cancelled"] > 0:
		status = "partial"
	default:
		status = "succeeded"
	}

	summaryJSON, err := json.Marshal(map[string]any{
		"task_count":      total,
		"root_task_count": rootTasks,
		"status_counts":   statusCounts,
		"task_kinds":      taskKindCounts,
	})
	if err != nil {
		return fmt.Errorf("marshal discovery batch summary: %w", err)
	}

	_, err = s.db.Exec(ctx, `
		UPDATE discovery_batches
		SET status = $2,
			summary = $3,
			latest_error = $4,
			finished_at = CASE WHEN $2 IN ('succeeded', 'partial', 'failed', 'cancelled') THEN NOW() ELSE NULL END
		WHERE id = $1::uuid
	`, batchID, status, summaryJSON, latestError)
	if err != nil {
		return fmt.Errorf("update discovery batch summary: %w", err)
	}

	return nil
}

func (s *Store) ListDiscoveryTasks(ctx context.Context, params ListDiscoveryTasksParams) ([]DiscoveryTask, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 50
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			batch_id::text,
			CASE WHEN parent_task_id IS NULL THEN NULL ELSE parent_task_id::text END,
			task_kind,
			status,
			priority,
			source,
			topic_shard,
			query,
			target_kind,
			CASE WHEN target_id IS NULL THEN NULL ELSE target_id::text END,
			direction_key,
			scheduled_for,
			attempt,
			input_payload,
			result_payload,
			error,
			created_at,
			updated_at,
			started_at,
			finished_at
		FROM discovery_tasks
		WHERE ($1 = '' OR batch_id = $1::uuid)
		  AND ($2 = '' OR status = $2)
		  AND ($3 = '' OR task_kind = $3)
		  AND ($4 = '' OR target_kind = $4)
		  AND ($5 = '' OR target_id = $5::uuid)
		  AND ($6 = '' OR direction_key = $6)
		ORDER BY created_at DESC
		LIMIT $7
	`, strings.TrimSpace(params.BatchID), strings.TrimSpace(params.Status), strings.TrimSpace(params.TaskKind), strings.TrimSpace(params.TargetKind), strings.TrimSpace(params.TargetID), strings.TrimSpace(params.DirectionKey), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list discovery tasks: %w", err)
	}
	defer rows.Close()

	out := make([]DiscoveryTask, 0)
	for rows.Next() {
		var task DiscoveryTask
		if err := rows.Scan(
			&task.ID,
			&task.BatchID,
			&task.ParentTaskID,
			&task.TaskKind,
			&task.Status,
			&task.Priority,
			&task.Source,
			&task.TopicShard,
			&task.Query,
			&task.TargetKind,
			&task.TargetID,
			&task.DirectionKey,
			&task.ScheduledFor,
			&task.Attempt,
			&task.InputPayloadJSON,
			&task.ResultPayloadJSON,
			&task.Error,
			&task.CreatedAt,
			&task.UpdatedAt,
			&task.StartedAt,
			&task.FinishedAt,
		); err != nil {
			return nil, fmt.Errorf("scan discovery task: %w", err)
		}
		out = append(out, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate discovery tasks: %w", err)
	}

	return out, nil
}

func (s *Store) CreateScoutEvidence(ctx context.Context, params CreateScoutEvidenceParams) (ScoutEvidence, error) {
	if s.db == nil {
		return ScoutEvidence{}, fmt.Errorf("database not configured")
	}

	var evidence ScoutEvidence
	err := s.db.QueryRow(ctx, `
		INSERT INTO scout_evidence (
			research_item_id,
			observation_id,
			discovery_task_id,
			source,
			topic_shard,
			scout_key,
			scout_label,
			recommendation,
			relevance_score,
			novelty_score,
			urgency_score,
			bridging_score,
			tractability_score,
			impact_score,
			community_score,
			strategic_fit_score,
			final_score,
			confidence,
			rationale,
			signals,
			explanation,
			model_provider,
			model_name
		) VALUES (
			$1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23
		)
		RETURNING
			id::text,
			research_item_id::text,
			CASE WHEN observation_id IS NULL THEN NULL ELSE observation_id::text END,
			discovery_task_id::text,
			source,
			topic_shard,
			scout_key,
			scout_label,
			recommendation,
			relevance_score,
			novelty_score,
			urgency_score,
			bridging_score,
			tractability_score,
			impact_score,
			community_score,
			strategic_fit_score,
			final_score,
			confidence,
			rationale,
			signals,
			explanation,
			model_provider,
			model_name,
			created_at,
			updated_at
	`,
		params.ResearchItemID,
		nullableStringPtr(params.ObservationID),
		params.DiscoveryTaskID,
		strings.TrimSpace(params.Source),
		strings.TrimSpace(params.TopicShard),
		params.ScoutKey,
		params.ScoutLabel,
		params.Recommendation,
		params.RelevanceScore,
		params.NoveltyScore,
		params.UrgencyScore,
		params.BridgingScore,
		params.TractabilityScore,
		params.ImpactScore,
		params.CommunityScore,
		params.StrategicFitScore,
		params.FinalScore,
		params.Confidence,
		params.Rationale,
		coalesceJSON(params.SignalsJSON, json.RawMessage(`{}`)),
		coalesceJSON(params.ExplanationJSON, json.RawMessage(`{}`)),
		strings.TrimSpace(params.ModelProvider),
		strings.TrimSpace(params.ModelName),
	).Scan(
		&evidence.ID,
		&evidence.ResearchItemID,
		&evidence.ObservationID,
		&evidence.DiscoveryTaskID,
		&evidence.Source,
		&evidence.TopicShard,
		&evidence.ScoutKey,
		&evidence.ScoutLabel,
		&evidence.Recommendation,
		&evidence.RelevanceScore,
		&evidence.NoveltyScore,
		&evidence.UrgencyScore,
		&evidence.BridgingScore,
		&evidence.TractabilityScore,
		&evidence.ImpactScore,
		&evidence.CommunityScore,
		&evidence.StrategicFitScore,
		&evidence.FinalScore,
		&evidence.Confidence,
		&evidence.Rationale,
		&evidence.SignalsJSON,
		&evidence.ExplanationJSON,
		&evidence.ModelProvider,
		&evidence.ModelName,
		&evidence.CreatedAt,
		&evidence.UpdatedAt,
	)
	if err != nil {
		return ScoutEvidence{}, fmt.Errorf("create scout evidence: %w", err)
	}

	return evidence, nil
}

func (s *Store) ListScoutEvidence(ctx context.Context, params ListScoutEvidenceParams) ([]ScoutEvidence, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 50
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			research_item_id::text,
			CASE WHEN observation_id IS NULL THEN NULL ELSE observation_id::text END,
			discovery_task_id::text,
			source,
			topic_shard,
			scout_key,
			scout_label,
			recommendation,
			relevance_score,
			novelty_score,
			urgency_score,
			bridging_score,
			tractability_score,
			impact_score,
			community_score,
			strategic_fit_score,
			final_score,
			confidence,
			rationale,
			signals,
			explanation,
			model_provider,
			model_name,
			created_at,
			updated_at
		FROM scout_evidence
		WHERE ($1 = '' OR research_item_id = $1::uuid)
		  AND ($2 = '' OR discovery_task_id = $2::uuid)
		  AND ($3 = '' OR source = $3)
		  AND ($4 = '' OR topic_shard = $4)
		ORDER BY created_at DESC
		LIMIT $5
	`, strings.TrimSpace(params.ResearchItemID), strings.TrimSpace(params.DiscoveryTaskID), strings.TrimSpace(params.Source), strings.TrimSpace(params.TopicShard), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list scout evidence: %w", err)
	}
	defer rows.Close()

	out := make([]ScoutEvidence, 0)
	for rows.Next() {
		var evidence ScoutEvidence
		if err := rows.Scan(
			&evidence.ID,
			&evidence.ResearchItemID,
			&evidence.ObservationID,
			&evidence.DiscoveryTaskID,
			&evidence.Source,
			&evidence.TopicShard,
			&evidence.ScoutKey,
			&evidence.ScoutLabel,
			&evidence.Recommendation,
			&evidence.RelevanceScore,
			&evidence.NoveltyScore,
			&evidence.UrgencyScore,
			&evidence.BridgingScore,
			&evidence.TractabilityScore,
			&evidence.ImpactScore,
			&evidence.CommunityScore,
			&evidence.StrategicFitScore,
			&evidence.FinalScore,
			&evidence.Confidence,
			&evidence.Rationale,
			&evidence.SignalsJSON,
			&evidence.ExplanationJSON,
			&evidence.ModelProvider,
			&evidence.ModelName,
			&evidence.CreatedAt,
			&evidence.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan scout evidence: %w", err)
		}
		out = append(out, evidence)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate scout evidence: %w", err)
	}

	return out, nil
}

func (s *Store) ListLatestScoutEvidenceForResearchItem(ctx context.Context, researchItemID string) ([]ScoutEvidence, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT DISTINCT ON (COALESCE(observation_id::text, ''), scout_key)
			id::text,
			research_item_id::text,
			CASE WHEN observation_id IS NULL THEN NULL ELSE observation_id::text END,
			discovery_task_id::text,
			source,
			topic_shard,
			scout_key,
			scout_label,
			recommendation,
			relevance_score,
			novelty_score,
			urgency_score,
			bridging_score,
			tractability_score,
			impact_score,
			community_score,
			strategic_fit_score,
			final_score,
			confidence,
			rationale,
			signals,
			explanation,
			model_provider,
			model_name,
			created_at,
			updated_at
		FROM scout_evidence
		WHERE research_item_id = $1::uuid
		ORDER BY COALESCE(observation_id::text, ''), scout_key, created_at DESC
	`, researchItemID)
	if err != nil {
		return nil, fmt.Errorf("list latest scout evidence: %w", err)
	}
	defer rows.Close()

	out := make([]ScoutEvidence, 0)
	for rows.Next() {
		var evidence ScoutEvidence
		if err := rows.Scan(
			&evidence.ID,
			&evidence.ResearchItemID,
			&evidence.ObservationID,
			&evidence.DiscoveryTaskID,
			&evidence.Source,
			&evidence.TopicShard,
			&evidence.ScoutKey,
			&evidence.ScoutLabel,
			&evidence.Recommendation,
			&evidence.RelevanceScore,
			&evidence.NoveltyScore,
			&evidence.UrgencyScore,
			&evidence.BridgingScore,
			&evidence.TractabilityScore,
			&evidence.ImpactScore,
			&evidence.CommunityScore,
			&evidence.StrategicFitScore,
			&evidence.FinalScore,
			&evidence.Confidence,
			&evidence.Rationale,
			&evidence.SignalsJSON,
			&evidence.ExplanationJSON,
			&evidence.ModelProvider,
			&evidence.ModelName,
			&evidence.CreatedAt,
			&evidence.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan latest scout evidence: %w", err)
		}
		out = append(out, evidence)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate latest scout evidence: %w", err)
	}

	return out, nil
}

func (s *Store) HasQueuedDirectionScan(ctx context.Context, directionKey, topicShard string, until time.Time) (bool, error) {
	if s.db == nil {
		return false, fmt.Errorf("database not configured")
	}

	var exists bool
	err := s.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM discovery_tasks
			WHERE task_kind = 'source_scan'
			  AND status IN ('queued', 'running')
			  AND direction_key = $1
			  AND topic_shard = $2
			  AND scheduled_for <= $3
		)
	`, strings.TrimSpace(directionKey), strings.TrimSpace(topicShard), until.UTC()).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("query queued direction scan: %w", err)
	}

	return exists, nil
}

func (s *Store) HasPendingDiscoveryTask(ctx context.Context, batchID string, taskKind string, targetKind string, targetID string) (bool, error) {
	if s.db == nil {
		return false, fmt.Errorf("database not configured")
	}

	var exists bool
	err := s.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM discovery_tasks
			WHERE batch_id = $1::uuid
			  AND task_kind = $2
			  AND target_kind = $3
			  AND target_id = $4::uuid
			  AND status IN ('queued', 'running')
		)
	`, batchID, strings.TrimSpace(taskKind), strings.TrimSpace(targetKind), targetID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("query pending discovery task: %w", err)
	}
	return exists, nil
}

func (s *Store) UpsertDiscoveryDirectionWatch(ctx context.Context, params UpsertDiscoveryDirectionWatchParams) (DiscoveryDirectionWatch, error) {
	if s.db == nil {
		return DiscoveryDirectionWatch{}, fmt.Errorf("database not configured")
	}
	if params.MergedCount <= 0 {
		params.MergedCount = 1
	}
	if params.LastMergedAt.IsZero() {
		params.LastMergedAt = time.Now().UTC()
	}
	if strings.TrimSpace(params.Status) == "" {
		params.Status = "active"
	}

	var watch DiscoveryDirectionWatch
	err := s.db.QueryRow(ctx, `
		INSERT INTO discovery_direction_watches (
			direction_key,
			topic_shard,
			direction_summary,
			status,
			lead_research_item_id,
			lead_source,
			strongest_recommendation,
			strongest_score,
			strongest_confidence,
			predicted_horizon_days,
			merged_count,
			support_sources,
			agenda_sources,
			last_merged_at,
			last_scheduled_at,
			next_scheduled_for,
			metadata
		) VALUES (
			$1, $2, $3, $4, $5::uuid, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17
		)
		ON CONFLICT (direction_key) DO UPDATE
		SET topic_shard = CASE
				WHEN EXCLUDED.topic_shard <> '' THEN EXCLUDED.topic_shard
				ELSE discovery_direction_watches.topic_shard
			END,
			direction_summary = CASE
				WHEN EXCLUDED.direction_summary <> '' THEN EXCLUDED.direction_summary
				ELSE discovery_direction_watches.direction_summary
			END,
			status = CASE
				WHEN discovery_direction_watches.status IN ('paused', 'dismissed') THEN discovery_direction_watches.status
				ELSE EXCLUDED.status
			END,
			lead_research_item_id = COALESCE(EXCLUDED.lead_research_item_id, discovery_direction_watches.lead_research_item_id),
			lead_source = CASE
				WHEN EXCLUDED.lead_source <> '' THEN EXCLUDED.lead_source
				ELSE discovery_direction_watches.lead_source
			END,
			strongest_recommendation = CASE
				WHEN EXCLUDED.strongest_score >= discovery_direction_watches.strongest_score THEN EXCLUDED.strongest_recommendation
				ELSE discovery_direction_watches.strongest_recommendation
			END,
			strongest_score = GREATEST(discovery_direction_watches.strongest_score, EXCLUDED.strongest_score),
			strongest_confidence = CASE
				WHEN EXCLUDED.strongest_score >= discovery_direction_watches.strongest_score THEN EXCLUDED.strongest_confidence
				ELSE GREATEST(discovery_direction_watches.strongest_confidence, EXCLUDED.strongest_confidence)
			END,
			predicted_horizon_days = CASE
				WHEN EXCLUDED.predicted_horizon_days > 0 THEN EXCLUDED.predicted_horizon_days
				ELSE discovery_direction_watches.predicted_horizon_days
			END,
			merged_count = discovery_direction_watches.merged_count + EXCLUDED.merged_count,
			support_sources = EXCLUDED.support_sources,
			agenda_sources = CASE
				WHEN jsonb_typeof(EXCLUDED.agenda_sources) = 'array' AND jsonb_array_length(EXCLUDED.agenda_sources) > 0 THEN EXCLUDED.agenda_sources
				ELSE discovery_direction_watches.agenda_sources
			END,
			last_merged_at = GREATEST(discovery_direction_watches.last_merged_at, EXCLUDED.last_merged_at),
			last_scheduled_at = COALESCE(EXCLUDED.last_scheduled_at, discovery_direction_watches.last_scheduled_at),
			next_scheduled_for = COALESCE(EXCLUDED.next_scheduled_for, discovery_direction_watches.next_scheduled_for),
			metadata = CASE
				WHEN EXCLUDED.metadata <> '{}'::jsonb THEN EXCLUDED.metadata
				ELSE discovery_direction_watches.metadata
			END
		RETURNING
			direction_key,
			topic_shard,
			direction_summary,
			status,
			CASE WHEN lead_research_item_id IS NULL THEN NULL ELSE lead_research_item_id::text END,
			lead_source,
			strongest_recommendation,
			strongest_score,
			strongest_confidence,
			predicted_horizon_days,
			merged_count,
			support_sources,
			agenda_sources,
			last_merged_at,
			last_scheduled_at,
			next_scheduled_for,
			metadata,
			created_at,
			updated_at
	`,
		strings.TrimSpace(params.DirectionKey),
		strings.TrimSpace(params.TopicShard),
		strings.TrimSpace(params.DirectionSummary),
		strings.TrimSpace(params.Status),
		nullableStringPtr(params.LeadResearchItemID),
		strings.TrimSpace(params.LeadSource),
		strings.TrimSpace(params.StrongestRecommendation),
		params.StrongestScore,
		params.StrongestConfidence,
		params.PredictedHorizonDays,
		params.MergedCount,
		coalesceJSON(params.SupportSourcesJSON, json.RawMessage(`[]`)),
		coalesceJSON(params.AgendaSourcesJSON, json.RawMessage(`[]`)),
		params.LastMergedAt.UTC(),
		params.LastScheduledAt,
		params.NextScheduledFor,
		coalesceJSON(params.MetadataJSON, json.RawMessage(`{}`)),
	).Scan(
		&watch.DirectionKey,
		&watch.TopicShard,
		&watch.DirectionSummary,
		&watch.Status,
		&watch.LeadResearchItemID,
		&watch.LeadSource,
		&watch.StrongestRecommendation,
		&watch.StrongestScore,
		&watch.StrongestConfidence,
		&watch.PredictedHorizonDays,
		&watch.MergedCount,
		&watch.SupportSourcesJSON,
		&watch.AgendaSourcesJSON,
		&watch.LastMergedAt,
		&watch.LastScheduledAt,
		&watch.NextScheduledFor,
		&watch.MetadataJSON,
		&watch.CreatedAt,
		&watch.UpdatedAt,
	)
	if err != nil {
		return DiscoveryDirectionWatch{}, fmt.Errorf("upsert discovery direction watch: %w", err)
	}

	return watch, nil
}

func (s *Store) GetDiscoveryDirectionWatch(ctx context.Context, directionKey string) (DiscoveryDirectionWatch, bool, error) {
	if s.db == nil {
		return DiscoveryDirectionWatch{}, false, fmt.Errorf("database not configured")
	}

	var watch DiscoveryDirectionWatch
	err := s.db.QueryRow(ctx, `
		SELECT
			direction_key,
			topic_shard,
			direction_summary,
			status,
			CASE WHEN lead_research_item_id IS NULL THEN NULL ELSE lead_research_item_id::text END,
			lead_source,
			strongest_recommendation,
			strongest_score,
			strongest_confidence,
			predicted_horizon_days,
			merged_count,
			support_sources,
			agenda_sources,
			last_merged_at,
			last_scheduled_at,
			next_scheduled_for,
			metadata,
			created_at,
			updated_at
		FROM discovery_direction_watches
		WHERE direction_key = $1
	`, strings.TrimSpace(directionKey)).Scan(
		&watch.DirectionKey,
		&watch.TopicShard,
		&watch.DirectionSummary,
		&watch.Status,
		&watch.LeadResearchItemID,
		&watch.LeadSource,
		&watch.StrongestRecommendation,
		&watch.StrongestScore,
		&watch.StrongestConfidence,
		&watch.PredictedHorizonDays,
		&watch.MergedCount,
		&watch.SupportSourcesJSON,
		&watch.AgendaSourcesJSON,
		&watch.LastMergedAt,
		&watch.LastScheduledAt,
		&watch.NextScheduledFor,
		&watch.MetadataJSON,
		&watch.CreatedAt,
		&watch.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return DiscoveryDirectionWatch{}, false, nil
		}
		return DiscoveryDirectionWatch{}, false, fmt.Errorf("get discovery direction watch: %w", err)
	}

	return watch, true, nil
}

func (s *Store) ListDiscoveryDirectionWatches(ctx context.Context, params ListDiscoveryDirectionWatchesParams) ([]DiscoveryDirectionWatch, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 50
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			direction_key,
			topic_shard,
			direction_summary,
			status,
			CASE WHEN lead_research_item_id IS NULL THEN NULL ELSE lead_research_item_id::text END,
			lead_source,
			strongest_recommendation,
			strongest_score,
			strongest_confidence,
			predicted_horizon_days,
			merged_count,
			support_sources,
			agenda_sources,
			last_merged_at,
			last_scheduled_at,
			next_scheduled_for,
			metadata,
			created_at,
			updated_at
		FROM discovery_direction_watches
		WHERE ($1 = '' OR status = $1)
		  AND ($2 = '' OR topic_shard = $2)
		  AND ($3 = '' OR direction_key = $3)
		ORDER BY updated_at DESC
		LIMIT $4
	`, strings.TrimSpace(params.Status), strings.TrimSpace(params.TopicShard), strings.TrimSpace(params.DirectionKey), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list discovery direction watches: %w", err)
	}
	defer rows.Close()

	out := make([]DiscoveryDirectionWatch, 0)
	for rows.Next() {
		var watch DiscoveryDirectionWatch
		if err := rows.Scan(
			&watch.DirectionKey,
			&watch.TopicShard,
			&watch.DirectionSummary,
			&watch.Status,
			&watch.LeadResearchItemID,
			&watch.LeadSource,
			&watch.StrongestRecommendation,
			&watch.StrongestScore,
			&watch.StrongestConfidence,
			&watch.PredictedHorizonDays,
			&watch.MergedCount,
			&watch.SupportSourcesJSON,
			&watch.AgendaSourcesJSON,
			&watch.LastMergedAt,
			&watch.LastScheduledAt,
			&watch.NextScheduledFor,
			&watch.MetadataJSON,
			&watch.CreatedAt,
			&watch.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan discovery direction watch: %w", err)
		}
		out = append(out, watch)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate discovery direction watches: %w", err)
	}

	return out, nil
}

func (s *Store) UpdateDiscoveryDirectionWatchStatus(ctx context.Context, params UpdateDiscoveryDirectionWatchStatusParams) (DiscoveryDirectionWatch, bool, error) {
	if s.db == nil {
		return DiscoveryDirectionWatch{}, false, fmt.Errorf("database not configured")
	}

	var watch DiscoveryDirectionWatch
	err := s.db.QueryRow(ctx, `
		UPDATE discovery_direction_watches
		SET status = $2,
			next_scheduled_for = CASE
				WHEN $2 IN ('paused', 'dismissed') THEN NULL
				ELSE next_scheduled_for
			END
		WHERE direction_key = $1
		RETURNING
			direction_key,
			topic_shard,
			direction_summary,
			status,
			CASE WHEN lead_research_item_id IS NULL THEN NULL ELSE lead_research_item_id::text END,
			lead_source,
			strongest_recommendation,
			strongest_score,
			strongest_confidence,
			predicted_horizon_days,
			merged_count,
			support_sources,
			agenda_sources,
			last_merged_at,
			last_scheduled_at,
			next_scheduled_for,
			metadata,
			created_at,
			updated_at
	`, strings.TrimSpace(params.DirectionKey), strings.TrimSpace(params.Status)).Scan(
		&watch.DirectionKey,
		&watch.TopicShard,
		&watch.DirectionSummary,
		&watch.Status,
		&watch.LeadResearchItemID,
		&watch.LeadSource,
		&watch.StrongestRecommendation,
		&watch.StrongestScore,
		&watch.StrongestConfidence,
		&watch.PredictedHorizonDays,
		&watch.MergedCount,
		&watch.SupportSourcesJSON,
		&watch.AgendaSourcesJSON,
		&watch.LastMergedAt,
		&watch.LastScheduledAt,
		&watch.NextScheduledFor,
		&watch.MetadataJSON,
		&watch.CreatedAt,
		&watch.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return DiscoveryDirectionWatch{}, false, nil
		}
		return DiscoveryDirectionWatch{}, false, fmt.Errorf("update discovery direction watch status: %w", err)
	}

	return watch, true, nil
}

func (s *Store) GetDiscoveryDirectionDetail(ctx context.Context, directionKey string, recentTaskLimit int) (DiscoveryDirectionDetail, bool, error) {
	if s.db == nil {
		return DiscoveryDirectionDetail{}, false, fmt.Errorf("database not configured")
	}
	if recentTaskLimit <= 0 {
		recentTaskLimit = 10
	}

	watch, ok, err := s.GetDiscoveryDirectionWatch(ctx, directionKey)
	if err != nil {
		return DiscoveryDirectionDetail{}, false, err
	}
	if !ok {
		return DiscoveryDirectionDetail{}, false, nil
	}

	var summary DiscoveryDirectionTaskSummary
	err = s.db.QueryRow(ctx, `
		SELECT
			COUNT(*)::int,
			COUNT(*) FILTER (WHERE status = 'queued')::int,
			COUNT(*) FILTER (WHERE status = 'running')::int,
			COUNT(*) FILTER (WHERE status = 'succeeded')::int,
			COUNT(*) FILTER (WHERE status = 'failed')::int,
			COUNT(*) FILTER (WHERE status = 'partial')::int,
			COUNT(*) FILTER (WHERE task_kind = 'source_scan')::int,
			COUNT(*) FILTER (WHERE task_kind = 'source_scan' AND status IN ('queued', 'running'))::int,
			MAX(created_at),
			MIN(scheduled_for) FILTER (WHERE status = 'queued')
		FROM discovery_tasks
		WHERE direction_key = $1
	`, strings.TrimSpace(directionKey)).Scan(
		&summary.TotalTasks,
		&summary.QueuedTasks,
		&summary.RunningTasks,
		&summary.SucceededTasks,
		&summary.FailedTasks,
		&summary.PartialTasks,
		&summary.SourceScanTasks,
		&summary.ActiveSourceScans,
		&summary.LatestTaskCreatedAt,
		&summary.NextQueuedFor,
	)
	if err != nil {
		return DiscoveryDirectionDetail{}, false, fmt.Errorf("get discovery direction task summary: %w", err)
	}

	recentTasks, err := s.ListDiscoveryTasks(ctx, ListDiscoveryTasksParams{
		Limit:        recentTaskLimit,
		DirectionKey: directionKey,
	})
	if err != nil {
		return DiscoveryDirectionDetail{}, false, err
	}

	return DiscoveryDirectionDetail{
		Watch:       watch,
		TaskSummary: summary,
		RecentTasks: recentTasks,
	}, true, nil
}
