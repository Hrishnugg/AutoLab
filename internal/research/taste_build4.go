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

type TasteComparisonRun struct {
	ID                   string          `json:"id"`
	WorkflowRunID        *string         `json:"workflow_run_id,omitempty"`
	BaselineVersionID    string          `json:"baseline_version_id"`
	BaselineVersionName  string          `json:"baseline_version_name"`
	CandidateVersionID   string          `json:"candidate_version_id"`
	CandidateVersionName string          `json:"candidate_version_name"`
	Source               string          `json:"source"`
	TopicShardsJSON      json.RawMessage `json:"topic_shards"`
	FromDate             *time.Time      `json:"from_date,omitempty"`
	ToDate               *time.Time      `json:"to_date,omitempty"`
	SampleLimit          int             `json:"sample_limit"`
	CohortHash           string          `json:"cohort_hash"`
	Status               string          `json:"status"`
	SummaryMetricsJSON   json.RawMessage `json:"summary_metrics"`
	ReportMarkdownURI    string          `json:"report_markdown_uri"`
	ReportJSONURI        string          `json:"report_json_uri"`
	WinnerVersionID      *string         `json:"winner_version_id,omitempty"`
	Error                string          `json:"error"`
	CreatedAt            time.Time       `json:"created_at"`
	FinishedAt           *time.Time      `json:"finished_at,omitempty"`
}

type TasteComparisonExample struct {
	ID                          string          `json:"id"`
	ComparisonRunID             string          `json:"comparison_run_id"`
	Source                      string          `json:"source"`
	ExternalID                  string          `json:"external_id"`
	CanonicalKey                string          `json:"canonical_key"`
	CanonicalURL                string          `json:"canonical_url"`
	Title                       string          `json:"title"`
	TopicShard                  string          `json:"topic_shard"`
	PublishedAt                 *time.Time      `json:"published_at,omitempty"`
	InputSnapshotJSON           json.RawMessage `json:"input_snapshot"`
	OutcomeSnapshotJSON         json.RawMessage `json:"outcome_snapshot"`
	BaselinePredictedScores     json.RawMessage `json:"baseline_predicted_scores"`
	BaselinePredictedDirection  json.RawMessage `json:"baseline_predicted_direction"`
	CandidatePredictedScores    json.RawMessage `json:"candidate_predicted_scores"`
	CandidatePredictedDirection json.RawMessage `json:"candidate_predicted_direction"`
	ScoreDelta                  float64         `json:"score_delta"`
	ConfidenceDelta             float64         `json:"confidence_delta"`
	BaselineTopDecile           bool            `json:"baseline_top_decile"`
	CandidateTopDecile          bool            `json:"candidate_top_decile"`
	ActualTopDecile             bool            `json:"actual_top_decile"`
	WinnerVersionID             *string         `json:"winner_version_id,omitempty"`
	CreatedAt                   time.Time       `json:"created_at"`
}

type CreateTasteComparisonRunParams struct {
	WorkflowRunID      *string
	BaselineVersionID  string
	CandidateVersionID string
	Source             string
	TopicShardsJSON    json.RawMessage
	FromDate           *time.Time
	ToDate             *time.Time
	SampleLimit        int
	CohortHash         string
	Status             string
}

type CompleteTasteComparisonRunParams struct {
	ID                 string
	Status             string
	SummaryMetricsJSON json.RawMessage
	ReportMarkdownURI  string
	ReportJSONURI      string
	WinnerVersionID    *string
	Error              string
}

type CreateTasteComparisonExampleParams struct {
	ComparisonRunID                 string
	Source                          string
	ExternalID                      string
	CanonicalKey                    string
	CanonicalURL                    string
	Title                           string
	TopicShard                      string
	PublishedAt                     *time.Time
	InputSnapshotJSON               json.RawMessage
	OutcomeSnapshotJSON             json.RawMessage
	BaselinePredictedScoresJSON     json.RawMessage
	BaselinePredictedDirectionJSON  json.RawMessage
	CandidatePredictedScoresJSON    json.RawMessage
	CandidatePredictedDirectionJSON json.RawMessage
	ScoreDelta                      float64
	ConfidenceDelta                 float64
	BaselineTopDecile               bool
	CandidateTopDecile              bool
	ActualTopDecile                 bool
	WinnerVersionID                 *string
}

type ListTasteComparisonRunsParams struct {
	Limit     int
	VersionID string
}

type TasteOutcomeSignal struct {
	ResearchItemID          string          `json:"research_item_id"`
	Title                   string          `json:"title,omitempty"`
	Kind                    string          `json:"kind,omitempty"`
	Source                  string          `json:"source,omitempty"`
	CanonicalURL            string          `json:"canonical_url,omitempty"`
	CitationCount           int             `json:"citation_count"`
	InfluenceScore          float64         `json:"influence_score"`
	DerivativeRepoCount     int             `json:"derivative_repo_count"`
	DerivativeModelCount    int             `json:"derivative_model_count"`
	DownstreamAdoptionCount int             `json:"downstream_adoption_count"`
	AdoptionScore           float64         `json:"adoption_score"`
	OverallOutcomeScore     float64         `json:"overall_outcome_score"`
	EvidenceJSON            json.RawMessage `json:"evidence"`
	RefreshedAt             time.Time       `json:"refreshed_at"`
	CreatedAt               time.Time       `json:"created_at"`
	UpdatedAt               time.Time       `json:"updated_at"`
}

