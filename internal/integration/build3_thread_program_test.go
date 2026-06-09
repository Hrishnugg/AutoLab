package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/architect"
	"github.com/Hrishnugg/AutoLab/internal/chronicler"
	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/jobs"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestBuild3ThreadProgramLifecycle(t *testing.T) {
	if os.Getenv("AUTOLAB_RUN_DB_INTEGRATION") == "" {
		t.Skip("set AUTOLAB_RUN_DB_INTEGRATION=1 to run the database-backed Build 3 integration harness")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	env := newIntegrationDB(t, ctx)
	t.Cleanup(func() {
		env.Close(context.Background())
	})

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	analysisProvider := providers.NewNamedMockAnalysisProvider("integration-mock")
	artifactStore := storage.NewLocalStore(env.artifactsDir)
	providerRegistry := providers.NewRegistry(newMockLocalPythonProvider())
	architectScheduler := architect.NewPersistedScheduler(env.store)

	architectRunner := architect.NewService(logger, env.store, analysisProvider).WithScheduler(architectScheduler)
	engineerService := engineer.NewService(logger, env.store, providerRegistry, artifactStore, engineer.ServiceConfig{
		WorkspacesDir:    env.workspacesDir,
		DefaultProvider:  "mock",
		LocalExecTimeout: 45 * time.Minute,
	}).WithArchitectScheduler(architectScheduler)
	chroniclerService := chronicler.NewService(logger, env.store, artifactStore).WithArchitectScheduler(architectScheduler)

	jobManager := jobs.NewManager(logger, env.store)
	jobManager.Register("architect_thread_plan", func(ctx context.Context, payload json.RawMessage) (any, error) {
		var request architect.RunRequest
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &request); err != nil {
				return nil, err
			}
		}
		request.Mode = architect.RunModeThreadPlan
		return architectRunner.Run(ctx, request)
	})

	jobCtx, jobCancel := context.WithCancel(ctx)
	defer jobCancel()
	go jobManager.Run(jobCtx)

	researchItemID := seedResearchItem(t, ctx, env.pool)
	thread, created, err := env.store.EnsureThreadForResearchItem(ctx, research.EnsureThreadForResearchItemParams{
		ResearchItemID: researchItemID,
		Slug:           "integration-build3-thread",
		Title:          "Integration Build 3 Thread",
		Goal:           "Validate the Build 3 lifecycle end to end against a real migrated database.",
		Priority:       5,
		Domain:         "ml",
		OwnerKind:      "architect",
		OwnerRef:       "integration",
		MetadataJSON:   json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("ensure thread: %v", err)
	}
	if !created {
		t.Fatal("expected integration harness to create a fresh thread")
	}

	originalProposal, created, err := env.store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             thread.ID,
		SourceResearchItemID: researchItemID,
		Title:                "Integration Build 3 Proposal",
		Summary:              "Base proposal for revision-requested thread-program coverage.",
		Hypothesis:           "If Build 3 orchestration is wired correctly, a successor draft and durable program state should appear from thread planning.",
		ExecutionPlanJSON:    json.RawMessage(`{"phases":[{"name":"setup","goal":"Prepare thread program smoke path"}],"inputs":["source_paper"]}`),
		BaselinesJSON:        json.RawMessage(`[]`),
		EvaluationPlanJSON:   json.RawMessage(`{"primary_axes":["correctness","operability"],"deliverables":["report","artifacts"],"success_criteria":["thread program persisted","report published"]}`),
		ComputeEstimateJSON:  json.RawMessage(`{"tier":"small","expected_runtime":"10m","gpu_class":"cpu","provider_hint":"mock","execution_mode":"mock"}`),
		RiskAssessmentJSON:   json.RawMessage(`{"risks":["Duplicate replans would indicate broken idempotency."]}`),
		Status:               "revision_requested",
		CreatedBy:            "architect",
		RevisionNumber:       1,
		RevisionReason:       "Need a successor draft after merge.",
	})
	if err != nil {
		t.Fatalf("create original proposal: %v", err)
	}
	if !created {
		t.Fatal("expected integration harness to create the seed proposal")
	}

	initialResult, err := architectRunner.Run(ctx, architect.RunRequest{
		Mode:        architect.RunModeThreadPlan,
		ThreadID:    thread.ID,
		TriggerKind: "human_override",
		Limit:       1,
	})
	if err != nil {
		t.Fatalf("initial architect thread plan: %v", err)
	}
	if initialResult.PlannedThreads != 1 || len(initialResult.ProgramPlanIDs) != 1 {
		t.Fatalf("expected one initial thread plan, got %+v", initialResult)
	}
	if len(initialResult.ProposalIDs) != 1 {
		t.Fatalf("expected successor proposal from initial thread plan, got %+v", initialResult)
	}

	successorProposalID := initialResult.ProposalIDs[0]
	successorDetail, err := env.store.GetProposalDetail(ctx, successorProposalID)
	if err != nil {
		t.Fatalf("get successor proposal detail: %v", err)
	}
	if successorDetail.Proposal.Status != "draft" {
		t.Fatalf("expected successor proposal to be draft, got %s", successorDetail.Proposal.Status)
	}
	if successorDetail.Proposal.RevisionNumber != 2 {
		t.Fatalf("expected successor revision number 2, got %d", successorDetail.Proposal.RevisionNumber)
	}
	if successorDetail.Parent == nil || successorDetail.Parent.ID != originalProposal.ID {
		t.Fatalf("expected successor parent to reference original proposal, got %+v", successorDetail.Parent)
	}
	if successorDetail.Supersedes == nil || successorDetail.Supersedes.ID != originalProposal.ID {
		t.Fatalf("expected successor supersedes to reference original proposal, got %+v", successorDetail.Supersedes)
	}
	if _, err := env.pool.Exec(ctx, `
		UPDATE proposals
		SET compute_estimate = $2
		WHERE id = $1::uuid
	`,
		successorProposalID,
		json.RawMessage(`{"tier":"small","expected_runtime":"10m","gpu_class":"cpu","provider_hint":"local_python","execution_mode":"local_python"}`),
	); err != nil {
		t.Fatalf("force successor compute estimate to local_python for integration harness: %v", err)
	}

	threadDetail, err := env.store.GetThreadDetail(ctx, thread.ID)
	if err != nil {
		t.Fatalf("get thread detail after initial plan: %v", err)
	}
	if threadDetail.ProgramRevisionCount != 1 {
		t.Fatalf("expected one program revision after initial plan, got %d", threadDetail.ProgramRevisionCount)
	}
	if threadDetail.ActiveProgram == nil || threadDetail.ActiveProgram.Plan.TriggerKind != "human_override" {
		t.Fatalf("expected active thread program with human_override trigger, got %+v", threadDetail.ActiveProgram)
	}

	approvedBy := "integration-harness"
	if err := env.store.UpdateProposalStatus(ctx, successorProposalID, "approved", &approvedBy); err != nil {
		t.Fatalf("approve successor proposal: %v", err)
	}

	dispatchResult, err := engineerService.Dispatch(ctx, engineer.DispatchRequest{Limit: 5})
	if err != nil {
		t.Fatalf("engineer dispatch: %v", err)
	}
	if dispatchResult.Dispatched != 1 || len(dispatchResult.ExperimentIDs) != 1 {
		t.Fatalf("expected one dispatched experiment, got %+v", dispatchResult)
	}

	syncResult, err := engineerService.Sync(ctx, engineer.SyncRequest{Limit: 5})
	if err != nil {
		t.Fatalf("engineer sync: %v", err)
	}
	if syncResult.Succeeded != 1 {
		t.Fatalf("expected one succeeded experiment sync, got %+v", syncResult)
	}

	waitForThreadProgramCount(t, ctx, env.store, thread.ID, 2)
	assertThreadProgramTriggers(t, ctx, env.store, thread.ID, map[string]bool{
		"human_override":        true,
		"experiment_transition": true,
	})

	chroniclerResult, err := chroniclerService.Run(ctx, chronicler.RunRequest{Limit: 5})
	if err != nil {
		t.Fatalf("chronicler run: %v", err)
	}
	if chroniclerResult.Drafted != 1 || len(chroniclerResult.ReportIDs) != 1 {
		t.Fatalf("expected one drafted report, got %+v", chroniclerResult)
	}
	if _, err := chroniclerService.PublishReport(ctx, chroniclerResult.ReportIDs[0]); err != nil {
		t.Fatalf("publish report: %v", err)
	}

	waitForThreadProgramCount(t, ctx, env.store, thread.ID, 3)
	assertThreadProgramTriggers(t, ctx, env.store, thread.ID, map[string]bool{
		"human_override":        true,
		"experiment_transition": true,
		"report_published":      true,
	})

	finalProposalDetail, err := env.store.GetProposalDetail(ctx, successorProposalID)
	if err != nil {
		t.Fatalf("get final proposal detail: %v", err)
	}
	if len(finalProposalDetail.Experiments) != 1 {
		t.Fatalf("expected successor proposal to have one experiment, got %d", len(finalProposalDetail.Experiments))
	}
	if finalProposalDetail.LatestReport == nil || finalProposalDetail.LatestReport.Status != "published" {
		t.Fatalf("expected published report linked to successor proposal, got %+v", finalProposalDetail.LatestReport)
	}

	unchangedResult, err := architectRunner.Run(ctx, architect.RunRequest{
		Mode:        architect.RunModeThreadPlan,
		ThreadID:    thread.ID,
		TriggerKind: "report_published",
		Limit:       1,
	})
	if err != nil {
		t.Fatalf("unchanged architect rerun: %v", err)
	}
	if unchangedResult.SkippedUnchanged != 1 || unchangedResult.PlannedThreads != 0 {
		t.Fatalf("expected unchanged rerun to skip, got %+v", unchangedResult)
	}

	plans, err := env.store.ListThreadProgramPlans(ctx, thread.ID, 10)
	if err != nil {
		t.Fatalf("list final thread program plans: %v", err)
	}
	if len(plans) != 3 {
		t.Fatalf("expected exactly three persisted thread program revisions, got %d", len(plans))
	}
}

