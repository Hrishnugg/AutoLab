package research_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestGetEngineerSessionContext(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)

	externalID := "engineer-session-context-" + uuid.NewString()
	itemID, err := db.Store.UpsertObservedResearchItemWithDocument(ctx,
		research.UpsertResearchItemParams{
			Kind:         "paper",
			Source:       "semantic_scholar",
			ExternalID:   externalID,
			CanonicalKey: "canonical:" + externalID,
			Title:        "Engineer MCP Context Paper",
			Summary:      "Paper used for engineer MCP session-context tests.",
			CanonicalURL: "https://github.com/example/session-context-paper",
			Status:       "threaded",
			Domain:       "ai_ml",
			Subdomain:    "agents",
			AuthorsJSON:  []byte(`["Ada Lovelace"]`),
			TagsJSON:     []byte(`["engineer","mcp"]`),
			MetadataJSON: []byte(`{"github_repo":"https://github.com/example/context-repo.git"}`),
		},
		research.UpsertSourceDocumentParams{
			ContentType:   "full_text",
			StorageURI:    "memory://" + externalID,
			ExtractedText: "Engineer MCP context full text.",
			MetadataJSON:  []byte(`{"seed":"engineer_mcp"}`),
		},
		research.UpsertResearchObservationParams{
			Source:       "github",
			ExternalID:   externalID + "-obs",
			Kind:         "paper",
			CanonicalKey: "canonical:" + externalID + ":obs",
			Title:        "Engineer MCP Observation",
			Summary:      "Observation metadata for engineer MCP tests.",
			CanonicalURL: "https://example.com/" + externalID + "/obs",
			AuthorsJSON:  []byte(`["Grace Hopper"]`),
			TagsJSON:     []byte(`["engineer"]`),
			MetadataJSON: []byte(`{"repo_links":["https://github.com/example/observation-repo"]}`),
		},
	)
	if err != nil {
		t.Fatalf("seed observed research item: %v", err)
	}

	thread, _, err := db.Store.EnsureThreadForResearchItem(ctx, research.EnsureThreadForResearchItemParams{
		ResearchItemID: itemID,
		Slug:           "thread-" + externalID[:8],
		Title:          "Engineer MCP Thread",
		Goal:           "Exercise engineer session context reads.",
		Priority:       75,
		Domain:         "ai_ml",
		OwnerKind:      "architect",
		OwnerRef:       "testdb",
		MetadataJSON:   []byte(`{"seed":"engineer_mcp"}`),
	})
	if err != nil {
		t.Fatalf("ensure thread: %v", err)
	}

	proposal, _, err := db.Store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             thread.ID,
		SourceResearchItemID: itemID,
		Title:                "Engineer MCP Proposal",
		Summary:              "Proposal used to seed engineer MCP reads.",
		Hypothesis:           "Session context should carry proposal and source fields.",
		ExecutionPlanJSON:    []byte(`{"phases":["plan","build"]}`),
		BaselinesJSON:        []byte(`[]`),
		EvaluationPlanJSON:   []byte(`{"success_criteria":["pass"]}`),
		ComputeEstimateJSON:  []byte(`{"tier":"small"}`),
		RiskAssessmentJSON:   []byte(`{"risks":["none"]}`),
		Status:               "draft",
		CreatedBy:            "testdb",
	})
	if err != nil {
		t.Fatalf("create proposal: %v", err)
	}
	if err := db.Store.SetProposalSuccessCriteria(ctx, proposal.ID, []byte(`{"human_readable":["pass"],"criteria":[{"name":"accuracy","threshold":0.7,"direction":"gte"}]}`)); err != nil {
		t.Fatalf("set proposal success criteria: %v", err)
	}

	experiment, _, err := db.Store.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:     proposal.ID,
		ThreadID:       thread.ID,
		ExperimentKind: "primary",
		Name:           "Engineer MCP Experiment",
		Objective:      "Exercise engineer session context reads.",
		TemplateName:   "seed-template",
		SpecJSON:       []byte(`{"seed":"engineer_mcp"}`),
		Status:         "queued",
		BudgetCents:    500,
	})
	if err != nil {
		t.Fatalf("ensure experiment: %v", err)
	}
	if err := db.Store.SetExperimentWorkspace(ctx, experiment.ID, "/tmp/autolab/thread/exp", "/tmp/autolab/thread/exp"); err != nil {
		t.Fatalf("set experiment workspace: %v", err)
	}

	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}

	item, ok, err := db.Store.GetEngineerSessionContext(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetEngineerSessionContext returned error: %v", err)
	}
	if !ok {
		t.Fatal("expected engineer session context")
	}
	if item.SessionID != session.ID || item.ExperimentID != experiment.ID || item.ProposalID != proposal.ID || item.ThreadID != thread.ID {
		t.Fatalf("unexpected engineer session linkage: %+v", item)
	}
	if item.WorkspacePath == nil || *item.WorkspacePath != "/tmp/autolab/thread/exp" {
		t.Fatalf("unexpected workspace path: %+v", item.WorkspacePath)
	}
	if item.ProposalTitle != "Engineer MCP Proposal" || item.Hypothesis == "" {
		t.Fatalf("unexpected proposal fields: %+v", item)
	}
	if item.SourceTitle != "Engineer MCP Context Paper" || item.CanonicalURL != "https://github.com/example/session-context-paper" {
		t.Fatalf("unexpected source fields: %+v", item)
	}
	if len(item.ObservationMetadata) != 1 {
		t.Fatalf("expected one observation metadata entry, got %d", len(item.ObservationMetadata))
	}
	var criteria struct {
		HumanReadable []string `json:"human_readable"`
	}
	if err := json.Unmarshal(item.SuccessCriteriaJSON, &criteria); err != nil {
		t.Fatalf("unmarshal success criteria: %v", err)
	}
	if len(criteria.HumanReadable) != 1 || criteria.HumanReadable[0] != "pass" {
		t.Fatalf("unexpected success criteria payload: %+v", criteria)
	}
}