type UpsertTasteOutcomeSignalParams struct {
	ResearchItemID          string
	CitationCount           int
	InfluenceScore          float64
	DerivativeRepoCount     int
	DerivativeModelCount    int
	DownstreamAdoptionCount int
	AdoptionScore           float64
	OverallOutcomeScore     float64
	EvidenceJSON            json.RawMessage
}

type ListTasteOutcomeSignalsParams struct {
	Limit          int
	ResearchItemID string
	ThreadID       string
}

type OutcomeSignalCandidate struct {
	ResearchItemID       string
	Kind                 string
	Source               string
	Title                string
	CanonicalURL         string
	CitationCount        int
	OwnAdoptionCount     int
	DerivativeRepoCount  int
	DerivativeModelCount int
	RelatedAdoptionCount int
	ThreadIDs            []string
	MetadataJSON         json.RawMessage
}

type ThreadTasteRollup struct {
	ThreadID              string          `json:"thread_id"`
	ThreadSlug            string          `json:"thread_slug,omitempty"`
	ThreadTitle           string          `json:"thread_title,omitempty"`
	ThreadStatus          string          `json:"thread_status,omitempty"`
	VersionID             string          `json:"version_id"`
	VersionName           string          `json:"version_name"`
	ComparisonRunID       *string         `json:"comparison_run_id,omitempty"`
	QualityScore          float64         `json:"quality_score"`
	CalibrationConfidence float64         `json:"calibration_confidence"`
	OutcomeMomentum       float64         `json:"outcome_momentum"`
	EvidenceBreadth       float64         `json:"evidence_breadth"`
	AllocationHintJSON    json.RawMessage `json:"allocation_hint"`
	PayloadJSON           json.RawMessage `json:"payload"`
	CreatedAt             time.Time       `json:"created_at"`
	UpdatedAt             time.Time       `json:"updated_at"`
}

type UpsertThreadTasteRollupParams struct {
	ThreadID              string
	VersionID             string
	ComparisonRunID       *string
	QualityScore          float64
	CalibrationConfidence float64
	OutcomeMomentum       float64
	EvidenceBreadth       float64
	AllocationHintJSON    json.RawMessage
	PayloadJSON           json.RawMessage
}

type ListThreadTasteRollupsParams struct {
	Limit     int
	VersionID string
	ThreadID  string
}

type ThreadTasteRollupCandidate struct {
	ThreadID                 string
	ThreadSlug               string
	ThreadTitle              string
	ThreadStatus             string
	Priority                 int
	Allocation               ThreadAllocation
	ResearchItemCount        int
	AverageTasteScore        float64
	AverageTasteConfidence   float64
	PaperOutcomeAverage      float64
	OverallOutcomeAverage    float64
	DerivativeEvidenceCount  int
	ReportCount              int
	LatestReportCreatedAt    *time.Time
	SucceededExperimentCount int
	FailedExperimentCount    int
	ProgramRevisionCount     int
	ActiveBacklogCount       int
}

type ListTasteRollupCandidatesParams struct {
	ThreadID  string
	VersionID string
	Limit     int
}

func (s *Store) CreateTasteComparisonRun(ctx context.Context, params CreateTasteComparisonRunParams) (TasteComparisonRun, error) {
	if s.db == nil {
		return TasteComparisonRun{}, fmt.Errorf("database not configured")
	}
	if params.Status == "" {
		params.Status = "queued"
	}
	if strings.TrimSpace(params.Source) == "" {
		params.Source = "openalex"
	}
	var run TasteComparisonRun
	err := s.db.QueryRow(ctx, `
		INSERT INTO taste_comparison_runs (
			workflow_run_id,
			baseline_version_id,
			candidate_version_id,
			source,
			topic_shards,
			from_date,
			to_date,
			sample_limit,
			cohort_hash,
			status
		) VALUES (
			$1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10
		)
		RETURNING
			id::text,
			CASE WHEN workflow_run_id IS NULL THEN NULL ELSE workflow_run_id::text END,
			baseline_version_id::text,
			(SELECT name FROM taste_score_versions WHERE id = baseline_version_id),
			candidate_version_id::text,
			(SELECT name FROM taste_score_versions WHERE id = candidate_version_id),
			source,
			topic_shards,
			from_date::timestamptz,
			to_date::timestamptz,
			sample_limit,
			cohort_hash,
			status,
			summary_metrics,
			report_markdown_uri,
			report_json_uri,
			CASE WHEN winner_version_id IS NULL THEN NULL ELSE winner_version_id::text END,
			error,
			created_at,
			finished_at
	`,
		nullableStringPtr(params.WorkflowRunID),
		params.BaselineVersionID,
		params.CandidateVersionID,
		params.Source,
		coalesceJSON(params.TopicShardsJSON, json.RawMessage(`[]`)),
		params.FromDate,
		params.ToDate,
		params.SampleLimit,
		strings.TrimSpace(params.CohortHash),
		params.Status,
	).Scan(
		&run.ID,
		&run.WorkflowRunID,
		&run.BaselineVersionID,
		&run.BaselineVersionName,
		&run.CandidateVersionID,
		&run.CandidateVersionName,
		&run.Source,
		&run.TopicShardsJSON,
		&run.FromDate,
		&run.ToDate,
		&run.SampleLimit,
		&run.CohortHash,
		&run.Status,
		&run.SummaryMetricsJSON,
		&run.ReportMarkdownURI,
		&run.ReportJSONURI,
		&run.WinnerVersionID,
		&run.Error,
		&run.CreatedAt,
		&run.FinishedAt,
	)
	if err != nil {
		return TasteComparisonRun{}, fmt.Errorf("create taste comparison run: %w", err)
	}
	s.publishLiveUpdate("taste_comparison_created", []string{live.TopicTaste})
	return run, nil
}

