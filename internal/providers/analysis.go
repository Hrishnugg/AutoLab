package providers

import (
	"context"
	"fmt"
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
	ResearchItemID  string
	Source          string
	ScoutKey        string
	ScoutLabel      string
	EvaluationMode  string
	HistoricalCutoff *time.Time
	TopicShard      string
	DiscoveryQuery  string
	Title           string
	Summary         string
	Domain          string
	CanonicalURL    string
	Tags            []string
	HasPDFArtifact  bool
	HasFullText     bool
	PDF             *DocumentAttachment
	FullTextSnippet string
	SourceEvidence  []SourceEvidence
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
	ThreadTitle     string
	ThreadGoal      string
	ProposalTitle   string
	ProposalSummary string
	Hypothesis      string
	ExecutionPhases []ProposalPhase
	Inputs          []string
	Baselines       []BaselineRef
	EvaluationAxes  []string
	Deliverables    []string
	SuccessCriteria []string
	ComputeTier     string
	ExpectedRuntime string
	GPUClass        string
	Risks           []string
	Call            *AnalysisCall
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

type AnalysisProvider interface {
	Name() string
	AnalyzeResearchItem(context.Context, ScoutAnalysisRequest) (ScoutAssessment, error)
	DraftProposal(context.Context, ProposalDraftRequest) (ProposalDraft, error)
	ReviewProposal(context.Context, ProposalReviewRequest) (ProposalReviewResult, error)
	ComposeManifest(context.Context, ManifestComposeRequest) (ManifestComposition, error)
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
