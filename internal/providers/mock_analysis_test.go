package providers

import (
	"context"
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