func (s *Store) CompleteTasteComparisonRun(ctx context.Context, params CompleteTasteComparisonRunParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		UPDATE taste_comparison_runs
		SET status = $2,
			summary_metrics = $3,
			report_markdown_uri = $4,
			report_json_uri = $5,
			winner_version_id = $6::uuid,
			error = $7,
			finished_at = NOW()
		WHERE id = $1::uuid
	`, params.ID, params.Status, coalesceJSON(params.SummaryMetricsJSON, json.RawMessage(`{}`)), params.ReportMarkdownURI, params.ReportJSONURI, nullableStringPtr(params.WinnerVersionID), params.Error)
	if err != nil {
		return fmt.Errorf("complete taste comparison run: %w", err)
	}
	s.publishLiveUpdate("taste_comparison_completed", []string{live.TopicTaste})
	return nil
}

func (s *Store) CreateTasteComparisonExample(ctx context.Context, params CreateTasteComparisonExampleParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO taste_comparison_examples (
			comparison_run_id,
			source,
			external_id,
			canonical_key,
			canonical_url,
			title,
			topic_shard,
			published_at,
			input_snapshot,
			outcome_snapshot,
			baseline_predicted_scores,
			baseline_predicted_direction,
			candidate_predicted_scores,
			candidate_predicted_direction,
			score_delta,
			confidence_delta,
			baseline_top_decile,
			candidate_top_decile,
			actual_top_decile,
			winner_version_id
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10,
			$11, $12, $13, $14, $15, $16, $17, $18, $19, $20::uuid
		)
		ON CONFLICT (comparison_run_id, source, external_id)
		DO UPDATE SET
			canonical_key = EXCLUDED.canonical_key,
			canonical_url = EXCLUDED.canonical_url,
			title = EXCLUDED.title,
			topic_shard = EXCLUDED.topic_shard,
			published_at = EXCLUDED.published_at,
			input_snapshot = EXCLUDED.input_snapshot,
			outcome_snapshot = EXCLUDED.outcome_snapshot,
			baseline_predicted_scores = EXCLUDED.baseline_predicted_scores,
			baseline_predicted_direction = EXCLUDED.baseline_predicted_direction,
			candidate_predicted_scores = EXCLUDED.candidate_predicted_scores,
			candidate_predicted_direction = EXCLUDED.candidate_predicted_direction,
			score_delta = EXCLUDED.score_delta,
			confidence_delta = EXCLUDED.confidence_delta,
			baseline_top_decile = EXCLUDED.baseline_top_decile,
			candidate_top_decile = EXCLUDED.candidate_top_decile,
			actual_top_decile = EXCLUDED.actual_top_decile,
			winner_version_id = EXCLUDED.winner_version_id
	`,
		params.ComparisonRunID,
		params.Source,
		params.ExternalID,
		params.CanonicalKey,
		params.CanonicalURL,
		params.Title,
		params.TopicShard,
		params.PublishedAt,
		coalesceJSON(params.InputSnapshotJSON, json.RawMessage(`{}`)),
		coalesceJSON(params.OutcomeSnapshotJSON, json.RawMessage(`{}`)),
		coalesceJSON(params.BaselinePredictedScoresJSON, json.RawMessage(`{}`)),
		coalesceJSON(params.BaselinePredictedDirectionJSON, json.RawMessage(`{}`)),
		coalesceJSON(params.CandidatePredictedScoresJSON, json.RawMessage(`{}`)),
		coalesceJSON(params.CandidatePredictedDirectionJSON, json.RawMessage(`{}`)),
		params.ScoreDelta,
		params.ConfidenceDelta,
		params.BaselineTopDecile,
		params.CandidateTopDecile,
		params.ActualTopDecile,
		nullableStringPtr(params.WinnerVersionID),
	)
	if err != nil {
		return fmt.Errorf("create taste comparison example: %w", err)
	}
	return nil
}

