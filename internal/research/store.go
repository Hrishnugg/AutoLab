package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

type Store struct {
	db   *pgxpool.Pool
	live *live.Broker
}

var ErrResearchItemNotFound = errors.New("research item not found")
var ErrExperimentNotFound = errors.New("experiment not found")

type ResearchItem struct {
	ID           string
	Source       string
	ExternalID   string
	Title        string
	Summary      string
	CanonicalURL string
	MetadataJSON json.RawMessage
}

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

type ScoutCandidate struct {
	ID              string
	Kind            string
	Source          string
	Title           string
	Summary         string
	CanonicalURL    string
	Domain          string
	Tags            []string
	HasPDFArtifact  bool
	PDFStorageURI   string
	HasFullText     bool
	FullTextSnippet string
	Observations    []ResearchItemObservation
}

type ArchitectCandidate struct {
	ResearchItemID      string
	Source              string
	Title               string
	Summary             string
	CanonicalURL        string
	Domain              string
	Tags                []string
	ScoutKey            string
	ScoutRecommendation string
	TasteVersion        string
	TasteScore          float64
	TasteConfidence     float64
	HasPDFArtifact      bool
	PDFStorageURI       string
	HasFullText         bool
	FullTextSnippet     string
}

type ScoutFinding struct {
	ID             string    `json:"id"`
	ResearchItemID string    `json:"research_item_id"`
	ScoutKey       string    `json:"scout_key"`
	ScoutLabel     string    `json:"scout_label"`
	Recommendation string    `json:"recommendation"`
	RelevanceScore float64   `json:"relevance_score"`
	NoveltyScore   float64   `json:"novelty_score"`
	UrgencyScore   float64   `json:"urgency_score"`
	Confidence     float64   `json:"confidence"`
	Rationale      string    `json:"rationale"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type ListScoutCandidatesParams struct {
	Limit      int
	Source     string
	TopicShard string
}

type ListScoutFindingsParams struct {
	Limit      int
	Source     string
	TopicShard string
}

type UpsertScoutFindingParams struct {
	ResearchItemID string
	ScoutKey       string
	ScoutLabel     string
	Recommendation string
	RelevanceScore float64
	NoveltyScore   float64
	UrgencyScore   float64
	Confidence     float64
	Rationale      string
	SignalsJSON    json.RawMessage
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

type Thread struct {
	ID     string
	Slug   string
	Title  string
	Status string
}

type EnsureThreadForResearchItemParams struct {
	ResearchItemID string
	Slug           string
	Title          string
	Goal           string
	Priority       int
	Domain         string
	OwnerKind      string
	OwnerRef       string
	MetadataJSON   json.RawMessage
}

type Proposal struct {
	ID                   string
	ThreadID             string
	SourceResearchItemID string
	Title                string
	Status               string
	CurrentManifestID    *string
	ParentProposalID     *string
	SupersedesProposalID *string
	BacklogItemID        *string
	RevisionNumber       int
	RevisionReason       string
}

type ProposalReviewCandidate struct {
	ProposalID           string
	ThreadID             string
	SourceResearchItemID string
	ProposalTitle        string
	ProposalSummary      string
	Hypothesis           string
	Status               string
	ComputeEstimateJSON  json.RawMessage
	RiskAssessmentJSON   json.RawMessage
	SourceTitle          string
	CanonicalURL         string
	Domain               string
	ScoutKey             string
	TasteScore           float64
	TasteConfidence      float64
	HasPDFArtifact       bool
	PDFStorageURI        string
	HasFullText          bool
	FullTextSnippet      string
}

type ProposalReview struct {
	ID             string    `json:"id"`
	ProposalID     string    `json:"proposal_id"`
	ReviewerRole   string    `json:"reviewer_role"`
	ModelProvider  string    `json:"model_provider"`
	ModelName      string    `json:"model_name"`
	PrimaryAxis    string    `json:"primary_axis"`
	Recommendation string    `json:"recommendation"`
	CreatedAt      time.Time `json:"created_at"`
}

type ListProposalReviewsParams struct {
	Limit      int
	ProposalID string
}

type EngineerDispatchCandidate struct {
	ProposalID          string
	ThreadID            string
	ProposalTitle       string
	ProposalSummary     string
	Hypothesis          string
	ExecutionPlanJSON   json.RawMessage
	EvaluationPlanJSON  json.RawMessage
	ComputeEstimateJSON json.RawMessage
	RiskAssessmentJSON  json.RawMessage
	ApprovedBy          string
	BacklogItemID       *string
	BacklogTitle        string
	BacklogObjective    string
	BacklogKind         string
	SourceExperimentID  *string
}

type Experiment struct {
	ID                 string
	ProposalID         string
	ThreadID           string
	BacklogItemID      *string
	ParentExperimentID *string
	ExperimentKind     string
	Name               string
	Objective          string
	TemplateName       string
	Status             string
	BudgetCents        int64
	SpecJSON           json.RawMessage
}

type ExperimentRun struct {
	ID                        string
	ExperimentID              string
	ParentRunID               *string
	ProviderName              string
	ProviderRunID             string
	Status                    string
	WorkspaceURI              string
	FailureSummary            string
	FailureClass              string
	FailureStage              string
	Retryable                 bool
	RecommendedOperatorAction string
}

type EnsureExperimentParams struct {
	ProposalID         string
	ThreadID           string
	BacklogItemID      *string
	ParentExperimentID *string
	ExperimentKind     string
	Name               string
	Objective          string
	TemplateName       string
	SpecJSON           json.RawMessage
	Status             string
	BudgetCents        int64
}

type CreateExperimentRunParams struct {
	ExperimentID              string
	ParentRunID               *string
	ProviderName              string
	ProviderRunID             string
	RunStatus                 string
	CodeRef                   string
	DatasetRefsJSON           json.RawMessage
	EnvironmentRef            string
	Seed                      int
	RunConfigJSON             json.RawMessage
	WorkspaceURI              string
	FailureSummary            string
	FailureClass              string
	FailureStage              string
	Retryable                 bool
	RecommendedOperatorAction string
	ProviderMetadataJSON      json.RawMessage
}

type UpdateExperimentRunLaunchParams struct {
	ExperimentID              string
	RunID                     string
	ProviderRunID             string
	Status                    string
	CodeRef                   string
	DatasetRefsJSON           json.RawMessage
	EnvironmentRef            string
	Seed                      int
	RunConfigJSON             json.RawMessage
	WorkspaceURI              string
	FailureClass              string
	FailureStage              string
	Retryable                 bool
	RecommendedOperatorAction string
	ProviderMetadataJSON      json.RawMessage
}

type EngineerSyncCandidate struct {
	ExperimentID         string
	ExperimentName       string
	ProposalID           string
	ThreadID             string
	RunID                string
	ProviderName         string
	ProviderRunID        string
	Status               string
	WorkspaceURI         string
	ProviderMetadataJSON json.RawMessage
}

type ApplyExperimentRunSyncParams struct {
	ExperimentID              string
	RunID                     string
	Status                    string
	MetricsJSON               json.RawMessage
	CostCents                 int64
	StartedAt                 *time.Time
	FinishedAt                *time.Time
	FailureSummary            string
	FailureClass              string
	FailureStage              string
	Retryable                 bool
	RecommendedOperatorAction string
	ProviderMetadataJSON      json.RawMessage
}

type ExperimentRunDetail struct {
	ID                        string          `json:"id"`
	ParentRunID               *string         `json:"parent_run_id,omitempty"`
	ProviderName              string          `json:"provider_name"`
	ProviderRunID             string          `json:"provider_run_id"`
	Status                    string          `json:"status"`
	CodeRef                   string          `json:"code_ref"`
	EnvironmentRef            string          `json:"environment_ref"`
	WorkspaceURI              string          `json:"workspace_uri"`
	FailureSummary            string          `json:"failure_summary,omitempty"`
	FailureClass              string          `json:"failure_class,omitempty"`
	FailureStage              string          `json:"failure_stage,omitempty"`
	Retryable                 bool            `json:"retryable"`
	RecommendedOperatorAction string          `json:"recommended_operator_action,omitempty"`
	CostCents                 int64           `json:"cost_cents"`
	Seed                      int             `json:"seed"`
	MetricsJSON               json.RawMessage `json:"metrics,omitempty"`
	ProviderMetadata          json.RawMessage `json:"provider_metadata,omitempty"`
	StartedAt                 *time.Time      `json:"started_at,omitempty"`
	FinishedAt                *time.Time      `json:"finished_at,omitempty"`
	CreatedAt                 time.Time       `json:"created_at"`
	UpdatedAt                 time.Time       `json:"updated_at"`
}

type ExperimentDetail struct {
	Experiment Experiment
	Runs       []ExperimentRunDetail
}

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

type ChroniclerCandidate struct {
	ExperimentID    string
	ThreadID        string
	ProposalID      string
	ExperimentName  string
	ProposalTitle   string
	ProposalSummary string
	Hypothesis      string
	RunID           string
	ProviderName    string
	ProviderRunID   string
	MetricsJSON     json.RawMessage
	CostCents       int64
}

type Report struct {
	ID                       string          `json:"id"`
	ThreadID                 string          `json:"thread_id"`
	ProposalID               *string         `json:"proposal_id"`
	ExperimentID             *string         `json:"experiment_id"`
	Title                    string          `json:"title"`
	Summary                  string          `json:"summary"`
	RecommendedNextStepsJSON json.RawMessage `json:"recommended_next_steps,omitempty"`
	Status                   string          `json:"status"`
	StorageURI               string          `json:"storage_uri"`
	CreatedAt                time.Time       `json:"created_at"`
	UpdatedAt                time.Time       `json:"updated_at"`
}

type ListReportsParams struct {
	Limit        int
	Status       string
	ThreadID     string
	ProposalID   string
	ExperimentID string
}

type MemoryEmbedCandidate struct {
	SourceDocumentID string
	ResearchItemID   string
	ResearchTitle    string
	ContentType      string
	ExtractedText    string
}

type MemoryChunkInput struct {
	ChunkIndex    int
	Content       string
	VectorLiteral string
	MetadataJSON  json.RawMessage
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

type CreateReportParams struct {
	ThreadID                 string
	ProposalID               *string
	ExperimentID             *string
	Title                    string
	Summary                  string
	ConclusionsJSON          json.RawMessage
	OpenQuestionsJSON        json.RawMessage
	RecommendedNextStepsJSON json.RawMessage
	StorageURI               string
	Status                   string
}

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

type ThreadSummary struct {
	ID    string
	Slug  string
	Title string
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

type CreateProposalParams struct {
	ThreadID             string
	SourceResearchItemID string
	ParentProposalID     *string
	SupersedesProposalID *string
	BacklogItemID        *string
	RevisionNumber       int
	RevisionReason       string
	SkipActiveLookup     bool
	Title                string
	Summary              string
	Hypothesis           string
	ExecutionPlanJSON    json.RawMessage
	BaselinesJSON        json.RawMessage
	EvaluationPlanJSON   json.RawMessage
	ComputeEstimateJSON  json.RawMessage
	RiskAssessmentJSON   json.RawMessage
	Status               string
	CreatedBy            string
}

type UpsertProposalReviewParams struct {
	ProposalID            string
	ReviewerRole          string
	ModelProvider         string
	ModelName             string
	PrimaryAxis           string
	ScoresJSON            json.RawMessage
	Recommendation        string
	ReasoningJSON         json.RawMessage
	DisagreementFlagsJSON json.RawMessage
	LLMRunID              *string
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

func NewStore(db *pgxpool.Pool) *Store {
	return &Store{db: db}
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

func (s *Store) ListScoutCandidates(ctx context.Context, params ListScoutCandidatesParams) ([]ScoutCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 25
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			ri.id::text,
			ri.kind,
			ri.source,
			ri.title,
			ri.summary,
			ri.canonical_url,
			ri.domain,
			ri.tags,
			COALESCE(pdf.storage_uri, '') AS pdf_storage_uri,
			(pdf.storage_uri IS NOT NULL) AS has_pdf_artifact,
			(ft.extracted_text IS NOT NULL) AS has_full_text,
			LEFT(COALESCE(ft.extracted_text, ''), 12000) AS full_text_snippet
		FROM research_items ri
		LEFT JOIN LATERAL (
			SELECT storage_uri
			FROM artifacts a
			WHERE a.owner_kind = 'research_item'
			  AND a.owner_id = ri.id
			  AND a.artifact_kind = 'source_pdf'
			ORDER BY a.created_at DESC
			LIMIT 1
		) pdf ON TRUE
		LEFT JOIN LATERAL (
			SELECT extracted_text
			FROM source_documents sd
			WHERE sd.research_item_id = ri.id
			  AND sd.content_type = 'full_text'
			ORDER BY sd.created_at DESC
			LIMIT 1
		) ft ON TRUE
		WHERE (
			ri.status = 'ingested'
			OR NOT EXISTS (
				SELECT 1
				FROM taste_scores ts
				WHERE ts.target_kind = 'research_item'
				  AND ts.target_id = ri.id
			)
		)
		  AND (
			$1 = ''
			OR EXISTS (
				SELECT 1
				FROM research_item_observations rio
				WHERE rio.research_item_id = ri.id
				  AND rio.source = $1
			)
		  )
		  AND (
			$2 = ''
			OR EXISTS (
				SELECT 1
				FROM research_item_observations rio
				WHERE rio.research_item_id = ri.id
				  AND rio.topic_shard = $2
			)
		  )
		ORDER BY ri.created_at DESC
		LIMIT $3
	`, params.Source, params.TopicShard, params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list scout candidates: %w", err)
	}
	defer rows.Close()

	out := make([]ScoutCandidate, 0)
	itemIDs := make([]string, 0)
	for rows.Next() {
		var candidate ScoutCandidate
		var tagsJSON []byte
		if err := rows.Scan(
			&candidate.ID,
			&candidate.Kind,
			&candidate.Source,
			&candidate.Title,
			&candidate.Summary,
			&candidate.CanonicalURL,
			&candidate.Domain,
			&tagsJSON,
			&candidate.PDFStorageURI,
			&candidate.HasPDFArtifact,
			&candidate.HasFullText,
			&candidate.FullTextSnippet,
		); err != nil {
			return nil, fmt.Errorf("scan scout candidate: %w", err)
		}
		if len(tagsJSON) > 0 {
			if err := json.Unmarshal(tagsJSON, &candidate.Tags); err != nil {
				return nil, fmt.Errorf("unmarshal scout candidate tags: %w", err)
			}
		}
		out = append(out, candidate)
		itemIDs = append(itemIDs, candidate.ID)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate scout candidates: %w", err)
	}

	observationsByItem, err := s.loadObservationsByResearchItem(ctx, itemIDs, params.Source, params.TopicShard)
	if err != nil {
		return nil, err
	}
	for index := range out {
		out[index].Observations = observationsByItem[out[index].ID]
	}

	return out, nil
}

