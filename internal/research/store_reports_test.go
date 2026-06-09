package research_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestListChroniclerCandidatesPrefersReviewedFullRunAndSurfacesCriticContext(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	authoring := createReportTestRun(t, ctx, db.Store, experiment.ID, nil, "engineer2", "engineer2-authoring", "running", `{}`)
	full := createReportTestRun(t, ctx, db.Store, experiment.ID, &authoring.ID, "modal", "modal-reviewed", "running", `{"reviewed_workspace":true}`)
	legacy := createReportTestRun(t, ctx, db.Store, experiment.ID, nil, "local_python", "local-legacy", "running", `{}`)

	syncReportTestRun(t, ctx, db.Store, experiment.ID, full.ID, "succeeded", `{"accuracy":0.92}`, 321, `{"reviewed_workspace":true,"critic_verdict":"launch_full"}`)
	if err := db.Store.SetExperimentRunGitMetadata(ctx, full.ID, "abc123reviewed", 2); err != nil {
		t.Fatalf("set reviewed full run git metadata: %v", err)
	}
	syncReportTestRun(t, ctx, db.Store, experiment.ID, legacy.ID, "succeeded", `{"accuracy":0.12}`, 111, `{}`)
	syncReportTestRun(t, ctx, db.Store, experiment.ID, authoring.ID, "succeeded", `{}`, 0, `{"authoring_run":true}`)

	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
		MetadataJSON:    []byte(`{"seed":"chronicler_candidate"}`),
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	iteration, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 2,
		Status:          "reviewed",
		Mode:            "build",
		MetadataJSON:    []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}
	targetID := full.ID
	workflowRun, err := db.Store.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind: "critic_review",
		TargetKind:   "experiment_run",
		TargetID:     &targetID,
		InputPayloadJSON: []byte(`{
			"review_stage":"post_run",
			"engineer_session_id":"` + session.ID + `"
		}`),
	})
	if err != nil {
		t.Fatalf("create critic workflow run: %v", err)
	}
	review, err := db.Store.CreateCriticReview(ctx, research.CreateCriticReviewParams{
		IterationID:       iteration.ID,
		WorkflowRunID:     &workflowRun.ID,
		ReviewedGitSHA:    "abc123reviewed",
		ReviewStage:       "post_run",
		Verdict:           "conclusive",
		Confidence:        0.88,
		FeedbackJSON:      []byte(`{"summary":"full run confirms the criterion"}`),
		FlaggedIssuesJSON: []byte(`[{"severity":"minor","message":"document seed handling"}]`),
	})
	if err != nil {
		t.Fatalf("create critic review: %v", err)
	}

	candidates, err := db.Store.ListChroniclerCandidates(ctx, 10)
	if err != nil {
		t.Fatalf("list chronicler candidates: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("expected one chronicler candidate, got %+v", candidates)
	}
	got := candidates[0]
	if got.RunID != full.ID || got.ProviderName != "modal" || got.ProviderRunID != "modal-reviewed" {
		t.Fatalf("expected reviewed full run candidate, got %+v", got)
	}
	if got.ParentRunID == nil || *got.ParentRunID != authoring.ID {
		t.Fatalf("expected parent authoring run id %s, got %+v", authoring.ID, got.ParentRunID)
	}
	if got.GitSHA == nil || *got.GitSHA != "abc123reviewed" || got.Iteration == nil || *got.Iteration != 2 {
		t.Fatalf("expected reviewed git metadata, got sha=%+v iteration=%+v", got.GitSHA, got.Iteration)
	}
	if got.SourceRunKind != "engineer2_reviewed_full_run" {
		t.Fatalf("expected reviewed source kind, got %q", got.SourceRunKind)
	}
	if got.CriticReviewID == nil || *got.CriticReviewID != review.ID || got.CriticVerdict != "conclusive" {
		t.Fatalf("expected final critic context, got %+v", got)
	}
	if got.CriticConfidence == nil || *got.CriticConfidence != 0.88 || got.EngineerSessionID == nil || *got.EngineerSessionID != session.ID {
		t.Fatalf("expected critic confidence/session, got confidence=%+v session=%+v", got.CriticConfidence, got.EngineerSessionID)
	}
	if !strings.Contains(string(got.CriticFeedbackJSON), "confirms") || !strings.Contains(string(got.CriticFlaggedIssuesJSON), "document seed") {
		t.Fatalf("expected critic payload JSON, got feedback=%s issues=%s", got.CriticFeedbackJSON, got.CriticFlaggedIssuesJSON)
	}
}

func TestListChroniclerCandidatesSkipsEngineer2AuthoringOnly(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	authoring := createReportTestRun(t, ctx, db.Store, experiment.ID, nil, "engineer2", "engineer2-authoring", "running", `{}`)
	syncReportTestRun(t, ctx, db.Store, experiment.ID, authoring.ID, "succeeded", `{}`, 0, `{"authoring_run":true}`)

	candidates, err := db.Store.ListChroniclerCandidates(ctx, 10)
	if err != nil {
		t.Fatalf("list chronicler candidates: %v", err)
	}
	if len(candidates) != 0 {
		t.Fatalf("expected no candidate for authoring-only run, got %+v", candidates)
	}
}

