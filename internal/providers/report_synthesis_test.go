package providers

import (
	"context"
	"strings"
	"testing"
)

func TestMockAnalysisProviderComposeReportFailedRun(t *testing.T) {
	provider := NewMockAnalysisProvider()

	result, err := provider.ComposeReport(context.Background(), ReportSynthesisRequest{
		ExperimentName:   "Failure Report",
		ExperimentStatus: "failed",
		RunStatus:        "failed",
		FailureSummary:   "process exited with code 2",
		ProviderName:     "modal",
		CostSource:       "modal_resource_estimate",
	})
	if err != nil {
		t.Fatalf("ComposeReport returned error: %v", err)
	}
	if strings.Contains(strings.ToLower(result.Summary), "completed successfully") {
		t.Fatalf("failed report should not claim success: %q", result.Summary)
	}
	if result.Conclusions.Outcome != "failed" {
		t.Fatalf("expected failed outcome, got %+v", result.Conclusions)
	}
	if len(result.OpenQuestions) == 0 || len(result.RecommendedNextSteps) == 0 {
		t.Fatalf("expected questions and next steps, got %+v", result)
	}
}
