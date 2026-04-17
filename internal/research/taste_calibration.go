package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

type TasteBacktestRun struct {
	ID                string          `json:"id"`
	WorkflowRunID     *string         `json:"workflow_run_id,omitempty"`
	VersionID         string          `json:"version_id"`
	VersionName       string          `json:"version_name"`
	Source            string          `json:"source"`
	TopicShardsJSON   json.RawMessage `json:"topic_shards"`
	FromDate          *time.Time      `json:"from_date,omitempty"`
	ToDate            *time.Time      `json:"to_date,omitempty"`
	SampleLimit       int             `json:"sample_limit"`
	Status            string          `json:"status"`
	SummaryMetrics    json.RawMessage `json:"summary_metrics"`
	ReportMarkdownURI string          `json:"report_markdown_uri"`
	ReportJSONURI     string          `json:"report_json_uri"`
	Error             string          `json:"error"`
	CreatedAt         time.Time       `json:"created_at"`
	FinishedAt        *time.Time      `json:"finished_at,omitempty"`
}

type TasteBacktestExample struct {
	ID                     string          `json:"id"`
	BacktestRunID          string          `json:"backtest_run_id"`
	Source                 string          `json:"source"`
	ExternalID             string          `json:"external_id"`
	CanonicalKey           string          `json:"canonical_key"`
	CanonicalURL           string          `json:"canonical_url"`
	Title                  string          `json:"title"`
	TopicShard             string          `json:"topic_shard"`
	PublishedAt            *time.Time      `json:"published_at,omitempty"`
	InputSnapshotJSON      json.RawMessage `json:"input_snapshot"`
	PredictedScoresJSON    json.RawMessage `json:"predicted_scores"`
	PredictedDirectionJSON json.RawMessage `json:"predicted_direction"`
	OutcomeSnapshotJSON    json.RawMessage `json:"outcome_snapshot"`
	OutcomeScore           float64         `json:"outcome_score"`
	Label                  string          `json:"label"`
	CreatedAt              time.Time       `json:"created_at"`
}

type TasteMetricSnapshot struct {
	ID            string          `json:"id"`
	WorkflowRunID *string         `json:"workflow_run_id,omitempty"`
	VersionID     string          `json:"version_id"`
	VersionName   string          `json:"version_name"`
	MetricKind    string          `json:"metric_kind"`
	WindowLabel   string          `json:"window_label"`
	PayloadJSON   json.RawMessage `json:"payload"`
	CreatedAt     time.Time       `json:"created_at"`
}

type TasteConvergenceEvent struct {
	ID                         string          `json:"id"`
	ResearchItemID             string          `json:"research_item_id"`
	VersionID                  string          `json:"version_id"`
	VersionName                string          `json:"version_name"`
	DirectionKey               string          `json:"direction_key"`
	LagDays                    int             `json:"lag_days"`
	SignalStrength             float64         `json:"signal_strength"`
	MatchedResearchItemIDsJSON json.RawMessage `json:"matched_research_item_ids"`
	EvidenceJSON               json.RawMessage `json:"evidence"`
	CreatedAt                  time.Time       `json:"created_at"`
}

type TasteInternalConsistencyEvent struct {
	ID             string          `json:"id"`
	ResearchItemID string          `json:"research_item_id"`
	ProposalID     *string         `json:"proposal_id,omitempty"`
	ExperimentID   *string         `json:"experiment_id,omitempty"`
	ReportID       *string         `json:"report_id,omitempty"`
	VersionID      string          `json:"version_id"`
	VersionName    string          `json:"version_name"`
	OutcomeScore   float64         `json:"outcome_score"`
	Label          string          `json:"label"`
	EvidenceJSON   json.RawMessage `json:"evidence"`
	CreatedAt      time.Time       `json:"created_at"`
}

type CreateTasteBacktestRunParams struct {
	WorkflowRunID   *string
	VersionID       string
	Source          string
	TopicShardsJSON json.RawMessage
	FromDate        *time.Time
	ToDate          *time.Time
	SampleLimit     int
	Status          string
}

type CompleteTasteBacktestRunParams struct {
	ID                 string
	Status             string
	SummaryMetricsJSON json.RawMessage
	ReportMarkdownURI  string
	ReportJSONURI      string
	Error              string
}