func TestListPriorExperimentsForThread(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)

	proposal := testdb.SeedProposal(t, ctx, db.Store)
	priorExperiment, _, err := db.Store.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:     proposal.ID,
		ThreadID:       proposal.ThreadID,
		ExperimentKind: "primary",
		Name:           "Prior Experiment",
		Objective:      "Prior experiment for MCP list tests.",
		TemplateName:   "seed-template",
		SpecJSON:       []byte(`{"seed":"prior"}`),
		Status:         "queued",
		BudgetCents:    500,
	})
	if err != nil {
		t.Fatalf("ensure prior experiment: %v", err)
	}
	if err := db.Store.SetExperimentWorkspace(ctx, priorExperiment.ID, "/tmp/autolab/prior", "/tmp/autolab/prior"); err != nil {
		t.Fatalf("set prior experiment workspace: %v", err)
	}

	run, err := db.Store.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:         priorExperiment.ID,
		ProviderName:         "local_python",
		ProviderRunID:        "prior-run-1",
		RunStatus:            "succeeded",
		CodeRef:              "refs/heads/main",
		DatasetRefsJSON:      []byte(`[]`),
		EnvironmentRef:       "local",
		Seed:                 1,
		RunConfigJSON:        []byte(`{"seed":"prior"}`),
		WorkspaceURI:         "file:///tmp/autolab/prior",
		ProviderMetadataJSON: []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("create experiment run: %v", err)
	}
	if err := db.Store.SetExperimentRunGitMetadata(ctx, run.ID, "deadbeef", 2); err != nil {
		t.Fatalf("set run git metadata: %v", err)
	}
	if _, _, err := db.Store.CreateReport(ctx, research.CreateReportParams{
		ThreadID:                 proposal.ThreadID,
		ProposalID:               &proposal.ID,
		ExperimentID:             &priorExperiment.ID,
		Title:                    "Prior Report",
		Summary:                  "Prior report summary.",
		ConclusionsJSON:          []byte(`[]`),
		OpenQuestionsJSON:        []byte(`[]`),
		RecommendedNextStepsJSON: []byte(`[]`),
		StorageURI:               "file:///tmp/prior-report.md",
		Status:                   "published",
	}); err != nil {
		t.Fatalf("create report: %v", err)
	}

	currentSourceItemID := testdb.SeedResearchItem(t, ctx, db.Store)
	currentProposal, _, err := db.Store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             proposal.ThreadID,
		SourceResearchItemID: currentSourceItemID,
		SkipActiveLookup:     true,
		Title:                "Current Proposal",
		Summary:              "Current proposal for MCP list tests.",
		Hypothesis:           "Current hypothesis.",
		ExecutionPlanJSON:    []byte(`{"phases":[]}`),
		BaselinesJSON:        []byte(`[]`),
		EvaluationPlanJSON:   []byte(`{"success_criteria":["pass"]}`),
		ComputeEstimateJSON:  []byte(`{"tier":"small"}`),
		RiskAssessmentJSON:   []byte(`{"risks":[]}`),
		Status:               "approved",
		CreatedBy:            "testdb",
	})
	if err != nil {
		t.Fatalf("create current proposal: %v", err)
	}
	currentExperiment, _, err := db.Store.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:     currentProposal.ID,
		ThreadID:       proposal.ThreadID,
		ExperimentKind: "follow_up",
		Name:           "Current Experiment",
		Objective:      "Current experiment for MCP list tests.",
		TemplateName:   "seed-template",
		SpecJSON:       []byte(`{"seed":"current"}`),
		Status:         "queued",
		BudgetCents:    500,
	})
	if err != nil {
		t.Fatalf("ensure current experiment: %v", err)
	}

	items, err := db.Store.ListPriorExperimentsForThread(ctx, proposal.ThreadID, currentExperiment.ID, 10)
	if err != nil {
		t.Fatalf("ListPriorExperimentsForThread returned error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected one prior experiment, got %d", len(items))
	}
	item := items[0]
	if item.ID != priorExperiment.ID || item.WorkspacePath == nil || *item.WorkspacePath != "/tmp/autolab/prior" {
		t.Fatalf("unexpected prior experiment summary: %+v", item)
	}
	if item.LatestRun == nil || item.LatestRun.GitSHA == nil || *item.LatestRun.GitSHA != "deadbeef" || item.LatestRun.Iteration == nil || *item.LatestRun.Iteration != 2 {
		t.Fatalf("unexpected latest run summary: %+v", item.LatestRun)
	}
	if item.LatestReport == nil || item.LatestReport.Title != "Prior Report" || item.LatestReport.StorageURI != "file:///tmp/prior-report.md" {
		t.Fatalf("unexpected latest report summary: %+v", item.LatestReport)
	}
}

