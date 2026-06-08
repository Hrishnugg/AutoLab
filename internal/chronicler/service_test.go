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
	if strings.Contains(markdown, "Engineer V2 Reviewed Workspace") {
		t.Fatalf("legacy report should not include reviewed workspace section: %q", markdown)
	}
}

func TestBuildReportArtifactsIncludesEngineerV2ReviewedContext(t *testing.T) {
	service := NewService(nil, nil, nil)
	parentRunID := "authoring-run-1"
	gitSHA := "abc123reviewed"
	iteration := 3
	reviewID := "critic-review-1"
	confidence := 0.91
	sessionID := "engineer-session-1"

	reportJSON, markdown, _, conclusions, _, _, err := service.buildReportArtifacts(research.ChroniclerCandidate{
		ExperimentID:            "experiment-1",
		ProposalID:              "proposal-1",
		ThreadID:                "thread-1",
		ExperimentName:          "Reviewed Experiment",
		ProposalTitle:           "Proposal A",
		ProposalSummary:         "Proposal summary",
		Hypothesis:              "Test the core claim",
		RunID:                   "full-run-1",
		ParentRunID:             &parentRunID,
		ProviderName:            "modal",
		ProviderRunID:           "modal-run-1",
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