func (s *Store) ListTasteComparisonRuns(ctx context.Context, params ListTasteComparisonRunsParams) ([]TasteComparisonRun, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			tcr.id::text,
			CASE WHEN tcr.workflow_run_id IS NULL THEN NULL ELSE tcr.workflow_run_id::text END,
			tcr.baseline_version_id::text,
			baseline.name,
			tcr.candidate_version_id::text,
			candidate.name,
			tcr.source,
			tcr.topic_shards,
			tcr.from_date::timestamptz,
			tcr.to_date::timestamptz,
			tcr.sample_limit,
			tcr.cohort_hash,
			tcr.status,
			tcr.summary_metrics,
			tcr.report_markdown_uri,
			tcr.report_json_uri,
			CASE WHEN tcr.winner_version_id IS NULL THEN NULL ELSE tcr.winner_version_id::text END,
			tcr.error,
			tcr.created_at,
			tcr.finished_at
		FROM taste_comparison_runs tcr
		JOIN taste_score_versions baseline ON baseline.id = tcr.baseline_version_id
		JOIN taste_score_versions candidate ON candidate.id = tcr.candidate_version_id
		WHERE ($1 = '' OR tcr.baseline_version_id::text = $1 OR tcr.candidate_version_id::text = $1)
		ORDER BY tcr.created_at DESC
		LIMIT $2
	`, strings.TrimSpace(params.VersionID), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list taste comparison runs: %w", err)
	}
	defer rows.Close()

	out := make([]TasteComparisonRun, 0)
	for rows.Next() {
		var item TasteComparisonRun
		if err := rows.Scan(
			&item.ID,
			&item.WorkflowRunID,
			&item.BaselineVersionID,
			&item.BaselineVersionName,
			&item.CandidateVersionID,
			&item.CandidateVersionName,
			&item.Source,
			&item.TopicShardsJSON,
			&item.FromDate,
			&item.ToDate,
			&item.SampleLimit,
			&item.CohortHash,
			&item.Status,
			&item.SummaryMetricsJSON,
			&item.ReportMarkdownURI,
			&item.ReportJSONURI,
			&item.WinnerVersionID,
			&item.Error,
			&item.CreatedAt,
			&item.FinishedAt,
		); err != nil {
			return nil, fmt.Errorf("scan taste comparison run: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetTasteComparisonRun(ctx context.Context, id string) (TasteComparisonRun, []TasteComparisonExample, bool, error) {
	if s.db == nil {
		return TasteComparisonRun{}, nil, false, fmt.Errorf("database not configured")
	}
	var run TasteComparisonRun
	err := s.db.QueryRow(ctx, `
		SELECT
			tcr.id::text,
			CASE WHEN tcr.workflow_run_id IS NULL THEN NULL ELSE tcr.workflow_run_id::text END,
			tcr.baseline_version_id::text,
			baseline.name,
			tcr.candidate_version_id::text,
			candidate.name,
			tcr.source,
			tcr.topic_shards,
			tcr.from_date::timestamptz,
			tcr.to_date::timestamptz,
			tcr.sample_limit,
			tcr.cohort_hash,
			tcr.status,
			tcr.summary_metrics,
			tcr.report_markdown_uri,
			tcr.report_json_uri,
			CASE WHEN tcr.winner_version_id IS NULL THEN NULL ELSE tcr.winner_version_id::text END,
			tcr.error,
			tcr.created_at,
			tcr.finished_at
		FROM taste_comparison_runs tcr
		JOIN taste_score_versions baseline ON baseline.id = tcr.baseline_version_id
		JOIN taste_score_versions candidate ON candidate.id = tcr.candidate_version_id
		WHERE tcr.id = $1::uuid
	`, id).Scan(
		&run.ID,
		&run.WorkflowRunID,
		&run.BaselineVersionID,
		&run.BaselineVersionName,
		&run.CandidateVersionID,
		&run.CandidateVersionName,
		&run.Source,
		&run.TopicShardsJSON,
		&run.FromDate,
		&run.ToDate,
		&run.SampleLimit,
		&run.CohortHash,
		&run.Status,
		&run.SummaryMetricsJSON,
		&run.ReportMarkdownURI,
		&run.ReportJSONURI,
		&run.WinnerVersionID,
		&run.Error,
		&run.CreatedAt,
		&run.FinishedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TasteComparisonRun{}, nil, false, nil
		}
		return TasteComparisonRun{}, nil, false, fmt.Errorf("get taste comparison run: %w", err)
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			comparison_run_id::text,
			source,
			external_id,
			canonical_key,
			canonical_url,
			title,
			topic_shard,
			published_at,
			input_snapshot,
			outcome_snapshot,
			baseline_predicted_scores,
			baseline_predicted_direction,
			candidate_predicted_scores,
			candidate_predicted_direction,
			score_delta,
			confidence_delta,
			baseline_top_decile,
			candidate_top_decile,
			actual_top_decile,
			CASE WHEN winner_version_id IS NULL THEN NULL ELSE winner_version_id::text END,
			created_at
		FROM taste_comparison_examples
		WHERE comparison_run_id = $1::uuid
		ORDER BY ABS(score_delta) DESC, created_at ASC
	`, id)
	if err != nil {
		return TasteComparisonRun{}, nil, false, fmt.Errorf("list taste comparison examples: %w", err)
	}
	defer rows.Close()

	examples := make([]TasteComparisonExample, 0)
	for rows.Next() {
		var item TasteComparisonExample
		if err := rows.Scan(
			&item.ID,
			&item.ComparisonRunID,
			&item.Source,
			&item.ExternalID,
			&item.CanonicalKey,
			&item.CanonicalURL,
			&item.Title,
			&item.TopicShard,
			&item.PublishedAt,
			&item.InputSnapshotJSON,
			&item.OutcomeSnapshotJSON,
			&item.BaselinePredictedScores,
			&item.BaselinePredictedDirection,
			&item.CandidatePredictedScores,
			&item.CandidatePredictedDirection,
			&item.ScoreDelta,
			&item.ConfidenceDelta,
			&item.BaselineTopDecile,
			&item.CandidateTopDecile,
			&item.ActualTopDecile,
			&item.WinnerVersionID,
			&item.CreatedAt,
		); err != nil {
			return TasteComparisonRun{}, nil, false, fmt.Errorf("scan taste comparison example: %w", err)
		}
		examples = append(examples, item)
	}
	return run, examples, true, rows.Err()
}

