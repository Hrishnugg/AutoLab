package strategic

import (
	"encoding/json"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestWeightedVoteScoreUsesPrimaryAxisWeight(t *testing.T) {
	vote := memberVote{
		PrimaryAxis: "strategy",
		AxisScores: map[string]float64{
			"novelty":          40,
			"pragmatism":       50,
			"bridge_potential": 60,
			"skepticism":       70,
			"strategy":         90,
		},
	}

	score := weightedVoteScore(vote, 2)
	if score <= 62 || score >= 68 {
		t.Fatalf("expected strategy weighting to pull score upward, got %.2f", score)
	}
}

func TestSecondRoundTriggersOnVarianceAndActionConflict(t *testing.T) {
	service := NewService(nil, nil, Config{
		PrimaryAxisWeight:     2,
		DisagreementThreshold: 20,
	})
	votes := []memberVote{
		{
			SeatRole:       "a",
			PrimaryAxis:    "novelty",
			Recommendation: "accelerate",
			AxisScores: map[string]float64{
				"novelty":          90,
				"pragmatism":       70,
				"bridge_potential": 70,
				"skepticism":       40,
				"strategy":         75,
			},
			ProposedActions: providers.StrategicActions{DispatchPolicy: "eligible"},
		},
		{
			SeatRole:       "b",
			PrimaryAxis:    "skepticism",
			Recommendation: "hold",
			AxisScores: map[string]float64{
				"novelty":          55,
				"pragmatism":       68,
				"bridge_potential": 72,
				"skepticism":       85,
				"strategy":         45,
			},
			ProposedActions: providers.StrategicActions{DispatchPolicy: "hold"},
		},
	}

	reasons, variances := service.secondRoundTriggers(votes)
	if len(reasons) == 0 {
		t.Fatal("expected second-round triggers")
	}
	if variances["strategy"] < 20 {
		t.Fatalf("expected high strategy variance, got %.2f", variances["strategy"])
	}
}

func TestResolveDecisionSeparatesHumanGateLifecycleActions(t *testing.T) {
	service := NewService(nil, nil, Config{
		PrimaryAxisWeight:     2,
		DisagreementThreshold: 25,
	})
	votes := []memberVote{
		{
			SeatRole:       "strategist",
			PrimaryAxis:    "strategy",
			Recommendation: "pause",
			Confidence:     82,
			AxisScores: map[string]float64{
				"novelty":          72,
				"pragmatism":       45,
				"bridge_potential": 60,
				"skepticism":       88,
				"strategy":         62,
			},
			ProposedActions: providers.StrategicActions{
				PortfolioTier:          "micro",
				QueuePriority:          20,
				DispatchPolicy:         "hold",
				TargetBudgetCents:      200,
				MaxParallelExperiments: 1,
				LifecycleAction:        "pause",
			},
		},
		{
			SeatRole:       "skeptic",
			PrimaryAxis:    "skepticism",
			Recommendation: "hold",
			Confidence:     79,
			HardVeto:       true,
			AxisScores: map[string]float64{
				"novelty":          60,
				"pragmatism":       48,
				"bridge_potential": 58,
				"skepticism":       92,
				"strategy":         50,
			},
			ProposedActions: providers.StrategicActions{
				PortfolioTier:          "micro",
				QueuePriority:          15,
				DispatchPolicy:         "hold",
				TargetBudgetCents:      100,
				MaxParallelExperiments: 1,
				LifecycleAction:        "pause",
			},
		},
	}

	decision := service.resolveDecision(votes, nil, axisVariances(votes))
	if !decision.HumanGate {
		t.Fatal("expected human gate for pause/hard-veto path")
	}
	if decision.HumanActions.LifecycleAction != "pause" {
		t.Fatalf("expected pause human action, got %q", decision.HumanActions.LifecycleAction)
	}
	if decision.AutoActions.DispatchPolicy != "hold" {
		t.Fatalf("expected low-risk hold action to remain auto-applicable, got %q", decision.AutoActions.DispatchPolicy)
	}
}

func TestAllocatePortfolioTiersHonorsMoonshotMinimum(t *testing.T) {
	policy := research.PortfolioPolicy{
		MoonshotTargetPct:  15,
		CoreTargetPct:      65,
		MicroTargetPct:     20,
		MinActiveMoonshots: 1,
	}
	decisions := []threadDecisionRecord{
		{
			Candidate: research.StrategicThreadCandidate{ThreadID: "thread-a"},
			Decision:  sessionDecision{AutoActions: providers.StrategicActions{PortfolioTier: "core", QueuePriority: 90}},
		},
		{
			Candidate: research.StrategicThreadCandidate{ThreadID: "thread-b"},
			Decision:  sessionDecision{AutoActions: providers.StrategicActions{PortfolioTier: "core", QueuePriority: 70}},
		},
		{
			Candidate: research.StrategicThreadCandidate{ThreadID: "thread-c"},
			Decision:  sessionDecision{AutoActions: providers.StrategicActions{PortfolioTier: "micro", QueuePriority: 30}},
		},
	}

	assigned := allocatePortfolioTiers(policy, decisions)
	moonshots := 0
	for _, tier := range assigned {
		if tier == "moonshot" {
			moonshots++
		}
	}
	if moonshots < 1 {
		t.Fatalf("expected at least one moonshot, got %d", moonshots)
	}
	if assigned["thread-a"] != "moonshot" {
		t.Fatalf("expected highest-priority thread to be promoted to moonshot, got %q", assigned["thread-a"])
	}
}

func TestApplyTasteRollupAdjustsActionsAndHumanGatesTierChange(t *testing.T) {
	service := NewService(nil, nil, Config{})
	decision := sessionDecision{
		Summary: "Strategic council reviewed the thread.",
		AutoActions: providers.StrategicActions{
			PortfolioTier:          "core",
			QueuePriority:          60,
			DispatchPolicy:         "eligible",
			TargetBudgetCents:      1000,
			MaxParallelExperiments: 2,
		},
		Evidence: map[string]any{},
	}
	candidate := research.StrategicThreadCandidate{
		ThreadID: "thread-1",
		Allocation: research.ThreadAllocation{
			PortfolioTier:          "core",
			QueuePriority:          60,
			DispatchPolicy:         "eligible",
			TargetBudgetCents:      1000,
			MaxParallelExperiments: 2,
		},
		TasteRollup: &research.ThreadTasteRollup{
			VersionID:   "v2",
			VersionName: "build-4",
			AllocationHintJSON: json.RawMessage(`{
				"recommended_queue_priority": 88,
				"recommended_target_budget_cents": 1500,
				"suggested_portfolio_tier": "moonshot",
				"human_gate_required": true
			}`),
			PayloadJSON: json.RawMessage(`{
				"comparison_summary": {
					"delta": {"composite_delta": 0.12}
				}
			}`),
		},
	}

	service.applyTasteRollup(candidate, &decision)

	if !decision.HumanGate {
		t.Fatal("expected taste rollup tier change to require human gate")
	}
	if decision.AutoActions.QueuePriority != 74 {
		t.Fatalf("expected averaged queue priority 74, got %d", decision.AutoActions.QueuePriority)
	}
	if decision.AutoActions.TargetBudgetCents != 1250 {
		t.Fatalf("expected averaged budget 1250, got %d", decision.AutoActions.TargetBudgetCents)
	}
	if decision.HumanActions.PortfolioTier != "moonshot" {
		t.Fatalf("expected human-gated moonshot tier suggestion, got %q", decision.HumanActions.PortfolioTier)
	}
	if decision.AutoActions.PortfolioTier != "core" {
		t.Fatalf("expected auto-applied tier to remain current tier, got %q", decision.AutoActions.PortfolioTier)
	}
	if _, ok := decision.Evidence["taste_allocation_hint"]; !ok {
		t.Fatalf("expected taste allocation hint in evidence, got %+v", decision.Evidence)
	}
	if _, ok := decision.Evidence["taste_comparison_summary"]; !ok {
		t.Fatalf("expected comparison summary in evidence, got %+v", decision.Evidence)
	}
}
