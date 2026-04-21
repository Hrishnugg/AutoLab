//go:build e2e

package engineer2

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Hrishnugg/AutoLab/internal/critic"
	"github.com/Hrishnugg/AutoLab/internal/mcpserver"
	"github.com/Hrishnugg/AutoLab/internal/memory"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/providers"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

const (
	engineerE2ETokenEnv  = "AUTOLAB_ENGINEER_E2E_MCP_TOKEN"
	defaultEngineerModel = "openai/gpt-5.4-mini"
)

func TestE2EFisherIrisReproduction(t *testing.T) {
	if os.Getenv("AUTOLAB_RUN_DB_INTEGRATION") == "" {
		t.Skip("set AUTOLAB_RUN_DB_INTEGRATION=1 to run the engineer2 e2e harness")
	}
	if os.Getenv("AUTOLAB_RUN_ENGINEER_E2E") == "" {
		t.Skip("set AUTOLAB_RUN_ENGINEER_E2E=1 to run the live engineer2 e2e harness")
	}

	opencodeBin := lookupBinaryOrSkip(t, "opencode")
	uvBin := lookupBinaryOrSkip(t, "uv")
	gitBin := lookupBinaryOrSkip(t, "git")
	ensureOpenCodeProviderOrSkip(t, "OpenAI")

	model := strings.TrimSpace(os.Getenv("AUTOLAB_E2E_ENGINEER_MODEL"))
	if model == "" {
		model = defaultEngineerModel
	}
	modelRef := parseModelRef(t, model)

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	db := testdb.New(t)

	fixture := seedFisherIrisExperiment(t, ctx, db.Store)
	sessionRow, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    fixture.Experiment.ID,
		OpencodeVersion: opencodeVersion(t, opencodeBin),
		Status:          "running",
	})
	if err != nil {
		t.Fatalf("precreate engineer session: %v", err)
	}

	token := "session:" + sessionRow.ID + ":e2e-" + uuid.NewString()
	if err := os.Setenv(engineerE2ETokenEnv, token); err != nil {
		t.Fatalf("set mcp token env: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Unsetenv(engineerE2ETokenEnv)
	})

	bus := mcpserver.NewSignalBus(8)
	mcp := mcpserver.New(logger, mcpserver.Options{Name: "autolab-engineer-e2e", Version: "1.0.0"})
	readOnly := mcpserver.NewReadOnlyHandlers(logger, db.Store, emptyMemorySearcher{}, nil, fixture.ResearchRoot)
	readOnly.RegisterOn(mcp)
	mcpserver.NewSignalHandlers(logger, db.Store, bus).RegisterOn(mcp)
	mcpServer := httptest.NewServer(mcp.HTTPHandler())
	defer func() {
		mcpServer.CloseClientConnections()
		mcpServer.Close()
	}()

	planModel := modelRef
	buildModel := modelRef
	openCodeConfig, err := workspace.GenerateOpenCodeConfig(workspace.OpenCodeConfigInput{
		MCPBaseURL:       mcpServer.URL,
		MCPAuthTokenEnv:  engineerE2ETokenEnv,
		PlanProvider:     planModel.ProviderID,
		PlanModel:        planModel.ModelID,
		BuildProvider:    buildModel.ProviderID,
		BuildModel:       buildModel.ModelID,
		DenyExternalDir:  true,
		DenyNetworkTools: true,
	})
	if err != nil {
		t.Fatalf("generate opencode config: %v", err)
	}

	agentsFile, err := workspace.GenerateAgentsFile(workspace.AgentsFileInput{
		ExperimentID:              fixture.Experiment.ID,
		ThreadID:                  fixture.Thread.ID,
		ProposalTitle:             fixture.Proposal.Title,
		ProposalSummary:           fixture.ProposalSummary,
		Hypothesis:                fixture.Hypothesis,
		SourceTitle:               fixture.SourceTitle,
		CanonicalURL:              fixture.CanonicalURL,
		SuccessCriteriaJSON:       fixture.SuccessCriteriaJSON,
		ExecutionProvider:         "local_python",
		WorkspaceRoot:             filepath.Join(fixture.ResearchRoot, fixture.Thread.ID, fixture.Experiment.ID),
		IterationCap:              1,
		TurnsPerIteration:         16,
		DollarsPerExperimentCents: 1000,
		DiskHardQuotaMB:           2048,
	})
	if err != nil {
		t.Fatalf("generate AGENTS.md: %v", err)
	}

	ocSup := opencode.NewSupervisor(logger, opencode.Config{
		Binary:       opencodeBin,
		Host:         "127.0.0.1",
		Port:         0,
		Username:     "autolab",
		Password:     "e2e-test-password",
		ReadyTimeout: 45 * time.Second,
	})
	if err := ocSup.Start(ctx); err != nil {
		t.Fatalf("start opencode supervisor: %v", err)
	}
	defer func() {
		_ = ocSup.Stop()
	}()

	client := opencode.NewClient(opencode.ClientConfig{
		BaseURL:  ocSup.BaseURL(),
		Username: "autolab",
		Password: "e2e-test-password",
	})
	ingest := opencode.NewIngest(logger, db.Store)
	mockCritic := providers.NewNamedMockAnalysisProvider("engineer2-e2e-critic")
	mockCritic.SetCriticVerdict("launch_full")
	criticService := critic.NewService(logger, db.Store, mockCritic)
	launches := &supervisorLaunchHandler{}
	scaffolder := workspace.NewScaffolder(logger, workspace.ScaffolderConfig{
		ResearchRoot: fixture.ResearchRoot,
		GitBinary:    gitBin,
		UVBinary:     uvBin,
	})
	workspaceManager := &e2eWorkspaceManager{
		base:     scaffolder,
		seed:     fixture.SeedContext,
		uvBinary: uvBin,
	}

	session, err := Start(ctx, Dependencies{
		Logger:    logger,
		Store:     db.Store,
		Audit:     db.Store,
		Workspace: workspaceManager,
		Client:    client,
		Signals:   bus,
	}, StartInput{
		ExperimentID:           fixture.Experiment.ID,
		ProposalID:             fixture.Proposal.ID,
		ThreadID:               fixture.Thread.ID,
		ExperimentRunID:        fixture.Run.ID,
		InitialMode:            "build",
		Budget:                 Budget{IterationCap: 1, TotalTurnsCap: 16, TotalCostCents: 1000, WallClock: 10 * time.Minute, DiskHardBytes: 2 * 1024 * 1024 * 1024},
		AgentsFile:             agentsFile,
		OpenCodeConfig:         openCodeConfig,
		ScratchpadFile:         []byte("# Scratchpad\n\nKeep concise iteration notes here.\n"),
		RequirementsFile:       []byte("scikit-learn==1.5.2\n"),
		InitialContextManifest: []byte(`{"files":[],"reference_repo":{"status":"not_requested"}}`),
		InitialPrompt:          fisherIrisInitialPrompt(),
		PlanModel:              planModel,
		BuildModel:             buildModel,
		OpenCodeVersion:        opencodeVersion(t, opencodeBin),
	})
	if err != nil {
		t.Fatalf("start engineer session: %v", err)
	}

	supervisor := NewSupervisor(logger, SupervisorDependencies{
		Subscriber:   NewEventSubscriber(client),
		Ingest:       ingest,
		Critic:       criticService,
		LaunchFull:   launches,
		ResearchRoot: fixture.ResearchRoot,
	})

	done := make(chan error, 1)
	go func() {
		done <- supervisor.Run(ctx, session)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("supervisor returned error: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("engineer2 e2e timed out: %v", ctx.Err())
	}

	sessionRow, ok, err := db.Store.GetEngineerSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("get engineer session: %v", err)
	}
	if !ok {
		t.Fatal("expected engineer session row")
	}
	if sessionRow.Status != "completed" {
		t.Fatalf("expected completed engineer session, got %+v", sessionRow)
	}

	if len(launches.requests) != 1 {
		t.Fatalf("expected one launch_full handoff, got %+v", launches.requests)
	}

	iterations, err := db.Store.ListEngineerIterationsBySession(ctx, session.ID)
	if err != nil {
		t.Fatalf("list engineer iterations: %v", err)
	}
	if len(iterations) != 1 {
		t.Fatalf("expected one engineer iteration, got %+v", iterations)
	}
	if iterations[0].Status != "terminal" && iterations[0].Status != "reviewed" {
		t.Fatalf("unexpected engineer iteration status: %+v", iterations[0])
	}
	if iterations[0].ReadyGitSHA == nil || strings.TrimSpace(*iterations[0].ReadyGitSHA) == "" {
		t.Fatalf("expected ready git sha on iteration: %+v", iterations[0])
	}

	reviews, err := db.Store.ListCriticReviewsByIteration(ctx, iterations[0].ID)
	if err != nil {
		t.Fatalf("list critic reviews: %v", err)
	}
	if len(reviews) != 1 || reviews[0].Verdict != "launch_full" {
		t.Fatalf("unexpected critic reviews: %+v", reviews)
	}

	toolCalls, err := db.Store.ListEngineerToolCallsByIteration(ctx, iterations[0].ID, 100)
	if err != nil {
		t.Fatalf("list engineer tool calls: %v", err)
	}
	if len(toolCalls) == 0 {
		t.Fatal("expected persisted engineer tool calls")
	}

	metricsPath := filepath.Join(session.Workspace.Layout.Outputs, "metrics.json")
	reportPath := filepath.Join(session.Workspace.Layout.Outputs, "report.md")
	metricsBody, err := os.ReadFile(metricsPath)
	if err != nil {
		t.Fatalf("read outputs/metrics.json: %v", err)
	}
	reportBody, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read outputs/report.md: %v", err)
	}

	var metrics struct {
		Accuracy        float64          `json:"accuracy"`
		RandomState     int              `json:"random_state"`
		ConfusionMatrix [][]int          `json:"confusion_matrix"`
		Models          []map[string]any `json:"models"`
		Notes           []string         `json:"notes"`
	}
	if err := json.Unmarshal(metricsBody, &metrics); err != nil {
		t.Fatalf("decode metrics.json: %v", err)
	}
	if metrics.Accuracy < 0.90 {
		t.Fatalf("expected accuracy >= 0.90, got %.4f in %s", metrics.Accuracy, metricsPath)
	}
	if metrics.RandomState != 42 {
		t.Fatalf("expected deterministic random_state=42, got %+v", metrics)
	}
	if len(metrics.ConfusionMatrix) == 0 {
		t.Fatalf("expected confusion matrix in metrics: %+v", metrics)
	}
	if len(metrics.Models) == 0 {
		t.Fatalf("expected at least one persisted model description in metrics: %+v", metrics)
	}
	reportText := string(reportBody)
	if !strings.Contains(reportText, "random_state=42") || !strings.Contains(reportText, "accuracy") {
		t.Fatalf("expected deterministic split and accuracy in report, got:\n%s", reportText)
	}
}