func TestGetLatestCriticReviewForSession(t *testing.T) {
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

	iterationOne, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 1,
		Mode:            "build",
	})
	if err != nil {
		t.Fatalf("create first iteration: %v", err)
	}
	if _, err := db.Store.CreateCriticReview(ctx, research.CreateCriticReviewParams{
		IterationID:       iterationOne.ID,
		ReviewedGitSHA:    "aaaa1111",
		ReviewStage:       "pre_launch",
		Verdict:           "revise",
		FeedbackJSON:      []byte(`{"summary":"first"}`),
		Confidence:        0.51,
		FlaggedIssuesJSON: []byte(`[]`),
	}); err != nil {
		t.Fatalf("create first critic review: %v", err)
	}

	time.Sleep(10 * time.Millisecond)

	iterationTwo, err := db.Store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       session.ID,
		IterationNumber: 2,
		Mode:            "build",
	})
	if err != nil {
		t.Fatalf("create second iteration: %v", err)
	}
	if _, err := db.Store.CreateCriticReview(ctx, research.CreateCriticReviewParams{
		IterationID:       iterationTwo.ID,
		ReviewedGitSHA:    "bbbb2222",
		ReviewStage:       "pre_launch",
		Verdict:           "launch_full",
		FeedbackJSON:      []byte(`{"summary":"second"}`),
		Confidence:        0.91,
		FlaggedIssuesJSON: []byte(`[]`),
	}); err != nil {
		t.Fatalf("create second critic review: %v", err)
	}

	item, ok, err := db.Store.GetLatestCriticReviewForSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetLatestCriticReviewForSession returned error: %v", err)
	}
	if !ok {
		t.Fatal("expected latest critic review")
	}
	if item.IterationNumber != 2 || item.Review.ReviewedGitSHA != "bbbb2222" || item.Review.Verdict != "launch_full" {
		t.Fatalf("unexpected latest critic review payload: %+v", item)
	}
}
