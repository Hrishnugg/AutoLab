package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Hrishnugg/AutoLab/internal/chronicler"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
)

func TestEngineer2ChroniclerHandoffReportsReviewedFullRun(t *testing.T) {
	if os.Getenv("AUTOLAB_RUN_DB_INTEGRATION") == "" {
		t.Skip("set AUTOLAB_RUN_DB_INTEGRATION=1 to run the database-backed Engineer v2 Chronicler handoff test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	env := newIntegrationDB(t, ctx)
	t.Cleanup(func() {
		env.Close(context.Background())
	})

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	artifactStore := storage.NewLocalStore(env.artifactsDir)
	chroniclerService := chronicler.NewService(logger, env.store, artifactStore)

	researchItemID := seedResearchItem(t, ctx, env.pool)
	thread, _, err := env.store.EnsureThreadForResearchItem(ctx, research.EnsureThreadForResearchItemParams{
		ResearchItemID: researchItemID,
		Slug:           "engineer2-handoff-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8],
		Title:          "Engineer v2 Chronicler Handoff Thread",
		Goal:           "Validate that Chronicler reports from the reviewed full run.",
		Priority:       5,
		Domain:         "ml",
		OwnerKind:      "architect",
		OwnerRef:       "engineer2-chronicler-handoff",
		MetadataJSON:   json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("ensure thread: %v", err)
	}
	proposal, _, err := env.store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             thread.ID,
		SourceResearchItemID: researchItemID,
		Title:                "Engineer v2 Handoff Proposal",
		Summary:              "Proposal used to validate reviewed-workspace report selection.",
		Hypothesis:           "Chronicler should report from the full provider run, not the authoring anchor.",
		ExecutionPlanJSON:    json.RawMessage(`{"phases":["author","launch_full"]}`),
		BaselinesJSON:        json.RawMessage(`[]`),
		EvaluationPlanJSON:   json.RawMessage(`{"success_criteria":["report full run metrics"]}`),
		ComputeEstimateJSON:  json.RawMessage(`{"tier":"small","execution_mode":"local_python"}`),
		RiskAssessmentJSON:   json.RawMessage(`{"risks":[]}`),
		Status:               "approved",
		CreatedBy:            "integration",
	})
	if err != nil {
		t.Fatalf("create proposal: %v", err)
	}
	experiment, _, err := env.store.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:     proposal.ID,
		ThreadID:       thread.ID,
		ExperimentKind: "primary",
		Name:           "Engineer v2 Handoff Experiment",
		Objective:      "Publish a report from the reviewed full run.",
		TemplateName:   "engineer2_reviewed_workspace",
		SpecJSON:       json.RawMessage(`{"seed":"engineer2_handoff"}`),
		Status:         "queued",
		BudgetCents:    1000,
	})
	if err != nil {
		t.Fatalf("ensure experiment: %v", err)
	}

	authoringRun, err := env.store.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:         experiment.ID,
		ProviderName:         "engineer2",
		ProviderRunID:        "engineer2-authoring-handoff",
		RunStatus:            "running",
		CodeRef:              "refs/heads/main",
		DatasetRefsJSON:      json.RawMessage(`[]`),
		EnvironmentRef:       "engineer2",
		Seed:                 42,
		RunConfigJSON:        json.RawMessage(`{"authoring":true}`),
		WorkspaceURI:         "file:///tmp/engineer2-authoring",
		ProviderMetadataJSON: json.RawMessage(`{"authoring_run":true}`),
	})
	if err != nil {
		t.Fatalf("create authoring run: %v", err)
	}
	fullRun, err := env.store.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:         experiment.ID,
		ParentRunID:          &authoringRun.ID,
		ProviderName:         "local_python",
		ProviderRunID:        "local-reviewed-full-run",
		RunStatus:            "running",
		CodeRef:              "abc123reviewed",
		DatasetRefsJSON:      json.RawMessage(`["reviewed-engineer-workspace"]`),
		EnvironmentRef:       "local_python",
		Seed:                 42,
		RunConfigJSON:        json.RawMessage(`{"command":["python","run_reproduction.py"],"reviewed_git_sha":"abc123reviewed","iteration":1}`),
		WorkspaceURI:         "file:///tmp/engineer2-reviewed-workspace",
		ProviderMetadataJSON: json.RawMessage(`{"reviewed_workspace":true}`),
	})
	if err != nil {
		t.Fatalf("create full run: %v", err)
	}
	finishedAt := time.Now().UTC()
	if err := env.store.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
		ExperimentID:         experiment.ID,
		RunID:                fullRun.ID,
		Status:               "succeeded",
		MetricsJSON:          json.RawMessage(`{"accuracy":0.97,"source":"full_run"}`),
		CostCents:            912,
		StartedAt:            &finishedAt,
		FinishedAt:           &finishedAt,
		ProviderMetadataJSON: json.RawMessage(`{"reviewed_workspace":true,"critic_verdict":"launch_full"}`),
	}); err != nil {
		t.Fatalf("sync full run: %v", err)
	}
	if err := env.store.SetExperimentRunGitMetadata(ctx, fullRun.ID, "abc123reviewed", 1); err != nil {
		t.Fatalf("set full run git metadata: %v", err)
	}
	if err := env.store.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
		ExperimentID:         experiment.ID,
		RunID:                authoringRun.ID,
		Status:               "succeeded",
		MetricsJSON:          json.RawMessage(`{}`),
		CostCents:            0,
		StartedAt:            &finishedAt,
		FinishedAt:           &finishedAt,
		ProviderMetadataJSON: json.RawMessage(`{"authoring_run":true}`),
	}); err != nil {
		t.Fatalf("sync authoring run: %v", err)
	}

	session, err := env.store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
		MetadataJSON:    json.RawMessage(`{"seed":"engineer2_handoff"}`),
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	iteration, err := env.store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 1,
		Status:          "reviewed",
		Mode:            "build",
		MetadataJSON:    json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}
	targetID := fullRun.ID
	workflowRun, err := env.store.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind:     "critic_review",
		TargetKind:       "experiment_run",
		TargetID:         &targetID,
		InputPayloadJSON: json.RawMessage(`{"review_stage":"post_run"}`),
	})
	if err != nil {
		t.Fatalf("create critic workflow run: %v", err)
	}
	if _, err := env.store.CreateCriticReview(ctx, research.CreateCriticReviewParams{
		IterationID:       iteration.ID,
		WorkflowRunID:     &workflowRun.ID,
		ReviewedGitSHA:    "abc123reviewed",
		ReviewStage:       "post_run",
		Verdict:           "conclusive",
		Confidence:        0.93,
		FeedbackJSON:      json.RawMessage(`{"summary":"full run is conclusive"}`),
		FlaggedIssuesJSON: json.RawMessage(`[]`),
	}); err != nil {
		t.Fatalf("create critic review: %v", err)
	}

	result, err := chroniclerService.Run(ctx, chronicler.RunRequest{Limit: 1})
	if err != nil {
		t.Fatalf("chronicler run: %v", err)
	}
	if result.Drafted != 1 || len(result.ReportIDs) != 1 {
		t.Fatalf("expected one drafted report, got %+v", result)
	}
	if _, err := chroniclerService.PublishReport(ctx, result.ReportIDs[0]); err != nil {
		t.Fatalf("publish report: %v", err)
	}
	reports, err := env.store.ListReports(ctx, research.ListReportsParams{ExperimentID: experiment.ID, Status: "published", Limit: 5})
	if err != nil {
		t.Fatalf("list reports: %v", err)
	}
	if len(reports) != 1 {
		t.Fatalf("expected one report row, got %+v", reports)
	}
	markdown, _, err := artifactStore.ReadURI(ctx, reports[0].StorageURI)
	if err != nil {
		t.Fatalf("read report markdown: %v", err)
	}
	markdownText := string(markdown)
	if !strings.Contains(markdownText, "Source Run ID: "+fullRun.ID) ||
		!strings.Contains(markdownText, "Parent Authoring Run ID: "+authoringRun.ID) ||
		!strings.Contains(markdownText, "Reviewed Git SHA: abc123reviewed") ||
		strings.Contains(markdownText, "Provider Run ID: engineer2-authoring-handoff") {
		t.Fatalf("report markdown used wrong run source:\n%s", markdownText)
	}

	artifacts, _, err := env.store.ListArtifacts(ctx, research.ListArtifactsParams{
		OwnerKind:    "report",
		OwnerID:      reports[0].ID,
		ArtifactKind: "report_json",
		Limit:        5,
	})
	if err != nil {
		t.Fatalf("list report artifacts: %v", err)
	}
	if len(artifacts) != 1 {
		t.Fatalf("expected report_json artifact, got %+v", artifacts)
	}
	reportJSON, _, err := artifactStore.ReadURI(ctx, artifacts[0].StorageURI)
	if err != nil {
		t.Fatalf("read report JSON: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(reportJSON, &payload); err != nil {
		t.Fatalf("unmarshal report JSON: %v", err)
	}
	if payload["source_run_id"] != fullRun.ID || payload["provider_run_id"] != "local-reviewed-full-run" {
		t.Fatalf("report JSON used wrong run source: %#v", payload)
	}
	if payload["source_run_kind"] != "engineer2_reviewed_full_run" || payload["parent_authoring_run_id"] != authoringRun.ID {
		t.Fatalf("report JSON missing reviewed lineage: %#v", payload)
	}
}