func TestListChroniclerCandidatesLegacyProviderRunStillWorks(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	run := createReportTestRun(t, ctx, db.Store, experiment.ID, nil, "local_python", "legacy-provider-run", "running", `{}`)
	syncReportTestRun(t, ctx, db.Store, experiment.ID, run.ID, "succeeded", `{"score":0.73}`, 45, `{}`)

	candidates, err := db.Store.ListChroniclerCandidates(ctx, 10)
	if err != nil {
		t.Fatalf("list chronicler candidates: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("expected one legacy candidate, got %+v", candidates)
	}
	got := candidates[0]
	if got.RunID != run.ID || got.SourceRunKind != "provider_run" || got.CriticReviewID != nil {
		t.Fatalf("unexpected legacy candidate: %+v", got)
	}
}

func TestListChroniclerCandidatesIncludesFailedTerminalRuns(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	run := createReportTestRun(t, ctx, db.Store, experiment.ID, nil, "modal", "failed-provider-run", "running", `{}`)
	syncReportTestRunWithFailure(t, ctx, db.Store, experiment.ID, run.ID, "failed", "modal process exited with code 2", "execution", "execution", true, "inspect_logs")

	candidates, err := db.Store.ListChroniclerCandidates(ctx, 10)
	if err != nil {
		t.Fatalf("list chronicler candidates: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("expected one failed-run candidate, got %+v", candidates)
	}
	got := candidates[0]
	if got.RunID != run.ID || got.RunStatus != "failed" || got.ExperimentStatus != "failed" {
		t.Fatalf("expected failed run candidate, got %+v", got)
	}
	if got.FailureSummary != "modal process exited with code 2" || got.FailureClass != "execution" || got.FailureStage != "execution" || !got.Retryable || got.RecommendedAction != "inspect_logs" {
		t.Fatalf("expected failure diagnostics, got %+v", got)
	}
}

func TestCreateReportDraftThenPublish(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	proposalID := experiment.ProposalID
	experimentID := experiment.ID
	report, created, err := db.Store.CreateReport(ctx, research.CreateReportParams{
		ThreadID:                 experiment.ThreadID,
		ProposalID:               &proposalID,
		ExperimentID:             &experimentID,
		Title:                    "Draft report",
		Summary:                  "Needs operator review.",
		ConclusionsJSON:          []byte(`{"outcome":"failed"}`),
		OpenQuestionsJSON:        []byte(`["what failed?"]`),
		RecommendedNextStepsJSON: []byte(`["inspect logs"]`),
		StorageURI:               "file:///tmp/report.md",
		Status:                   "draft",
	})
	if err != nil {
		t.Fatalf("create report: %v", err)
	}
	if !created || report.Status != "draft" {
		t.Fatalf("expected created draft report, created=%t report=%+v", created, report)
	}

	published, err := db.Store.PublishReport(ctx, report.ID)
	if err != nil {
		t.Fatalf("publish report: %v", err)
	}
	if published.ID != report.ID || published.Status != "published" {
		t.Fatalf("expected published report, got %+v", published)
	}

	reports, err := db.Store.ListPublishedReports(ctx, 10)
	if err != nil {
		t.Fatalf("list published reports: %v", err)
	}
	if len(reports) != 1 || reports[0].ID != report.ID {
		t.Fatalf("expected published report in published list, got %+v", reports)
	}
}

func createReportTestRun(t *testing.T, ctx context.Context, store *research.Store, experimentID string, parentRunID *string, providerName, providerRunID, status, metadata string) research.ExperimentRun {
	t.Helper()
	run, err := store.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:         experimentID,
		ParentRunID:          parentRunID,
		ProviderName:         providerName,
		ProviderRunID:        providerRunID,
		RunStatus:            status,
		CodeRef:              "refs/heads/main",
		DatasetRefsJSON:      []byte(`[]`),
		EnvironmentRef:       providerName,
		Seed:                 42,
		RunConfigJSON:        []byte(`{"command":["python","run.py"]}`),
		WorkspaceURI:         "file:///tmp/" + providerRunID,
		ProviderMetadataJSON: json.RawMessage(metadata),
	})
	if err != nil {
		t.Fatalf("create experiment run %s: %v", providerRunID, err)
	}
	time.Sleep(time.Millisecond)
	return run
}

func syncReportTestRunWithFailure(t *testing.T, ctx context.Context, store *research.Store, experimentID, runID, status, summary, class, stage string, retryable bool, recommendedAction string) {
	t.Helper()
	now := time.Now().UTC()
	if err := store.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
		ExperimentID:              experimentID,
		RunID:                     runID,
		Status:                    status,
		MetricsJSON:               json.RawMessage(`{}`),
		CostCents:                 13,
		CostSource:                "modal_resource_estimate",
		StartedAt:                 &now,
		FinishedAt:                &now,
		FailureSummary:            summary,
		FailureClass:              class,
		FailureStage:              stage,
		Retryable:                 retryable,
		RecommendedOperatorAction: recommendedAction,
		ProviderMetadataJSON:      json.RawMessage(`{}`),
	}); err != nil {
		t.Fatalf("sync failed experiment run %s: %v", runID, err)
	}
	time.Sleep(time.Millisecond)
}

func syncReportTestRun(t *testing.T, ctx context.Context, store *research.Store, experimentID, runID, status, metrics string, costCents int64, metadata string) {
	t.Helper()
	now := time.Now().UTC()
	if err := store.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
		ExperimentID:         experimentID,
		RunID:                runID,
		Status:               status,
		MetricsJSON:          json.RawMessage(metrics),
		CostCents:            costCents,
		StartedAt:            &now,
		FinishedAt:           &now,
		ProviderMetadataJSON: json.RawMessage(metadata),
	}); err != nil {
		t.Fatalf("sync experiment run %s: %v", runID, err)
	}
	time.Sleep(time.Millisecond)
}
