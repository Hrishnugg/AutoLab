package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type DocumentAttachment struct {
	Kind        string
	URI         string
	ContentType string
	Label       string
}

type ScoutAnalysisRequest struct {
	ResearchItemID   string
	Source           string
	ScoutKey         string
	ScoutLabel       string
	EvaluationMode   string
	HistoricalCutoff *time.Time
	TopicShard       string
	DiscoveryQuery   string
	Title            string
	Summary          string
	Domain           string
	CanonicalURL     string
	Tags             []string
	HasPDFArtifact   bool
	HasFullText      bool
	PDF              *DocumentAttachment
	FullTextSnippet  string
	SourceEvidence   []SourceEvidence
}

type SourceEvidence struct {
	Source           string
	TopicShard       string
	Query            string
	RankWithinSource int
	Title            string
	Summary          string
	CanonicalURL     string
	Tags             []string
}

type ScoutAssessment struct {
	ScoutKey          string
	ScoutLabel        string
	Recommendation    string
	Rationale         string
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
	Signals           map[string]any
	Explanation       map[string]any
	Call              *AnalysisCall
}

type ProposalPhase struct {
	Name  string
	Goal  string
	Needs []string
}

type BaselineRef struct {
	Name   string
	Source string
}

type CriterionSpec struct {
	Name                  string  `json:"name"`
	Threshold             float64 `json:"threshold,omitempty"`
	Direction             string  `json:"direction,omitempty"`
	Unit                  string  `json:"unit,omitempty"`
	Baseline              string  `json:"baseline,omitempty"`
	NegativeResultIsValid bool    `json:"negative_result_is_valid,omitempty"`
	Notes                 string  `json:"notes,omitempty"`
}

type ProposalDraftRequest struct {
	ResearchItemID  string
	Source          string
	Title           string
	Summary         string
	CanonicalURL    string
	Domain          string
	Tags            []string
	ScoutKey        string
	ScoutLabel      string
	TasteVersion    string
	TasteScore      float64
	TasteConfidence float64
	HasPDFArtifact  bool
	HasFullText     bool
	PDF             *DocumentAttachment
	FullTextSnippet string
}

type ProposalDraft struct {
	ThreadTitle         string
	ThreadGoal          string
	ProposalTitle       string
	ProposalSummary     string
	Hypothesis          string
	ExecutionPhases     []ProposalPhase
	Inputs              []string
	Baselines           []BaselineRef
	EvaluationAxes      []string
	Deliverables        []string
	SuccessCriteria     []string
	SuccessCriteriaSpec []CriterionSpec
	ComputeTier         string
	ExpectedRuntime     string
	GPUClass            string
	Risks               []string
	Call                *AnalysisCall
}

type ProposalReviewRequest struct {
	ProposalID                       string
	ThreadID                         string
	SourceResearchItemID             string
	ProposalTitle                    string
	ProposalSummary                  string
	Hypothesis                       string
	Status                           string
	SourceTitle                      string
	CanonicalURL                     string
	Domain                           string
	ScoutKey                         string
	TasteScore                       float64
	TasteConfidence                  float64
	HasPDFArtifact                   bool
	HasFullText                      bool
	PDF                              *DocumentAttachment
	FullTextSnippet                  string
	ReviewerRole                     string
	PrimaryAxis                      string
	DeliberationStage                string
	EscalationSummary                string
	EscalationReasons                []string
	PriorReviewSummary               string
	WorkingContext                   string
	CouncilRound                     int
	PriorCouncilVotes                []CouncilVoteContext
	PriorCouncilRecommendationCounts map[string]int
}

type ProposalReviewResult struct {
	Recommendation    string
	AxisScore         float64
	Summary           string
	Checks            []string
	DisagreementFlags map[string]any
	Scores            map[string]any
	Reasoning         map[string]any
	Call              *AnalysisCall
}

type CritiqueRequest struct {
	IterationID      string
	ExperimentID     string
	ProposalID       string
	ThreadID         string
	ReviewStage      string
	ProposalTitle    string
	Hypothesis       string
	SuccessCriteria  json.RawMessage
	AGENTSMDBody     string
	GitDiff          string
	CurrentFileTree  string
	KeyFiles         map[string]string
	OutputsSummary   string
	PriorVerdictJSON json.RawMessage
	WorkingContext   string
}

type CritiqueResult struct {
	Verdict            string
	Confidence         float64
	Summary            string
	FlaggedIssues      []CritiqueIssue
	SuggestedNextSteps []string
	Call               *AnalysisCall
}

type CritiqueIssue struct {
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Severity string `json:"severity"`
	Category string `json:"category"`
	Message  string `json:"message"`
}

type CouncilVoteContext struct {
	CouncilRole    string
	ModelProvider  string
	ModelName      string
	Recommendation string
	Confidence     float64
	Summary        string
	Round          int
}

