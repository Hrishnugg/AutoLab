package mcpserver

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/Hrishnugg/AutoLab/internal/memory"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

type stubSearcher struct {
	result memory.SearchResult
	err    error
}

func (s stubSearcher) Search(context.Context, memory.SearchRequest) (memory.SearchResult, error) {
	return s.result, s.err
}

func TestSearchMemoryHandler(t *testing.T) {
	h := NewReadOnlyHandlers(nil, &research.Store{}, stubSearcher{
		result: memory.SearchResult{
			Query: "attention",
			Chunks: []research.MemorySearchHit{{
				ResearchItemID:   "item-1",
				SourceDocumentID: "doc-1",
				Content:          "attention is all you need",
				Score:            0.9,
			}},
		},
	}, nil, "/tmp/autolab")

	res, err := h.SearchMemory(context.Background(), map[string]any{"query": "attention"})
	if err != nil {
		t.Fatalf("SearchMemory returned error: %v", err)
	}
	if res["query"] != "attention" {
		t.Fatalf("unexpected query payload: %+v", res)
	}
}

func TestFetchProposalContextRequiresSessionToken(t *testing.T) {
	h := NewReadOnlyHandlers(nil, &research.Store{}, nil, nil, "/tmp/autolab")

	_, err := h.FetchProposalContext(context.Background(), nil)
	if err == nil {
		t.Fatal("expected missing session token error")
	}
	typed, ok := err.(*ToolCallError)
	if !ok || typed.Code != "missing_session_token" {
		t.Fatalf("unexpected error: %#v", err)
	}
}