func (s *Store) ListArchitectCandidates(ctx context.Context, limit int) ([]ArchitectCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			ri.id::text,
			ri.source,
			ri.title,
			ri.summary,
			ri.canonical_url,
			ri.domain,
			ri.tags,
			sf.scout_key,
			sf.recommendation,
			COALESCE(ts.version_name, '') AS taste_version,
			COALESCE(ts.final_score, 0) AS taste_score,
			COALESCE(ts.confidence, 0) AS taste_confidence,
			COALESCE(pdf.storage_uri, '') AS pdf_storage_uri,
			(pdf.storage_uri IS NOT NULL) AS has_pdf_artifact,
			(ft.extracted_text IS NOT NULL) AS has_full_text,
			LEFT(COALESCE(ft.extracted_text, ''), 12000) AS full_text_snippet
		FROM research_items ri
		JOIN LATERAL (
			SELECT scout_key, recommendation
			FROM scout_findings sf
			WHERE sf.research_item_id = ri.id
			  AND sf.scout_key = 'merged__all'
			ORDER BY sf.updated_at DESC
			LIMIT 1
		) sf ON TRUE
		LEFT JOIN LATERAL (
			SELECT storage_uri
			FROM artifacts a
			WHERE a.owner_kind = 'research_item'
			  AND a.owner_id = ri.id
			  AND a.artifact_kind = 'source_pdf'
			ORDER BY a.created_at DESC
			LIMIT 1
		) pdf ON TRUE
		LEFT JOIN LATERAL (
			SELECT extracted_text
			FROM source_documents sd
			WHERE sd.research_item_id = ri.id
			  AND sd.content_type = 'full_text'
			ORDER BY sd.created_at DESC
			LIMIT 1
		) ft ON TRUE
		LEFT JOIN LATERAL (
			SELECT tsv.name AS version_name, ts.final_score, ts.confidence
			FROM taste_scores ts
			JOIN taste_score_versions tsv ON tsv.id = ts.version_id
			WHERE ts.target_kind = 'research_item'
			  AND ts.target_id = ri.id
			ORDER BY ts.scored_at DESC
			LIMIT 1
		) ts ON TRUE
		WHERE sf.recommendation = 'propose'
		  AND NOT EXISTS (
			SELECT 1
			FROM proposals p
			WHERE p.source_research_item_id = ri.id
			  AND p.status IN ('draft', 'under_review', 'revision_requested', 'council_required', 'human_gate_required', 'approved', 'scheduled')
		  )
		ORDER BY
			COALESCE(ts.final_score, 0) DESC,
			ri.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list architect candidates: %w", err)
	}
	defer rows.Close()

	out := make([]ArchitectCandidate, 0)
	for rows.Next() {
		var candidate ArchitectCandidate
		var tagsJSON []byte
		if err := rows.Scan(
			&candidate.ResearchItemID,
			&candidate.Source,
			&candidate.Title,
			&candidate.Summary,
			&candidate.CanonicalURL,
			&candidate.Domain,
			&tagsJSON,
			&candidate.ScoutKey,
			&candidate.ScoutRecommendation,
			&candidate.TasteVersion,
			&candidate.TasteScore,
			&candidate.TasteConfidence,
			&candidate.PDFStorageURI,
			&candidate.HasPDFArtifact,
			&candidate.HasFullText,
			&candidate.FullTextSnippet,
		); err != nil {
			return nil, fmt.Errorf("scan architect candidate: %w", err)
		}
		if len(tagsJSON) > 0 {
			if err := json.Unmarshal(tagsJSON, &candidate.Tags); err != nil {
				return nil, fmt.Errorf("unmarshal architect candidate tags: %w", err)
			}
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate architect candidates: %w", err)
	}

	return out, nil
}

