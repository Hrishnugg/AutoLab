package research_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestEngineerSessionLifecycle(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
		MetadataJSON:    []byte(`{"provider":"opencode"}`),
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}

	got, ok, err := db.Store.GetEngineerSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("get engineer session: %v", err)
	}
	if !ok {
		t.Fatal("expected engineer session to exist")
	}
	if got.ExperimentID != experiment.ID || got.Status != "running" {
		t.Fatalf("unexpected engineer session row: %+v", got)
	}

	byExperiment, ok, err := db.Store.GetEngineerSessionByExperiment(ctx, experiment.ID)
	if err != nil {
		t.Fatalf("get engineer session by experiment: %v", err)
	}
	if !ok || byExperiment.ID != session.ID {
		t.Fatalf("unexpected engineer session by experiment: %+v ok=%v", byExperiment, ok)
	}

	if err := db.Store.SetEngineerSessionOpenCodeSessionID(ctx, session.ID, "opencode-session-1"); err != nil {
		t.Fatalf("set opencode session id: %v", err)
	}
	if count, err := db.Store.IncrementEngineerSessionIterationCount(ctx, session.ID); err != nil {
		t.Fatalf("increment engineer iteration count: %v", err)
	} else if count != 1 {
		t.Fatalf("expected iteration count 1, got %d", count)
	}
	if err := db.Store.AddEngineerSessionUsage(ctx, research.AddEngineerSessionUsageParams{
		ID:        session.ID,
		TokensIn:  120,
		TokensOut: 45,
		CostCents: 37,
	}); err != nil {
		t.Fatalf("add engineer session usage: %v", err)
	}
	if err := db.Store.UpdateEngineerSessionDiskPeak(ctx, session.ID, 4096); err != nil {
		t.Fatalf("update engineer session disk peak: %v", err)
	}
	if err := db.Store.TerminateEngineerSession(ctx, research.TerminateEngineerSessionParams{
		ID:             session.ID,
		Status:         "completed",
		TerminalReason: "ready_for_launch",
	}); err != nil {
		t.Fatalf("terminate engineer session: %v", err)
	}

	got, ok, err = db.Store.GetEngineerSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("re-get engineer session: %v", err)
	}
	if !ok {
		t.Fatal("expected engineer session after updates")
	}
	if got.OpencodeSessionID == nil || *got.OpencodeSessionID != "opencode-session-1" {
		t.Fatalf("unexpected opencode session id: %+v", got.OpencodeSessionID)
	}
	if got.IterationCount != 1 || got.TotalTokensIn != 120 || got.TotalTokensOut != 45 || got.TotalCostCents != 37 || got.DiskBytesPeak != 4096 {
		t.Fatalf("unexpected engineer session accounting: %+v", got)
	}
	if got.Status != "completed" || got.TerminalReason != "ready_for_launch" || got.EndedAt == nil {
		t.Fatalf("unexpected engineer session termination state: %+v", got)
	}

	sessions, err := db.Store.ListEngineerSessions(ctx, 10)
	if err != nil {
		t.Fatalf("list engineer sessions: %v", err)
	}
	if len(sessions) == 0 {
		t.Fatal("expected engineer sessions to list at least one row")
	}
}

