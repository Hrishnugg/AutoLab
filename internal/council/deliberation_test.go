package council

import (
	"encoding/json"
	"testing"
)

func TestShouldRunSecondRoundOnVeto(t *testing.T) {
	reasons := ShouldRunSecondRound([]string{"disagreement"}, EvaluateVotes([]MemberVote{
		{CouncilRole: "chair", Recommendation: "approve"},
		{CouncilRole: "contrarian", Recommendation: "veto"},
		{CouncilRole: "resource", Recommendation: "approve"},
	}))

	assertStringContains(t, reasons, "veto_present")
}

func TestShouldRunSecondRoundOnHighRiskAndHighCost(t *testing.T) {
	reasons := ShouldRunSecondRound([]string{"high_risk", "high_cost"}, EvaluateVotes([]MemberVote{
		{CouncilRole: "chair", Recommendation: "approve"},
		{CouncilRole: "contrarian", Recommendation: "approve"},
		{CouncilRole: "resource", Recommendation: "approve"},
	}))

	assertStringContains(t, reasons, "high_risk")
	assertStringContains(t, reasons, "high_cost")
}

func TestShouldRunSecondRoundOnNoMajorityAndApproveRejectSplit(t *testing.T) {
	reasons := ShouldRunSecondRound([]string{"disagreement"}, EvaluateVotes([]MemberVote{
		{CouncilRole: "chair", Recommendation: "approve"},
		{CouncilRole: "contrarian", Recommendation: "reject"},
		{CouncilRole: "resource", Recommendation: "revise"},
	}))

	assertStringContains(t, reasons, "no_majority")
	assertStringContains(t, reasons, "approve_reject_split")
}

func TestResolveAfterRoundOneApprovesWhenSafe(t *testing.T) {
	deliberation := ResolveAfterRoundOne("Proposal", "Straightforward case", json.RawMessage(`["disagreement"]`), []MemberVote{
		{CouncilRole: "chair", ModelProvider: "openai", Recommendation: "approve", Confidence: 88, Summary: "Strong governance case."},
		{CouncilRole: "contrarian", ModelProvider: "anthropic", Recommendation: "approve", Confidence: 79, Summary: "Risks are bounded."},
		{CouncilRole: "resource", ModelProvider: "gemini", Recommendation: "revise", Confidence: 68, Summary: "Budget needs minor changes."},
	})

	if deliberation.Recommendation != "approve" {
		t.Fatalf("expected approve, got %q", deliberation.Recommendation)
	}
	if deliberation.HumanGate {
		t.Fatal("did not expect human gate")
	}
	if deliberation.Evidence.RoundCount != 1 {
		t.Fatalf("expected round count 1, got %d", deliberation.Evidence.RoundCount)
	}
}

func TestResolveAfterRoundTwoRequiresHumanGateOnPersistentVeto(t *testing.T) {
	deliberation := ResolveAfterRoundTwo(
		"Proposal",
		"High risk case",
		json.RawMessage(`["high_risk"]`),
		[]MemberVote{
			{CouncilRole: "chair", ModelProvider: "openai", Recommendation: "approve", Confidence: 82},
			{CouncilRole: "contrarian", ModelProvider: "anthropic", Recommendation: "veto", Confidence: 90},
			{CouncilRole: "resource", ModelProvider: "gemini", Recommendation: "approve", Confidence: 72},
		},
		[]MemberVote{
			{CouncilRole: "chair", ModelProvider: "openai", Recommendation: "approve", Confidence: 84},
			{CouncilRole: "contrarian", ModelProvider: "anthropic", Recommendation: "veto", Confidence: 92},
			{CouncilRole: "resource", ModelProvider: "gemini", Recommendation: "revise", Confidence: 66},
		},
		[]string{"veto_present", "high_risk"},
	)

	if !deliberation.HumanGate {
		t.Fatal("expected human gate for persistent veto")
	}
	if deliberation.Recommendation != "veto" {
		t.Fatalf("expected veto recommendation, got %q", deliberation.Recommendation)
	}
	if deliberation.Evidence.ResolutionPath != "round_2_human_gate_veto" {
		t.Fatalf("unexpected resolution path %q", deliberation.Evidence.ResolutionPath)
	}
}

func TestResolveAfterRoundTwoRequiresHumanGateOnDeadlock(t *testing.T) {
	deliberation := ResolveAfterRoundTwo(
		"Proposal",
		"Mixed evidence",
		json.RawMessage(`["disagreement"]`),
		[]MemberVote{
			{CouncilRole: "chair", ModelProvider: "openai", Recommendation: "approve", Confidence: 80},
			{CouncilRole: "contrarian", ModelProvider: "anthropic", Recommendation: "reject", Confidence: 81},
			{CouncilRole: "resource", ModelProvider: "gemini", Recommendation: "revise", Confidence: 82},
		},
		[]MemberVote{
			{CouncilRole: "chair", ModelProvider: "openai", Recommendation: "approve", Confidence: 78},
			{CouncilRole: "contrarian", ModelProvider: "anthropic", Recommendation: "reject", Confidence: 79},
			{CouncilRole: "resource", ModelProvider: "gemini", Recommendation: "revise", Confidence: 76},
		},
		[]string{"no_majority", "approve_reject_split"},
	)

	if !deliberation.HumanGate {
		t.Fatal("expected human gate on unresolved second round")
	}
	if deliberation.Evidence.ResolutionPath != "round_2_human_gate_deadlock" {
		t.Fatalf("unexpected resolution path %q", deliberation.Evidence.ResolutionPath)
	}
}

func assertStringContains(t *testing.T, values []string, want string) {
	t.Helper()
	for _, value := range values {
		if value == want {
			return
		}
	}
	t.Fatalf("expected %q in %#v", want, values)
}