func (s *Store) UpsertScoutFinding(ctx context.Context, params UpsertScoutFindingParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		WITH upserted AS (
			INSERT INTO scout_findings (
				research_item_id,
				scout_key,
				scout_label,
				recommendation,
				relevance_score,
				novelty_score,
				urgency_score,
				confidence,
				rationale,
				signals
			) VALUES (
				$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10
			)
			ON CONFLICT (research_item_id, scout_key)
			DO UPDATE SET
				scout_label = EXCLUDED.scout_label,
				recommendation = EXCLUDED.recommendation,
				relevance_score = EXCLUDED.relevance_score,
				novelty_score = EXCLUDED.novelty_score,
				urgency_score = EXCLUDED.urgency_score,
				confidence = EXCLUDED.confidence,
				rationale = EXCLUDED.rationale,
				signals = EXCLUDED.signals
			RETURNING research_item_id
		)
		UPDATE research_items
		SET status = 'triaged'
		WHERE id IN (SELECT research_item_id FROM upserted)
	`,
		params.ResearchItemID,
		params.ScoutKey,
		params.ScoutLabel,
		params.Recommendation,
		params.RelevanceScore,
		params.NoveltyScore,
		params.UrgencyScore,
		params.Confidence,
		params.Rationale,
		params.SignalsJSON,
	)
	if err != nil {
		return fmt.Errorf("upsert scout finding: %w", err)
	}

	s.publishLiveUpdate("scout_finding_updated", []string{live.TopicResearch, live.TopicDiscovery, live.TopicControlPlane})
	return nil
}

func (s *Store) ListScoutFindings(ctx context.Context, params ListScoutFindingsParams) ([]ScoutFinding, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 25
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			research_item_id::text,
			scout_key,
			scout_label,
			recommendation,
			relevance_score,
			novelty_score,
			urgency_score,
			confidence,
			rationale,
			created_at,
			updated_at
		FROM scout_findings
		WHERE (
			$1 = ''
			OR COALESCE(signals->>'source', '') = $1
		)
		  AND (
			$2 = ''
			OR COALESCE(signals->>'topic_shard', '') = $2
		)
		ORDER BY updated_at DESC
		LIMIT $3
	`, params.Source, params.TopicShard, params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list scout findings: %w", err)
	}
	defer rows.Close()

	out := make([]ScoutFinding, 0)
	for rows.Next() {
		var finding ScoutFinding
		if err := rows.Scan(
			&finding.ID,
			&finding.ResearchItemID,
			&finding.ScoutKey,
			&finding.ScoutLabel,
			&finding.Recommendation,
			&finding.RelevanceScore,
			&finding.NoveltyScore,
			&finding.UrgencyScore,
			&finding.Confidence,
			&finding.Rationale,
			&finding.CreatedAt,
			&finding.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan scout finding: %w", err)
		}
		out = append(out, finding)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate scout findings: %w", err)
	}

	return out, nil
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

func (s *Store) EnsureThreadForResearchItem(ctx context.Context, params EnsureThreadForResearchItemParams) (Thread, bool, error) {
	if s.db == nil {
		return Thread{}, false, fmt.Errorf("database not configured")
	}

	var thread Thread
	var created bool

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT
				rt.id::text,
				rt.slug,
				rt.title,
				rt.status
			FROM research_threads rt
			JOIN thread_items ti ON ti.thread_id = rt.id
			WHERE ti.research_item_id = $1::uuid
			  AND ti.relationship = 'seed'
			ORDER BY rt.created_at DESC
			LIMIT 1
		`, params.ResearchItemID).Scan(
			&thread.ID,
			&thread.Slug,
			&thread.Title,
			&thread.Status,
		)
		switch {
		case err == nil:
			if _, err := tx.Exec(ctx, `
				UPDATE research_items
				SET status = 'threaded'
				WHERE id = $1::uuid
				  AND status <> 'archived'
			`, params.ResearchItemID); err != nil {
				return fmt.Errorf("update research item status: %w", err)
			}
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("lookup existing thread: %w", err)
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO research_threads (
				slug,
				title,
				goal,
				status,
				priority,
				domain,
				owner_kind,
				owner_ref,
				metadata
			) VALUES (
				$1, $2, $3, 'active', $4, $5, $6, $7, $8
			)
			RETURNING id::text, slug, title, status
		`,
			params.Slug,
			params.Title,
			params.Goal,
			params.Priority,
			params.Domain,
			params.OwnerKind,
			params.OwnerRef,
			params.MetadataJSON,
		).Scan(
			&thread.ID,
			&thread.Slug,
			&thread.Title,
			&thread.Status,
		)
		if err != nil {
			return fmt.Errorf("insert research thread: %w", err)
		}

		created = true

		if _, err := tx.Exec(ctx, `
			INSERT INTO thread_items (
				thread_id,
				research_item_id,
				relationship
			) VALUES (
				$1::uuid, $2::uuid, 'seed'
			)
			ON CONFLICT DO NOTHING
		`, thread.ID, params.ResearchItemID); err != nil {
			return fmt.Errorf("insert thread item: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE research_items
			SET status = 'threaded'
			WHERE id = $1::uuid
			  AND status <> 'archived'
		`, params.ResearchItemID); err != nil {
			return fmt.Errorf("update research item status: %w", err)
		}

		return nil
	})
	if err != nil {
		return Thread{}, false, err
	}

	return thread, created, nil
}

func (s *Store) CreateProposal(ctx context.Context, params CreateProposalParams) (Proposal, bool, error) {
	if s.db == nil {
		return Proposal{}, false, fmt.Errorf("database not configured")
	}

	proposal := Proposal{}
	created := false

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var err error
		if !params.SkipActiveLookup {
			err := tx.QueryRow(ctx, `
				SELECT
					id::text,
					thread_id::text,
					COALESCE(source_research_item_id::text, ''),
					title,
					status,
					CASE WHEN current_manifest_id IS NULL THEN NULL ELSE current_manifest_id::text END,
					CASE WHEN parent_proposal_id IS NULL THEN NULL ELSE parent_proposal_id::text END,
					CASE WHEN supersedes_proposal_id IS NULL THEN NULL ELSE supersedes_proposal_id::text END,
					CASE WHEN backlog_item_id IS NULL THEN NULL ELSE backlog_item_id::text END,
					revision_number,
					revision_reason
				FROM proposals
				WHERE source_research_item_id = $1::uuid
				  AND status IN ('draft', 'under_review', 'revision_requested', 'council_required', 'human_gate_required', 'approved', 'scheduled')
				ORDER BY updated_at DESC
				LIMIT 1
			`, params.SourceResearchItemID).Scan(
				&proposal.ID,
				&proposal.ThreadID,
				&proposal.SourceResearchItemID,
				&proposal.Title,
				&proposal.Status,
				&proposal.CurrentManifestID,
				&proposal.ParentProposalID,
				&proposal.SupersedesProposalID,
				&proposal.BacklogItemID,
				&proposal.RevisionNumber,
				&proposal.RevisionReason,
			)
			switch {
			case err == nil:
				return nil
			case !errors.Is(err, pgx.ErrNoRows):
				return fmt.Errorf("lookup existing proposal: %w", err)
			}
		}

		revisionNumber := params.RevisionNumber
		if revisionNumber <= 0 {
			revisionNumber = 1
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO proposals (
				thread_id,
				source_research_item_id,
				parent_proposal_id,
				supersedes_proposal_id,
				backlog_item_id,
				revision_number,
				revision_reason,
				title,
				summary,
				hypothesis,
				execution_plan,
				baselines,
				evaluation_plan,
				compute_estimate,
				risk_assessment,
				status,
				created_by
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17
			)
			RETURNING
				id::text,
				thread_id::text,
				source_research_item_id::text,
				title,
				status,
				CASE WHEN current_manifest_id IS NULL THEN NULL ELSE current_manifest_id::text END,
				CASE WHEN parent_proposal_id IS NULL THEN NULL ELSE parent_proposal_id::text END,
				CASE WHEN supersedes_proposal_id IS NULL THEN NULL ELSE supersedes_proposal_id::text END,
				CASE WHEN backlog_item_id IS NULL THEN NULL ELSE backlog_item_id::text END,
				revision_number,
				revision_reason
		`,
			params.ThreadID,
			params.SourceResearchItemID,
			nullableStringPtr(params.ParentProposalID),
			nullableStringPtr(params.SupersedesProposalID),
			nullableStringPtr(params.BacklogItemID),
			revisionNumber,
			params.RevisionReason,
			params.Title,
			params.Summary,
			params.Hypothesis,
			params.ExecutionPlanJSON,
			params.BaselinesJSON,
			params.EvaluationPlanJSON,
			params.ComputeEstimateJSON,
			params.RiskAssessmentJSON,
			params.Status,
			params.CreatedBy,
		).Scan(
			&proposal.ID,
			&proposal.ThreadID,
			&proposal.SourceResearchItemID,
			&proposal.Title,
			&proposal.Status,
			&proposal.CurrentManifestID,
			&proposal.ParentProposalID,
			&proposal.SupersedesProposalID,
			&proposal.BacklogItemID,
			&proposal.RevisionNumber,
			&proposal.RevisionReason,
		)
		if err != nil {
			return fmt.Errorf("insert proposal: %w", err)
		}

		created = true
		return nil
	})
	if err != nil {
		return Proposal{}, false, err
	}

	return proposal, created, nil
}