type emptyMemorySearcher struct{}

func (emptyMemorySearcher) Search(context.Context, memory.SearchRequest) (memory.SearchResult, error) {
	return memory.SearchResult{}, nil
}

type e2eWorkspaceManager struct {
	base     *workspace.Scaffolder
	seed     workspace.SeedContext
	uvBinary string
}

func (m *e2eWorkspaceManager) Materialize(ctx context.Context, req workspace.MaterializeRequest) (workspace.MaterializedWorkspace, error) {
	ws, err := m.base.Materialize(ctx, req)
	if err != nil {
		return workspace.MaterializedWorkspace{}, err
	}
	if _, err := workspace.HydrateContext(ctx, ws.Layout, workspace.ContextHydrationRequest{
		SeedContext: m.seed,
	}); err != nil {
		return workspace.MaterializedWorkspace{}, fmt.Errorf("hydrate workspace context: %w", err)
	}
	if err := workspace.EnsureVenv(ctx, ws.Layout, workspace.VenvRequest{
		UVBinary:         m.uvBinary,
		RequirementsPath: ws.Layout.RequirementsFile,
	}); err != nil {
		return workspace.MaterializedWorkspace{}, fmt.Errorf("ensure workspace venv: %w", err)
	}
	return ws, nil
}

func (m *e2eWorkspaceManager) HasChanges(ctx context.Context, dir string) (bool, error) {
	return m.base.HasChanges(ctx, dir)
}