func TestReadOnlyHandlersSessionBoundTools(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	artifactStore := storage.NewLocalStore(t.TempDir())
	researchRoot := t.TempDir()

	externalID := "mcp-readonly-" + uuid.NewString()
	itemID, err := db.Store.UpsertObservedResearchItemWithDocument(ctx,
		research.UpsertResearchItemParams{
			Kind:         "paper",
			Source:       "semantic_scholar",
			ExternalID:   externalID,
			CanonicalKey: "canonical:" + externalID,
			Title:        "MCP Read-Only Paper",
			Summary:      "Paper used to seed MCP read-only handlers.",
			CanonicalURL: "https://example.com/" + externalID,
			Status:       "threaded",
			Domain:       "ai_ml",
			Subdomain:    "agents",
			AuthorsJSON:  []byte(`["Ada Lovelace"]`),
			TagsJSON:     []byte(`["mcp"]`),
			MetadataJSON: []byte(`{"github_repo":"https://github.com/example/current-repo.git"}`),
		},
		research.UpsertSourceDocumentParams{
			ContentType:   "full_text",
			StorageURI:    "memory://" + externalID,
			ExtractedText: "MCP full text content.",
			MetadataJSON:  []byte(`{"seed":"mcp"}`),
		},
		research.UpsertResearchObservationParams{
			Source:       "github",
			ExternalID:   externalID + "-obs",
			Kind:         "paper",
			CanonicalKey: "canonical:" + externalID + ":obs",
			Title:        "MCP Observation",
			Summary:      "Observation metadata for MCP read-only handlers.",
			CanonicalURL: "https://example.com/" + externalID + "/obs",
			AuthorsJSON:  []byte(`["Grace Hopper"]`),
			TagsJSON:     []byte(`["mcp"]`),
			MetadataJSON: []byte(`{"repo_links":["https://github.com/example/from-observation"]}`),
		},
	)
	if err != nil {
		t.Fatalf("seed observed research item: %v", err)
	}

	thread, _, err := db.Store.EnsureThreadForResearchItem(ctx, research.EnsureThreadForResearchItemParams{
		ResearchItemID: itemID,
		Slug:           "thread-" + externalID[:8],
		Title:          "MCP Thread",
		Goal:           "Exercise MCP read-only handlers.",
		Priority:       80,
		Domain:         "ai_ml",
		OwnerKind:      "architect",
		OwnerRef:       "testdb",
		MetadataJSON:   []byte(`{"seed":"mcp"}`),
	})
	if err != nil {
		t.Fatalf("ensure thread: %v", err)
	}

	priorProposal, _, err := db.Store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             thread.ID,
		SourceResearchItemID: itemID,
		Title:                "Prior Proposal",
		Summary:              "Prior proposal summary.",
		Hypothesis:           "Prior hypothesis.",
		ExecutionPlanJSON:    []byte(`{"phases":["build"]}`),
		BaselinesJSON:        []byte(`[]`),
		EvaluationPlanJSON:   []byte(`{"success_criteria":["prior"]}`),
		ComputeEstimateJSON:  []byte(`{"tier":"small"}`),
		RiskAssessmentJSON:   []byte(`{"risks":[]}`),
		Status:               "approved",
		CreatedBy:            "testdb",
	})
	if err != nil {
		t.Fatalf("create prior proposal: %v", err)
	}
	priorExperiment, _, err := db.Store.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:     priorProposal.ID,
		ThreadID:       thread.ID,
		ExperimentKind: "primary",
		Name:           "Prior Experiment",
		Objective:      "Prior experiment objective.",
		TemplateName:   "seed-template",
		SpecJSON:       []byte(`{"seed":"prior"}`),
		Status:         "queued",
		BudgetCents:    500,
	})
	if err != nil {
		t.Fatalf("ensure prior experiment: %v", err)
	}
	priorWorkspace := filepath.Join(researchRoot, thread.ID, priorExperiment.ID)
	if err := seedWorkspace(priorWorkspace); err != nil {
		t.Fatalf("seed prior workspace: %v", err)
	}
	if err := db.Store.SetExperimentWorkspace(ctx, priorExperiment.ID, priorWorkspace, priorWorkspace); err != nil {
		t.Fatalf("set prior workspace: %v", err)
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
		WorkspaceURI:         "file://" + priorWorkspace,
		ProviderMetadataJSON: []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("create prior experiment run: %v", err)
	}
	if err := db.Store.SetExperimentRunGitMetadata(ctx, run.ID, "cafebabe", 3); err != nil {
		t.Fatalf("set prior run git metadata: %v", err)
	}
	reportURI, err := artifactStore.Save(ctx, "reports/prior.md", []byte("# Prior report\nThis is the prior report body.\n"))
	if err != nil {
		t.Fatalf("save report artifact: %v", err)
	}
	if _, _, err := db.Store.CreateReport(ctx, research.CreateReportParams{
		ThreadID:                 thread.ID,
		ProposalID:               &priorProposal.ID,
		ExperimentID:             &priorExperiment.ID,
		Title:                    "Prior Report",
		Summary:                  "Prior report summary.",
		ConclusionsJSON:          []byte(`[]`),
		OpenQuestionsJSON:        []byte(`[]`),
		RecommendedNextStepsJSON: []byte(`[]`),
		StorageURI:               reportURI,
		Status:                   "published",
	}); err != nil {
		t.Fatalf("create prior report: %v", err)
	}

	currentExternalID := "mcp-readonly-current-" + uuid.NewString()
	currentItemID, err := db.Store.UpsertObservedResearchItemWithDocument(ctx,
		research.UpsertResearchItemParams{
			Kind:         "paper",
			Source:       "semantic_scholar",
			ExternalID:   currentExternalID,
			CanonicalKey: "canonical:" + currentExternalID,
			Title:        "Current MCP Paper",
			Summary:      "Current paper used for proposal-context MCP tests.",
			CanonicalURL: "https://example.com/" + currentExternalID,
			Status:       "threaded",
			Domain:       "ai_ml",
			Subdomain:    "agents",
			AuthorsJSON:  []byte(`["Katherine Johnson"]`),
			TagsJSON:     []byte(`["mcp"]`),
			MetadataJSON: []byte(`{"github_repo":"https://github.com/example/current-proposal-repo.git"}`),
		},
		research.UpsertSourceDocumentParams{
			ContentType:   "full_text",
			StorageURI:    "memory://" + currentExternalID,
			ExtractedText: "Current MCP proposal full text.",
			MetadataJSON:  []byte(`{"seed":"mcp-current"}`),
		},
		research.UpsertResearchObservationParams{
			Source:       "github",
			ExternalID:   currentExternalID + "-obs",
			Kind:         "paper",
			CanonicalKey: "canonical:" + currentExternalID + ":obs",
			Title:        "Current MCP Observation",
			Summary:      "Observation metadata for current MCP proposal.",
			CanonicalURL: "https://example.com/" + currentExternalID + "/obs",
			AuthorsJSON:  []byte(`["Dorothy Vaughan"]`),
			TagsJSON:     []byte(`["mcp"]`),
			MetadataJSON: []byte(`{"repo_links":["https://github.com/example/current-proposal-observation"]}`),
		},
	)
	if err != nil {
		t.Fatalf("seed current observed research item: %v", err)
	}

	currentProposal, _, err := db.Store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             thread.ID,
		SourceResearchItemID: currentItemID,
		SkipActiveLookup:     true,
		Title:                "Current Proposal",
		Summary:              "Current proposal summary.",
		Hypothesis:           "Current hypothesis.",
		ExecutionPlanJSON:    []byte(`{"phases":["plan","build"]}`),
		BaselinesJSON:        []byte(`[]`),
		EvaluationPlanJSON:   []byte(`{"success_criteria":["ship"]}`),
		ComputeEstimateJSON:  []byte(`{"tier":"small"}`),
		RiskAssessmentJSON:   []byte(`{"risks":[]}`),
		Status:               "approved",
		CreatedBy:            "testdb",
	})
	if err != nil {
		t.Fatalf("create current proposal: %v", err)
	}
	if err := db.Store.SetProposalSuccessCriteria(ctx, currentProposal.ID, []byte(`{"human_readable":["ship"],"criteria":[{"name":"accuracy","threshold":0.7,"direction":"gte"}]}`)); err != nil {
		t.Fatalf("set current proposal success criteria: %v", err)
	}
	currentExperiment, _, err := db.Store.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:     currentProposal.ID,
		ThreadID:       thread.ID,
		ExperimentKind: "follow_up",
		Name:           "Current Experiment",
		Objective:      "Current experiment objective.",
		TemplateName:   "seed-template",
		SpecJSON:       []byte(`{"seed":"current"}`),
		Status:         "queued",
		BudgetCents:    500,
	})
	if err != nil {
		t.Fatalf("ensure current experiment: %v", err)
	}
	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    currentExperiment.ID,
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
	if _, err := db.Store.CreateCriticReview(ctx, research.CreateCriticReviewParams{
		IterationID:       iteration.ID,
		ReviewedGitSHA:    "feedface",
		ReviewStage:       "pre_launch",
		Verdict:           "revise",
		FeedbackJSON:      []byte(`{"summary":"needs changes"}`),
		Confidence:        0.82,
		FlaggedIssuesJSON: []byte(`[{"issue":"retry"}]`),
	}); err != nil {
		t.Fatalf("create critic review: %v", err)
	}

	h := NewReadOnlyHandlers(nil, db.Store, stubSearcher{}, artifactStore, researchRoot)
	sessionCtx := WithSession(ctx, SessionContext{
		SessionID: session.ID,
		Token:     "session:" + session.ID + ":opaque",
	})

	proposalContext, err := h.FetchProposalContext(sessionCtx, nil)
	if err != nil {
		t.Fatalf("FetchProposalContext returned error: %v", err)
	}
	if proposalContext["proposal_id"] != currentProposal.ID || proposalContext["reference_repo_url"] == "" {
		t.Fatalf("unexpected proposal context: %+v", proposalContext)
	}

	priorList, err := h.GetPriorExperiments(sessionCtx, map[string]any{"limit": 10})
	if err != nil {
		t.Fatalf("GetPriorExperiments returned error: %v", err)
	}
	experiments, ok := priorList["experiments"].([]research.PriorExperimentSummary)
	if !ok || len(experiments) != 1 || experiments[0].ID != priorExperiment.ID {
		t.Fatalf("unexpected prior experiments payload: %#v", priorList["experiments"])
	}

	priorPayload, err := h.FetchPriorExperiment(sessionCtx, map[string]any{"experiment_id": priorExperiment.ID})
	if err != nil {
		t.Fatalf("FetchPriorExperiment returned error: %v", err)
	}
	workspaceSnapshot, ok := priorPayload["workspace_snapshot"].(map[string]any)
	if !ok || workspaceSnapshot["status"] != "ok" {
		t.Fatalf("unexpected workspace snapshot payload: %#v", priorPayload["workspace_snapshot"])
	}
	reportPayload, ok := priorPayload["latest_report_excerpt"].(map[string]any)
	if !ok || reportPayload["status"] != "ok" || reportPayload["content"] == "" {
		t.Fatalf("unexpected report payload: %#v", priorPayload["latest_report_excerpt"])
	}

	criticPayload, err := h.GetCriticFeedback(sessionCtx, nil)
	if err != nil {
		t.Fatalf("GetCriticFeedback returned error: %v", err)
	}
	review, ok := criticPayload["review"].(map[string]any)
	if !ok || review["verdict"] != "revise" {
		t.Fatalf("unexpected critic feedback payload: %#v", criticPayload)
	}
}