type CreateTasteBacktestExampleParams struct {
	BacktestRunID          string
	Source                 string
	ExternalID             string
	CanonicalKey           string
	CanonicalURL           string
	Title                  string
	TopicShard             string
	PublishedAt            *time.Time
	InputSnapshotJSON      json.RawMessage
	PredictedScoresJSON    json.RawMessage
	PredictedDirectionJSON json.RawMessage
	OutcomeSnapshotJSON    json.RawMessage
	OutcomeScore           float64
	Label                  string
}

type CreateTasteMetricSnapshotParams struct {
	WorkflowRunID *string
	VersionID     string
	MetricKind    string
	WindowLabel   string
	PayloadJSON   json.RawMessage
}

type UpsertTasteConvergenceEventParams struct {
	ResearchItemID             string
	VersionID                  string
	DirectionKey               string
	LagDays                    int
	SignalStrength             float64
	MatchedResearchItemIDsJSON json.RawMessage
	EvidenceJSON               json.RawMessage
}

type CreateTasteInternalConsistencyEventParams struct {
	ResearchItemID string
	ProposalID     *string
	ExperimentID   *string
	ReportID       *string
	VersionID      string
	OutcomeScore   float64
	Label          string
	EvidenceJSON   json.RawMessage
}

type ListTasteBacktestRunsParams struct {
	Limit     int
	VersionID string
}

type ListTasteMetricSnapshotsParams struct {
	Limit     int
	VersionID string
}

type ListTasteConvergenceEventsParams struct {
	Limit          int
	ResearchItemID string
	VersionID      string
}

type ListTasteInternalConsistencyEventsParams struct {
	Limit          int
	ResearchItemID string
	ProposalID     string
	VersionID      string
}

type TasteConvergenceCandidate struct {
	ResearchItemID   string
	VersionID        string
	VersionName      string
	Title            string
	Summary          string
	CanonicalURL     string
	CanonicalKey     string
	Domain           string
	TopicShard       string
	DirectionKey     string
	DirectionSummary string
	Tags             []string
	FinalScore       float64
	Confidence       float64
	ScoredAt         time.Time
	PublishedAt      *time.Time
	CreatedAt        time.Time
}

type TasteConvergenceMatchCandidate struct {
	ResearchItemID string
	Title          string
	Summary        string
	CanonicalURL   string
	CanonicalKey   string
	Source         string
	Domain         string
	Tags           []string
	PublishedAt    *time.Time
	CreatedAt      time.Time
}

type ListTasteConvergenceCandidatesParams struct {
	VersionID     string
	Since         time.Time
	TopicShards   []string
	MinScore      float64
	MinConfidence float64
}

type ListTasteConvergenceMatchesParams struct {
	ResearchItemID string
	Domain         string
	Since          time.Time
	Until          time.Time
}

type InternalConsistencyCandidate struct {
	ResearchItemID   string
	ProposalID       *string
	ExperimentID     *string
	ReportID         *string
	VersionID        string
	VersionName      string
	FinalScore       float64
	Confidence       float64
	PrimaryMetric    *float64
	ExperimentStatus string
	ReportPublished  bool
	ReportCreatedAt  time.Time
}

func (s *Store) GetActiveTasteScoreVersion(ctx context.Context) (TasteScoreVersion, bool, error) {
	if s.db == nil {
		return TasteScoreVersion{}, false, fmt.Errorf("database not configured")
	}

	var version TasteScoreVersion
	err := s.db.QueryRow(ctx, `
		SELECT id::text, name, status, description, weights, normalization, scoring_config
		FROM taste_score_versions
		WHERE status = 'active'
		ORDER BY created_at DESC
		LIMIT 1
	`).Scan(
		&version.ID,
		&version.Name,
		&version.Status,
		&version.Description,
		&version.WeightsJSON,
		&version.NormalizationJSON,
		&version.ScoringConfigJSON,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TasteScoreVersion{}, false, nil
		}
		return TasteScoreVersion{}, false, fmt.Errorf("get active taste score version: %w", err)
	}
	return version, true, nil
}