func TestEngineerSessionOperatorSummaries(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)
	if err := db.Store.SetExperimentWorkspace(ctx, experiment.ID, "/tmp/autolab/thread/experiment", "/tmp/autolab/thread/experiment"); err != nil {
		t.Fatalf("set experiment workspace: %v", err)
	}

	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
		Status:          "running",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	if _, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 1,
		Status:          "reviewed",
		Mode:            "plan",
		CriticVerdict:   "revise",
	}); err != nil {
		t.Fatalf("create iteration 1: %v", err)
	}
	iteration, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 2,
		Status:          "ready_for_review",
		Mode:            "build",
		CriticVerdict:   "launch_full",
	})
	if err != nil {
		t.Fatalf("create iteration 2: %v", err)
	}

	summaries, err := db.Store.ListEngineerSessionSummaries(ctx, research.ListEngineerSessionSummariesParams{
		Status: "running",
		Limit:  200,
	})
	if err != nil {
		t.Fatalf("list engineer session summaries: %v", err)
	}
	if len(summaries) != 1 {
		t.Fatalf("expected 1 running summary, got %d", len(summaries))
	}
	got := summaries[0]
	if got.ID != session.ID || got.ExperimentName != experiment.Name || got.ExperimentStatus != experiment.Status {
		t.Fatalf("unexpected summary identity: %+v", got)
	}
	if got.WorkspacePath == nil || *got.WorkspacePath != "/tmp/autolab/thread/experiment" {
		t.Fatalf("expected workspace path in summary, got %+v", got.WorkspacePath)
	}
	if got.LatestIterationID == nil || *got.LatestIterationID != iteration.ID {
		t.Fatalf("expected latest iteration id %s, got %+v", iteration.ID, got.LatestIterationID)
	}
	if got.LatestIterationNumber == nil || *got.LatestIterationNumber != 2 || got.LatestIterationStatus == nil || *got.LatestIterationStatus != "ready_for_review" {
		t.Fatalf("unexpected latest iteration fields: %+v", got)
	}
	if got.LatestCriticVerdict == nil || *got.LatestCriticVerdict != "launch_full" {
		t.Fatalf("expected latest critic verdict, got %+v", got.LatestCriticVerdict)
	}

	detail, ok, err := db.Store.GetEngineerSessionSummary(ctx, session.ID)
	if err != nil {
		t.Fatalf("get engineer session summary: %v", err)
	}
	if !ok || detail.ID != session.ID || detail.LatestIterationNumber == nil || *detail.LatestIterationNumber != 2 {
		t.Fatalf("unexpected detail summary: %+v ok=%v", detail, ok)
	}
}

func TestEngineerSessionOperatorSummariesFilter(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	runningExperiment := testdb.SeedExperiment(t, ctx, db.Store)
	completedExperiment := testdb.SeedExperiment(t, ctx, db.Store)

	if _, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    runningExperiment.ID,
		OpencodeVersion: "v1.4.11",
		Status:          "running",
	}); err != nil {
		t.Fatalf("create running session: %v", err)
	}
	completed, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    completedExperiment.ID,
		OpencodeVersion: "v1.4.11",
		Status:          "completed",
	})
	if err != nil {
		t.Fatalf("create completed session: %v", err)
	}

	summaries, err := db.Store.ListEngineerSessionSummaries(ctx, research.ListEngineerSessionSummariesParams{
		Status: "completed",
	})
	if err != nil {
		t.Fatalf("list completed summaries: %v", err)
	}
	if len(summaries) != 1 || summaries[0].ID != completed.ID {
		t.Fatalf("expected only completed session, got %+v", summaries)
	}

	_, ok, err := db.Store.GetEngineerSessionSummary(ctx, "00000000-0000-0000-0000-000000000000")
	if err != nil {
		t.Fatalf("get missing summary: %v", err)
	}
	if ok {
		t.Fatal("expected missing summary to return ok=false")
	}
}

