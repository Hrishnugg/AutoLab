package reviewer

import (
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestRecommendationForScore(t *testing.T) {
	if got := recommendationForScore(82); got != "approve" {
		t.Fatalf("expected approve, got %s", got)
	}
	if got := recommendationForScore(70); got != "revise" {
		t.Fatalf("expected revise, got %s", got)
	}
	if got := recommendationForScore(50); got != "reject" {
		t.Fatalf("expected reject, got %s", got)
	}
}

func TestAxisScoreRewardsFullText(t *testing.T) {
	candidate := research.ProposalReviewCandidate{
		ProposalTitle:   "Reproduce and extend: benchmarked agent system",
		ProposalSummary: "benchmark reproduction plan",
		Hypothesis:      "validate the reported improvement",
		SourceTitle:     "Agent paper",
		TasteScore:      74,
		TasteConfidence: 72,
		Domain:          "ai_ml",
		ScoutKey:        "agents",
		HasPDFArtifact:  true,
		HasFullText:     true,
	}

	feasibility := axisScore(candidate, "feasibility")
	if feasibility < 90 {
		t.Fatalf("expected feasibility score to reflect full text and pdf availability, got %.2f", feasibility)
	}
}