type integrationDB struct {
	adminPool     *pgxpool.Pool
	pool          *pgxpool.Pool
	databaseName  string
	store         *research.Store
	artifactsDir  string
	workspacesDir string
}

func newIntegrationDB(t *testing.T, ctx context.Context) *integrationDB {
	t.Helper()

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
		terminateAndDropDatabase(t, adminPool, databaseName)
		adminPool.Close()
		t.Fatalf("connect integration database %s: %v", databaseName, err)
	}
	if err := applyMigrations(ctx, pool); err != nil {
		pool.Close()
		terminateAndDropDatabase(t, adminPool, databaseName)
		adminPool.Close()
		t.Fatalf("apply integration migrations: %v", err)
	}

	baseDir := t.TempDir()
	return &integrationDB{
		adminPool:     adminPool,
		pool:          pool,
		databaseName:  databaseName,
		store:         research.NewStore(pool),
		artifactsDir:  filepath.Join(baseDir, "artifacts"),
		workspacesDir: filepath.Join(baseDir, "workspaces"),
	}
}

func (db *integrationDB) Close(ctx context.Context) {
	if db == nil {
		return
	}
	if db.pool != nil {
		db.pool.Close()
	}
	if db.adminPool != nil && db.databaseName != "" {
		terminateAndDropDatabase(nil, db.adminPool, db.databaseName)
		db.adminPool.Close()
	}
	if ctx != nil {
		_ = ctx.Err()
	}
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

func repoRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("unable to resolve integration test path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func seedResearchItem(t *testing.T, ctx context.Context, pool *pgxpool.Pool) string {
	t.Helper()
	researchItemID := uuid.NewString()
	_, err := pool.Exec(ctx, `
		INSERT INTO research_items (
			id,
			kind,
			source,
			external_id,
			title,
			summary,
			canonical_url,
			status,
			domain,
			subdomain,
			authors,
			tags,
			metadata
		) VALUES (
			$1::uuid,
			'paper',
			'semantic_scholar',
			$2,
			$3,
			$4,
			$5,
			'threaded',
			'ml',
			'agents',
			'[]'::jsonb,
			'["integration","build3"]'::jsonb,
			'{}'::jsonb
		)
	`,
		researchItemID,
		"integration-build3-"+researchItemID,
		"Integration Build 3 Research Item",
		"Synthetic research item for the Build 3 database-backed integration harness.",
		"https://example.com/integration/build3/"+researchItemID,
	)
	if err != nil {
		t.Fatalf("seed research item: %v", err)
	}
	return researchItemID
}

func waitForThreadProgramCount(t *testing.T, ctx context.Context, store *research.Store, threadID string, want int) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		plans, err := store.ListThreadProgramPlans(ctx, threadID, 10)
		if err == nil && len(plans) >= want {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	plans, err := store.ListThreadProgramPlans(ctx, threadID, 10)
	if err != nil {
		t.Fatalf("list thread program plans while waiting: %v", err)
	}
	t.Fatalf("timed out waiting for %d thread program revisions, got %d", want, len(plans))
}

func assertThreadProgramTriggers(t *testing.T, ctx context.Context, store *research.Store, threadID string, expected map[string]bool) {
	t.Helper()
	plans, err := store.ListThreadProgramPlans(ctx, threadID, 10)
	if err != nil {
		t.Fatalf("list thread program plans: %v", err)
	}
	actual := make(map[string]bool, len(plans))
	for _, plan := range plans {
		actual[plan.TriggerKind] = true
	}
	for trigger := range expected {
		if !actual[trigger] {
			t.Fatalf("expected trigger %q in persisted thread programs, got %#v", trigger, actual)
		}
	}
}

func terminateAndDropDatabase(t *testing.T, adminPool *pgxpool.Pool, databaseName string) {
	if adminPool == nil || databaseName == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _ = adminPool.Exec(ctx, `
		SELECT pg_terminate_backend(pid)
		FROM pg_stat_activity
		WHERE datname = $1
		  AND pid <> pg_backend_pid()
	`, databaseName)
	if _, err := adminPool.Exec(ctx, "DROP DATABASE IF EXISTS "+databaseName); err != nil && t != nil {
		t.Fatalf("drop integration database %s: %v", databaseName, err)
	}
}

type mockLocalPythonProvider struct {
	inner *providers.MockProvider
}

func newMockLocalPythonProvider() *mockLocalPythonProvider {
	return &mockLocalPythonProvider{inner: providers.NewMockProvider()}
}

func (p *mockLocalPythonProvider) Name() string {
	return engineer.ExecutionModeLocalPython
}

func (p *mockLocalPythonProvider) Capabilities() providers.ProviderCapabilities {
	return providers.ProviderCapabilities{
		SupportsLocalWorkspaces: true,
	}
}

func (p *mockLocalPythonProvider) LaunchRun(ctx context.Context, spec providers.MaterializedRunSpec) (providers.ProviderRun, error) {
	run, err := p.inner.LaunchRun(ctx, spec)
	if err != nil {
		return providers.ProviderRun{}, err
	}
	run.Metadata["provider"] = engineer.ExecutionModeLocalPython
	return run, nil
}

func (p *mockLocalPythonProvider) GetRun(ctx context.Context, providerRunID string) (providers.ProviderRunStatus, error) {
	status, err := p.inner.GetRun(ctx, providerRunID)
	if err != nil {
		return providers.ProviderRunStatus{}, err
	}
	status.ProviderMetadata["provider"] = engineer.ExecutionModeLocalPython
	return status, nil
}

func (p *mockLocalPythonProvider) CancelRun(ctx context.Context, providerRunID string) error {
	return p.inner.CancelRun(ctx, providerRunID)
}

func (p *mockLocalPythonProvider) PauseRun(ctx context.Context, providerRunID string) error {
	return p.inner.PauseRun(ctx, providerRunID)
}
