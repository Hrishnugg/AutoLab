package taste

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestNormalizeOutcomeComponents(t *testing.T) {
	components := normalizeOutcomeComponents(320, 1200, 3, 2)
	if components.InfluenceScore <= 0 {
		t.Fatalf("expected positive influence score, got %.3f", components.InfluenceScore)
	}
	if components.AdoptionScore <= 0 {
		t.Fatalf("expected positive adoption score, got %.3f", components.AdoptionScore)
	}
	if components.DerivativeSignal <= 0 {
		t.Fatalf("expected positive derivative signal, got %.3f", components.DerivativeSignal)
	}
	if components.OverallScore < components.DerivativeSignal {
		t.Fatalf("expected blended score to remain at least as strong as derivative signal, got %.3f", components.OverallScore)
	}
}

func TestBuildAllocationHintRequiresHumanGateForTierChange(t *testing.T) {
	hint := buildAllocationHint(research.ThreadTasteRollupCandidate{
		ThreadTitle: "Agentic Planning",
		Allocation: research.ThreadAllocation{
			PortfolioTier:     "core",
			QueuePriority:     50,
			TargetBudgetCents: 1000,
		},
		Priority: 45,
	}, 0.84, 0.65, 0.71)

	if hint["human_gate_required"] != true {
		t.Fatalf("expected tier change to require human gate, got %v", hint["human_gate_required"])
	}
	if hint["suggested_portfolio_tier"] != "moonshot" {
		t.Fatalf("expected moonshot suggestion, got %v", hint["suggested_portfolio_tier"])
	}
	if hint["recommended_queue_priority"].(int) <= 50 {
		t.Fatalf("expected priority increase, got %v", hint["recommended_queue_priority"])
	}
}

func TestBuildThreadRollupProducesBoundedScores(t *testing.T) {
	now := time.Now().UTC()
	rollup := buildThreadRollup(
		research.TasteScoreVersion{ID: "v1", Name: "build-4"},
		research.ThreadTasteRollupCandidate{
			ThreadID:                 "thread-1",
			ThreadSlug:               "agentic-planning",
			ThreadTitle:              "Agentic Planning",
			ThreadStatus:             "active",
			Priority:                 70,
			ResearchItemCount:        6,
			AverageTasteScore:        78,
			AverageTasteConfidence:   74,
			PaperOutcomeAverage:      0.63,
			OverallOutcomeAverage:    0.66,
			DerivativeEvidenceCount:  4,
			ReportCount:              2,
			LatestReportCreatedAt:    &now,
			SucceededExperimentCount: 3,
			FailedExperimentCount:    1,
			ProgramRevisionCount:     2,
			ActiveBacklogCount:       3,
			Allocation: research.ThreadAllocation{
				PortfolioTier:          "core",
				QueuePriority:          64,
				DispatchPolicy:         "eligible",
				TargetBudgetCents:      1200,
				MaxParallelExperiments: 2,
			},
		},
		map[string]any{"winner_version_id": "v1"},
		map[string]any{"precision_at_top_decile": 0.72, "confidence_calibration_error": 0.11},
		map[string]any{"convergence_rate": 0.58},
		map[string]any{"hit_rate": 0.67},
	)

	if rollup.QualityScore <= 0 || rollup.QualityScore > 1 {
		t.Fatalf("expected bounded quality score, got %.3f", rollup.QualityScore)
	}
	if rollup.CalibrationConfidence <= 0 || rollup.CalibrationConfidence > 1 {
		t.Fatalf("expected bounded calibration confidence, got %.3f", rollup.CalibrationConfidence)
	}
	if rollup.OutcomeMomentum <= 0 || rollup.OutcomeMomentum > 1 {
		t.Fatalf("expected bounded outcome momentum, got %.3f", rollup.OutcomeMomentum)
	}

	var hint map[string]any
	if err := json.Unmarshal(rollup.AllocationHintJSON, &hint); err != nil {
		t.Fatalf("unmarshal allocation hint: %v", err)
	}
	if hint["recommended_queue_priority"] == nil {
		t.Fatalf("expected allocation hint to include queue priority: %+v", hint)
	}
}