func (m *e2eWorkspaceManager) CommitAndTag(ctx context.Context, dir, msg, tag string) (string, error) {
	return m.base.CommitAndTag(ctx, dir, msg, tag)
}

func (m *e2eWorkspaceManager) Tag(ctx context.Context, dir, tag string) (string, error) {
	return m.base.Tag(ctx, dir, tag)
}

func (m *e2eWorkspaceManager) HeadSHA(ctx context.Context, dir string) (string, error) {
	return m.base.HeadSHA(ctx, dir)
}

type fisherFixture struct {
	Thread              research.Thread
	Proposal            research.Proposal
	ProposalSummary     string
	Hypothesis          string
	Experiment          research.Experiment
	Run                 research.ExperimentRun
	ResearchRoot        string
	SourceTitle         string
	CanonicalURL        string
	SuccessCriteriaJSON json.RawMessage
	SeedContext         workspace.SeedContext
}

func seedFisherIrisExperiment(t *testing.T, ctx context.Context, store *research.Store) fisherFixture {
	t.Helper()

	researchItemID := testdb.SeedResearchItem(t, ctx, store)
	sourceTitle := "Fisher 1936 Iris Measurements (integration harness summary)"
	canonicalURL := "https://example.com/papers/fisher-iris-integration"
	proposalSummary := "Starting from a Fisher-inspired iris classification context, build a compact and reproducible baseline experiment with fixed seeds and explicit outputs."
	hypothesis := "A multinomial logistic regression baseline on the scikit-learn iris dataset with a fixed stratified split should achieve at least 0.90 accuracy and produce a stable confusion matrix."

	thread, _, err := store.EnsureThreadForResearchItem(ctx, research.EnsureThreadForResearchItemParams{
		ResearchItemID: researchItemID,
		Slug:           "engineer2-e2e-iris-" + uuid.NewString()[:8],
		Title:          "Engineer2 E2E Iris Thread",
		Goal:           "Validate the Engineer v2 session loop against a small, deterministic reproduction task.",
		Priority:       90,
		Domain:         "ai_ml",
		OwnerKind:      "architect",
		OwnerRef:       "engineer2-e2e",
		MetadataJSON:   json.RawMessage(`{"seed":"engineer2-e2e"}`),
	})
	if err != nil {
		t.Fatalf("ensure thread: %v", err)
	}

	proposal, _, err := store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             thread.ID,
		SourceResearchItemID: researchItemID,
		Title:                "Reproduce a deterministic Iris classification baseline",
		Summary:              proposalSummary,
		Hypothesis:           hypothesis,
		ExecutionPlanJSON:    json.RawMessage(`{"phases":[{"name":"environment","goal":"install exact runtime dependencies"},{"name":"implementation","goal":"write a deterministic experiment script"},{"name":"evaluation","goal":"write metrics and a concise report"}]}`),
		BaselinesJSON:        json.RawMessage(`[]`),
		EvaluationPlanJSON:   json.RawMessage(`{"primary_axes":["accuracy","reproducibility"],"deliverables":["outputs/metrics.json","outputs/report.md"],"success_criteria":["accuracy >= 0.90","random_state = 42","report includes exact rerun command"]}`),
		ComputeEstimateJSON:  json.RawMessage(`{"tier":"small","provider_hint":"local_python"}`),
		RiskAssessmentJSON:   json.RawMessage(`{"risks":["missing Python dependencies","non-deterministic split","report missing rerun details"]}`),
		Status:               "draft",
		CreatedBy:            "engineer2-e2e",
	})
	if err != nil {
		t.Fatalf("create proposal: %v", err)
	}

	successCriteria := json.RawMessage(`{
  "human_readable": [
    "Train a deterministic iris classifier baseline and write the outputs under outputs/.",
    "Persist outputs/metrics.json with accuracy, confusion_matrix, models, and random_state.",
    "Persist outputs/report.md with method, exact rerun command, and interpretation.",
    "Achieve accuracy >= 0.90 on a fixed stratified split with random_state = 42."
  ],
  "criteria": [
    {
      "name": "accuracy",
      "threshold": 0.90,
      "direction": "gte",
      "unit": "fraction",
      "baseline": 0.33,
      "negative_result_is_valid": false,
      "notes": "Evaluate on the held-out deterministic test split."
    }
  ]
}`)
	if err := store.SetProposalSuccessCriteria(ctx, proposal.ID, successCriteria); err != nil {
		t.Fatalf("set proposal success criteria: %v", err)
	}

	experiment, _, err := store.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:     proposal.ID,
		ThreadID:       thread.ID,
		ExperimentKind: "primary",
		Name:           "Fisher Iris deterministic baseline",
		Objective:      "Produce a small, fully reproducible classification baseline and artifacts.",
		TemplateName:   "engineer2-e2e",
		SpecJSON:       json.RawMessage(`{"seed":"engineer2-e2e"}`),
		Status:         "queued",
		BudgetCents:    1000,
	})
	if err != nil {
		t.Fatalf("ensure experiment: %v", err)
	}

	run, err := store.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:    experiment.ID,
		ProviderName:    "local_python",
		ProviderRunID:   "engineer2-e2e-" + uuid.NewString(),
		RunStatus:       "queued",
		CodeRef:         "refs/heads/main",
		DatasetRefsJSON: json.RawMessage(`["sklearn.datasets.load_iris"]`),
		EnvironmentRef:  "local",
		Seed:            42,
		RunConfigJSON:   json.RawMessage(`{"seed":"engineer2-e2e","split_random_state":42}`),
		WorkspaceURI:    "file:///tmp/autolab-engineer2-e2e",
	})
	if err != nil {
		t.Fatalf("create experiment run: %v", err)
	}

	researchRoot := t.TempDir()
	seedContext := workspace.SeedContext{
		ProposalID:           proposal.ID,
		ThreadID:             thread.ID,
		ExperimentID:         experiment.ID,
		ProposalTitle:        proposal.Title,
		ProposalSummary:      proposalSummary,
		Hypothesis:           hypothesis,
		SourceResearchItemID: researchItemID,
		SourceTitle:          sourceTitle,
		CanonicalURL:         canonicalURL,
		SuccessCriteriaJSON:  successCriteria,
		FullText: strings.TrimSpace(`
This integration harness uses a simplified Fisher-inspired iris classification task.

Goal:
- build a deterministic baseline on the sklearn iris dataset
- use a stratified train/test split with random_state=42
- train at least one multinomial logistic regression baseline
- report held-out accuracy and a confusion matrix
- write outputs/metrics.json and outputs/report.md

Requirements:
- keep the implementation compact and reproducible
- make the rerun command explicit in the report
- negative or imperfect results are acceptable only if the run still completes cleanly and the report explains them
`),
	}

	return fisherFixture{
		Thread:              thread,
		Proposal:            proposal,
		ProposalSummary:     proposalSummary,
		Hypothesis:          hypothesis,
		Experiment:          experiment,
		Run:                 run,
		ResearchRoot:        researchRoot,
		SourceTitle:         sourceTitle,
		CanonicalURL:        canonicalURL,
		SuccessCriteriaJSON: successCriteria,
		SeedContext:         seedContext,
	}
}

