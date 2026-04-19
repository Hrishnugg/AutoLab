package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type DB struct {
	AdminPool    *pgxpool.Pool
	Pool         *pgxpool.Pool
	DatabaseName string
	Store        *research.Store
}

func New(t *testing.T) *DB {
	t.Helper()

	if os.Getenv("AUTOLAB_RUN_DB_INTEGRATION") == "" {
		t.Skip("set AUTOLAB_RUN_DB_INTEGRATION=1 to run database-backed tests")
	}

	ctx := context.Background()
	adminURL := strings.TrimSpace(os.Getenv("AUTOLAB_TEST_ADMIN_DATABASE_URL"))
	if adminURL == "" {
		adminURL = "postgres://lab:lab@localhost:5432/postgres?sslmode=disable"
	}

	adminPool, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Skipf("integration database unavailable: %v", err)
	}
	if err := adminPool.Ping(ctx); err != nil {
		adminPool.Close()
		t.Skipf("integration database not reachable: %v", err)
	}

	databaseName := "autolab_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+databaseName); err != nil {
		adminPool.Close()
		t.Fatalf("create integration database %s: %v", databaseName, err)
	}

	testURL := deriveDatabaseURL(t, adminURL, databaseName)
	pool, err := pgxpool.New(ctx, testURL)
	if err != nil {
		terminateAndDropDatabase(adminPool, databaseName)
		adminPool.Close()
		t.Fatalf("connect integration database %s: %v", databaseName, err)
	}
	if err := applyMigrations(ctx, pool); err != nil {
		pool.Close()
		terminateAndDropDatabase(adminPool, databaseName)
		adminPool.Close()
		t.Fatalf("apply integration migrations: %v", err)
	}

	db := &DB{
		AdminPool:    adminPool,
		Pool:         pool,
		DatabaseName: databaseName,
		Store:        research.NewStore(pool),
	}
	t.Cleanup(func() {
		db.Close()
	})
	return db
}

func (db *DB) Close() {
	if db == nil {
		return
	}
	if db.Pool != nil {
		db.Pool.Close()
	}
	if db.AdminPool != nil && db.DatabaseName != "" {
		terminateAndDropDatabase(db.AdminPool, db.DatabaseName)
		db.AdminPool.Close()
	}
}

func SeedResearchItem(t *testing.T, ctx context.Context, store *research.Store) string {
	t.Helper()

	externalID := "test-item-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	researchItemID, err := store.UpsertResearchItemWithDocument(ctx,
		research.UpsertResearchItemParams{
			Kind:         "paper",
			Source:       "semantic_scholar",
			ExternalID:   externalID,
			CanonicalKey: "canonical:" + externalID,
			Title:        "Engineer Slice 1 Test Paper",
			Summary:      "A seeded research item for Engineer v2 persistence tests.",
			CanonicalURL: "https://example.com/" + externalID,
			Status:       "ingested",
			Domain:       "ai_ml",
			Subdomain:    "agents",
			AuthorsJSON:  jsonRaw(`[]`),
			TagsJSON:     jsonRaw(`["engineer","slice1"]`),
			MetadataJSON: jsonRaw(`{"source":"testdb"}`),
		},
		research.UpsertSourceDocumentParams{
			ContentType:   "full_text",
			StorageURI:    "memory://" + externalID,
			ExtractedText: "Full text for seeded Architect/Engineer persistence tests.",
			MetadataJSON:  jsonRaw(`{}`),
		},
	)
	if err != nil {
		t.Fatalf("seed research item: %v", err)
	}
	return researchItemID
}

func SeedArchitectCandidate(t *testing.T, ctx context.Context, store *research.Store) string {
	t.Helper()

	researchItemID := SeedResearchItem(t, ctx, store)
	if err := store.UpsertScoutFinding(ctx, research.UpsertScoutFindingParams{
		ResearchItemID: researchItemID,
		ScoutKey:       "merged__all",
		ScoutLabel:     "Merged Scout",
		Recommendation: "propose",
		RelevanceScore: 92,
		NoveltyScore:   84,
		UrgencyScore:   73,
		Confidence:     0.88,
		Rationale:      "Seeded as a proposal candidate for Architect integration tests.",
		SignalsJSON:    jsonRaw(`{"source":"testdb"}`),
	}); err != nil {
		t.Fatalf("seed scout finding: %v", err)
	}

	version, err := store.EnsureTasteScoreVersion(ctx, research.EnsureTasteScoreVersionParams{
		Name:              "test-seeded-v1",
		Description:       "Seeded taste version for testdb helpers",
		WeightsJSON:       jsonRaw(`{}`),
		NormalizationJSON: jsonRaw(`{}`),
		ScoringConfigJSON: jsonRaw(`{}`),
		Status:            "active",
	})
	if err != nil {
		t.Fatalf("seed taste score version: %v", err)
	}

	if err := store.UpsertTasteScore(ctx, research.UpsertTasteScoreParams{
		TargetKind:        "research_item",
		TargetID:          researchItemID,
		VersionID:         version.ID,
		NoveltyScore:      84,
		BridgingScore:     75,
		TractabilityScore: 81,
		ImpactScore:       86,
		CommunityScore:    74,
		StrategicFitScore: 88,
		FinalScore:        85,
		Confidence:        0.91,
		ExplanationJSON:   jsonRaw(`{"seed":"testdb"}`),
		SignalsJSON:       jsonRaw(`{"seed":"testdb"}`),
	}); err != nil {
		t.Fatalf("seed taste score: %v", err)
	}

	return researchItemID
}