func (s *Store) ListProposalReviewCandidates(ctx context.Context, limit int) ([]ProposalReviewCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			p.id::text,
			p.thread_id::text,
			COALESCE(p.source_research_item_id::text, ''),
			p.title,
			p.summary,
			p.hypothesis,
			p.status,
			p.compute_estimate,
			p.risk_assessment,
			COALESCE(ri.title, '') AS source_title,
			COALESCE(ri.canonical_url, '') AS canonical_url,
			COALESCE(ri.domain, '') AS domain,
			COALESCE(sf.scout_key, '') AS scout_key,
			COALESCE(ts.final_score, 0) AS taste_score,
			COALESCE(ts.confidence, 0) AS taste_confidence,
			COALESCE(pdf.storage_uri, '') AS pdf_storage_uri,
			(pdf.storage_uri IS NOT NULL) AS has_pdf_artifact,
			(ft.extracted_text IS NOT NULL) AS has_full_text,
			LEFT(COALESCE(ft.extracted_text, ''), 12000) AS full_text_snippet
		FROM proposals p
		LEFT JOIN research_items ri ON ri.id = p.source_research_item_id
		LEFT JOIN LATERAL (
			SELECT storage_uri
			FROM artifacts a
			WHERE a.owner_kind = 'research_item'
			  AND a.owner_id = p.source_research_item_id
			  AND a.artifact_kind = 'source_pdf'
			ORDER BY a.created_at DESC
			LIMIT 1
		) pdf ON TRUE
		LEFT JOIN LATERAL (
			SELECT extracted_text
			FROM source_documents sd
			WHERE sd.research_item_id = p.source_research_item_id
			  AND sd.content_type = 'full_text'
			ORDER BY sd.created_at DESC
			LIMIT 1
		) ft ON TRUE
		LEFT JOIN LATERAL (
			SELECT scout_key
			FROM scout_findings sf
			WHERE sf.research_item_id = p.source_research_item_id
			ORDER BY sf.updated_at DESC
			LIMIT 1
		) sf ON TRUE
		LEFT JOIN LATERAL (
			SELECT final_score, confidence
			FROM taste_scores ts
			WHERE ts.target_kind = 'research_item'
			  AND ts.target_id = p.source_research_item_id
			ORDER BY ts.scored_at DESC
			LIMIT 1
		) ts ON TRUE
		WHERE p.status = 'draft'
		  AND NOT EXISTS (
			SELECT 1
			FROM proposal_reviews pr
			WHERE pr.proposal_id = p.id
		  )
		ORDER BY
			COALESCE(ts.final_score, 0) DESC,
			p.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list proposal review candidates: %w", err)
	}
	defer rows.Close()

	out := make([]ProposalReviewCandidate, 0)
	for rows.Next() {
		var candidate ProposalReviewCandidate
		if err := rows.Scan(
			&candidate.ProposalID,
			&candidate.ThreadID,
			&candidate.SourceResearchItemID,
			&candidate.ProposalTitle,
			&candidate.ProposalSummary,
			&candidate.Hypothesis,
			&candidate.Status,
			&candidate.ComputeEstimateJSON,
			&candidate.RiskAssessmentJSON,
			&candidate.SourceTitle,
			&candidate.CanonicalURL,
			&candidate.Domain,
			&candidate.ScoutKey,
			&candidate.TasteScore,
			&candidate.TasteConfidence,
			&candidate.PDFStorageURI,
			&candidate.HasPDFArtifact,
			&candidate.HasFullText,
			&candidate.FullTextSnippet,
		); err != nil {
			return nil, fmt.Errorf("scan proposal review candidate: %w", err)
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate proposal review candidates: %w", err)
	}

	return out, nil
}

func (s *Store) UpsertProposalReview(ctx context.Context, params UpsertProposalReviewParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		WITH upserted AS (
			INSERT INTO proposal_reviews (
				proposal_id,
				reviewer_role,
				model_provider,
				model_name,
				primary_axis,
				scores,
				recommendation,
				reasoning,
				disagreement_flags,
				llm_run_id
			) VALUES (
				$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10::uuid
			)
			ON CONFLICT (proposal_id, reviewer_role, model_provider, model_name)
			DO UPDATE SET
				primary_axis = EXCLUDED.primary_axis,
				scores = EXCLUDED.scores,
				recommendation = EXCLUDED.recommendation,
				reasoning = EXCLUDED.reasoning,
				disagreement_flags = EXCLUDED.disagreement_flags,
				llm_run_id = EXCLUDED.llm_run_id
			RETURNING proposal_id
		)
		UPDATE proposals
		SET status = 'under_review',
			updated_at = NOW()
		WHERE id IN (SELECT proposal_id FROM upserted)
		  AND status = 'draft'
	`, params.ProposalID, params.ReviewerRole, params.ModelProvider, params.ModelName, params.PrimaryAxis, params.ScoresJSON, params.Recommendation, params.ReasoningJSON, params.DisagreementFlagsJSON, nullableStringPtr(params.LLMRunID))
	if err != nil {
		return fmt.Errorf("upsert proposal review: %w", err)
	}

	s.publishLiveUpdate("proposal_review_updated", []string{live.TopicProposals, live.TopicCouncil, live.TopicControlPlane}, live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(params.ProposalID)})
	return nil
}

func (s *Store) UpdateProposalStatus(ctx context.Context, proposalID, status string, approvedBy *string) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	_, err := s.db.Exec(ctx, `
		UPDATE proposals
		SET status = $2,
			approved_by = CASE
				WHEN $2 = 'approved' THEN COALESCE($3, approved_by, 'human')
				ELSE approved_by
			END,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, proposalID, status, approvedBy)
	if err != nil {
		return fmt.Errorf("update proposal status: %w", err)
	}

	s.publishLiveUpdate("proposal_status_changed", []string{live.TopicProposals, live.TopicCouncil, live.TopicControlPlane}, live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(proposalID)})
	return nil
}

