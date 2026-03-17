package reviewer

import (
	"encoding/json"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/council"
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

func TestCouncilDecisionForCandidateEscalatesOnDisagreement(t *testing.T) {
	candidate := research.ProposalReviewCandidate{
		ProposalID:      "proposal-1",
		ProposalTitle:   "Reproduce and extend: benchmarked agent system",
		TasteConfidence: 84,
	}

	approveScores, _ := json.Marshal(map[string]any{"axis_score": 82, "taste_confidence": 84})
	rejectScores, _ := json.Marshal(map[string]any{"axis_score": 59, "taste_confidence": 84})
	noDisagreement, _ := json.Marshal(map[string]any{"needs_human_check": false, "axis": "feasibility"})

	decision := councilDecisionForCandidate(candidate, []research.UpsertProposalReviewParams{
		{
			ReviewerRole:          "feasibility_reviewer",
			PrimaryAxis:           "feasibility",
			Recommendation:        "approve",
			ScoresJSON:            approveScores,
			DisagreementFlagsJSON: noDisagreement,
		},
		{
			ReviewerRole:          "novelty_reviewer",
			PrimaryAxis:           "novelty",
			Recommendation:        "reject",
			ScoresJSON:            rejectScores,
			DisagreementFlagsJSON: noDisagreement,
		},
		{
			ReviewerRole:          "strategic_fit_reviewer",
			PrimaryAxis:           "strategic_fit",
			Recommendation:        "approve",
			ScoresJSON:            approveScores,
			DisagreementFlagsJSON: noDisagreement,
		},
	}, council.DefaultLitePolicy())

	if !decision.Escalate {
		t.Fatalf("expected disagreement escalation")
	}
	found := false
	for _, reason := range decision.Reasons {
		if reason == council.EscalationReasonDisagreement {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected disagreement reason, got %#v", decision.Reasons)
	}
}

func TestCouncilDecisionForCandidateEscalatesOnLowConfidence(t *testing.T) {
	candidate := research.ProposalReviewCandidate{
		ProposalID:      "proposal-2",
		ProposalTitle:   "Low confidence plan",
		TasteConfidence: 41,
	}

	scores, _ := json.Marshal(map[string]any{"axis_score": 80, "taste_confidence": 41})
	disagreement, _ := json.Marshal(map[string]any{"needs_human_check": false, "axis": "novelty"})
	decision := councilDecisionForCandidate(candidate, []research.UpsertProposalReviewParams{
		{Recommendation: "approve", ScoresJSON: scores, DisagreementFlagsJSON: disagreement},
		{Recommendation: "approve", ScoresJSON: scores, DisagreementFlagsJSON: disagreement},
		{Recommendation: "approve", ScoresJSON: scores, DisagreementFlagsJSON: disagreement},
	}, council.DefaultLitePolicy())

	if !decision.Escalate {
		t.Fatalf("expected low-confidence escalation")
	}
	found := false
	for _, reason := range decision.Reasons {
		if reason == council.EscalationReasonLowConfidence {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected low confidence reason, got %#v", decision.Reasons)
	}
}
