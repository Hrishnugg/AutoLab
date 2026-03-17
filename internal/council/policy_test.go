package council

import "testing"

func TestEvaluateEscalatesOnDisagreement(t *testing.T) {
	decision := DefaultLitePolicy().Evaluate(ProposalEvidence{
		ProposalID: "proposal-1",
		ReviewerDecisions: []ReviewerDecision{
			{ReviewerRole: "feasibility_reviewer", Recommendation: "approve", Confidence: 80},
			{ReviewerRole: "novelty_reviewer", Recommendation: "reject", Confidence: 78},
			{ReviewerRole: "strategic_fit_reviewer", Recommendation: "approve", Confidence: 82},
		},
		ProposalConfidence: 84,
	})

	if !decision.Escalate {
		t.Fatalf("expected escalation for disagreement")
	}
	if decision.Route != RouteCouncilLite {
		t.Fatalf("expected route %q, got %q", RouteCouncilLite, decision.Route)
	}
	assertReason(t, decision, EscalationReasonDisagreement)
}

func TestEvaluateEscalatesOnHighRisk(t *testing.T) {
	riskScore := 82.0
	decision := DefaultLitePolicy().Evaluate(ProposalEvidence{
		ProposalID:         "proposal-1",
		ProposalConfidence: 85,
		RiskScore:          &riskScore,
		ReviewerDecisions: []ReviewerDecision{
			{Recommendation: "approve", Confidence: 80},
			{Recommendation: "approve", Confidence: 80},
			{Recommendation: "approve", Confidence: 80},
		},
	})

	if !decision.Escalate {
		t.Fatalf("expected escalation for high risk")
	}
	assertReason(t, decision, EscalationReasonHighRisk)
}

func TestEvaluateEscalatesOnHighCost(t *testing.T) {
	budget := int64(12000)
	decision := DefaultLitePolicy().Evaluate(ProposalEvidence{
		ProposalID:           "proposal-1",
		ProposalConfidence:   85,
		EstimatedBudgetCents: &budget,
		ReviewerDecisions: []ReviewerDecision{
			{Recommendation: "approve", Confidence: 85},
			{Recommendation: "approve", Confidence: 85},
			{Recommendation: "approve", Confidence: 85},
		},
	})

	if !decision.Escalate {
		t.Fatalf("expected escalation for high cost")
	}
	assertReason(t, decision, EscalationReasonHighCost)
}

func TestEvaluateEscalatesOnLowConfidence(t *testing.T) {
	decision := DefaultLitePolicy().Evaluate(ProposalEvidence{
		ProposalID:         "proposal-1",
		ProposalConfidence: 42,
		ReviewerDecisions: []ReviewerDecision{
			{Recommendation: "approve", Confidence: 44},
			{Recommendation: "approve", Confidence: 45},
			{Recommendation: "approve", Confidence: 43},
		},
	})

	if !decision.Escalate {
		t.Fatalf("expected escalation for low confidence")
	}
	assertReason(t, decision, EscalationReasonLowConfidence)
}

func TestEvaluateNoEscalation(t *testing.T) {
	riskScore := 30.0
	budget := int64(1800)
	decision := DefaultLitePolicy().Evaluate(ProposalEvidence{
		ProposalID:           "proposal-1",
		ProposalTitle:        "Safe proposal",
		ProposalConfidence:   88,
		EstimatedBudgetCents: &budget,
		RiskScore:            &riskScore,
		RiskFlags:            []string{"small implementation uncertainty"},
		ReviewerDecisions: []ReviewerDecision{
			{Recommendation: "approve", Confidence: 87},
			{Recommendation: "approve", Confidence: 89},
			{Recommendation: "approve", Confidence: 90},
		},
	})

	if decision.Escalate {
		t.Fatalf("expected no escalation, got reasons: %#v", decision.Reasons)
	}
	if decision.Route != RouteReviewerFinalize {
		t.Fatalf("expected route %q, got %q", RouteReviewerFinalize, decision.Route)
	}
}

func TestEvaluateRiskFlagsCanEscalateWithoutRiskScore(t *testing.T) {
	decision := DefaultLitePolicy().Evaluate(ProposalEvidence{
		ProposalID:         "proposal-1",
		ProposalConfidence: 88,
		RiskFlags:          []string{"Potential legal and compliance exposure"},
		ReviewerDecisions: []ReviewerDecision{
			{Recommendation: "approve", Confidence: 85},
			{Recommendation: "approve", Confidence: 86},
			{Recommendation: "approve", Confidence: 87},
		},
	})

	if !decision.Escalate {
		t.Fatalf("expected escalation from critical risk flags")
	}
	assertReason(t, decision, EscalationReasonHighRisk)
}

func assertReason(t *testing.T, decision Decision, reason EscalationReason) {
	t.Helper()
	for _, item := range decision.Reasons {
		if item == reason {
			return
		}
	}
	t.Fatalf("expected reason %q in %#v", reason, decision.Reasons)
}