func (s *Store) ListProposalReviews(ctx context.Context, params ListProposalReviewsParams) ([]ProposalReview, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}
	if params.Limit <= 0 {
		params.Limit = 20
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			proposal_id::text,
			reviewer_role,
			model_provider,
			model_name,
			primary_axis,
			recommendation,
			created_at
		FROM proposal_reviews
		WHERE ($1 = '' OR proposal_id = $1::uuid)
		ORDER BY created_at DESC
		LIMIT $2
	`, strings.TrimSpace(params.ProposalID), params.Limit)
	if err != nil {
		return nil, fmt.Errorf("list proposal reviews: %w", err)
	}
	defer rows.Close()

	out := make([]ProposalReview, 0)
	for rows.Next() {
		var review ProposalReview
		if err := rows.Scan(
			&review.ID,
			&review.ProposalID,
			&review.ReviewerRole,
			&review.ModelProvider,
			&review.ModelName,
			&review.PrimaryAxis,
			&review.Recommendation,
			&review.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan proposal review: %w", err)
		}
		out = append(out, review)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate proposal reviews: %w", err)
	}

	return out, nil
}

func (s *Store) ListEngineerDispatchCandidates(ctx context.Context, limit int) ([]EngineerDispatchCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			p.id::text,
			p.thread_id::text,
			p.title,
			p.summary,
			p.hypothesis,
			p.execution_plan,
			p.evaluation_plan,
			p.compute_estimate,
			p.risk_assessment,
			COALESCE(p.approved_by, '') AS approved_by,
			CASE WHEN p.backlog_item_id IS NULL THEN NULL ELSE p.backlog_item_id::text END,
			COALESCE(tbi.title, ''),
			COALESCE(tbi.objective, ''),
			COALESCE(tbi.kind, 'primary'),
			CASE WHEN tbi.source_experiment_id IS NULL THEN NULL ELSE tbi.source_experiment_id::text END
		FROM proposals p
		JOIN research_threads t ON t.id = p.thread_id
		LEFT JOIN effective_thread_allocations ta ON ta.thread_id = p.thread_id
		LEFT JOIN thread_backlog_items tbi ON tbi.id = p.backlog_item_id
		LEFT JOIN LATERAL (
			SELECT COUNT(*) AS active_runs
			FROM experiments e
			LEFT JOIN LATERAL (
				SELECT status
				FROM experiment_runs er
				WHERE er.experiment_id = e.id
				ORDER BY er.created_at DESC, er.updated_at DESC
				LIMIT 1
			) latest_run ON TRUE
			WHERE e.thread_id = p.thread_id
			  AND COALESCE(latest_run.status, e.status) IN ('queued', 'starting', 'running')
		) active ON TRUE
		WHERE p.status IN ('approved', 'scheduled')
		  AND COALESCE(ta.dispatch_policy, 'eligible') = 'eligible'
		  AND COALESCE(active.active_runs, 0) < COALESCE(ta.max_parallel_experiments, 1)
		ORDER BY COALESCE(ta.queue_priority, t.priority) DESC, p.updated_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list engineer dispatch candidates: %w", err)
	}
	defer rows.Close()

	out := make([]EngineerDispatchCandidate, 0)
	for rows.Next() {
		var candidate EngineerDispatchCandidate
		if err := rows.Scan(
			&candidate.ProposalID,
			&candidate.ThreadID,
			&candidate.ProposalTitle,
			&candidate.ProposalSummary,
			&candidate.Hypothesis,
			&candidate.ExecutionPlanJSON,
			&candidate.EvaluationPlanJSON,
			&candidate.ComputeEstimateJSON,
			&candidate.RiskAssessmentJSON,
			&candidate.ApprovedBy,
			&candidate.BacklogItemID,
			&candidate.BacklogTitle,
			&candidate.BacklogObjective,
			&candidate.BacklogKind,
			&candidate.SourceExperimentID,
		); err != nil {
			return nil, fmt.Errorf("scan engineer dispatch candidate: %w", err)
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate engineer dispatch candidates: %w", err)
	}

	return out, nil
}

func (s *Store) EnsureExperiment(ctx context.Context, params EnsureExperimentParams) (Experiment, bool, error) {
	if s.db == nil {
		return Experiment{}, false, fmt.Errorf("database not configured")
	}

	var experiment Experiment
	created := false

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		queryArgs := []any{params.ProposalID}
		query := `
			SELECT
				id::text,
				proposal_id::text,
				thread_id::text,
				CASE WHEN backlog_item_id IS NULL THEN NULL ELSE backlog_item_id::text END,
				CASE WHEN parent_experiment_id IS NULL THEN NULL ELSE parent_experiment_id::text END,
				experiment_kind,
				name,
				objective,
				template_name,
				status,
				budget_cents,
				spec
			FROM experiments
			WHERE proposal_id = $1::uuid
		`
		if params.BacklogItemID != nil && *params.BacklogItemID != "" {
			query += `
			  AND backlog_item_id IS NOT DISTINCT FROM $2::uuid
			`
			queryArgs = append(queryArgs, *params.BacklogItemID)
		}
		query += `
			ORDER BY updated_at DESC
			LIMIT 1
		`
		err := tx.QueryRow(ctx, query, queryArgs...).Scan(
			&experiment.ID,
			&experiment.ProposalID,
			&experiment.ThreadID,
			&experiment.BacklogItemID,
			&experiment.ParentExperimentID,
			&experiment.ExperimentKind,
			&experiment.Name,
			&experiment.Objective,
			&experiment.TemplateName,
			&experiment.Status,
			&experiment.BudgetCents,
			&experiment.SpecJSON,
		)
		switch {
		case err == nil:
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("lookup existing experiment: %w", err)
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO experiments (
				proposal_id,
				thread_id,
				backlog_item_id,
				parent_experiment_id,
				experiment_kind,
				name,
				objective,
				template_name,
				spec,
				status,
				budget_cents
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9, $10, $11
			)
			RETURNING
				id::text,
				proposal_id::text,
				thread_id::text,
				CASE WHEN backlog_item_id IS NULL THEN NULL ELSE backlog_item_id::text END,
				CASE WHEN parent_experiment_id IS NULL THEN NULL ELSE parent_experiment_id::text END,
				experiment_kind,
				name,
				objective,
				template_name,
				status,
				budget_cents,
				spec
		`,
			params.ProposalID,
			params.ThreadID,
			nullableStringPtr(params.BacklogItemID),
			nullableStringPtr(params.ParentExperimentID),
			defaultExperimentKind(params.ExperimentKind),
			params.Name,
			params.Objective,
			params.TemplateName,
			params.SpecJSON,
			params.Status,
			params.BudgetCents,
		).Scan(
			&experiment.ID,
			&experiment.ProposalID,
			&experiment.ThreadID,
			&experiment.BacklogItemID,
			&experiment.ParentExperimentID,
			&experiment.ExperimentKind,
			&experiment.Name,
			&experiment.Objective,
			&experiment.TemplateName,
			&experiment.Status,
			&experiment.BudgetCents,
			&experiment.SpecJSON,
		)
		if err != nil {
			return fmt.Errorf("insert experiment: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE proposals
			SET status = 'scheduled',
				updated_at = NOW()
			WHERE id = $1::uuid
			  AND status = 'approved'
		`, params.ProposalID); err != nil {
			return fmt.Errorf("update proposal status: %w", err)
		}

		created = true
		return nil
	})
	if err != nil {
		return Experiment{}, false, err
	}

	if created {
		s.publishLiveUpdate(
			"experiment_created",
			[]string{live.TopicExperiments, live.TopicProposals, live.TopicThreads, live.TopicControlPlane},
			live.Ref{Kind: live.RefExperiment, ID: strings.TrimSpace(experiment.ID)},
			live.Ref{Kind: live.RefProposal, ID: strings.TrimSpace(experiment.ProposalID)},
			live.Ref{Kind: live.RefThread, ID: strings.TrimSpace(experiment.ThreadID)},
		)
	}
	return experiment, created, nil
}

func (s *Store) CreateExperimentRun(ctx context.Context, params CreateExperimentRunParams) (ExperimentRun, error) {
	if s.db == nil {
		return ExperimentRun{}, fmt.Errorf("database not configured")
	}

	var run ExperimentRun
	err := s.db.QueryRow(ctx, `
		INSERT INTO experiment_runs (
			experiment_id,
			parent_run_id,
			provider_name,
			provider_run_id,
			status,
			code_ref,
			dataset_refs,
			environment_ref,
			seed,
			config,
			workspace_uri,
			failure_summary,
			failure_class,
			failure_stage,
			retryable,
			recommended_operator_action,
			provider_metadata
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17
		)
		RETURNING
			id::text,
			experiment_id::text,
			CASE WHEN parent_run_id IS NULL THEN NULL ELSE parent_run_id::text END,
			provider_name,
			COALESCE(provider_run_id, ''),
			status,
			workspace_uri,
			failure_summary,
			failure_class,
			failure_stage,
			retryable,
			recommended_operator_action
	`,
		params.ExperimentID,
		nullableStringPtr(params.ParentRunID),
		params.ProviderName,
		nullableString(params.ProviderRunID),
		params.RunStatus,
		params.CodeRef,
		params.DatasetRefsJSON,
		params.EnvironmentRef,
		params.Seed,
		params.RunConfigJSON,
		params.WorkspaceURI,
		params.FailureSummary,
		params.FailureClass,
		params.FailureStage,
		params.Retryable,
		params.RecommendedOperatorAction,
		coalesceJSON(params.ProviderMetadataJSON, json.RawMessage(`{}`)),
	).Scan(
		&run.ID,
		&run.ExperimentID,
		&run.ParentRunID,
		&run.ProviderName,
		&run.ProviderRunID,
		&run.Status,
		&run.WorkspaceURI,
		&run.FailureSummary,
		&run.FailureClass,
		&run.FailureStage,
		&run.Retryable,
		&run.RecommendedOperatorAction,
	)
	if err != nil {
		return ExperimentRun{}, fmt.Errorf("create experiment run: %w", err)
	}

	s.publishLiveUpdate("experiment_run_created", []string{live.TopicExperiments, live.TopicControlPlane}, live.Ref{Kind: live.RefExperiment, ID: strings.TrimSpace(run.ExperimentID)})
	return run, nil
}

func (s *Store) UpdateExperimentRunLaunch(ctx context.Context, params UpdateExperimentRunLaunchParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE experiment_runs
			SET provider_run_id = $3,
				status = $4,
				code_ref = $5,
				dataset_refs = $6,
				environment_ref = $7,
				seed = $8,
				config = $9,
				workspace_uri = $10,
				failure_class = $11,
				failure_stage = $12,
				retryable = $13,
				recommended_operator_action = $14,
				provider_metadata = $15,
				updated_at = NOW()
			WHERE id = $1::uuid
			  AND experiment_id = $2::uuid
		`,
			params.RunID,
			params.ExperimentID,
			nullableString(params.ProviderRunID),
			params.Status,
			params.CodeRef,
			params.DatasetRefsJSON,
			params.EnvironmentRef,
			params.Seed,
			params.RunConfigJSON,
			params.WorkspaceURI,
			params.FailureClass,
			params.FailureStage,
			params.Retryable,
			params.RecommendedOperatorAction,
			coalesceJSON(params.ProviderMetadataJSON, json.RawMessage(`{}`)),
		); err != nil {
			return fmt.Errorf("update experiment run launch: %w", err)
		}

		if err := syncExperimentStatusToLatestRun(ctx, tx, params.ExperimentID); err != nil {
			return fmt.Errorf("update experiment launch status: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	s.publishLiveUpdate("experiment_run_launched", []string{live.TopicExperiments, live.TopicControlPlane}, live.Ref{Kind: live.RefExperiment, ID: strings.TrimSpace(params.ExperimentID)})
	return nil
}

func (s *Store) ListEngineerSyncCandidates(ctx context.Context, limit int) ([]EngineerSyncCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			e.id::text,
			e.name,
			e.proposal_id::text,
			e.thread_id::text,
			er.id::text,
			er.provider_name,
			COALESCE(er.provider_run_id, ''),
			er.status,
			er.workspace_uri,
			er.provider_metadata
		FROM experiment_runs er
		JOIN experiments e ON e.id = er.experiment_id
		WHERE er.status IN ('queued', 'starting', 'running')
		  AND er.provider_run_id IS NOT NULL
		  AND er.provider_run_id <> ''
		ORDER BY er.updated_at ASC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list engineer sync candidates: %w", err)
	}
	defer rows.Close()

	out := make([]EngineerSyncCandidate, 0)
	for rows.Next() {
		var candidate EngineerSyncCandidate
		if err := rows.Scan(
			&candidate.ExperimentID,
			&candidate.ExperimentName,
			&candidate.ProposalID,
			&candidate.ThreadID,
			&candidate.RunID,
			&candidate.ProviderName,
			&candidate.ProviderRunID,
			&candidate.Status,
			&candidate.WorkspaceURI,
			&candidate.ProviderMetadataJSON,
		); err != nil {
			return nil, fmt.Errorf("scan engineer sync candidate: %w", err)
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate engineer sync candidates: %w", err)
	}

	return out, nil
}

func (s *Store) ApplyExperimentRunSync(ctx context.Context, params ApplyExperimentRunSyncParams) error {
	if s.db == nil {
		return fmt.Errorf("database not configured")
	}

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE experiment_runs
			SET status = $2,
				metrics = $3,
				cost_cents = $4,
				started_at = COALESCE($5, started_at),
				finished_at = $6,
				failure_summary = $7,
				failure_class = $8,
				failure_stage = $9,
				retryable = $10,
				recommended_operator_action = $11,
				provider_metadata = $12,
				updated_at = NOW()
			WHERE id = $1::uuid
			  AND experiment_id = $13::uuid
		`,
			params.RunID,
			params.Status,
			coalesceJSON(params.MetricsJSON, json.RawMessage(`{}`)),
			params.CostCents,
			params.StartedAt,
			params.FinishedAt,
			params.FailureSummary,
			params.FailureClass,
			params.FailureStage,
			params.Retryable,
			params.RecommendedOperatorAction,
			coalesceJSON(params.ProviderMetadataJSON, json.RawMessage(`{}`)),
			params.ExperimentID,
		); err != nil {
			return fmt.Errorf("update experiment run: %w", err)
		}

		if err := syncExperimentStatusToLatestRun(ctx, tx, params.ExperimentID); err != nil {
			return fmt.Errorf("update experiment status: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	s.publishLiveUpdate("experiment_run_synced", []string{live.TopicExperiments, live.TopicControlPlane}, live.Ref{Kind: live.RefExperiment, ID: strings.TrimSpace(params.ExperimentID)})
	return nil
}

func (s *Store) GetExperimentDetail(ctx context.Context, experimentID string) (ExperimentDetail, error) {
	if s.db == nil {
		return ExperimentDetail{}, fmt.Errorf("database not configured")
	}

	var detail ExperimentDetail
	var latestRunStatus *string
	err := s.db.QueryRow(ctx, `
		SELECT
			e.id::text,
			e.proposal_id::text,
			e.thread_id::text,
			CASE WHEN e.backlog_item_id IS NULL THEN NULL ELSE e.backlog_item_id::text END,
			CASE WHEN e.parent_experiment_id IS NULL THEN NULL ELSE e.parent_experiment_id::text END,
			e.experiment_kind,
			e.name,
			e.objective,
			e.template_name,
			e.status,
			e.budget_cents,
			e.spec,
			latest_run.status
		FROM experiments e
		LEFT JOIN LATERAL (
			SELECT status
			FROM experiment_runs er
			WHERE er.experiment_id = e.id
			ORDER BY er.created_at DESC, er.updated_at DESC
			LIMIT 1
		) latest_run ON TRUE
		WHERE e.id = $1::uuid
	`, experimentID).Scan(
		&detail.Experiment.ID,
		&detail.Experiment.ProposalID,
		&detail.Experiment.ThreadID,
		&detail.Experiment.BacklogItemID,
		&detail.Experiment.ParentExperimentID,
		&detail.Experiment.ExperimentKind,
		&detail.Experiment.Name,
		&detail.Experiment.Objective,
		&detail.Experiment.TemplateName,
		&detail.Experiment.Status,
		&detail.Experiment.BudgetCents,
		&detail.Experiment.SpecJSON,
		&latestRunStatus,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ExperimentDetail{}, ErrExperimentNotFound
		}
		return ExperimentDetail{}, fmt.Errorf("get experiment detail: %w", err)
	}
	detail.Experiment.Status = effectiveExperimentStatus(detail.Experiment.Status, latestRunStatus)

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			CASE WHEN parent_run_id IS NULL THEN NULL ELSE parent_run_id::text END,
			provider_name,
			COALESCE(provider_run_id, ''),
			status,
			code_ref,
			environment_ref,
			workspace_uri,
			failure_summary,
			failure_class,
			failure_stage,
			retryable,
			recommended_operator_action,
			cost_cents,
			seed,
			metrics,
			provider_metadata,
			started_at,
			finished_at,
			created_at,
			updated_at
		FROM experiment_runs
		WHERE experiment_id = $1::uuid
		ORDER BY created_at DESC
	`, experimentID)
	if err != nil {
		return ExperimentDetail{}, fmt.Errorf("query experiment runs: %w", err)
	}
	defer rows.Close()

	detail.Runs = make([]ExperimentRunDetail, 0)
	for rows.Next() {
		var run ExperimentRunDetail
		if err := rows.Scan(
			&run.ID,
			&run.ParentRunID,
			&run.ProviderName,
			&run.ProviderRunID,
			&run.Status,
			&run.CodeRef,
			&run.EnvironmentRef,
			&run.WorkspaceURI,
			&run.FailureSummary,
			&run.FailureClass,
			&run.FailureStage,
			&run.Retryable,
			&run.RecommendedOperatorAction,
			&run.CostCents,
			&run.Seed,
			&run.MetricsJSON,
			&run.ProviderMetadata,
			&run.StartedAt,
			&run.FinishedAt,
			&run.CreatedAt,
			&run.UpdatedAt,
		); err != nil {
			return ExperimentDetail{}, fmt.Errorf("scan experiment run detail: %w", err)
		}
		detail.Runs = append(detail.Runs, run)
	}

	if err := rows.Err(); err != nil {
		return ExperimentDetail{}, fmt.Errorf("iterate experiment runs: %w", err)
	}

	return detail, nil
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

func (s *Store) ListChroniclerCandidates(ctx context.Context, limit int) ([]ChroniclerCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			e.id::text,
			e.thread_id::text,
			e.proposal_id::text,
			e.name,
			COALESCE(p.title, '') AS proposal_title,
			COALESCE(p.summary, '') AS proposal_summary,
			COALESCE(p.hypothesis, '') AS hypothesis,
			er.id::text,
			er.provider_name,
			COALESCE(er.provider_run_id, ''),
			er.metrics,
			er.cost_cents
		FROM experiments e
		JOIN LATERAL (
			SELECT id, provider_name, provider_run_id, metrics, cost_cents
			FROM experiment_runs er
			WHERE er.experiment_id = e.id
			  AND er.status = 'succeeded'
			ORDER BY er.updated_at DESC
			LIMIT 1
		) er ON TRUE
		LEFT JOIN proposals p ON p.id = e.proposal_id
		WHERE e.status = 'succeeded'
		  AND NOT EXISTS (
			SELECT 1
			FROM reports r
			WHERE r.experiment_id = e.id
			  AND r.status IN ('draft', 'published')
		  )
		ORDER BY e.updated_at ASC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list chronicler candidates: %w", err)
	}
	defer rows.Close()

	out := make([]ChroniclerCandidate, 0)
	for rows.Next() {
		var candidate ChroniclerCandidate
		if err := rows.Scan(
			&candidate.ExperimentID,
			&candidate.ThreadID,
			&candidate.ProposalID,
			&candidate.ExperimentName,
			&candidate.ProposalTitle,
			&candidate.ProposalSummary,
			&candidate.Hypothesis,
			&candidate.RunID,
			&candidate.ProviderName,
			&candidate.ProviderRunID,
			&candidate.MetricsJSON,
			&candidate.CostCents,
		); err != nil {
			return nil, fmt.Errorf("scan chronicler candidate: %w", err)
		}
		out = append(out, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate chronicler candidates: %w", err)
	}

	return out, nil
}

func (s *Store) CreateReport(ctx context.Context, params CreateReportParams) (Report, bool, error) {
	if s.db == nil {
		return Report{}, false, fmt.Errorf("database not configured")
	}

	var report Report
	created := false

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if params.ExperimentID != nil && *params.ExperimentID != "" {
			err := tx.QueryRow(ctx, `
				SELECT
					id::text,
					thread_id::text,
					CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
					CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
					title,
					summary,
					recommended_next_steps,
					status,
					storage_uri,
					created_at,
					updated_at
				FROM reports
				WHERE experiment_id = $1::uuid
				  AND status IN ('draft', 'published')
				ORDER BY updated_at DESC
				LIMIT 1
			`, *params.ExperimentID).Scan(
				&report.ID,
				&report.ThreadID,
				&report.ProposalID,
				&report.ExperimentID,
				&report.Title,
				&report.Summary,
				&report.RecommendedNextStepsJSON,
				&report.Status,
				&report.StorageURI,
				&report.CreatedAt,
				&report.UpdatedAt,
			)
			switch {
			case err == nil:
				return nil
			case !errors.Is(err, pgx.ErrNoRows):
				return fmt.Errorf("lookup existing report: %w", err)
			}
		}

		err := tx.QueryRow(ctx, `
			INSERT INTO reports (
				thread_id,
				proposal_id,
				experiment_id,
				title,
				summary,
				conclusions,
				open_questions,
				recommended_next_steps,
				storage_uri,
				status
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10
			)
			RETURNING
				id::text,
				thread_id::text,
				CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
				CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
				title,
				summary,
				recommended_next_steps,
				status,
				storage_uri,
				created_at,
				updated_at
		`,
			params.ThreadID,
			nullableStringPtr(params.ProposalID),
			nullableStringPtr(params.ExperimentID),
			params.Title,
			params.Summary,
			params.ConclusionsJSON,
			params.OpenQuestionsJSON,
			coalesceJSON(params.RecommendedNextStepsJSON, json.RawMessage(`[]`)),
			params.StorageURI,
			params.Status,
		).Scan(
			&report.ID,
			&report.ThreadID,
			&report.ProposalID,
			&report.ExperimentID,
			&report.Title,
			&report.Summary,
			&report.RecommendedNextStepsJSON,
			&report.Status,
			&report.StorageURI,
			&report.CreatedAt,
			&report.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert report: %w", err)
		}

		created = true
		return nil
	})
	if err != nil {
		return Report{}, false, err
	}

	return report, created, nil
}