func TestEngineerIterationLifecycle(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}

	iteration, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 1,
		Mode:            "plan",
		Scratchpad:      "initial plan",
		MetadataJSON:    []byte(`{"phase":"plan"}`),
	})
	if err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}
	if iteration.Status != "authoring" {
		t.Fatalf("expected authoring iteration status, got %+v", iteration)
	}

	if err := db.Store.MarkEngineerIterationReady(ctx, research.MarkEngineerIterationReadyParams{
		ID:          iteration.ID,
		ReadyGitSHA: "abc123",
		ReadyGitTag: "iter-1-ready",
		Scratchpad:  "ready summary",
	}); err != nil {
		t.Fatalf("mark engineer iteration ready: %v", err)
	}
	if err := db.Store.SetEngineerIterationCriticVerdict(ctx, iteration.ID, "revise"); err != nil {
		t.Fatalf("set engineer iteration critic verdict: %v", err)
	}

	iterations, err := db.Store.ListEngineerIterationsBySession(ctx, session.ID)
	if err != nil {
		t.Fatalf("list engineer iterations: %v", err)
	}
	if len(iterations) != 1 {
		t.Fatalf("expected 1 engineer iteration, got %d", len(iterations))
	}
	got := iterations[0]
	if got.ReadyGitSHA == nil || *got.ReadyGitSHA != "abc123" || got.ReadyGitTag == nil || *got.ReadyGitTag != "iter-1-ready" {
		t.Fatalf("unexpected ready git metadata: %+v", got)
	}
	if got.Scratchpad != "ready summary" {
		t.Fatalf("expected scratchpad to persist ready summary, got %+v", got)
	}
	if got.CriticVerdict != "revise" || got.Status != "reviewed" || got.ReadyAt == nil {
		t.Fatalf("unexpected iteration review state: %+v", got)
	}
}

func TestTerminateEngineerIterationAndStartWorkflowRun(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	run, err := db.Store.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind: "engineer_iteration",
		TargetKind:   "experiment",
		TargetID:     &experiment.ID,
	})
	if err != nil {
		t.Fatalf("create workflow run: %v", err)
	}
	if err := db.Store.StartWorkflowRun(ctx, run.ID); err != nil {
		t.Fatalf("start workflow run: %v", err)
	}

	startedRun, ok, err := db.Store.GetWorkflowRun(ctx, run.ID)
	if err != nil {
		t.Fatalf("get workflow run: %v", err)
	}
	if !ok || startedRun.Status != "running" || startedRun.StartedAt == nil {
		t.Fatalf("unexpected started workflow run: %+v ok=%v", startedRun, ok)
	}

	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	iteration, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		WorkflowRunID:   &run.ID,
		IterationNumber: 1,
		Mode:            "build",
	})
	if err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}

	endedAt := time.Now().UTC()
	if err := db.Store.TerminateEngineerIteration(ctx, iteration.ID, &endedAt); err != nil {
		t.Fatalf("terminate engineer iteration: %v", err)
	}

	iterations, err := db.Store.ListEngineerIterationsBySession(ctx, session.ID)
	if err != nil {
		t.Fatalf("list engineer iterations: %v", err)
	}
	if len(iterations) != 1 {
		t.Fatalf("expected 1 engineer iteration, got %d", len(iterations))
	}
	if iterations[0].Status != "terminal" || iterations[0].EndedAt == nil {
		t.Fatalf("unexpected terminated iteration: %+v", iterations[0])
	}
}

func TestCriticReviewLifecycle(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	iteration, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 1,
		Mode:            "build",
	})
	if err != nil {
		t.Fatalf("create engineer iteration: %v", err)
	}

	review, err := db.Store.CreateCriticReview(ctx, research.CreateCriticReviewParams{
		IterationID:       iteration.ID,
		ReviewedGitSHA:    "deadbeef",
		ReviewStage:       "pre_launch",
		Verdict:           "launch_full",
		FeedbackJSON:      []byte(`{"summary":"good to go"}`),
		Confidence:        0.91,
		FlaggedIssuesJSON: []byte(`[]`),
	})
	if err != nil {
		t.Fatalf("create critic review: %v", err)
	}
	if review.Verdict != "launch_full" {
		t.Fatalf("unexpected critic review: %+v", review)
	}

	reviews, err := db.Store.ListCriticReviewsByIteration(ctx, iteration.ID)
	if err != nil {
		t.Fatalf("list critic reviews: %v", err)
	}
	if len(reviews) != 1 {
		t.Fatalf("expected 1 critic review, got %d", len(reviews))
	}
	if reviews[0].ReviewedGitSHA != "deadbeef" || reviews[0].Confidence != 0.91 {
		t.Fatalf("unexpected listed critic review: %+v", reviews[0])
	}
}