func (s *Store) GetTasteScoreVersion(ctx context.Context, ref string) (TasteScoreVersion, bool, error) {
	if s.db == nil {
		return TasteScoreVersion{}, false, fmt.Errorf("database not configured")
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return TasteScoreVersion{}, false, nil
	}

	var version TasteScoreVersion
	err := s.db.QueryRow(ctx, `
		SELECT id::text, name, status, description, weights, normalization, scoring_config
		FROM taste_score_versions
		WHERE id::text = $1 OR name = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, ref).Scan(
		&version.ID,
		&version.Name,
		&version.Status,
		&version.Description,
		&version.WeightsJSON,
		&version.NormalizationJSON,
		&version.ScoringConfigJSON,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TasteScoreVersion{}, false, nil
		}
		return TasteScoreVersion{}, false, fmt.Errorf("get taste score version: %w", err)
	}
	return version, true, nil
}

func (s *Store) CreateTasteBacktestRun(ctx context.Context, params CreateTasteBacktestRunParams) (TasteBacktestRun, error) {
	if s.db == nil {
		return TasteBacktestRun{}, fmt.Errorf("database not configured")
	}
	if params.Status == "" {
		params.Status = "queued"
	}
	if params.Source == "" {
		params.Source = "openalex"
	}

	var run TasteBacktestRun
	err := s.db.QueryRow(ctx, `
		INSERT INTO taste_backtest_runs (
			workflow_run_id,
			version_id,
			source,
			topic_shards,
			from_date,
			to_date,
			sample_limit,
			status
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8
		)
		RETURNING
			id::text,
			CASE WHEN workflow_run_id IS NULL THEN NULL ELSE workflow_run_id::text END,
			version_id::text,
			(SELECT name FROM taste_score_versions WHERE id = version_id),
			source,
			topic_shards,
			from_date::timestamptz,
			to_date::timestamptz,
			sample_limit,
			status,
			summary_metrics,
			report_markdown_uri,
			report_json_uri,
			error,
			created_at,
			finished_at
	`,
		nullableStringPtr(params.WorkflowRunID),
		params.VersionID,
		params.Source,
		coalesceJSON(params.TopicShardsJSON, json.RawMessage(`[]`)),
		params.FromDate,
		params.ToDate,
		params.SampleLimit,
		params.Status,
	).Scan(
		&run.ID,
		&run.WorkflowRunID,
		&run.VersionID,
		&run.VersionName,
		&run.Source,
		&run.TopicShardsJSON,
		&run.FromDate,
		&run.ToDate,
		&run.SampleLimit,
		&run.Status,
		&run.SummaryMetrics,
		&run.ReportMarkdownURI,
		&run.ReportJSONURI,
		&run.Error,
		&run.CreatedAt,
		&run.FinishedAt,
	)
	if err != nil {
		return TasteBacktestRun{}, fmt.Errorf("create taste backtest run: %w", err)
	}
	s.publishLiveUpdate("taste_backtest_created", []string{live.TopicTaste})
	return run, nil
}

func (s *Store) CompleteTasteBacktestRun(ctx context.Context, params CompleteTasteBacktestRunParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE taste_backtest_runs
		SET status = $2,
			summary_metrics = $3,
			report_markdown_uri = $4,
			report_json_uri = $5,
			error = $6,
			finished_at = NOW()
		WHERE id = $1::uuid
	`, params.ID, params.Status, coalesceJSON(params.SummaryMetricsJSON, json.RawMessage(`{}`)), params.ReportMarkdownURI, params.ReportJSONURI, params.Error)
	if err != nil {
		return fmt.Errorf("complete taste backtest run: %w", err)
	}
	s.publishLiveUpdate("taste_backtest_completed", []string{live.TopicTaste})
	return nil
}

