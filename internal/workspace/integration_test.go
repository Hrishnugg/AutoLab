package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestWorkspaceMaterializeAndHydrateFromResearchStore(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)

	fixture := seedWorkspaceSeedFixture(t, ctx, db.Store)
	seed, ok, err := db.Store.GetWorkspaceSeedContext(ctx, fixture.Proposal.ID)
	if err != nil {
		t.Fatalf("GetWorkspaceSeedContext returned error: %v", err)
	}
	if !ok {
		t.Fatal("expected workspace seed context")
	}

	root := t.TempDir()
	layoutRoot, err := LayoutForExperiment(root, seed.ThreadID, seed.ExperimentID)
	if err != nil {
		t.Fatalf("LayoutForExperiment returned error: %v", err)
	}
	agents, err := GenerateAgentsFile(AgentsFileInput{
		ExperimentID:              seed.ExperimentID,
		ThreadID:                  seed.ThreadID,
		ProposalTitle:             seed.ProposalTitle,
		ProposalSummary:           seed.ProposalSummary,
		Hypothesis:                seed.Hypothesis,
		SourceTitle:               seed.SourceTitle,
		CanonicalURL:              seed.CanonicalURL,
		SuccessCriteriaJSON:       seed.SuccessCriteriaJSON,
		ExecutionProvider:         "local_python",
		WorkspaceRoot:             layoutRoot.Root,
		DollarsPerExperimentCents: 2500,
		DiskHardQuotaMB:           20480,
	})
	if err != nil {
		t.Fatalf("GenerateAgentsFile returned error: %v", err)
	}
	config, err := GenerateOpenCodeConfig(OpenCodeConfigInput{
		MCPBaseURL:       "http://127.0.0.1:8080/api/v1/mcp/engineer",
		MCPAuthTokenEnv:  "AUTOLAB_MCP_TOKEN",
		PlanProvider:     "anthropic",
		PlanModel:        "claude-haiku-4-5-20251001",
		BuildProvider:    "anthropic",
		BuildModel:       "claude-sonnet-4-6",
		DenyExternalDir:  true,
		DenyNetworkTools: true,
	})
	if err != nil {
		t.Fatalf("GenerateOpenCodeConfig returned error: %v", err)
	}

	git := lookupBinaryOrSkip(t, "git")
	ws, err := NewScaffolder(slog.Default(), ScaffolderConfig{
		ResearchRoot: root,
		GitBinary:    git,
	}).Materialize(ctx, MaterializeRequest{
		ThreadID:       seed.ThreadID,
		ExperimentID:   seed.ExperimentID,
		AgentsFile:     agents,
		OpenCodeConfig: config,
	})
	if err != nil {
		t.Fatalf("Materialize returned error: %v", err)
	}

	manifest, err := HydrateContext(ctx, ws.Layout, ContextHydrationRequest{
		SeedContext: SeedContext{
			ProposalID:          seed.ProposalID,
			ThreadID:            seed.ThreadID,
			ExperimentID:        seed.ExperimentID,
			ProposalTitle:       seed.ProposalTitle,
			ProposalSummary:     seed.ProposalSummary,
			Hypothesis:          seed.Hypothesis,
			SourceTitle:         seed.SourceTitle,
			CanonicalURL:        seed.CanonicalURL,
			SuccessCriteriaJSON: seed.SuccessCriteriaJSON,
			SourcePDFStorageURI: seed.SourcePDFStorageURI,
			FullText:            seed.FullText,
			SourceMetadataJSON:  seed.SourceMetadataJSON,
			ObservationMetadata: seed.ObservationMetadata,
		},
		ArtifactReader: fixture.ArtifactStore,
		RepoCloner:     &fakeRepoCloner{expectedURL: fixture.ExpectedRepoURL},
	})
	if err != nil {
		t.Fatalf("HydrateContext returned error: %v", err)
	}

	if manifest.ReferenceRepo.Status != "cloned" {
		t.Fatalf("expected cloned repo status, got %+v", manifest.ReferenceRepo)
	}
	if _, err := os.Stat(ws.Layout.PaperFile); err != nil {
		t.Fatalf("expected hydrated paper.pdf: %v", err)
	}
	if _, err := os.Stat(ws.Layout.FullTextFile); err != nil {
		t.Fatalf("expected hydrated full_text.txt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ws.Layout.ReferenceRepoDir, "README.md")); err != nil {
		t.Fatalf("expected hydrated reference repo README.md: %v", err)
	}
}

type workspaceSeedFixture struct {
	Proposal        research.Proposal
	ArtifactStore   *storage.LocalStore
	ExpectedRepoURL string
}