func (s *Store) GetLatestTasteComparisonRunForVersion(ctx context.Context, versionID string) (TasteComparisonRun, bool, error) {
	items, err := s.ListTasteComparisonRuns(ctx, ListTasteComparisonRunsParams{
		Limit:     1,
		VersionID: versionID,
	})
	if err != nil {
		return TasteComparisonRun{}, false, err
	}
	if len(items) == 0 {
		return TasteComparisonRun{}, false, nil
	}
	return items[0], true, nil
}

func (s *Store) UpsertTasteOutcomeSignal(ctx context.Context, params UpsertTasteOutcomeSignalParams) (TasteOutcomeSignal, error) {
	if s.db == nil {
		return TasteOutcomeSignal{}, fmt.Errorf("database not configured")
	}
	var signal TasteOutcomeSignal
	err := s.db.QueryRow(ctx, `
		INSERT INTO taste_outcome_signals (
			research_item_id,
			citation_count,
			influence_score,
			derivative_repo_count,
			derivative_model_count,
			downstream_adoption_count,
			adoption_score,
			overall_outcome_score,
			evidence,
			refreshed_at
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, NOW()
		)
		ON CONFLICT (research_item_id)
		DO UPDATE SET
			citation_count = EXCLUDED.citation_count,
			influence_score = EXCLUDED.influence_score,
			derivative_repo_count = EXCLUDED.derivative_repo_count,
			derivative_model_count = EXCLUDED.derivative_model_count,
			downstream_adoption_count = EXCLUDED.downstream_adoption_count,
			adoption_score = EXCLUDED.adoption_score,
			overall_outcome_score = EXCLUDED.overall_outcome_score,
			evidence = EXCLUDED.evidence,
			refreshed_at = NOW(),
			updated_at = NOW()
		RETURNING
			research_item_id::text,
			citation_count,
			influence_score,
			derivative_repo_count,
			derivative_model_count,
			downstream_adoption_count,
			adoption_score,
			overall_outcome_score,
			evidence,
			refreshed_at,
			created_at,
			updated_at
	`,
		params.ResearchItemID,
		params.CitationCount,
		params.InfluenceScore,
		params.DerivativeRepoCount,
		params.DerivativeModelCount,
		params.DownstreamAdoptionCount,
		params.AdoptionScore,
		params.OverallOutcomeScore,
		coalesceJSON(params.EvidenceJSON, json.RawMessage(`{}`)),
	).Scan(
		&signal.ResearchItemID,
		&signal.CitationCount,
		&signal.InfluenceScore,
		&signal.DerivativeRepoCount,
		&signal.DerivativeModelCount,
		&signal.DownstreamAdoptionCount,
		&signal.AdoptionScore,
		&signal.OverallOutcomeScore,
		&signal.EvidenceJSON,
		&signal.RefreshedAt,
		&signal.CreatedAt,
		&signal.UpdatedAt,
	)
	if err != nil {
		return TasteOutcomeSignal{}, fmt.Errorf("upsert taste outcome signal: %w", err)
	}
	s.publishLiveUpdate("taste_outcome_updated", []string{live.TopicTaste})
	return signal, nil
}