func SeedProposal(t *testing.T, ctx context.Context, store *research.Store) research.Proposal {
	t.Helper()

	researchItemID := SeedResearchItem(t, ctx, store)
	thread, _, err := store.EnsureThreadForResearchItem(ctx, research.EnsureThreadForResearchItemParams{
		ResearchItemID: researchItemID,
		Slug:           "thread-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8],
		Title:          "Seed Thread",
		Goal:           "Exercise Engineer v2 persistence helpers.",
		Priority:       80,
		Domain:         "ai_ml",
		OwnerKind:      "architect",
		OwnerRef:       "testdb",
		MetadataJSON:   jsonRaw(`{"seed":"testdb"}`),
	})
	if err != nil {
		t.Fatalf("seed thread: %v", err)
	}

	proposal, _, err := store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             thread.ID,
		SourceResearchItemID: researchItemID,
		Title:                "Seed Proposal",
		Summary:              "Seeded proposal for Engineer v2 persistence tests.",
		Hypothesis:           "Seeded hypothesis.",
		ExecutionPlanJSON:    jsonRaw(`{"phases":[],"inputs":[]}`),
		BaselinesJSON:        jsonRaw(`[]`),
		EvaluationPlanJSON:   jsonRaw(`{"primary_axes":["faithfulness"],"deliverables":["report"],"success_criteria":["match or explain the seeded result"]}`),
		ComputeEstimateJSON:  jsonRaw(`{"tier":"small"}`),
		RiskAssessmentJSON:   jsonRaw(`{"risks":[]}`),
		Status:               "draft",
		CreatedBy:            "testdb",
	})
	if err != nil {
		t.Fatalf("seed proposal: %v", err)
	}

	return proposal
}

func SeedExperiment(t *testing.T, ctx context.Context, store *research.Store) research.Experiment {
	t.Helper()

	proposal := SeedProposal(t, ctx, store)
	experiment, _, err := store.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:     proposal.ID,
		ThreadID:       proposal.ThreadID,
		ExperimentKind: "primary",
		Name:           "Seed Experiment",
		Objective:      "Exercise Engineer v2 experiment persistence helpers.",
		TemplateName:   "seed-template",
		SpecJSON:       jsonRaw(`{"seed":"testdb"}`),
		Status:         "queued",
		BudgetCents:    500,
	})
	if err != nil {
		t.Fatalf("seed experiment: %v", err)
	}

	return experiment
}

func deriveDatabaseURL(t *testing.T, adminURL, databaseName string) string {
	t.Helper()
	parsed, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("parse admin database url: %v", err)
	}
	parsed.Path = "/" + databaseName
	return parsed.String()
}

func applyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	migrationsRoot := filepath.Join(repoRoot(), "migrations")
	paths, err := filepath.Glob(filepath.Join(migrationsRoot, "*.up.sql"))
	if err != nil {
		return fmt.Errorf("glob migrations: %w", err)
	}
	sort.Strings(paths)
	for _, path := range paths {
		payload, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", filepath.Base(path), err)
		}
		if _, err := pool.Exec(ctx, string(payload)); err != nil {
			return fmt.Errorf("apply migration %s: %w", filepath.Base(path), err)
		}
	}
	return nil
}

func terminateAndDropDatabase(adminPool *pgxpool.Pool, databaseName string) {
	if adminPool == nil || databaseName == "" {
		return
	}
	ctx := context.Background()
	_, _ = adminPool.Exec(ctx, `
		SELECT pg_terminate_backend(pid)
		FROM pg_stat_activity
		WHERE datname = $1
		  AND pid <> pg_backend_pid()
	`, databaseName)
	_, _ = adminPool.Exec(ctx, "DROP DATABASE IF EXISTS "+databaseName)
}

func repoRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("unable to resolve testdb path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func jsonRaw(value string) []byte {
	return []byte(value)
}