func TestFetchPriorExperimentRejectsCrossThreadAccess(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)

	currentExperiment := testdb.SeedExperiment(t, ctx, db.Store)
	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    currentExperiment.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}
	otherExperiment := testdb.SeedExperiment(t, ctx, db.Store)

	h := NewReadOnlyHandlers(nil, db.Store, stubSearcher{}, nil, t.TempDir())
	sessionCtx := WithSession(ctx, SessionContext{
		SessionID: session.ID,
		Token:     "session:" + session.ID + ":opaque",
	})

	_, err = h.FetchPriorExperiment(sessionCtx, map[string]any{"experiment_id": otherExperiment.ID})
	if err == nil {
		t.Fatal("expected cross-thread access error")
	}
	typed, ok := err.(*ToolCallError)
	if !ok || typed.Code != "cross_thread_access_denied" {
		t.Fatalf("unexpected error: %#v", err)
	}
}

func TestFetchProposalContextRejectsUnknownSession(t *testing.T) {
	db := testdb.New(t)
	h := NewReadOnlyHandlers(nil, db.Store, stubSearcher{}, nil, t.TempDir())

	ctx := WithSession(context.Background(), SessionContext{
		SessionID: "11111111-1111-1111-1111-111111111111",
		Token:     "session:11111111-1111-1111-1111-111111111111:opaque",
	})
	_, err := h.FetchProposalContext(ctx, nil)
	if err == nil {
		t.Fatal("expected session not found error")
	}
	typed, ok := err.(*ToolCallError)
	if !ok || typed.Code != "session_not_found" {
		t.Fatalf("unexpected error: %#v", err)
	}
}

func seedWorkspace(root string) error {
	paths := map[string]string{
		"AGENTS.md":                     "agents",
		"scratchpad.md":                 "scratchpad",
		"outputs/result.txt":            "result",
		"context/context_manifest.json": `{"ok":true}`,
	}
	for relPath, body := range paths {
		path := filepath.Join(root, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(root, "binary.bin"), []byte{0x00, 0x01, 0x02}, 0o644)
}
