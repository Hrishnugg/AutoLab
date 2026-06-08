package providers

import (
	"context"
	"strings"
	"testing"
)

func TestMockAnalysisProviderScoutAssessment(t *testing.T) {
	provider := NewMockAnalysisProvider()

	assessment, err := provider.AnalyzeResearchItem(context.Background(), ScoutAnalysisRequest{
		ResearchItemID:  "item-1",
		Source:          "arxiv",
		Title:           "A new multimodal accessibility agent",
		Summary:         "This work introduces a new multimodal agent with benchmark and code release.",
		Domain:          "ai_ml",
		Tags:            []string{"cs.AI"},
		HasPDFArtifact:  true,
		HasFullText:     true,
		FullTextSnippet: "full text excerpt",
	})
	if err != nil {
		t.Fatalf("AnalyzeResearchItem returned error: %v", err)
	}
	if assessment.Recommendation != "propose" {
		t.Fatalf("expected propose recommendation, got %s", assessment.Recommendation)
	}
	if assessment.FinalScore <= 0 {
		t.Fatalf("expected positive final score, got %.2f", assessment.FinalScore)
	}
}

func TestMockAnalysisProviderReviewProposal(t *testing.T) {
	provider := NewMockAnalysisProvider()

	review, err := provider.ReviewProposal(context.Background(), ProposalReviewRequest{
		ProposalID:      "proposal-1",
		ProposalTitle:   "Reproduce and extend: benchmarked agent system",
		ProposalSummary: "benchmark reproduction plan",
		Hypothesis:      "validate the reported improvement",
		SourceTitle:     "Agent paper",
		Domain:          "ai_ml",
		ScoutKey:        "agents",
		TasteScore:      82,
		TasteConfidence: 78,
		HasPDFArtifact:  true,
		HasFullText:     true,
		ReviewerRole:    "feasibility_reviewer",
		PrimaryAxis:     "feasibility",
	})
	if err != nil {
		t.Fatalf("ReviewProposal returned error: %v", err)
	}
	if review.Recommendation != "approve" {
		t.Fatalf("expected approve recommendation, got %s", review.Recommendation)
	}
}

func TestMockAnalysisProviderPlanDiscoveryAgenda(t *testing.T) {
	provider := NewMockAnalysisProvider()

	result, err := provider.PlanDiscoveryAgenda(context.Background(), DiscoveryAgendaRequest{
		DirectionKey:         "dir-agent-memory",
		Summary:              "Agent memory benchmark direction with new releases",
		TopicShard:           "agents",
		CandidateKind:        "paper",
		CandidateSource:      "openalex",
		CandidateTitle:       "Agent memory benchmark systems",
		CandidateSummary:     "Need repo, release, and community corroboration.",
		MergedRecommendation: "revisit",
		PredictedHorizon:     "near_term",
		StrongestScore:       83,
		StrongestConfidence:  77,
		WatchStatus:          "active",
		MergedCount:          4,
		EnabledSources:       []string{"github", "releasefeeds", "socialnews", "openalex"},
		BaselineCandidates: []DiscoveryAgendaCandidate{
			{Source: "openalex", Query: "Agent memory benchmark systems benchmark reproduction"},
		},
	})
	if err != nil {
		t.Fatalf("PlanDiscoveryAgenda returned error: %v", err)
	}
	if result.Summary == "" {
		t.Fatal("expected non-empty summary")
	}
	if len(result.Candidates) == 0 {
		t.Fatal("expected at least one candidate")
	}
	if len(result.Candidates) > 4 {
		t.Fatalf("expected bounded candidate set, got %d", len(result.Candidates))
	}

	seenSocial := false
	for _, candidate := range result.Candidates {
		if candidate.Source == "socialnews" {
			seenSocial = true
			if candidate.PreferredMode != "shadow" {
				t.Fatalf("expected socialnews to be shadow, got %q", candidate.PreferredMode)
			}
			if candidate.SignalFamily != "social_news" {
				t.Fatalf("expected social_news signal family, got %q", candidate.SignalFamily)
			}
		}
		if candidate.Source == "releasefeeds" && candidate.SignalFamily != "release_feed" {
			t.Fatalf("expected releasefeeds candidate to use release_feed, got %q", candidate.SignalFamily)
		}
	}
	if !seenSocial {
		t.Fatal("expected socialnews candidate in mock output")
	}
	if result.Call == nil {
		t.Fatal("expected call metadata")
	}
}