func (s *Store) ListTasteOutcomeSignals(ctx context.Context, params ListTasteOutcomeSignalsParams) ([]TasteOutcomeSignal, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 50
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			tos.research_item_id::text,
			COALESCE(ri.title, ''),
			COALESCE(ri.kind, ''),
			COALESCE(ri.source, ''),
			COALESCE(ri.canonical_url, ''),
			tos.citation_count,
			tos.influence_score,
			tos.derivative_repo_count,
			tos.derivative_model_count,
			tos.downstream_adoption_count,
			tos.adoption_score,
			tos.overall_outcome_score,
			tos.evidence,
			tos.refreshed_at,
			tos.created_at,
			tos.updated_at
		FROM taste_outcome_signals tos
		JOIN research_items ri ON ri.id = tos.research_item_id
		WHERE ($1 = '' OR tos.research_item_id::text = $1)
		  AND ($2 = '' OR EXISTS (
			SELECT 1
			FROM thread_items ti
			WHERE ti.thread_id = $2::uuid
			  AND ti.research_item_id = tos.research_item_id
		  ))
		ORDER BY tos.overall_outcome_score DESC, tos.refreshed_at DESC
		LIMIT $3
	`, strings.TrimSpace(params.ResearchItemID), strings.TrimSpace(params.ThreadID), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list taste outcome signals: %w", err)
	}
	defer rows.Close()

	out := make([]TasteOutcomeSignal, 0)
	for rows.Next() {
		var item TasteOutcomeSignal
		if err := rows.Scan(
			&item.ResearchItemID,
			&item.Title,
			&item.Kind,
			&item.Source,
			&item.CanonicalURL,
			&item.CitationCount,
			&item.InfluenceScore,
			&item.DerivativeRepoCount,
			&item.DerivativeModelCount,
			&item.DownstreamAdoptionCount,
			&item.AdoptionScore,
			&item.OverallOutcomeScore,
			&item.EvidenceJSON,
			&item.RefreshedAt,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan taste outcome signal: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) ListOutcomeSignalCandidates(ctx context.Context, limit int) ([]OutcomeSignalCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if limit <= 0 {
		limit = 500
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			ri.id::text,
			ri.kind,
			ri.source,
			COALESCE(ri.title, ''),
			COALESCE(ri.canonical_url, ''),
			COALESCE(NULLIF(ri.metadata->>'cited_by_count', '')::int, 0),
			(
				COALESCE(NULLIF(ri.metadata->>'stargazers_count', '')::int, 0) +
				COALESCE(NULLIF(ri.metadata->>'forks_count', '')::int, 0) +
				COALESCE(NULLIF(ri.metadata->>'downloads', '')::int, 0) +
				COALESCE(NULLIF(ri.metadata->>'likes', '')::int, 0)
			) AS own_adoption_count,
			COALESCE(derivatives.repo_count, 0),
			COALESCE(derivatives.model_count, 0),
			COALESCE(derivatives.adoption_count, 0),
			COALESCE(threads.thread_ids, '[]'::jsonb),
			COALESCE(ri.metadata, '{}'::jsonb)
		FROM research_items ri
		LEFT JOIN LATERAL (
			SELECT
				COUNT(DISTINCT CASE WHEN related.kind = 'repo' THEN related.id END) AS repo_count,
				COUNT(DISTINCT CASE WHEN related.kind = 'model' THEN related.id END) AS model_count,
				COALESCE(SUM(
					CASE
						WHEN related.kind = 'repo' THEN
							COALESCE(NULLIF(related.metadata->>'stargazers_count', '')::int, 0) +
							COALESCE(NULLIF(related.metadata->>'forks_count', '')::int, 0)
						WHEN related.kind = 'model' THEN
							COALESCE(NULLIF(related.metadata->>'downloads', '')::int, 0) +
							COALESCE(NULLIF(related.metadata->>'likes', '')::int, 0)
						ELSE 0
					END
				), 0) AS adoption_count
			FROM thread_items seed
			JOIN thread_items linked ON linked.thread_id = seed.thread_id
			JOIN research_items related ON related.id = linked.research_item_id
			WHERE seed.research_item_id = ri.id
			  AND related.id <> ri.id
		) derivatives ON TRUE
		LEFT JOIN LATERAL (
			SELECT jsonb_agg(DISTINCT ti.thread_id::text) AS thread_ids
			FROM thread_items ti
			WHERE ti.research_item_id = ri.id
		) threads ON TRUE
		ORDER BY ri.updated_at DESC, ri.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list outcome signal candidates: %w", err)
	}
	defer rows.Close()

	out := make([]OutcomeSignalCandidate, 0)
	for rows.Next() {
		var item OutcomeSignalCandidate
		var threadIDsJSON json.RawMessage
		if err := rows.Scan(
			&item.ResearchItemID,
			&item.Kind,
			&item.Source,
			&item.Title,
			&item.CanonicalURL,
			&item.CitationCount,
			&item.OwnAdoptionCount,
			&item.DerivativeRepoCount,
			&item.DerivativeModelCount,
			&item.RelatedAdoptionCount,
			&threadIDsJSON,
			&item.MetadataJSON,
		); err != nil {
			return nil, fmt.Errorf("scan outcome signal candidate: %w", err)
		}
		item.ThreadIDs = decodeStringSliceJSON(threadIDsJSON)
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) UpsertThreadTasteRollup(ctx context.Context, params UpsertThreadTasteRollupParams) (ThreadTasteRollup, error) {
	if s.db == nil {
		return ThreadTasteRollup{}, fmt.Errorf("database not configured")
	}
	var rollup ThreadTasteRollup
	err := s.db.QueryRow(ctx, `
		INSERT INTO taste_thread_rollups (
			thread_id,
			version_id,
			comparison_run_id,
			quality_score,
			calibration_confidence,
			outcome_momentum,
			evidence_breadth,
			allocation_hint,
			payload
		) VALUES (
			$1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9
		)
		ON CONFLICT (thread_id)
		DO UPDATE SET
			version_id = EXCLUDED.version_id,
			comparison_run_id = EXCLUDED.comparison_run_id,
			quality_score = EXCLUDED.quality_score,
			calibration_confidence = EXCLUDED.calibration_confidence,
			outcome_momentum = EXCLUDED.outcome_momentum,
			evidence_breadth = EXCLUDED.evidence_breadth,
			allocation_hint = EXCLUDED.allocation_hint,
			payload = EXCLUDED.payload,
			updated_at = NOW()
		RETURNING
			thread_id::text,
			version_id::text,
			(SELECT name FROM taste_score_versions WHERE id = version_id),
			CASE WHEN comparison_run_id IS NULL THEN NULL ELSE comparison_run_id::text END,
			quality_score,
			calibration_confidence,
			outcome_momentum,
			evidence_breadth,
			allocation_hint,
			payload,
			created_at,
			updated_at
	`,
		params.ThreadID,
		params.VersionID,
		nullableStringPtr(params.ComparisonRunID),
		params.QualityScore,
		params.CalibrationConfidence,
		params.OutcomeMomentum,
		params.EvidenceBreadth,
		coalesceJSON(params.AllocationHintJSON, json.RawMessage(`{}`)),
		coalesceJSON(params.PayloadJSON, json.RawMessage(`{}`)),
	).Scan(
		&rollup.ThreadID,
		&rollup.VersionID,
		&rollup.VersionName,
		&rollup.ComparisonRunID,
		&rollup.QualityScore,
		&rollup.CalibrationConfidence,
		&rollup.OutcomeMomentum,
		&rollup.EvidenceBreadth,
		&rollup.AllocationHintJSON,
		&rollup.PayloadJSON,
		&rollup.CreatedAt,
		&rollup.UpdatedAt,
	)
	if err != nil {
		return ThreadTasteRollup{}, fmt.Errorf("upsert thread taste rollup: %w", err)
	}
	s.publishLiveUpdate("thread_taste_rollup_updated", []string{live.TopicTaste, live.TopicThreads}, live.Ref{Kind: live.RefThread, ID: strings.TrimSpace(rollup.ThreadID)})
	return rollup, nil
}

func (s *Store) ListThreadTasteRollups(ctx context.Context, params ListThreadTasteRollupsParams) ([]ThreadTasteRollup, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 50
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			ttr.thread_id::text,
			t.slug,
			t.title,
			t.status,
			ttr.version_id::text,
			tsv.name,
			CASE WHEN ttr.comparison_run_id IS NULL THEN NULL ELSE ttr.comparison_run_id::text END,
			ttr.quality_score,
			ttr.calibration_confidence,
			ttr.outcome_momentum,
			ttr.evidence_breadth,
			ttr.allocation_hint,
			ttr.payload,
			ttr.created_at,
			ttr.updated_at
		FROM taste_thread_rollups ttr
		JOIN research_threads t ON t.id = ttr.thread_id
		JOIN taste_score_versions tsv ON tsv.id = ttr.version_id
		WHERE ($1 = '' OR ttr.version_id::text = $1)
		  AND ($2 = '' OR ttr.thread_id::text = $2)
		ORDER BY ttr.quality_score DESC, ttr.updated_at DESC
		LIMIT $3
	`, strings.TrimSpace(params.VersionID), strings.TrimSpace(params.ThreadID), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list thread taste rollups: %w", err)
	}
	defer rows.Close()

	out := make([]ThreadTasteRollup, 0)
	for rows.Next() {
		var item ThreadTasteRollup
		if err := rows.Scan(
			&item.ThreadID,
			&item.ThreadSlug,
			&item.ThreadTitle,
			&item.ThreadStatus,
			&item.VersionID,
			&item.VersionName,
			&item.ComparisonRunID,
			&item.QualityScore,
			&item.CalibrationConfidence,
			&item.OutcomeMomentum,
			&item.EvidenceBreadth,
			&item.AllocationHintJSON,
			&item.PayloadJSON,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan thread taste rollup: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetThreadTasteRollup(ctx context.Context, threadID string) (ThreadTasteRollup, bool, error) {
	items, err := s.ListThreadTasteRollups(ctx, ListThreadTasteRollupsParams{
		ThreadID: threadID,
		Limit:    1,
	})
	if err != nil {
		return ThreadTasteRollup{}, false, err
	}
	if len(items) == 0 {
		return ThreadTasteRollup{}, false, nil
	}
	return items[0], true, nil
}

func (s *Store) ListTasteRollupCandidates(ctx context.Context, params ListTasteRollupCandidatesParams) ([]ThreadTasteRollupCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 50
	}
	rows, err := s.db.Query(ctx, `
		SELECT
			t.id::text,
			t.slug,
			t.title,
			t.status,
			t.priority,
			COALESCE(ta.portfolio_tier, 'core'),
			COALESCE(ta.queue_priority, t.priority),
			COALESCE(ta.dispatch_policy, 'eligible'),
			COALESCE(ta.target_budget_cents, 0),
			COALESCE(ta.max_parallel_experiments, 1),
			CASE WHEN ta.decision_source_session_id IS NULL THEN NULL ELSE ta.decision_source_session_id::text END,
			COALESCE(ta.rationale, ''),
			COALESCE(item_stats.research_item_count, 0),
			COALESCE(item_stats.average_taste_score, 0),
			COALESCE(item_stats.average_taste_confidence, 0),
			COALESCE(item_stats.paper_outcome_average, 0),
			COALESCE(item_stats.overall_outcome_average, 0),
			COALESCE(item_stats.derivative_evidence_count, 0),
			COALESCE(report_stats.report_count, 0),
			report_stats.latest_report_created_at,
			COALESCE(experiment_stats.succeeded_experiment_count, 0),
			COALESCE(experiment_stats.failed_experiment_count, 0),
			COALESCE(program_stats.program_revision_count, 0),
			COALESCE(program_stats.active_backlog_count, 0)
		FROM research_threads t
		LEFT JOIN effective_thread_allocations ta ON ta.thread_id = t.id
		LEFT JOIN LATERAL (
			SELECT
				COUNT(DISTINCT ti.research_item_id) AS research_item_count,
				AVG(ts.final_score) AS average_taste_score,
				AVG(ts.confidence) AS average_taste_confidence,
				AVG(CASE WHEN ri.kind = 'paper' THEN tos.overall_outcome_score END) AS paper_outcome_average,
				AVG(tos.overall_outcome_score) AS overall_outcome_average,
				COALESCE(SUM(tos.derivative_repo_count + tos.derivative_model_count), 0) AS derivative_evidence_count
			FROM thread_items ti
			JOIN research_items ri ON ri.id = ti.research_item_id
			LEFT JOIN LATERAL (
				SELECT final_score, confidence
				FROM taste_scores ts
				WHERE ts.target_kind = 'research_item'
				  AND ts.target_id = ri.id
				  AND ($1 = '' OR ts.version_id::text = $1)
				ORDER BY ts.scored_at DESC
				LIMIT 1
			) ts ON TRUE
			LEFT JOIN taste_outcome_signals tos ON tos.research_item_id = ri.id
			WHERE ti.thread_id = t.id
		) item_stats ON TRUE
		LEFT JOIN LATERAL (
			SELECT
				COUNT(*) AS report_count,
				MAX(created_at) AS latest_report_created_at
			FROM reports
			WHERE thread_id = t.id
			  AND status = 'published'
		) report_stats ON TRUE
		LEFT JOIN LATERAL (
			SELECT
				COUNT(*) FILTER (WHERE status = 'succeeded') AS succeeded_experiment_count,
				COUNT(*) FILTER (WHERE status IN ('failed', 'cancelled')) AS failed_experiment_count
			FROM experiments
			WHERE thread_id = t.id
		) experiment_stats ON TRUE
		LEFT JOIN LATERAL (
			SELECT COUNT(*) AS program_revision_count
			FROM thread_program_plans
			WHERE thread_id = t.id
		) plan_counts ON TRUE
		LEFT JOIN LATERAL (
			SELECT COUNT(*) AS active_backlog_count
			FROM thread_backlog_items
			WHERE thread_id = t.id
			  AND status IN ('planned', 'ready', 'blocked', 'in_progress')
		) backlog_counts ON TRUE
		LEFT JOIN LATERAL (
			SELECT
				COALESCE(plan_counts.program_revision_count, 0) AS program_revision_count,
				COALESCE(backlog_counts.active_backlog_count, 0) AS active_backlog_count
		) program_stats ON TRUE
		WHERE t.status IN ('active', 'paused', 'stalled')
		  AND ($2 = '' OR t.id = $2::uuid)
		ORDER BY COALESCE(ta.queue_priority, t.priority) DESC, t.updated_at DESC
		LIMIT $3
	`, strings.TrimSpace(params.VersionID), strings.TrimSpace(params.ThreadID), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list taste rollup candidates: %w", err)
	}
	defer rows.Close()

	out := make([]ThreadTasteRollupCandidate, 0)
	for rows.Next() {
		var item ThreadTasteRollupCandidate
		if err := rows.Scan(
			&item.ThreadID,
			&item.ThreadSlug,
			&item.ThreadTitle,
			&item.ThreadStatus,
			&item.Priority,
			&item.Allocation.PortfolioTier,
			&item.Allocation.QueuePriority,
			&item.Allocation.DispatchPolicy,
			&item.Allocation.TargetBudgetCents,
			&item.Allocation.MaxParallelExperiments,
			&item.Allocation.DecisionSourceSessionID,
			&item.Allocation.Rationale,
			&item.ResearchItemCount,
			&item.AverageTasteScore,
			&item.AverageTasteConfidence,
			&item.PaperOutcomeAverage,
			&item.OverallOutcomeAverage,
			&item.DerivativeEvidenceCount,
			&item.ReportCount,
			&item.LatestReportCreatedAt,
			&item.SucceededExperimentCount,
			&item.FailedExperimentCount,
			&item.ProgramRevisionCount,
			&item.ActiveBacklogCount,
		); err != nil {
			return nil, fmt.Errorf("scan taste rollup candidate: %w", err)
		}
		item.Allocation.ThreadID = item.ThreadID
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) GetLatestTasteMetricSnapshot(ctx context.Context, versionID, metricKind string) (TasteMetricSnapshot, bool, error) {
	if s.db == nil {
		return TasteMetricSnapshot{}, false, fmt.Errorf("database not configured")
	}
	var snapshot TasteMetricSnapshot
	err := s.db.QueryRow(ctx, `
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
		  AND ($2 = '' OR tms.metric_kind = $2)
		ORDER BY tms.created_at DESC
		LIMIT 1
	`, strings.TrimSpace(versionID), strings.TrimSpace(metricKind)).Scan(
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
		if errors.Is(err, pgx.ErrNoRows) {
			return TasteMetricSnapshot{}, false, nil
		}
		return TasteMetricSnapshot{}, false, fmt.Errorf("get latest taste metric snapshot: %w", err)
	}
	return snapshot, true, nil
}

func decodeStringSliceJSON(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	filtered := make([]string, 0, len(out))
	for _, value := range out {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		filtered = append(filtered, value)
	}
	return filtered
}