func (s *Store) ListReports(ctx context.Context, params ListReportsParams) ([]Report, error) {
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
	args := make([]any, 0, 5)
	if value := strings.TrimSpace(params.Status); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("status = $%d", len(args)))
	}
	if value := strings.TrimSpace(params.ThreadID); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("thread_id = $%d::uuid", len(args)))
	}
	if value := strings.TrimSpace(params.ProposalID); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("proposal_id = $%d::uuid", len(args)))
	}
	if value := strings.TrimSpace(params.ExperimentID); value != "" {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf("experiment_id = $%d::uuid", len(args)))
	}

	args = append(args, limit)
	rows, err := s.db.Query(ctx, fmt.Sprintf(`
		SELECT
			id::text,
			thread_id::text,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
			title,
			summary,
			recommended_next_steps,
			status,
			storage_uri,
			created_at,
			updated_at
		FROM reports
		WHERE %s
		ORDER BY updated_at DESC
		LIMIT $%d
	`, strings.Join(clauses, " AND "), len(args)), args...)
	if err != nil {
		return nil, fmt.Errorf("list reports: %w", err)
	}
	defer rows.Close()

	out := make([]Report, 0)
	for rows.Next() {
		var report Report
		if err := rows.Scan(
			&report.ID,
			&report.ThreadID,
			&report.ProposalID,
			&report.ExperimentID,
			&report.Title,
			&report.Summary,
			&report.RecommendedNextStepsJSON,
			&report.Status,
			&report.StorageURI,
			&report.CreatedAt,
			&report.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan report: %w", err)
		}
		out = append(out, report)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate reports: %w", err)
	}

	return out, nil
}