type AnalysisCall struct {
	ModelProvider    string
	ModelName        string
	InputTokens      int
	OutputTokens     int
	LatencyMs        int
	RequestPayload   map[string]any
	ResponsePayload  map[string]any
	StructuredOutput map[string]any
	Status           string
	Error            string
}

type ManifestComposeRequest struct {
	Scope               string
	ScopeRef            map[string]string
	DeterministicBundle research.ManifestDeterministicBundle
}

type ManifestComposition struct {
	Summary         string
	KeyFacts        []string
	Risks           []string
	OpenQuestions   []string
	RecentLearnings []string
	NextActions     []string
	Call            *AnalysisCall
}

type StrategicCouncilRequest struct {
	SessionKind           string
	ScopeKind             string
	ScopeRef              string
	SeatRole              string
	PrimaryAxis           string
	DeliberationStage     string
	CouncilRound          int
	ThreadSnapshotJSON    json.RawMessage
	PortfolioSnapshotJSON json.RawMessage
	AllocationPolicyJSON  json.RawMessage
	RecentSignalsJSON     json.RawMessage
	WorkingContext        string
	PriorSessionSummary   string
	PriorVotes            []StrategicVoteContext
}

type StrategicVoteContext struct {
	SeatRole        string             `json:"seat_role"`
	ModelProvider   string             `json:"model_provider"`
	ModelName       string             `json:"model_name"`
	PrimaryAxis     string             `json:"primary_axis"`
	Recommendation  string             `json:"recommendation"`
	Confidence      float64            `json:"confidence"`
	HardVeto        bool               `json:"hard_veto"`
	Summary         string             `json:"summary"`
	AxisScores      map[string]float64 `json:"axis_scores"`
	ProposedActions StrategicActions   `json:"proposed_actions"`
	Round           int                `json:"round"`
}

type StrategicActions struct {
	PortfolioTier          string `json:"portfolio_tier"`
	QueuePriority          int    `json:"queue_priority"`
	DispatchPolicy         string `json:"dispatch_policy"`
	TargetBudgetCents      int64  `json:"target_budget_cents"`
	MaxParallelExperiments int    `json:"max_parallel_experiments"`
	LifecycleAction        string `json:"lifecycle_action,omitempty"`
}

type StrategicCouncilResult struct {
	Recommendation    string             `json:"recommendation"`
	Confidence        float64            `json:"confidence"`
	HardVeto          bool               `json:"hard_veto"`
	Summary           string             `json:"summary"`
	AxisScores        map[string]float64 `json:"axis_scores"`
	CrossAxisTensions []string           `json:"cross_axis_tensions"`
	ProposedActions   StrategicActions   `json:"proposed_actions"`
	Reasoning         map[string]any     `json:"reasoning"`
	Call              *AnalysisCall      `json:"call"`
}

func normalizeStrategicActions(actions StrategicActions) StrategicActions {
	if strings.EqualFold(strings.TrimSpace(actions.LifecycleAction), "none") {
		actions.LifecycleAction = ""
	}
	return actions
}

func normalizeStrategicReasoning(value any) map[string]any {
	switch typed := value.(type) {
	case nil:
		return map[string]any{}
	case map[string]any:
		return typed
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return map[string]any{}
		}
		return map[string]any{"summary": trimmed}
	default:
		return map[string]any{"value": typed}
	}
}

type AnalysisProvider interface {
	Name() string
	AnalyzeResearchItem(context.Context, ScoutAnalysisRequest) (ScoutAssessment, error)
	PlanDiscoveryAgenda(context.Context, DiscoveryAgendaRequest) (DiscoveryAgendaResult, error)
	DraftProposal(context.Context, ProposalDraftRequest) (ProposalDraft, error)
	PlanThreadProgram(context.Context, ThreadProgramRequest) (ThreadProgramPlan, error)
	ReviewProposal(context.Context, ProposalReviewRequest) (ProposalReviewResult, error)
	ReviewCritique(context.Context, CritiqueRequest) (CritiqueResult, error)
	ComposeManifest(context.Context, ManifestComposeRequest) (ManifestComposition, error)
	ReviewStrategicCouncil(context.Context, StrategicCouncilRequest) (StrategicCouncilResult, error)
}

type AnalysisRegistry struct {
	byName map[string]AnalysisProvider
}

func NewAnalysisRegistry(providers ...AnalysisProvider) *AnalysisRegistry {
	byName := make(map[string]AnalysisProvider, len(providers))
	for _, provider := range providers {
		if provider == nil {
			continue
		}
		byName[provider.Name()] = provider
	}
	return &AnalysisRegistry{byName: byName}
}

func (r *AnalysisRegistry) Get(name string) (AnalysisProvider, error) {
	if r == nil {
		return nil, fmt.Errorf("analysis provider registry not configured")
	}

	provider, ok := r.byName[name]
	if !ok {
		return nil, fmt.Errorf("analysis provider %q not configured", name)
	}

	return provider, nil
}
