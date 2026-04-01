package taste

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

type stubSource struct {
	lastRequest discoverysources.DiscoverRequest
	items       []discoverysources.Item
}

func (s *stubSource) Name() string {
	return "openalex"
}

func (s *stubSource) Discover(_ context.Context, req discoverysources.DiscoverRequest) (discoverysources.DiscoverResult, error) {
	s.lastRequest = req
	return discoverysources.DiscoverResult{
		Source:     "openalex",
		TopicShard: req.TopicShard,
		Query:      req.Query,
		Items:      append([]discoverysources.Item(nil), s.items...),
	}, nil
}

func TestBuildHistoricalDatasetEnforcesDateWindow(t *testing.T) {
	fromDate := time.Date(2023, 3, 1, 0, 0, 0, 0, time.UTC)
	toDate := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	inside := time.Date(2023, 6, 15, 0, 0, 0, 0, time.UTC)
	before := time.Date(2022, 12, 15, 0, 0, 0, 0, time.UTC)
	after := time.Date(2024, 5, 15, 0, 0, 0, 0, time.UTC)
	source := &stubSource{
		items: []discoverysources.Item{
			{Source: "openalex", ExternalID: "inside", Title: "Inside", CanonicalURL: "https://example.com/inside", PublishedAt: &inside, Metadata: map[string]any{"doi": "10.1/inside"}},
			{Source: "openalex", ExternalID: "before", Title: "Before", CanonicalURL: "https://example.com/before", PublishedAt: &before, Metadata: map[string]any{"doi": "10.1/before"}},
			{Source: "openalex", ExternalID: "after", Title: "After", CanonicalURL: "https://example.com/after", PublishedAt: &after, Metadata: map[string]any{"doi": "10.1/after"}},
		},
	}
	service := NewService(nil, nil, nil, nil, "", source, Config{})

	papers, err := service.buildHistoricalDataset(context.Background(), "openalex", []string{"agents"}, fromDate, toDate, 10)
	if err != nil {
		t.Fatalf("build dataset: %v", err)
	}
	if len(papers) != 1 {
		t.Fatalf("expected 1 in-window paper, got %d", len(papers))
	}
	if papers[0].ExternalID != "inside" {
		t.Fatalf("expected inside paper, got %q", papers[0].ExternalID)
	}
	if source.lastRequest.Since == nil || !source.lastRequest.Since.Equal(fromDate) {
		t.Fatalf("expected since=%s, got %+v", fromDate, source.lastRequest.Since)
	}
	if source.lastRequest.Until == nil || !source.lastRequest.Until.Equal(toDate) {
		t.Fatalf("expected until=%s, got %+v", toDate, source.lastRequest.Until)
	}
}

func TestFilterConvergenceMatchesIgnoresSameCanonicalItem(t *testing.T) {
	candidate := research.TasteConvergenceCandidate{
		ResearchItemID:   "seed-1",
		CanonicalKey:     "doi::10.1/seed",
		DirectionKey:     "agents__tool_use_planning",
		DirectionSummary: "Agents: tool use, planning",
		Tags:             []string{"agents", "planning", "tool_use"},
	}
	later := time.Now().UTC().Add(24 * time.Hour)
	matches, strength := filterConvergenceMatches(candidate, []research.TasteConvergenceMatchCandidate{
		{ResearchItemID: "same", CanonicalKey: "doi::10.1/seed", Title: "Duplicate", Tags: []string{"agents"}},
		{ResearchItemID: "other-1", CanonicalKey: "doi::10.1/other-1", Title: "Agent planning benchmark", Tags: []string{"agents", "planning"}, PublishedAt: &later},
		{ResearchItemID: "other-2", CanonicalKey: "doi::10.1/other-2", Title: "Tool use in autonomous agents", Tags: []string{"tool_use", "agents"}, PublishedAt: &later},
	}, 2)

	if len(matches) != 2 {
		t.Fatalf("expected 2 accepted matches, got %d", len(matches))
	}
	if strength <= 0 {
		t.Fatalf("expected positive signal strength, got %.3f", strength)
	}
}

func TestScoreInternalConsistencyCandidateWithPrimaryMetric(t *testing.T) {
	outcomeScore, evidence, label := scoreInternalConsistencyCandidate(research.InternalConsistencyCandidate{
		FinalScore:       82,
		Confidence:       74,
		ExperimentStatus: "succeeded",
		ReportPublished:  true,
		PrimaryMetric:    ptrFloat(0.8),
	}, 70, 0.65)

	if label != "hit" {
		t.Fatalf("expected hit, got %q", label)
	}
	if outcomeScore < 0.9 {
		t.Fatalf("expected high outcome score, got %.3f", outcomeScore)
	}
	if evidence["outcome_high"] != true {
		t.Fatalf("expected outcome_high=true, got %v", evidence["outcome_high"])
	}
}

func TestScoreInternalConsistencyCandidateWithoutPrimaryMetric(t *testing.T) {
	outcomeScore, _, label := scoreInternalConsistencyCandidate(research.InternalConsistencyCandidate{
		FinalScore:       40,
		Confidence:       55,
		ExperimentStatus: "failed",
		ReportPublished:  true,
	}, 70, 0.65)

	if label != "hit" {
		t.Fatalf("expected low-taste low-outcome to count as hit, got %q", label)
	}
	if outcomeScore != 0.4 {
		t.Fatalf("expected outcome score 0.4, got %.3f", outcomeScore)
	}
}

func TestHistoricalPredictedScoresJSONIncludesLLMRunID(t *testing.T) {
	llmRunID := "llm-run-123"
	payload := historicalPredictedScoresJSON(providers.ScoutAssessment{
		Confidence:        74,
		FinalScore:        68.5,
		NoveltyScore:      61,
		BridgingScore:     52,
		TractabilityScore: 64,
		ImpactScore:       72,
		CommunityScore:    55,
		StrategicFitScore: 81,
		Recommendation:    "watch",
	}, research.TasteScoreVersion{Name: "scout-v2"}, "openai", map[string]any{"analysis_provider": "openai"}, &llmRunID)

	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("unmarshal predicted scores payload: %v", err)
	}
	if decoded["llm_run_id"] != llmRunID {
		t.Fatalf("expected llm_run_id %q, got %v", llmRunID, decoded["llm_run_id"])
	}
	if decoded["analysis_provider"] != "openai" {
		t.Fatalf("expected analysis_provider openai, got %v", decoded["analysis_provider"])
	}
}

func ptrFloat(value float64) *float64 {
	return &value
}