func TestExperimentWorkspaceAndGitMetadataSetters(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	if err := db.Store.SetExperimentWorkspace(ctx, experiment.ID, "/tmp/autolab/exp-1", "/tmp/autolab/exp-1"); err != nil {
		t.Fatalf("set experiment workspace: %v", err)
	}

	run, err := db.Store.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:         experiment.ID,
		ProviderName:         "local_python",
		ProviderRunID:        "run-1",
		RunStatus:            "queued",
		CodeRef:              "refs/heads/main",
		DatasetRefsJSON:      []byte(`[]`),
		EnvironmentRef:       "local",
		Seed:                 7,
		RunConfigJSON:        []byte(`{"batch_size":8}`),
		WorkspaceURI:         "file:///tmp/autolab/exp-1",
		ProviderMetadataJSON: []byte(`{"seed":"testdb"}`),
	})
	if err != nil {
		t.Fatalf("create experiment run: %v", err)
	}
	if err := db.Store.SetExperimentRunGitMetadata(ctx, run.ID, "cafebabe", 2); err != nil {
		t.Fatalf("set experiment run git metadata: %v", err)
	}

	detail, err := db.Store.GetExperimentDetail(ctx, experiment.ID)
	if err != nil {
		t.Fatalf("get experiment detail: %v", err)
	}
	if detail.Experiment.WorkspacePath == nil || *detail.Experiment.WorkspacePath != "/tmp/autolab/exp-1" {
		t.Fatalf("workspace_path mismatch: %+v", detail.Experiment.WorkspacePath)
	}
	if detail.Experiment.WorkspaceGitRoot == nil || *detail.Experiment.WorkspaceGitRoot != "/tmp/autolab/exp-1" {
		t.Fatalf("workspace_git_root mismatch: %+v", detail.Experiment.WorkspaceGitRoot)
	}
	if len(detail.Runs) != 1 {
		t.Fatalf("expected one run, got %d", len(detail.Runs))
	}
	if detail.Runs[0].GitSHA == nil || *detail.Runs[0].GitSHA != "cafebabe" || detail.Runs[0].Iteration == nil || *detail.Runs[0].Iteration != 2 {
		t.Fatalf("unexpected run git metadata: %+v", detail.Runs[0])
	}
}

func TestSetProposalSuccessCriteria(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	proposal := testdb.SeedProposal(t, ctx, db.Store)

	payload := []byte(`{"human_readable":["beat baseline"],"criteria":[{"name":"val_accuracy","threshold":0.72,"direction":"gte"}]}`)
	if err := db.Store.SetProposalSuccessCriteria(ctx, proposal.ID, payload); err != nil {
		t.Fatalf("set proposal success criteria: %v", err)
	}

	got, ok, err := db.Store.GetPlanningProposal(ctx, proposal.ID)
	if err != nil {
		t.Fatalf("get planning proposal: %v", err)
	}
	if !ok {
		t.Fatal("expected proposal to exist")
	}

	var parsed struct {
		HumanReadable []string `json:"human_readable"`
		Criteria      []struct {
			Name string `json:"name"`
		} `json:"criteria"`
	}
	if err := json.Unmarshal(got.SuccessCriteriaJSON, &parsed); err != nil {
		t.Fatalf("unmarshal success criteria payload: %v", err)
	}
	if len(parsed.HumanReadable) != 1 || parsed.HumanReadable[0] != "beat baseline" {
		t.Fatalf("unexpected human_readable criteria: %+v", parsed.HumanReadable)
	}
	if len(parsed.Criteria) != 1 || parsed.Criteria[0].Name != "val_accuracy" {
		t.Fatalf("unexpected structured criteria: %+v", parsed.Criteria)
	}
}