func (s *Store) CreateTasteBacktestExample(ctx context.Context, params CreateTasteBacktestExampleParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO taste_backtest_examples (
			backtest_run_id,
			source,
			external_id,
			canonical_key,
			canonical_url,
			title,
			topic_shard,
			published_at,
			input_snapshot,
			predicted_scores,
			predicted_direction,
			outcome_snapshot,
			outcome_score,
			label
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
		)
		ON CONFLICT (backtest_run_id, source, external_id)
		DO UPDATE SET
			canonical_key = EXCLUDED.canonical_key,
			canonical_url = EXCLUDED.canonical_url,
			title = EXCLUDED.title,
			topic_shard = EXCLUDED.topic_shard,
			published_at = EXCLUDED.published_at,
			input_snapshot = EXCLUDED.input_snapshot,
			predicted_scores = EXCLUDED.predicted_scores,
			predicted_direction = EXCLUDED.predicted_direction,
			outcome_snapshot = EXCLUDED.outcome_snapshot,
			outcome_score = EXCLUDED.outcome_score,
			label = EXCLUDED.label
	`,
		params.BacktestRunID,
		params.Source,
		params.ExternalID,
		params.CanonicalKey,
		params.CanonicalURL,
		params.Title,
		params.TopicShard,
		params.PublishedAt,
		coalesceJSON(params.InputSnapshotJSON, json.RawMessage(`{}`)),
		coalesceJSON(params.PredictedScoresJSON, json.RawMessage(`{}`)),
		coalesceJSON(params.PredictedDirectionJSON, json.RawMessage(`{}`)),
		coalesceJSON(params.OutcomeSnapshotJSON, json.RawMessage(`{}`)),
		params.OutcomeScore,
		params.Label,
	)
	if err != nil {
		return fmt.Errorf("create taste backtest example: %w", err)
	}
	return nil
}

func (s *Store) CreateTasteMetricSnapshot(ctx context.Context, params CreateTasteMetricSnapshotParams) (TasteMetricSnapshot, error) {
	if s.db == nil {
		return TasteMetricSnapshot{}, fmt.Errorf("database not configured")
	}
	var snapshot TasteMetricSnapshot
	err := s.db.QueryRow(ctx, `
		INSERT INTO taste_metric_snapshots (
			workflow_run_id,
			version_id,
			metric_kind,
			window_label,
			payload
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5
		)
		RETURNING
			id::text,
			CASE WHEN workflow_run_id IS NULL THEN NULL ELSE workflow_run_id::text END,
			version_id::text,
			(SELECT name FROM taste_score_versions WHERE id = version_id),
			metric_kind,
			window_label,
			payload,
			created_at
	`, nullableStringPtr(params.WorkflowRunID), params.VersionID, params.MetricKind, params.WindowLabel, coalesceJSON(params.PayloadJSON, json.RawMessage(`{}`))).Scan(
		&snapshot.ID,
		&snapshot.WorkflowRunID,
		&snapshot.VersionID,
		&snapshot.VersionName,
		&snapshot.MetricKind,
		&snapshot.WindowLabel,
		&snapshot.PayloadJSON,
		&snapshot.CreatedAt,
	)
	if err != nil {
		return TasteMetricSnapshot{}, fmt.Errorf("create taste metric snapshot: %w", err)
	}
	s.publishLiveUpdate("taste_metric_snapshot_created", []string{live.TopicTaste})
	return snapshot, nil
}

func (s *Store) UpsertTasteConvergenceEvent(ctx context.Context, params UpsertTasteConvergenceEventParams) (TasteConvergenceEvent, error) {
	if s.db == nil {
		return TasteConvergenceEvent{}, fmt.Errorf("database not configured")
	}
	var event TasteConvergenceEvent
	err := s.db.QueryRow(ctx, `
		INSERT INTO taste_convergence_events (
			research_item_id,
			version_id,
			direction_key,
			lag_days,
			signal_strength,
			matched_research_item_ids,
			evidence
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6, $7
		)
		ON CONFLICT (research_item_id, version_id, direction_key)
		DO UPDATE SET
			lag_days = EXCLUDED.lag_days,
			signal_strength = EXCLUDED.signal_strength,
			matched_research_item_ids = EXCLUDED.matched_research_item_ids,
			evidence = EXCLUDED.evidence,
			created_at = NOW()
		RETURNING
			id::text,
			research_item_id::text,
			version_id::text,
			(SELECT name FROM taste_score_versions WHERE id = version_id),
			direction_key,
			lag_days,
			signal_strength,
			matched_research_item_ids,
			evidence,
			created_at
	`, params.ResearchItemID, params.VersionID, params.DirectionKey, params.LagDays, params.SignalStrength, coalesceJSON(params.MatchedResearchItemIDsJSON, json.RawMessage(`[]`)), coalesceJSON(params.EvidenceJSON, json.RawMessage(`{}`))).Scan(
		&event.ID,
		&event.ResearchItemID,
		&event.VersionID,
		&event.VersionName,
		&event.DirectionKey,
		&event.LagDays,
		&event.SignalStrength,
		&event.MatchedResearchItemIDsJSON,
		&event.EvidenceJSON,
		&event.CreatedAt,
	)
	if err != nil {
		return TasteConvergenceEvent{}, fmt.Errorf("upsert taste convergence event: %w", err)
	}
	s.publishLiveUpdate("taste_convergence_updated", []string{live.TopicTaste})
	return event, nil
}

func (s *Store) CreateTasteInternalConsistencyEvent(ctx context.Context, params CreateTasteInternalConsistencyEventParams) (TasteInternalConsistencyEvent, error) {
	if s.db == nil {
		return TasteInternalConsistencyEvent{}, fmt.Errorf("database not configured")
	}
	var event TasteInternalConsistencyEvent
	err := s.db.QueryRow(ctx, `
		INSERT INTO taste_internal_consistency_events (
			research_item_id,
			proposal_id,
			experiment_id,
			report_id,
			version_id,
			outcome_score,
			label,
			evidence
		) VALUES (
			$1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, $7, $8
		)
		ON CONFLICT (report_id, version_id)
		WHERE report_id IS NOT NULL
		DO UPDATE SET
			research_item_id = EXCLUDED.research_item_id,
			proposal_id = EXCLUDED.proposal_id,
			experiment_id = EXCLUDED.experiment_id,
			outcome_score = EXCLUDED.outcome_score,
			label = EXCLUDED.label,
			evidence = EXCLUDED.evidence,
			created_at = NOW()
		RETURNING
			id::text,
			research_item_id::text,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
			CASE WHEN report_id IS NULL THEN NULL ELSE report_id::text END,
			version_id::text,
			(SELECT name FROM taste_score_versions WHERE id = version_id),
			outcome_score,
			label,
			evidence,
			created_at
	`,
		params.ResearchItemID,
		nullableStringPtr(params.ProposalID),
		nullableStringPtr(params.ExperimentID),
		nullableStringPtr(params.ReportID),
		params.VersionID,
		params.OutcomeScore,
		params.Label,
		coalesceJSON(params.EvidenceJSON, json.RawMessage(`{}`)),
	).Scan(
		&event.ID,
		&event.ResearchItemID,
		&event.ProposalID,
		&event.ExperimentID,
		&event.ReportID,
		&event.VersionID,
		&event.VersionName,
		&event.OutcomeScore,
		&event.Label,
		&event.EvidenceJSON,
		&event.CreatedAt,
	)
	if err != nil {
		return TasteInternalConsistencyEvent{}, fmt.Errorf("create taste internal consistency event: %w", err)
	}
	s.publishLiveUpdate("taste_internal_consistency_created", []string{live.TopicTaste})
	return event, nil
}

func (s *Store) ListTasteBacktestRuns(ctx context.Context, params ListTasteBacktestRunsParams) ([]TasteBacktestRun, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			tbr.id::text,
			CASE WHEN tbr.workflow_run_id IS NULL THEN NULL ELSE tbr.workflow_run_id::text END,
			tbr.version_id::text,
			tsv.name,
			tbr.source,
			tbr.topic_shards,
			tbr.from_date::timestamptz,
			tbr.to_date::timestamptz,
			tbr.sample_limit,
			tbr.status,
			tbr.summary_metrics,
			tbr.report_markdown_uri,
			tbr.report_json_uri,
			tbr.error,
			tbr.created_at,
			tbr.finished_at
		FROM taste_backtest_runs tbr
		JOIN taste_score_versions tsv ON tsv.id = tbr.version_id
		WHERE ($1 = '' OR tbr.version_id::text = $1)
		ORDER BY tbr.created_at DESC
		LIMIT $2
	`, strings.TrimSpace(params.VersionID), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list taste backtest runs: %w", err)
	}
	defer rows.Close()

	out := make([]TasteBacktestRun, 0)
	for rows.Next() {
		var item TasteBacktestRun
		if err := rows.Scan(
			&item.ID,
			&item.WorkflowRunID,
			&item.VersionID,
			&item.VersionName,
			&item.Source,
			&item.TopicShardsJSON,
			&item.FromDate,
			&item.ToDate,
			&item.SampleLimit,
			&item.Status,
			&item.SummaryMetrics,
			&item.ReportMarkdownURI,
			&item.ReportJSONURI,
			&item.Error,
			&item.CreatedAt,
			&item.FinishedAt,
		); err != nil {
			return nil, fmt.Errorf("scan taste backtest run: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetTasteBacktestRun(ctx context.Context, id string) (TasteBacktestRun, []TasteBacktestExample, bool, error) {
	if s.db == nil {
		return TasteBacktestRun{}, nil, false, fmt.Errorf("database not configured")
	}
	var run TasteBacktestRun
	err := s.db.QueryRow(ctx, `
		SELECT
			tbr.id::text,
			CASE WHEN tbr.workflow_run_id IS NULL THEN NULL ELSE tbr.workflow_run_id::text END,
			tbr.version_id::text,
			tsv.name,
			tbr.source,
			tbr.topic_shards,
			tbr.from_date::timestamptz,
			tbr.to_date::timestamptz,
			tbr.sample_limit,
			tbr.status,
			tbr.summary_metrics,
			tbr.report_markdown_uri,
			tbr.report_json_uri,
			tbr.error,
			tbr.created_at,
			tbr.finished_at
		FROM taste_backtest_runs tbr
		JOIN taste_score_versions tsv ON tsv.id = tbr.version_id
		WHERE tbr.id = $1::uuid
	`, id).Scan(
		&run.ID,
		&run.WorkflowRunID,
		&run.VersionID,
		&run.VersionName,
		&run.Source,
		&run.TopicShardsJSON,
		&run.FromDate,
		&run.ToDate,
		&run.SampleLimit,
		&run.Status,
		&run.SummaryMetrics,
		&run.ReportMarkdownURI,
		&run.ReportJSONURI,
		&run.Error,
		&run.CreatedAt,
		&run.FinishedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TasteBacktestRun{}, nil, false, nil
		}
		return TasteBacktestRun{}, nil, false, fmt.Errorf("get taste backtest run: %w", err)
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			backtest_run_id::text,
			source,
			external_id,
			canonical_key,
			canonical_url,
			title,
			topic_shard,
			published_at,
			input_snapshot,
			predicted_scores,
			predicted_direction,
			outcome_snapshot,
			outcome_score,
			label,
			created_at
		FROM taste_backtest_examples
		WHERE backtest_run_id = $1::uuid
		ORDER BY outcome_score DESC, created_at ASC
	`, id)
	if err != nil {
		return TasteBacktestRun{}, nil, false, fmt.Errorf("list taste backtest examples: %w", err)
	}
	defer rows.Close()

	examples := make([]TasteBacktestExample, 0)
	for rows.Next() {
		var item TasteBacktestExample
		if err := rows.Scan(
			&item.ID,
			&item.BacktestRunID,
			&item.Source,
			&item.ExternalID,
			&item.CanonicalKey,
			&item.CanonicalURL,
			&item.Title,
			&item.TopicShard,
			&item.PublishedAt,
			&item.InputSnapshotJSON,
			&item.PredictedScoresJSON,
			&item.PredictedDirectionJSON,
			&item.OutcomeSnapshotJSON,
			&item.OutcomeScore,
			&item.Label,
			&item.CreatedAt,
		); err != nil {
			return TasteBacktestRun{}, nil, false, fmt.Errorf("scan taste backtest example: %w", err)
		}
		examples = append(examples, item)
	}
	return run, examples, true, rows.Err()
}

func (s *Store) ListTasteMetricSnapshots(ctx context.Context, params ListTasteMetricSnapshotsParams) ([]TasteMetricSnapshot, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			tms.id::text,
			CASE WHEN tms.workflow_run_id IS NULL THEN NULL ELSE tms.workflow_run_id::text END,
			tms.version_id::text,
			tsv.name,
			tms.metric_kind,
			tms.window_label,
			tms.payload,
			tms.created_at
		FROM taste_metric_snapshots tms
		JOIN taste_score_versions tsv ON tsv.id = tms.version_id
		WHERE ($1 = '' OR tms.version_id::text = $1)
		ORDER BY tms.created_at DESC
		LIMIT $2
	`, strings.TrimSpace(params.VersionID), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list taste metric snapshots: %w", err)
	}
	defer rows.Close()

	out := make([]TasteMetricSnapshot, 0)
	for rows.Next() {
		var item TasteMetricSnapshot
		if err := rows.Scan(
			&item.ID,
			&item.WorkflowRunID,
			&item.VersionID,
			&item.VersionName,
			&item.MetricKind,
			&item.WindowLabel,
			&item.PayloadJSON,
			&item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan taste metric snapshot: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) ListTasteConvergenceEvents(ctx context.Context, params ListTasteConvergenceEventsParams) ([]TasteConvergenceEvent, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			tce.id::text,
			tce.research_item_id::text,
			tce.version_id::text,
			tsv.name,
			tce.direction_key,
			tce.lag_days,
			tce.signal_strength,
			tce.matched_research_item_ids,
			tce.evidence,
			tce.created_at
		FROM taste_convergence_events tce
		JOIN taste_score_versions tsv ON tsv.id = tce.version_id
		WHERE ($1 = '' OR tce.research_item_id::text = $1)
		  AND ($2 = '' OR tce.version_id::text = $2)
		ORDER BY tce.created_at DESC
		LIMIT $3
	`, strings.TrimSpace(params.ResearchItemID), strings.TrimSpace(params.VersionID), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list taste convergence events: %w", err)
	}
	defer rows.Close()

	out := make([]TasteConvergenceEvent, 0)
	for rows.Next() {
		var item TasteConvergenceEvent
		if err := rows.Scan(
			&item.ID,
			&item.ResearchItemID,
			&item.VersionID,
			&item.VersionName,
			&item.DirectionKey,
			&item.LagDays,
			&item.SignalStrength,
			&item.MatchedResearchItemIDsJSON,
			&item.EvidenceJSON,
			&item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan taste convergence event: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) ListTasteInternalConsistencyEvents(ctx context.Context, params ListTasteInternalConsistencyEventsParams) ([]TasteInternalConsistencyEvent, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			tice.id::text,
			tice.research_item_id::text,
			CASE WHEN tice.proposal_id IS NULL THEN NULL ELSE tice.proposal_id::text END,
			CASE WHEN tice.experiment_id IS NULL THEN NULL ELSE tice.experiment_id::text END,
			CASE WHEN tice.report_id IS NULL THEN NULL ELSE tice.report_id::text END,
			tice.version_id::text,
			tsv.name,
			tice.outcome_score,
			tice.label,
			tice.evidence,
			tice.created_at
		FROM taste_internal_consistency_events tice
		JOIN taste_score_versions tsv ON tsv.id = tice.version_id
		WHERE ($1 = '' OR tice.research_item_id::text = $1)
		  AND ($2 = '' OR tice.proposal_id::text = $2)
		  AND ($3 = '' OR tice.version_id::text = $3)
		ORDER BY tice.created_at DESC
		LIMIT $4
	`, strings.TrimSpace(params.ResearchItemID), strings.TrimSpace(params.ProposalID), strings.TrimSpace(params.VersionID), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list taste internal consistency events: %w", err)
	}
	defer rows.Close()

	out := make([]TasteInternalConsistencyEvent, 0)
	for rows.Next() {
		var item TasteInternalConsistencyEvent
		if err := rows.Scan(
			&item.ID,
			&item.ResearchItemID,
			&item.ProposalID,
			&item.ExperimentID,
			&item.ReportID,
			&item.VersionID,
			&item.VersionName,
			&item.OutcomeScore,
			&item.Label,
			&item.EvidenceJSON,
			&item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan taste internal consistency event: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) ListTasteConvergenceCandidates(ctx context.Context, params ListTasteConvergenceCandidatesParams) ([]TasteConvergenceCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			ri.id::text,
			ts.version_id::text,
			tsv.name,
			ri.title,
			ri.summary,
			ri.canonical_url,
			ri.canonical_key,
			ri.domain,
			COALESCE((ts.signals->>'topic_shard'), '') AS topic_shard,
			COALESCE((ts.signals->>'direction_key'), '') AS direction_key,
			COALESCE((ts.signals->>'direction_summary'), '') AS direction_summary,
			ri.tags,
			ts.final_score,
			ts.confidence,
			ts.scored_at,
			ri.published_at,
			ri.created_at
		FROM taste_scores ts
		JOIN research_items ri ON ri.id = ts.target_id
		JOIN taste_score_versions tsv ON tsv.id = ts.version_id
		WHERE ts.target_kind = 'research_item'
		  AND ts.version_id = $1::uuid
		  AND ts.scored_at >= $2
		  AND ts.final_score >= $3
		  AND ts.confidence >= $4
		  AND (
		  	cardinality($5::text[]) = 0
		  	OR COALESCE((ts.signals->>'topic_shard'), '') = ANY($5::text[])
		  )
		ORDER BY ts.scored_at DESC
	`, params.VersionID, params.Since, params.MinScore, params.MinConfidence, params.TopicShards)
	if err != nil {
		return nil, fmt.Errorf("list taste convergence candidates: %w", err)
	}
	defer rows.Close()

	out := make([]TasteConvergenceCandidate, 0)
	for rows.Next() {
		var (
			item     TasteConvergenceCandidate
			tagsJSON json.RawMessage
		)
		if err := rows.Scan(
			&item.ResearchItemID,
			&item.VersionID,
			&item.VersionName,
			&item.Title,
			&item.Summary,
			&item.CanonicalURL,
			&item.CanonicalKey,
			&item.Domain,
			&item.TopicShard,
			&item.DirectionKey,
			&item.DirectionSummary,
			&tagsJSON,
			&item.FinalScore,
			&item.Confidence,
			&item.ScoredAt,
			&item.PublishedAt,
			&item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan taste convergence candidate: %w", err)
		}
		_ = json.Unmarshal(tagsJSON, &item.Tags)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) ListTasteConvergenceMatches(ctx context.Context, params ListTasteConvergenceMatchesParams) ([]TasteConvergenceMatchCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			ri.id::text,
			ri.title,
			ri.summary,
			ri.canonical_url,
			ri.canonical_key,
			ri.source,
			ri.domain,
			ri.tags,
			ri.published_at,
			ri.created_at
		FROM research_items ri
		WHERE ri.id <> $1::uuid
		  AND ($2 = '' OR ri.domain = $2)
		  AND COALESCE(ri.published_at, ri.created_at) > $3
		  AND COALESCE(ri.published_at, ri.created_at) <= $4
		ORDER BY COALESCE(ri.published_at, ri.created_at) ASC
	`, params.ResearchItemID, params.Domain, params.Since, params.Until)
	if err != nil {
		return nil, fmt.Errorf("list taste convergence matches: %w", err)
	}
	defer rows.Close()

	out := make([]TasteConvergenceMatchCandidate, 0)
	for rows.Next() {
		var (
			item     TasteConvergenceMatchCandidate
			tagsJSON json.RawMessage
		)
		if err := rows.Scan(
			&item.ResearchItemID,
			&item.Title,
			&item.Summary,
			&item.CanonicalURL,
			&item.CanonicalKey,
			&item.Source,
			&item.Domain,
			&tagsJSON,
			&item.PublishedAt,
			&item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan taste convergence match candidate: %w", err)
		}
		_ = json.Unmarshal(tagsJSON, &item.Tags)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) ListInternalConsistencyCandidates(ctx context.Context, versionID string, since time.Time) ([]InternalConsistencyCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			p.source_research_item_id::text,
			CASE WHEN p.id IS NULL THEN NULL ELSE p.id::text END,
			CASE WHEN e.id IS NULL THEN NULL ELSE e.id::text END,
			CASE WHEN r.id IS NULL THEN NULL ELSE r.id::text END,
			ts.version_id::text,
			tsv.name,
			ts.final_score,
			ts.confidence,
			COALESCE((latest_run.metrics->>'primary_metric'), '') AS primary_metric,
			COALESCE(latest_run.status, '') AS experiment_status,
			(r.id IS NOT NULL) AS report_published,
			r.created_at
		FROM reports r
		JOIN proposals p ON p.id = r.proposal_id
		LEFT JOIN experiments e ON e.id = r.experiment_id
		LEFT JOIN LATERAL (
			SELECT status, metrics
			FROM experiment_runs er
			WHERE er.experiment_id = e.id
			ORDER BY er.created_at DESC, er.updated_at DESC
			LIMIT 1
		) latest_run ON TRUE
		JOIN taste_scores ts
		  ON ts.target_kind = 'research_item'
		 AND ts.target_id = p.source_research_item_id
		 AND ts.version_id = $1::uuid
		JOIN taste_score_versions tsv ON tsv.id = ts.version_id
		WHERE p.source_research_item_id IS NOT NULL
		  AND r.status = 'published'
		  AND r.created_at >= $2
		ORDER BY r.created_at DESC
	`, versionID, since)
	if err != nil {
		return nil, fmt.Errorf("list internal consistency candidates: %w", err)
	}
	defer rows.Close()

	out := make([]InternalConsistencyCandidate, 0)
	for rows.Next() {
		var (
			item             InternalConsistencyCandidate
			primaryMetricStr string
		)
		if err := rows.Scan(
			&item.ResearchItemID,
			&item.ProposalID,
			&item.ExperimentID,
			&item.ReportID,
			&item.VersionID,
			&item.VersionName,
			&item.FinalScore,
			&item.Confidence,
			&primaryMetricStr,
			&item.ExperimentStatus,
			&item.ReportPublished,
			&item.ReportCreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan internal consistency candidate: %w", err)
		}
		if primaryMetricStr != "" {
			if value, err := parseFloat(primaryMetricStr); err == nil {
				item.PrimaryMetric = &value
			}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func parseFloat(value string) (float64, error) {
	return json.Number(value).Float64()
}
