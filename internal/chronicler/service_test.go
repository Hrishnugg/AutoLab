package chronicler

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestBuildReportArtifacts(t *testing.T) {
	ctx := context.Background()
	service := NewService(nil, nil, nil)
	metricsJSON, _ := json.Marshal(map[string]any{
		"primary_metric":  0.71,
		"validation_loss": 0.44,
	})

	reportJSON, markdown, summary, conclusions, openQuestions, recommendedNextSteps, err := service.buildReportArtifacts(ctx, research.ChroniclerCandidate{
		ExperimentID:     "experiment-1",
		ProposalID:       "proposal-1",
		ThreadID:         "thread-1",
		ExperimentName:   "Experiment A",
		ExperimentStatus: "succeeded",
		ProposalTitle:    "Proposal A",
		ProposalSummary:  "Proposal summary",
		Hypothesis:       "Test the core claim",
		RunID:            "run-1",
		ProviderName:     "mock",
		ProviderRunID:    "mock-run-1",
		RunStatus:        "succeeded",
		MetricsJSON:      metricsJSON,
		CostCents:        468,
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
	if strings.Contains(markdown, "Engineer V2 Reviewed Workspace") {
		t.Fatalf("legacy report should not include reviewed workspace section: %q", markdown)
	}
}

func TestBuildReportArtifactsIncludesEngineerV2ReviewedContext(t *testing.T) {
	ctx := context.Background()
	service := NewService(nil, nil, nil)
	parentRunID := "authoring-run-1"
	gitSHA := "abc123reviewed"
	iteration := 3
	reviewID := "critic-review-1"
	confidence := 0.91
	sessionID := "engineer-session-1"

	reportJSON, markdown, _, conclusions, _, _, err := service.buildReportArtifacts(ctx, research.ChroniclerCandidate{
		ExperimentID:            "experiment-1",
		ProposalID:              "proposal-1",
		ThreadID:                "thread-1",
		ExperimentName:          "Reviewed Experiment",
		ExperimentStatus:        "succeeded",
		ProposalTitle:           "Proposal A",
		ProposalSummary:         "Proposal summary",
		Hypothesis:              "Test the core claim",
		RunID:                   "full-run-1",
		ParentRunID:             &parentRunID,
		ProviderName:            "modal",
		ProviderRunID:           "modal-run-1",
		RunStatus:               "succeeded",
		MetricsJSON:             []byte(`{"accuracy":0.94}`),
		CostCents:               812,
		GitSHA:                  &gitSHA,
		Iteration:               &iteration,
		WorkspaceURI:            "file:///tmp/reviewed-workspace",
		ProviderMetadataJSON:    []byte(`{"reviewed_workspace":true}`),
		RunConfigJSON:           []byte(`{"command":["python","run_reproduction.py"]}`),
		SourceRunKind:           "engineer2_reviewed_full_run",
		CriticReviewID:          &reviewID,
		CriticVerdict:           "conclusive",
		CriticConfidence:        &confidence,
		CriticReviewedGitSHA:    gitSHA,
		CriticFeedbackJSON:      []byte(`{"summary":"full run satisfies the criteria"}`),
		CriticFlaggedIssuesJSON: []byte(`[{"severity":"minor","message":"note variance"}]`),
		EngineerSessionID:       &sessionID,
	})
	if err != nil {
		t.Fatalf("buildReportArtifacts returned error: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(reportJSON, &payload); err != nil {
		t.Fatalf("unmarshal report JSON: %v", err)
	}
	if payload["source_run_id"] != "full-run-1" || payload["source_run_kind"] != "engineer2_reviewed_full_run" {
		t.Fatalf("report JSON missing reviewed source fields: %#v", payload)
	}
	if payload["parent_authoring_run_id"] != parentRunID || payload["reviewed_git_sha"] != gitSHA || payload["workspace_uri"] != "file:///tmp/reviewed-workspace" {
		t.Fatalf("report JSON missing lineage fields: %#v", payload)
	}
	if payload["iteration"].(float64) != 3 {
		t.Fatalf("report JSON missing iteration: %#v", payload["iteration"])
	}
	criticPayload, ok := payload["critic_review"].(map[string]any)
	if !ok || criticPayload["verdict"] != "conclusive" || criticPayload["reviewed_git_sha"] != gitSHA {
		t.Fatalf("report JSON missing critic payload: %#v", payload["critic_review"])
	}

	var conclusionsPayload map[string]any
	if err := json.Unmarshal(conclusions, &conclusionsPayload); err != nil {
		t.Fatalf("unmarshal conclusions JSON: %v", err)
	}
	if conclusionsPayload["source_run_id"] != "full-run-1" || conclusionsPayload["source_run_kind"] != "engineer2_reviewed_full_run" {
		t.Fatalf("conclusions missing source run fields: %#v", conclusionsPayload)
	}

	for _, expected := range []string{
		"## Engineer V2 Reviewed Workspace",
		"Source Run ID: full-run-1",
		"Parent Authoring Run ID: authoring-run-1",
		"Engineer Iteration: 3",
		"Reviewed Git SHA: abc123reviewed",
		"## Final Critic Verdict",
		"Verdict: conclusive",
		"full run satisfies the criteria",
	} {
		if !strings.Contains(markdown, expected) {
			t.Fatalf("expected markdown to contain %q, got:\n%s", expected, markdown)
		}
	}
}

func TestBuildReportArtifactsForFailedRunDoesNotClaimSuccess(t *testing.T) {
	ctx := context.Background()
	service := NewService(nil, nil, nil)

	reportJSON, markdown, summary, conclusions, openQuestions, recommendedNextSteps, err := service.buildReportArtifacts(ctx, research.ChroniclerCandidate{
		ExperimentID:      "experiment-failed",
		ProposalID:        "proposal-1",
		ThreadID:          "thread-1",
		ExperimentName:    "Failed Experiment",
		ExperimentStatus:  "failed",
		ProposalTitle:     "Proposal A",
		ProposalSummary:   "Proposal summary",
		Hypothesis:        "Test the core claim",
		RunID:             "run-failed",
		ProviderName:      "modal",
		ProviderRunID:     "modal-run-failed",
		RunStatus:         "failed",
		FailureSummary:    "modal process exited with code 2",
		FailureClass:      "execution",
		FailureStage:      "execution",
		RecommendedAction: "inspect_logs",
		MetricsJSON:       []byte(`{}`),
		CostCents:         72,
		CostSource:        "modal_resource_estimate",
	})
	if err != nil {
		t.Fatalf("buildReportArtifacts returned error: %v", err)
	}
	for _, output := range []string{string(reportJSON), markdown, summary, string(conclusions), string(openQuestions), string(recommendedNextSteps)} {
		if strings.Contains(strings.ToLower(output), "completed successfully") {
			t.Fatalf("failed report should not claim success, got %q", output)
		}
	}
	for _, expected := range []string{
		"Run Status: failed",
		"modal process exited with code 2",
		"Recommended Operator Action: inspect_logs",
		"Classify the failure reason",
	} {
		if !strings.Contains(markdown, expected) {
			t.Fatalf("expected markdown to contain %q, got:\n%s", expected, markdown)
		}
	}
}

func TestBuildReportArtifactsUsesComposerSynthesis(t *testing.T) {
	ctx := context.Background()
	service := NewService(nil, nil, nil).WithReportComposer(fakeReportComposer{})

	reportJSON, markdown, summary, conclusions, openQuestions, recommendedNextSteps, err := service.buildReportArtifacts(ctx, research.ChroniclerCandidate{
		ExperimentID:     "experiment-composed",
		ProposalID:       "proposal-1",
		ThreadID:         "thread-1",
		ExperimentName:   "Composed Experiment",
		ExperimentStatus: "succeeded",
		ProposalTitle:    "Proposal A",
		ProposalSummary:  "Proposal summary",
		Hypothesis:       "Test the core claim",
		RunID:            "run-composed",
		ProviderName:     "modal",
		ProviderRunID:    "modal-run-composed",
		RunStatus:        "succeeded",
		MetricsJSON:      []byte(`{"score":0.93}`),
		CostCents:        92,
		CostSource:       "modal_resource_estimate",
	})
	if err != nil {
		t.Fatalf("buildReportArtifacts returned error: %v", err)
	}
	if summary != "provider-composed summary" {
		t.Fatalf("expected composer summary, got %q", summary)
	}
	for _, expected := range []string{
		"provider-composed summary",
		"provider interpretation",
		"What variance source remains?",
		"Draft the follow-up ablation.",
	} {
		if !strings.Contains(markdown, expected) {
			t.Fatalf("expected markdown to contain %q, got:\n%s", expected, markdown)
		}
	}
	if !strings.Contains(string(reportJSON), "provider interpretation") || !strings.Contains(string(conclusions), "provider interpretation") {
		t.Fatalf("expected composed conclusions in report payload, report=%s conclusions=%s", reportJSON, conclusions)
	}
	if !strings.Contains(string(openQuestions), "variance") || !strings.Contains(string(recommendedNextSteps), "ablation") {
		t.Fatalf("expected composed question/step JSON, questions=%s steps=%s", openQuestions, recommendedNextSteps)
	}
}

type fakeReportComposer struct{}

func (fakeReportComposer) ComposeReport(context.Context, providers.ReportSynthesisRequest) (providers.ReportSynthesis, error) {
	return providers.ReportSynthesis{
		Summary: "provider-composed summary",
		Conclusions: providers.ReportConclusions{
			Outcome:        "succeeded",
			Evidence:       "score=0.93",
			Limitations:    "single seed only",
			Interpretation: "provider interpretation",
			CostProvenance: "modal_resource_estimate",
		},
		OpenQuestions:        []string{"What variance source remains?"},
		RecommendedNextSteps: []string{"Draft the follow-up ablation."},
		Call:                 nil,
	}, nil
}