func (s *Store) ListPublishedReports(ctx context.Context, limit int) ([]Report, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			id::text,
			thread_id::text,
			CASE WHEN proposal_id IS NULL THEN NULL ELSE proposal_id::text END,
			CASE WHEN experiment_id IS NULL THEN NULL ELSE experiment_id::text END,
			title,
			summary,
			recommended_next_steps,
			status,
			storage_uri,
			created_at,
			updated_at
		FROM reports
		WHERE status = 'published'
		ORDER BY updated_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list published reports: %w", err)
	}
	defer rows.Close()

	out := make([]Report, 0)
	for rows.Next() {
		var report Report
		if err := rows.Scan(
			&report.ID,
			&report.ThreadID,
			&report.ProposalID,
			&report.ExperimentID,
			&report.Title,
			&report.Summary,
			&report.RecommendedNextStepsJSON,
			&report.Status,
			&report.StorageURI,
			&report.CreatedAt,
			&report.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan published report: %w", err)
		}
		out = append(out, report)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate published reports: %w", err)
	}

	return out, nil
}

func (s *Store) ListMemoryEmbedCandidates(ctx context.Context, limit int) ([]MemoryEmbedCandidate, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
	}

	rows, err := s.db.Query(ctx, `
		SELECT
			sd.id::text,
			sd.research_item_id::text,
			ri.title,
			sd.content_type,
			sd.extracted_text
		FROM source_documents sd
		JOIN research_items ri ON ri.id = sd.research_item_id
		WHERE sd.content_type IN ('abstract', 'full_text')
		  AND sd.extracted_text <> ''
		  AND NOT EXISTS (
			SELECT 1
			FROM memory_chunks mc
			WHERE mc.source_document_id = sd.id
		  )
		ORDER BY sd.created_at ASC
		LIMIT $1
	`, limit)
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
					metadata
				) VALUES (
					$1::uuid, $2::uuid, $3, $4, $5::vector, $6
				)
			`,
				sourceDocumentID,
				researchItemID,
				chunk.ChunkIndex,
				chunk.Content,
				chunk.VectorLiteral,
				chunk.MetadataJSON,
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

func (s *Store) SearchMemoryChunks(ctx context.Context, vectorLiteral string, limit int) ([]MemorySearchHit, error) {
	if s.db == nil {
		return nil, fmt.Errorf("database not configured")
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
		ORDER BY mc.embedding <=> $1::vector
		LIMIT $2
	`, vectorLiteral, limit)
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
			WHERE to_tsvector('simple', regexp_replace(lower(title || ' ' || summary), '[^a-z0-9]+', ' ', 'g'))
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

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullableStringPtr(value *string) any {
	if value == nil || *value == "" {
		return nil
	}
	return *value
}

