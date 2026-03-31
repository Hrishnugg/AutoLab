package chronicler

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestBuildReportArtifacts(t *testing.T) {
	service := NewService(nil, nil, nil)
	metricsJSON, _ := json.Marshal(map[string]any{
		"primary_metric":  0.71,
		"validation_loss": 0.44,
	})

	reportJSON, markdown, summary, conclusions, openQuestions, recommendedNextSteps, err := service.buildReportArtifacts(research.ChroniclerCandidate{
		ExperimentID:    "experiment-1",
		ProposalID:      "proposal-1",
		ThreadID:        "thread-1",
		ExperimentName:  "Experiment A",
		ProposalTitle:   "Proposal A",
		ProposalSummary: "Proposal summary",
		Hypothesis:      "Test the core claim",
		RunID:           "run-1",
		ProviderName:    "mock",
		ProviderRunID:   "mock-run-1",
		MetricsJSON:     metricsJSON,
		CostCents:       468,
	})
	if err != nil {
		t.Fatalf("buildReportArtifacts returned error: %v", err)
	}
	if len(reportJSON) == 0 || len(conclusions) == 0 || len(openQuestions) == 0 || len(recommendedNextSteps) == 0 {
		t.Fatal("expected serialized report outputs")
	}
	if !strings.Contains(markdown, "primary_metric") {
		t.Fatalf("expected markdown to include metrics, got %q", markdown)
	}
	if !strings.Contains(summary, "468 cents") {
		t.Fatalf("expected summary to include cost, got %q", summary)
	}
}