func TestMockAnalysisProviderReviewCritique(t *testing.T) {
	provider := NewMockAnalysisProvider()
	provider.SetCriticVerdict("revise")

	result, err := provider.ReviewCritique(context.Background(), CritiqueRequest{
		ReviewStage:     "pre_launch",
		ProposalTitle:   "Engineer v2",
		Hypothesis:      "A persisted critic should catch iteration issues.",
		SuccessCriteria: []byte(`{"human_readable":["ship a clean critic service"],"criteria":[]}`),
		AGENTSMDBody:    "# AGENTS",
		GitDiff:         "diff --git a/service.go b/service.go",
		OutputsSummary:  "targeted tests pending",
		WorkingContext:  "review the slice 3 backend contract",
	})
	if err != nil {
		t.Fatalf("ReviewCritique returned error: %v", err)
	}
	if result.Verdict != "revise" {
		t.Fatalf("expected revise verdict, got %q", result.Verdict)
	}
	if result.Summary == "" {
		t.Fatal("expected summary")
	}
	if result.Call == nil {
		t.Fatal("expected call metadata")
	}
}

func TestBuildDiscoveryAgendaInputCompactsPromptContext(t *testing.T) {
	longText := strings.Repeat("signal ", 80)
	req := DiscoveryAgendaRequest{
		DirectionKey: "dir-agent-memory",
		Summary:      longText,
		TopicShard:   "agents",
		SupportSources: []string{
			"openalex", "openalex", "github", "releasefeeds", "socialnews", "paperswithcode", "semanticscholar",
			"websearch", "huggingface", "extra1", "extra2", "extra3", "extra4",
		},
		RecentTasks: []DiscoveryAgendaTask{
			{Source: "openalex", Query: longText, Status: "succeeded"},
			{Source: "github", Query: longText, Status: "succeeded"},
			{Source: "releasefeeds", Query: longText, Status: "partial"},
			{Source: "socialnews", Query: longText, Status: "failed"},
			{Source: "paperswithcode", Query: longText, Status: "queued"},
			{Source: "websearch", Query: longText, Status: "queued"},
			{Source: "huggingface", Query: longText, Status: "queued"},
		},
		LatestFeedHits: []DiscoveryAgendaFeedHit{
			{Source: "releasefeeds", Title: longText},
			{Source: "releasefeeds", Title: longText},
			{Source: "releasefeeds", Title: longText},
			{Source: "releasefeeds", Title: longText},
			{Source: "releasefeeds", Title: longText},
		},
		BaselineCandidates: []DiscoveryAgendaCandidate{
			{Source: "openalex", Query: longText, Rationale: longText},
			{Source: "github", Query: longText, Rationale: longText},
			{Source: "releasefeeds", Query: longText, Rationale: longText},
			{Source: "socialnews", Query: longText, Rationale: longText},
			{Source: "paperswithcode", Query: longText, Rationale: longText},
			{Source: "websearch", Query: longText, Rationale: longText},
			{Source: "huggingface", Query: longText, Rationale: longText},
		},
	}

	compacted := compactDiscoveryAgendaRequest(req)
	if len(compacted.SupportSources) != discoveryAgendaPromptSourcesLimit {
		t.Fatalf("expected support sources to be bounded to %d, got %d", discoveryAgendaPromptSourcesLimit, len(compacted.SupportSources))
	}
	if len(compacted.RecentTasks) != discoveryAgendaPromptRecentTasksLimit {
		t.Fatalf("expected recent tasks to be bounded to %d, got %d", discoveryAgendaPromptRecentTasksLimit, len(compacted.RecentTasks))
	}
	if len(compacted.LatestFeedHits) != discoveryAgendaPromptFeedHitsLimit {
		t.Fatalf("expected feed hits to be bounded to %d, got %d", discoveryAgendaPromptFeedHitsLimit, len(compacted.LatestFeedHits))
	}
	if len(compacted.BaselineCandidates) != discoveryAgendaPromptBaselineLimit {
		t.Fatalf("expected baseline candidates to be bounded to %d, got %d", discoveryAgendaPromptBaselineLimit, len(compacted.BaselineCandidates))
	}
	if !strings.HasSuffix(compacted.Summary, "...") {
		t.Fatalf("expected summary to be truncated, got %q", compacted.Summary)
	}

	prompt := buildDiscoveryAgendaInput(req)
	if strings.Count(prompt, "\"status\"") != 6 {
		t.Fatalf("expected recent tasks to be bounded to 6, got prompt %q", prompt)
	}
	if strings.Count(prompt, "\"title\"") < 4 || strings.Count(prompt, "\"title\"") > 4 {
		t.Fatalf("expected feed hits to be bounded to 4, got prompt %q", prompt)
	}
	if strings.Count(prompt, "\"rationale\"") != 6 {
		t.Fatalf("expected baseline candidates to be bounded to 6, got prompt %q", prompt)
	}
	if !strings.Contains(prompt, "...") {
		t.Fatalf("expected long prompt text to be truncated, got %q", prompt)
	}
}