func seedWorkspaceSeedFixture(t *testing.T, ctx context.Context, store *research.Store) workspaceSeedFixture {
	t.Helper()

	externalID := "workspace-seed-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	itemID, err := store.UpsertObservedResearchItemWithDocument(ctx,
		research.UpsertResearchItemParams{
			Kind:         "paper",
			Source:       "semantic_scholar",
			ExternalID:   externalID,
			CanonicalKey: "canonical:" + externalID,
			Title:        "Workspace Seed Paper",
			Summary:      "A paper used to seed Engineer workspace hydration tests.",
			CanonicalURL: "https://example.com/" + externalID,
			Status:       "threaded",
			Domain:       "ai_ml",
			Subdomain:    "agents",
			AuthorsJSON:  []byte(`["Ada Lovelace"]`),
			TagsJSON:     []byte(`["engineer","workspace"]`),
			MetadataJSON: []byte(`{"github_repo":"https://github.com/example/reference-repo.git","project_page":"https://example.com/project"}`),
		},
		research.UpsertSourceDocumentParams{
			ContentType:   "full_text",
			StorageURI:    "memory://" + externalID,
			ExtractedText: "Full text for workspace hydration integration tests.",
			MetadataJSON:  []byte(`{"seed":"workspace"}`),
		},
		research.UpsertResearchObservationParams{
			Source:       "github",
			ExternalID:   externalID + "-obs",
			Kind:         "paper",
			CanonicalKey: "canonical:" + externalID + ":obs",
			Title:        "Workspace Seed Paper Observation",
			Summary:      "Observation metadata for workspace hydration tests.",
			CanonicalURL: "https://example.com/" + externalID + "/obs",
			AuthorsJSON:  []byte(`["Grace Hopper"]`),
			TagsJSON:     []byte(`["workspace"]`),
			MetadataJSON: []byte(`{"repo_links":["https://github.com/example/from-observation"]}`),
		},
	)
	if err != nil {
		t.Fatalf("seed research item: %v", err)
	}

	thread, _, err := store.EnsureThreadForResearchItem(ctx, research.EnsureThreadForResearchItemParams{
		ResearchItemID: itemID,
		Slug:           "thread-" + externalID[:8],
		Title:          "Workspace Seed Thread",
		Goal:           "Exercise workspace hydration end to end.",
		Priority:       80,
		Domain:         "ai_ml",
		OwnerKind:      "architect",
		OwnerRef:       "testdb",
		MetadataJSON:   []byte(`{"seed":"workspace"}`),
	})
	if err != nil {
		t.Fatalf("seed thread: %v", err)
	}

	proposal, _, err := store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             thread.ID,
		SourceResearchItemID: itemID,
		Title:                "Workspace Seed Proposal",
		Summary:              "Seeded proposal for workspace hydration integration tests.",
		Hypothesis:           "Workspace hydration should materialize persisted context cleanly.",
		ExecutionPlanJSON:    []byte(`{"phases":[],"inputs":[]}`),
		BaselinesJSON:        []byte(`[]`),
		EvaluationPlanJSON:   []byte(`{"success_criteria":["beat baseline"]}`),
		ComputeEstimateJSON:  []byte(`{"tier":"small"}`),
		RiskAssessmentJSON:   []byte(`{"risks":[]}`),
		Status:               "draft",
		CreatedBy:            "testdb",
	})
	if err != nil {
		t.Fatalf("seed proposal: %v", err)
	}

	if err := store.SetProposalSuccessCriteria(ctx, proposal.ID, []byte(`{"human_readable":["beat baseline"],"criteria":[{"name":"val_accuracy","threshold":0.72,"direction":"gte"}]}`)); err != nil {
		t.Fatalf("set proposal success criteria: %v", err)
	}

	if _, _, err := store.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:     proposal.ID,
		ThreadID:       thread.ID,
		ExperimentKind: "primary",
		Name:           "Workspace Seed Experiment",
		Objective:      "Exercise workspace hydration end to end.",
		TemplateName:   "seed-template",
		SpecJSON:       []byte(`{"seed":"workspace"}`),
		Status:         "queued",
		BudgetCents:    500,
	}); err != nil {
		t.Fatalf("seed experiment: %v", err)
	}

	artifactRoot := t.TempDir()
	artifactStore := storage.NewLocalStore(artifactRoot)
	pdfBytes := []byte("%PDF-1.4 workspace seed")
	pdfURI, err := artifactStore.Save(ctx, filepath.Join("research-items", itemID, "paper.pdf"), pdfBytes)
	if err != nil {
		t.Fatalf("save test artifact: %v", err)
	}

	checksum := sha256.Sum256(pdfBytes)
	if err := store.UpsertArtifact(ctx, research.UpsertArtifactParams{
		OwnerKind:    "research_item",
		OwnerID:      itemID,
		ArtifactKind: "source_pdf",
		StorageURI:   pdfURI,
		ContentType:  "application/pdf",
		Checksum:     hex.EncodeToString(checksum[:]),
		SizeBytes:    int64(len(pdfBytes)),
		MetadataJSON: []byte(`{"seed":"workspace"}`),
	}); err != nil {
		t.Fatalf("upsert source_pdf artifact: %v", err)
	}

	return workspaceSeedFixture{
		Proposal:        proposal,
		ArtifactStore:   artifactStore,
		ExpectedRepoURL: "https://github.com/example/reference-repo",
	}
}
