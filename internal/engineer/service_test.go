package engineer

import (
	"encoding/json"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestEstimateBudgetCents(t *testing.T) {
	smallJSON, _ := json.Marshal(map[string]any{"tier": "small"})
	mediumJSON, _ := json.Marshal(map[string]any{"tier": "medium"})
	largeJSON, _ := json.Marshal(map[string]any{"tier": "large"})

	if got := estimateBudgetCents(smallJSON); got != 1500 {
		t.Fatalf("expected 1500, got %d", got)
	}
	if got := estimateBudgetCents(mediumJSON); got != 4000 {
		t.Fatalf("expected 4000, got %d", got)
	}
	if got := estimateBudgetCents(largeJSON); got != 10000 {
		t.Fatalf("expected 10000, got %d", got)
	}
}

func TestBuildRunArtifacts(t *testing.T) {
	service := NewService(nil, nil, nil, nil, "mock")

	computeEstimateJSON, _ := json.Marshal(map[string]any{"tier": "small"})
	spec, experimentSpec, runConfig, datasetRefs, budget, err := service.buildRunArtifacts(research.EngineerDispatchCandidate{
		ProposalID:          "proposal-1",
		ThreadID:            "thread-1",
		ProposalTitle:       "Proposal title",
		ProposalSummary:     "Proposal summary",
		Hypothesis:          "Hypothesis",
		ComputeEstimateJSON: computeEstimateJSON,
	})
	if err != nil {
		t.Fatalf("buildRunArtifacts returned error: %v", err)
	}
	if spec.TemplateName == "" || len(experimentSpec) == 0 || len(runConfig) == 0 || len(datasetRefs) == 0 {
		t.Fatal("expected populated run artifacts")
	}
	if budget != 1500 {
		t.Fatalf("expected small budget, got %d", budget)
	}
}
