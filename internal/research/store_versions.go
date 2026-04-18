package research

import (
	"context"
	"fmt"
	"strings"
	"time"

	"encoding/json"
	"github.com/jackc/pgx/v5"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

type TasteScoreVersion struct {
	ID                string
	Name              string
	Status            string
	Description       string
	WeightsJSON       json.RawMessage
	NormalizationJSON json.RawMessage
	ScoringConfigJSON json.RawMessage
}

type PromptVersion struct {
	ID               string
	Name             string
	Role             string
	Version          string
	Status           string
	Template         string
	OutputSchemaJSON json.RawMessage
	CreatedAt        time.Time
}

type UpsertTasteScoreParams struct {
	TargetKind        string
	TargetID          string
	VersionID         string
	NoveltyScore      float64
	BridgingScore     float64
	TractabilityScore float64
	ImpactScore       float64
	CommunityScore    float64
	StrategicFitScore float64
	FinalScore        float64
	Confidence        float64
	ExplanationJSON   json.RawMessage
	SignalsJSON       json.RawMessage
}

type EnsureTasteScoreVersionParams struct {
	Name              string
	Description       string
	WeightsJSON       json.RawMessage
	NormalizationJSON json.RawMessage
	ScoringConfigJSON json.RawMessage
	Status            string
}

type UpsertArtifactParams struct {
	OwnerKind    string
	OwnerID      string
	ArtifactKind string
	StorageURI   string
	ContentType  string
	Checksum     string
	SizeBytes    int64
	MetadataJSON json.RawMessage
}

type EnsurePromptVersionParams struct {
	Name             string
	Role             string
	Version          string
	Template         string
	OutputSchemaJSON json.RawMessage
	Status           string
}

type CreateLLMRunParams struct {
	WorkflowRunID        *string
	PromptVersionID      *string
	ModelProvider        string
	ModelName            string
	InputTokens          int
	OutputTokens         int
	LatencyMS            int
	RequestPayloadJSON   json.RawMessage
	ResponsePayloadJSON  json.RawMessage
	StructuredOutputJSON json.RawMessage
	Status               string
	Error                *string
}

func (s *Store) UpsertArtifact(ctx context.Context, params UpsertArtifactParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO artifacts (
			owner_kind,
			owner_id,
			artifact_kind,
			storage_uri,
			content_type,
			checksum,
			size_bytes,
			metadata
		) VALUES (
			$1, $2::uuid, $3, $4, $5, $6, $7, $8
		)
		ON CONFLICT (owner_kind, owner_id, artifact_kind)
		DO UPDATE SET
			storage_uri = EXCLUDED.storage_uri,
			content_type = EXCLUDED.content_type,
			checksum = EXCLUDED.checksum,
			size_bytes = EXCLUDED.size_bytes,
			metadata = EXCLUDED.metadata
	`,
		params.OwnerKind,
		params.OwnerID,
		params.ArtifactKind,
		params.StorageURI,
		params.ContentType,
		params.Checksum,
		params.SizeBytes,
		params.MetadataJSON,
	)
	if err != nil {
		return fmt.Errorf("upsert artifact: %w", err)
	}

	s.publishLiveUpdate("artifact_updated", artifactLiveTopics(params.OwnerKind), artifactLiveRefs(params.OwnerKind, params.OwnerID)...)
	return nil
}

func (s *Store) EnsureTasteScoreVersion(ctx context.Context, params EnsureTasteScoreVersionParams) (TasteScoreVersion, error) {
	if s.db == nil {
		return TasteScoreVersion{}, fmt.Errorf("database not configured")
	}
	status := params.Status
	if status == "" {
		status = "active"
	}

	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return TasteScoreVersion{}, fmt.Errorf("begin ensure taste score version tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var version TasteScoreVersion
	err = tx.QueryRow(ctx, `
		INSERT INTO taste_score_versions (
			name,
			description,
			weights,
			normalization,
			scoring_config,
			status
		) VALUES (
			$1, $2, $3, $4, $5, $6
		)
		ON CONFLICT (name)
		DO UPDATE SET
			description = EXCLUDED.description,
			weights = EXCLUDED.weights,
			normalization = EXCLUDED.normalization,
			scoring_config = EXCLUDED.scoring_config,
			status = EXCLUDED.status
		RETURNING id::text, name, status, description, weights, normalization, scoring_config
	`, params.Name, params.Description, params.WeightsJSON, params.NormalizationJSON, coalesceJSON(params.ScoringConfigJSON, json.RawMessage(`{}`)), status).Scan(
		&version.ID,
		&version.Name,
		&version.Status,
		&version.Description,
		&version.WeightsJSON,
		&version.NormalizationJSON,
		&version.ScoringConfigJSON,
	)
	if err != nil {
		return TasteScoreVersion{}, fmt.Errorf("ensure taste score version: %w", err)
	}

	if status == "active" {
		if _, err := tx.Exec(ctx, `
			UPDATE taste_score_versions
			SET status = 'retired'
			WHERE id <> $1::uuid
			  AND status = 'active'
		`, version.ID); err != nil {
			return TasteScoreVersion{}, fmt.Errorf("retire superseded taste score versions: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return TasteScoreVersion{}, fmt.Errorf("commit ensure taste score version: %w", err)
	}

	return version, nil
}

func (s *Store) EnsurePromptVersion(ctx context.Context, params EnsurePromptVersionParams) (PromptVersion, error) {
	if s.db == nil {
		return PromptVersion{}, fmt.Errorf("database not configured")
	}

	status := params.Status
	if status == "" {
		status = "active"
	}

	var version PromptVersion
	err := s.db.QueryRow(ctx, `
		INSERT INTO prompt_versions (
			name,
			role,
			version,
			template,
			output_schema,
			status
		) VALUES (
			$1, $2, $3, $4, $5, $6
		)
		ON CONFLICT (name, version)
		DO UPDATE SET
			role = EXCLUDED.role,
			template = EXCLUDED.template,
			output_schema = EXCLUDED.output_schema,
			status = EXCLUDED.status
		RETURNING id::text, name, role, version, status, template, output_schema, created_at
	`, params.Name, params.Role, params.Version, params.Template, params.OutputSchemaJSON, status).Scan(
		&version.ID,
		&version.Name,
		&version.Role,
		&version.Version,
		&version.Status,
		&version.Template,
		&version.OutputSchemaJSON,
		&version.CreatedAt,
	)
	if err != nil {
		return PromptVersion{}, fmt.Errorf("ensure prompt version: %w", err)
	}

	s.publishLiveUpdate("prompt_version_updated", []string{live.TopicPromptVersion, live.TopicLLM})
	return version, nil
}

func (s *Store) CreateLLMRun(ctx context.Context, params CreateLLMRunParams) (string, error) {
	if s.db == nil {
		return "", fmt.Errorf("database not configured")
	}

	var llmRunID string
	err := s.db.QueryRow(ctx, `
		INSERT INTO llm_runs (
			workflow_run_id,
			prompt_version_id,
			model_provider,
			model_name,
			input_tokens,
			output_tokens,
			latency_ms,
			request_payload,
			response_payload,
			structured_output,
			status,
			error
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
		)
		RETURNING id::text
	`,
		nullableStringPtr(params.WorkflowRunID),
		nullableStringPtr(params.PromptVersionID),
		params.ModelProvider,
		params.ModelName,
		params.InputTokens,
		params.OutputTokens,
		params.LatencyMS,
		params.RequestPayloadJSON,
		params.ResponsePayloadJSON,
		params.StructuredOutputJSON,
		params.Status,
		nullableStringPtr(params.Error),
	).Scan(&llmRunID)
	if err != nil {
		return "", fmt.Errorf("create llm run: %w", err)
	}

	refs := make([]live.Ref, 0, 1)
	if params.WorkflowRunID != nil && strings.TrimSpace(*params.WorkflowRunID) != "" {
		refs = append(refs, live.Ref{Kind: live.RefJob, ID: strings.TrimSpace(*params.WorkflowRunID)})
	}
	s.publishLiveUpdate("llm_run_persisted", []string{live.TopicLLM}, refs...)
	return llmRunID, nil
}

func (s *Store) UpsertTasteScore(ctx context.Context, params UpsertTasteScoreParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		INSERT INTO taste_scores (
			target_kind,
			target_id,
			version_id,
			novelty_score,
			bridging_score,
			tractability_score,
			impact_score,
			community_score,
			strategic_fit_score,
			final_score,
			confidence,
			explanation,
			signals
		) VALUES (
			$1, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
		)
		ON CONFLICT (target_kind, target_id, version_id)
		DO UPDATE SET
			novelty_score = EXCLUDED.novelty_score,
			bridging_score = EXCLUDED.bridging_score,
			tractability_score = EXCLUDED.tractability_score,
			impact_score = EXCLUDED.impact_score,
			community_score = EXCLUDED.community_score,
			strategic_fit_score = EXCLUDED.strategic_fit_score,
			final_score = EXCLUDED.final_score,
			confidence = EXCLUDED.confidence,
			explanation = EXCLUDED.explanation,
			signals = EXCLUDED.signals,
			scored_at = NOW()
	`,
		params.TargetKind,
		params.TargetID,
		params.VersionID,
		params.NoveltyScore,
		params.BridgingScore,
		params.TractabilityScore,
		params.ImpactScore,
		params.CommunityScore,
		params.StrategicFitScore,
		params.FinalScore,
		params.Confidence,
		params.ExplanationJSON,
		params.SignalsJSON,
	)
	if err != nil {
		return fmt.Errorf("upsert taste score: %w", err)
	}

	topics := []string{live.TopicTaste}
	topics = append(topics, topicForTargetKind(params.TargetKind)...)
	s.publishLiveUpdate("taste_score_updated", topics, targetLiveRefs(params.TargetKind, &params.TargetID)...)
	return nil
}