func lookupBinaryOrSkip(t *testing.T, name string) string {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s unavailable: %v", name, err)
	}
	return path
}

func ensureOpenCodeProviderOrSkip(t *testing.T, label string) {
	t.Helper()
	out, err := exec.Command("opencode", "providers", "list").CombinedOutput()
	if err != nil {
		t.Skipf("opencode providers list failed: %v", err)
	}
	if !strings.Contains(strings.ToLower(string(out)), strings.ToLower(label)) {
		t.Skipf("opencode provider %s not configured", label)
	}
}

func opencodeVersion(t *testing.T, binary string) string {
	t.Helper()
	out, err := exec.Command(binary, "--version").CombinedOutput()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func parseModelRef(t *testing.T, model string) opencode.ModelRef {
	t.Helper()
	parts := strings.SplitN(strings.TrimSpace(model), "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		t.Fatalf("invalid model ref %q, expected provider/model", model)
	}
	return opencode.ModelRef{ProviderID: parts[0], ModelID: parts[1]}
}

func fisherIrisInitialPrompt() string {
	return strings.TrimSpace(`
You are running a compact reproduction harness for a simple paper-inspired experiment.

Read AGENTS.md and the files under context/ before changing anything. You may call:
- autolab_fetch_proposal_context
- autolab_get_critic_feedback
- autolab_declare_ready_for_review

Your task in this first and only iteration:
1. Create a deterministic iris classification baseline in the workspace.
2. Use the sklearn iris dataset and a stratified train/test split with random_state=42.
3. Train at least one multinomial logistic regression baseline.
4. Write outputs/metrics.json with at least:
   - accuracy
   - confusion_matrix
   - random_state
   - models
5. Write outputs/report.md with:
   - the exact rerun command
   - a short method summary
   - the accuracy
   - a short interpretation
6. Run targeted validation yourself and include the validation command in the report.
7. Keep the solution compact. Do not browse the web. Work only from local context and locally installable Python packages.
8. When everything is ready, call autolab_declare_ready_for_review with a concise summary.

Do not stop after planning. Complete the experiment in this first iteration.
`)
}