func syncExperimentStatusToLatestRun(ctx context.Context, tx pgx.Tx, experimentID string) error {
	var latestRunStatus *string
	if err := tx.QueryRow(ctx, `
		SELECT status
		FROM experiment_runs
		WHERE experiment_id = $1::uuid
		ORDER BY created_at DESC, updated_at DESC
		LIMIT 1
	`, experimentID).Scan(&latestRunStatus); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("lookup latest experiment run status: %w", err)
	}

	nextStatus := effectiveExperimentStatus("queued", latestRunStatus)
	if _, err := tx.Exec(ctx, `
		UPDATE experiments
		SET status = $2,
			updated_at = NOW()
		WHERE id = $1::uuid
	`, experimentID, nextStatus); err != nil {
		return fmt.Errorf("update experiment status: %w", err)
	}

	return nil
}

func effectiveExperimentStatus(fallback string, latestRunStatus *string) string {
	if latestRunStatus == nil {
		return fallback
	}
	return translateExperimentStatus(*latestRunStatus)
}

func defaultExperimentKind(value string) string {
	switch strings.TrimSpace(value) {
	case "ablation", "follow_up", "rerun":
		return strings.TrimSpace(value)
	default:
		return "primary"
	}
}

func coalesceJSON(value json.RawMessage, fallback json.RawMessage) json.RawMessage {
	if len(value) == 0 {
		return fallback
	}
	return value
}

func translateExperimentStatus(status string) string {
	switch status {
	case "starting", "running":
		return "running"
	case "queued":
		return "queued"
	case "succeeded":
		return "succeeded"
	case "failed", "timed_out":
		return "failed"
	case "cancelled":
		return "cancelled"
	default:
		return "queued"
	}
}

func (s *Store) upsertResearchItem(ctx context.Context, tx pgx.Tx, params UpsertResearchItemParams) (string, error) {
	var id string
	if params.CanonicalKey == "" {
		params.CanonicalKey = fmt.Sprintf("source:%s:%s", params.Source, params.ExternalID)
	}

	err := tx.QueryRow(ctx, `
		SELECT id::text
		FROM research_items
		WHERE source = $1
		  AND external_id = $2
		LIMIT 1
	`, params.Source, params.ExternalID).Scan(&id)
	if err == nil {
		_, err = tx.Exec(ctx, `
			UPDATE research_items
			SET
				kind = $2,
				canonical_key = $3,
				title = $4,
				summary = $5,
				canonical_url = $6,
				published_at = $7,
				domain = $8,
				subdomain = $9,
				authors = $10,
				tags = $11,
				metadata = research_items.metadata || $12
			WHERE id = $1::uuid
		`,
			id,
			params.Kind,
			params.CanonicalKey,
			params.Title,
			params.Summary,
			params.CanonicalURL,
			params.PublishedAt,
			params.Domain,
			params.Subdomain,
			params.AuthorsJSON,
			params.TagsJSON,
			params.MetadataJSON,
		)
		if err != nil {
			return "", fmt.Errorf("update research item by source/external id: %w", err)
		}
		return id, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("lookup research item by source/external id: %w", err)
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO research_items (
			kind,
			source,
			external_id,
			canonical_key,
			title,
			summary,
			canonical_url,
			published_at,
			status,
			domain,
			subdomain,
			authors,
			tags,
			metadata
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
		)
		ON CONFLICT (kind, canonical_key)
		WHERE canonical_key <> ''
		DO UPDATE SET
			title = EXCLUDED.title,
			summary = EXCLUDED.summary,
			canonical_url = EXCLUDED.canonical_url,
			published_at = EXCLUDED.published_at,
			status = research_items.status,
			domain = EXCLUDED.domain,
			subdomain = EXCLUDED.subdomain,
			authors = EXCLUDED.authors,
			tags = EXCLUDED.tags,
			metadata = research_items.metadata || EXCLUDED.metadata
		RETURNING id::text
	`,
		params.Kind,
		params.Source,
		params.ExternalID,
		params.CanonicalKey,
		params.Title,
		params.Summary,
		params.CanonicalURL,
		params.PublishedAt,
		params.Status,
		params.Domain,
		params.Subdomain,
		params.AuthorsJSON,
		params.TagsJSON,
		params.MetadataJSON,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("upsert research item: %w", err)
	}

	return id, nil
}

func (s *Store) upsertResearchObservation(
	ctx context.Context,
	tx pgx.Tx,
	researchItemID string,
	params UpsertResearchObservationParams,
) error {
	params.RunMode = normalizeObservationRunMode(params.RunMode)

	_, err := tx.Exec(ctx, `
		INSERT INTO research_item_observations (
			research_item_id,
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
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18
		)
		ON CONFLICT (source, external_id, topic_shard)
		DO UPDATE SET
			research_item_id = EXCLUDED.research_item_id,
			kind = EXCLUDED.kind,
			canonical_key = EXCLUDED.canonical_key,
			query = EXCLUDED.query,
			topic_shard = EXCLUDED.topic_shard,
			run_mode = EXCLUDED.run_mode,
			auth_profile = EXCLUDED.auth_profile,
			allowlist_profile = EXCLUDED.allowlist_profile,
			rank_within_source = EXCLUDED.rank_within_source,
			title = EXCLUDED.title,
			summary = EXCLUDED.summary,
			canonical_url = EXCLUDED.canonical_url,
			published_at = EXCLUDED.published_at,
			authors = EXCLUDED.authors,
			tags = EXCLUDED.tags,
			metadata = EXCLUDED.metadata,
			last_seen_at = NOW()
	`,
		researchItemID,
		params.Source,
		params.ExternalID,
		params.Kind,
		params.CanonicalKey,
		params.Query,
		params.TopicShard,
		params.RunMode,
		params.AuthProfile,
		params.AllowlistProfile,
		params.RankWithinSource,
		params.Title,
		params.Summary,
		params.CanonicalURL,
		params.PublishedAt,
		params.AuthorsJSON,
		params.TagsJSON,
		params.MetadataJSON,
	)
	if err != nil {
		return fmt.Errorf("upsert research observation: %w", err)
	}

	return nil
}

func normalizeObservationRunMode(runMode string) string {
	switch strings.ToLower(strings.TrimSpace(runMode)) {
	case "interactive_web":
		return "interactive_web"
	default:
		return "api"
	}
}

func (s *Store) upsertSourceDocument(
	ctx context.Context,
	tx pgx.Tx,
	researchItemID string,
	params UpsertSourceDocumentParams,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO source_documents (
			research_item_id,
			content_type,
			storage_uri,
			checksum,
			token_count,
			extracted_text,
			metadata
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7
		)
		ON CONFLICT (research_item_id, content_type)
		DO UPDATE SET
			storage_uri = EXCLUDED.storage_uri,
			checksum = EXCLUDED.checksum,
			token_count = EXCLUDED.token_count,
			extracted_text = EXCLUDED.extracted_text,
			metadata = EXCLUDED.metadata
	`,
		researchItemID,
		params.ContentType,
		params.StorageURI,
		params.Checksum,
		params.TokenCount,
		params.ExtractedText,
		params.MetadataJSON,
	)
	if err != nil {
		return fmt.Errorf("upsert source document: %w", err)
	}

	return nil
}
