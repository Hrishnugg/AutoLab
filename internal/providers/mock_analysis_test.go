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
