package research_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestGetWorkspaceSeedContext(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)

	externalID := "workspace-seed-" + uuid.NewString()
	itemID, err := db.Store.UpsertObservedResearchItemWithDocument(ctx,
		research.UpsertResearchItemParams{
			Kind:         "paper",
			Source:       "semantic_scholar",
			ExternalID:   externalID,
			CanonicalKey: "canonical:" + externalID,
			Title:        "Workspace Seed Paper",
			Summary:      "A paper used to seed Engineer workspace context tests.",
			CanonicalURL: "https://example.com/" + externalID,
			Status:       "threaded",
			Domain:       "ai_ml",
			Subdomain:    "agents",
			AuthorsJSON:  []byte(`["Ada Lovelace"]`),
			TagsJSON:     []byte(`["engineer","workspace"]`),
			MetadataJSON: []byte(`{"github_repo":"https://github.com/example/from-item.git","repo_links":["https://github.com/example/from-item-links"]}`),
		},
		research.UpsertSourceDocumentParams{
			ContentType:   "full_text",
			StorageURI:    "memory://" + externalID,
			ExtractedText: "Full text for workspace seed context tests.",
			MetadataJSON:  []byte(`{"seed":"workspace"}`),
		},
		research.UpsertResearchObservationParams{
			Source:       "github",
			ExternalID:   externalID + "-obs",
			Kind:         "paper",
			CanonicalKey: "canonical:" + externalID + ":obs",
			Title:        "Workspace Seed Paper Observation",
			Summary:      "Observation metadata for workspace seed context tests.",
			CanonicalURL: "https://example.com/" + externalID + "/obs",
			AuthorsJSON:  []byte(`["Grace Hopper"]`),
			TagsJSON:     []byte(`["workspace"]`),
			MetadataJSON: []byte(`{"repo_links":["https://github.com/example/from-observation"]}`),
		},
	)
	if err != nil {
		t.Fatalf("seed research item: %v", err)
	}

	thread, _, err := db.Store.EnsureThreadForResearchItem(ctx, research.EnsureThreadForResearchItemParams{
		ResearchItemID: itemID,
		Slug:           "thread-" + externalID[:8],
		Title:          "Workspace Seed Thread",
		Goal:           "Exercise workspace seed context reads.",
		Priority:       80,
		Domain:         "ai_ml",
		OwnerKind:      "architect",
		OwnerRef:       "testdb",
		MetadataJSON:   []byte(`{"seed":"workspace"}`),
	})
	if err != nil {
		t.Fatalf("seed thread: %v", err)
	}

	proposal, _, err := db.Store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             thread.ID,
		SourceResearchItemID: itemID,
		Title:                "Workspace Seed Proposal",
		Summary:              "Seeded proposal for workspace seed context tests.",
		Hypothesis:           "Workspace seed context should include persisted proposal and source fields.",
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

	if err := db.Store.SetProposalSuccessCriteria(ctx, proposal.ID, []byte(`{"human_readable":["beat baseline"],"criteria":[{"name":"val_accuracy","threshold":0.72,"direction":"gte"}]}`)); err != nil {
		t.Fatalf("set proposal success criteria: %v", err)
	}

	experiment, _, err := db.Store.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:     proposal.ID,
		ThreadID:       thread.ID,
		ExperimentKind: "primary",
		Name:           "Workspace Seed Experiment",
		Objective:      "Exercise workspace seed context reads.",
		TemplateName:   "seed-template",
		SpecJSON:       []byte(`{"seed":"workspace"}`),
		Status:         "queued",
		BudgetCents:    500,
	})
	if err != nil {
		t.Fatalf("seed experiment: %v", err)
	}

	artifactRoot := t.TempDir()
	artifactStore := storage.NewLocalStore(artifactRoot)
	pdfBytes := []byte("%PDF-1.4 workspace seed")
	pdfURI, err := artifactStore.Save(ctx, "workspace/paper.pdf", pdfBytes)
	if err != nil {
		t.Fatalf("save source pdf artifact: %v", err)
	}
	checksum := sha256.Sum256(pdfBytes)
	if err := db.Store.UpsertArtifact(ctx, research.UpsertArtifactParams{
		OwnerKind:    "research_item",
		OwnerID:      itemID,
		ArtifactKind: "source_pdf",
		StorageURI:   pdfURI,
		ContentType:  "application/pdf",
		Checksum:     hex.EncodeToString(checksum[:]),
		SizeBytes:    int64(len(pdfBytes)),
		MetadataJSON: []byte(`{"seed":"workspace"}`),
	}); err != nil {
		t.Fatalf("upsert source pdf artifact: %v", err)
	}

	seed, ok, err := db.Store.GetWorkspaceSeedContext(ctx, proposal.ID)
	if err != nil {
		t.Fatalf("GetWorkspaceSeedContext returned error: %v", err)
	}
	if !ok {
		t.Fatal("expected workspace seed context")
	}

	if seed.ProposalID != proposal.ID || seed.ThreadID != thread.ID {
		t.Fatalf("unexpected proposal/thread linkage: %+v", seed)
	}
	if seed.ExperimentID != experiment.ID {
		t.Fatalf("expected experiment linkage %q, got %+v", experiment.ID, seed.ExperimentID)
	}
	if seed.SourceResearchItemID != itemID {
		t.Fatalf("expected source item %q, got %q", itemID, seed.SourceResearchItemID)
	}
	if seed.SourceTitle != "Workspace Seed Paper" || seed.CanonicalURL != "https://example.com/"+externalID {
		t.Fatalf("unexpected source metadata: %+v", seed)
	}
	if seed.SourcePDFStorageURI != pdfURI {
		t.Fatalf("expected pdf uri %q, got %q", pdfURI, seed.SourcePDFStorageURI)
	}
	if seed.FullText != "Full text for workspace seed context tests." {
		t.Fatalf("unexpected full text: %q", seed.FullText)
	}
	var parsed struct {
		HumanReadable []string `json:"human_readable"`
		Criteria      []struct {
			Name      string  `json:"name"`
			Threshold float64 `json:"threshold"`
			Direction string  `json:"direction"`
		} `json:"criteria"`
	}
	if err := json.Unmarshal(seed.SuccessCriteriaJSON, &parsed); err != nil {
		t.Fatalf("unmarshal success criteria: %v", err)
	}
	if len(parsed.HumanReadable) != 1 || parsed.HumanReadable[0] != "beat baseline" {
		t.Fatalf("unexpected human-readable criteria: %+v", parsed.HumanReadable)
	}
	if len(parsed.Criteria) != 1 || parsed.Criteria[0].Name != "val_accuracy" || parsed.Criteria[0].Threshold != 0.72 || parsed.Criteria[0].Direction != "gte" {
		t.Fatalf("unexpected structured criteria: %+v", parsed.Criteria)
	}
	if string(seed.SourceMetadataJSON) == "" {
		t.Fatalf("expected source metadata json, got empty")
	}
	if len(seed.ObservationMetadata) != 1 {
		t.Fatalf("expected one observation metadata entry, got %d", len(seed.ObservationMetadata))
	}
}
