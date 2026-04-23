//go:build e2e

package engineer2

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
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
	engineerE2ETokenEnv              = "AUTOLAB_ENGINEER_E2E_MCP_TOKEN"
	engineerE2EPreserveWorkspaceEnv  = "AUTOLAB_E2E_PRESERVE_WORKSPACE"
	engineerE2EResearchRootEnv       = "AUTOLAB_E2E_RESEARCH_ROOT"
	defaultEngineerModel             = "openai/gpt-5.4-mini"
	fisher1936PaperTitle             = "The Use of Multiple Measurements in Taxonomic Problems"
	fisher1936CanonicalURL           = "https://doi.org/10.1111/j.1469-1809.1936.tb02137.x"
	fisher1936ExpectedLOOAccuracyMin = 0.95
)

func TestE2EFisher1936DiscriminantReproduction(t *testing.T) {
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

	fixture := seedFisher1936Experiment(t, ctx, db.Store)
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
		TurnsPerIteration:         20,
		DollarsPerExperimentCents: 1000,
		DiskHardQuotaMB:           2048,
		ReferencedFiles:           []string{"context/full_text.txt", "context/source.json", "outputs/"},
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
		Budget:                 Budget{IterationCap: 1, TotalTurnsCap: 20, TotalCostCents: 1000, WallClock: 10 * time.Minute, DiskHardBytes: 2 * 1024 * 1024 * 1024},
		AgentsFile:             agentsFile,
		OpenCodeConfig:         openCodeConfig,
		ScratchpadFile:         []byte("# Scratchpad\n\nKeep concise iteration notes here.\n"),
		RequirementsFile:       []byte("scikit-learn==1.5.2\nnumpy==2.1.3\n"),
		InitialContextManifest: []byte(`{"files":["full_text.txt","source.json"],"reference_repo":{"status":"not_requested"}}`),
		InitialPrompt:          fisher1936InitialPrompt(),
		PlanModel:              planModel,
		BuildModel:             buildModel,
		OpenCodeVersion:        opencodeVersion(t, opencodeBin),
	})
	if err != nil {
		t.Fatalf("start engineer session: %v", err)
	}
	t.Logf("workspace root: %s", session.Workspace.Layout.Root)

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

	verified := verifyFisher1936Workspace(t, session.Workspace.Layout.Root)
	t.Logf("verified loo_accuracy=%.4f via rerun in %s", verified.LOOAccuracy, session.Workspace.Layout.Root)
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

type fisher1936Metrics struct {
	PaperTitle         string         `json:"paper_title"`
	CanonicalURL       string         `json:"canonical_url"`
	EvaluationProtocol string         `json:"evaluation_protocol"`
	LOOAccuracy        float64        `json:"loo_accuracy"`
	ConfusionMatrix    [][]int        `json:"confusion_matrix"`
	ClassLabels        []string       `json:"class_labels"`
	ModelSummary       map[string]any `json:"model_summary"`
	Notes              flexibleNotes  `json:"notes"`
}

type flexibleNotes []string

func (f *flexibleNotes) UnmarshalJSON(data []byte) error {
	var list []string
	if err := json.Unmarshal(data, &list); err == nil {
		out := make([]string, 0, len(list))
		for _, item := range list {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			out = append(out, item)
		}
		*f = out
		return nil
	}

	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		single = strings.TrimSpace(single)
		if single == "" {
			*f = nil
		} else {
			*f = []string{single}
		}
		return nil
	}

	return fmt.Errorf("unsupported notes payload: %s", string(data))
}

func verifyFisher1936Workspace(t *testing.T, workspaceRoot string) fisher1936Metrics {
	t.Helper()

	runScript := filepath.Join(workspaceRoot, "run_reproduction.py")
	validateScript := filepath.Join(workspaceRoot, "validate_reproduction.py")
	metricsPath := filepath.Join(workspaceRoot, "outputs", "metrics.json")
	reportPath := filepath.Join(workspaceRoot, "outputs", "report.md")
	pythonBin := filepath.Join(workspaceRoot, ".venv", "bin", "python")

	for _, path := range []string{pythonBin, runScript, validateScript, metricsPath, reportPath} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("expected generated artifact %s: %v", path, err)
		}
		if info.IsDir() {
			t.Fatalf("expected file, found directory: %s", path)
		}
	}

	pythonSource := workspacePythonSource(t, workspaceRoot)
	if !strings.Contains(pythonSource, "LinearDiscriminantAnalysis") && !strings.Contains(strings.ToLower(pythonSource), "linear discriminant") {
		t.Fatalf("expected Fisher-style discriminant implementation somewhere in workspace python files, got:\n%s", pythonSource)
	}

	validateBody, err := os.ReadFile(validateScript)
	if err != nil {
		t.Fatalf("read validate_reproduction.py: %v", err)
	}
	validateText := string(validateBody)
	recomputesMetrics := strings.Contains(validateText, "compute_metrics") ||
		strings.Contains(validateText, "compute_results") ||
		strings.Contains(validateText, "compute_reproduction")
	readsMetricsFile := strings.Contains(validateText, "METRICS_PATH") || strings.Contains(validateText, "metrics.json")
	comparesCoreResults := strings.Contains(validateText, "loo_accuracy") && (strings.Contains(validateText, "confusion_matrix") || strings.Contains(validateText, "class_labels"))
	if !recomputesMetrics || !readsMetricsFile || !comparesCoreResults {
		t.Fatalf("expected validate_reproduction.py to recompute and compare metrics, got:\n%s", validateText)
	}

	initialMetrics := readFisher1936Metrics(t, metricsPath)
	validateFisher1936Metrics(t, initialMetrics, metricsPath)
	validateFisher1936Report(t, reportPath)

	cmdCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	runPythonCommand(t, cmdCtx, workspaceRoot, pythonBin, "validate_reproduction.py")
	runPythonCommand(t, cmdCtx, workspaceRoot, pythonBin, "run_reproduction.py")
	runPythonCommand(t, cmdCtx, workspaceRoot, pythonBin, "validate_reproduction.py")

	rerunMetrics := readFisher1936Metrics(t, metricsPath)
	validateFisher1936Metrics(t, rerunMetrics, metricsPath)

	if !sameFloat(initialMetrics.LOOAccuracy, rerunMetrics.LOOAccuracy) {
		t.Fatalf("expected deterministic loo_accuracy after rerun, got initial=%.12f rerun=%.12f", initialMetrics.LOOAccuracy, rerunMetrics.LOOAccuracy)
	}
	if !reflect.DeepEqual(initialMetrics.ConfusionMatrix, rerunMetrics.ConfusionMatrix) {
		t.Fatalf("expected deterministic confusion matrix after rerun, initial=%v rerun=%v", initialMetrics.ConfusionMatrix, rerunMetrics.ConfusionMatrix)
	}
	if !reflect.DeepEqual(initialMetrics.ClassLabels, rerunMetrics.ClassLabels) {
		t.Fatalf("expected stable class labels after rerun, initial=%v rerun=%v", initialMetrics.ClassLabels, rerunMetrics.ClassLabels)
	}
	if !strings.EqualFold(strings.TrimSpace(initialMetrics.EvaluationProtocol), strings.TrimSpace(rerunMetrics.EvaluationProtocol)) {
		t.Fatalf("expected stable evaluation protocol after rerun, initial=%q rerun=%q", initialMetrics.EvaluationProtocol, rerunMetrics.EvaluationProtocol)
	}

	return rerunMetrics
}

func readFisher1936Metrics(t *testing.T, metricsPath string) fisher1936Metrics {
	t.Helper()

	body, err := os.ReadFile(metricsPath)
	if err != nil {
		t.Fatalf("read outputs/metrics.json: %v", err)
	}
	var metrics fisher1936Metrics
	if err := json.Unmarshal(body, &metrics); err != nil {
		t.Fatalf("decode metrics.json: %v", err)
	}
	return metrics
}

func validateFisher1936Metrics(t *testing.T, metrics fisher1936Metrics, metricsPath string) {
	t.Helper()

	if !strings.Contains(strings.ToLower(metrics.PaperTitle), strings.ToLower("multiple measurements in taxonomic problems")) {
		t.Fatalf("expected Fisher paper title in metrics at %s, got %+v", metricsPath, metrics)
	}
	if strings.TrimSpace(metrics.CanonicalURL) != fisher1936CanonicalURL {
		t.Fatalf("expected canonical url %q in metrics at %s, got %+v", fisher1936CanonicalURL, metricsPath, metrics)
	}
	if !strings.Contains(strings.ToLower(metrics.EvaluationProtocol), "leave-one-out") {
		t.Fatalf("expected leave-one-out evaluation protocol in metrics at %s, got %+v", metricsPath, metrics)
	}
	if metrics.LOOAccuracy < fisher1936ExpectedLOOAccuracyMin {
		t.Fatalf("expected loo_accuracy >= %.2f, got %.4f in %s", fisher1936ExpectedLOOAccuracyMin, metrics.LOOAccuracy, metricsPath)
	}
	if len(metrics.ConfusionMatrix) != 3 {
		t.Fatalf("expected 3x3 confusion matrix in %s, got %+v", metricsPath, metrics)
	}
	total := 0
	for _, row := range metrics.ConfusionMatrix {
		if len(row) != 3 {
			t.Fatalf("expected 3x3 confusion matrix rows in %s, got %+v", metricsPath, metrics)
		}
		for _, value := range row {
			total += value
		}
	}
	if total != 150 {
		t.Fatalf("expected 150 classified samples in confusion matrix, got %d in %s", total, metricsPath)
	}
	expectedLabels := []string{"setosa", "versicolor", "virginica"}
	if !reflect.DeepEqual(metrics.ClassLabels, expectedLabels) {
		t.Fatalf("expected class labels %v in %s, got %+v", expectedLabels, metricsPath, metrics)
	}
	if len(metrics.ModelSummary) == 0 {
		t.Fatalf("expected model_summary in %s, got %+v", metricsPath, metrics)
	}
}

func validateFisher1936Report(t *testing.T, reportPath string) {
	t.Helper()

	body, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read outputs/report.md: %v", err)
	}
	text := string(body)
	requirements := []string{
		fisher1936PaperTitle,
		fisher1936CanonicalURL,
		"run_reproduction.py",
		"validate_reproduction.py",
		"leave-one-out",
	}
	for _, needle := range requirements {
		if !strings.Contains(text, needle) {
			t.Fatalf("expected %q in report %s, got:\n%s", needle, reportPath, text)
		}
	}
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "loo_accuracy") && !strings.Contains(lower, "leave-one-out accuracy") {
		t.Fatalf("expected leave-one-out accuracy mention in report %s, got:\n%s", reportPath, text)
	}
}

func runPythonCommand(t *testing.T, ctx context.Context, dir, pythonBin, script string) {
	t.Helper()

	cmd := exec.CommandContext(ctx, pythonBin, script)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run %s in %s: %v\n%s", script, dir, err, strings.TrimSpace(string(out)))
	}
}

func sameFloat(a, b float64) bool {
	return math.Abs(a-b) <= 1e-12
}

func workspacePythonSource(t *testing.T, workspaceRoot string) string {
	t.Helper()

	entries, err := os.ReadDir(workspaceRoot)
	if err != nil {
		t.Fatalf("read workspace root %s: %v", workspaceRoot, err)
	}
	var builder strings.Builder
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".py") {
			continue
		}
		path := filepath.Join(workspaceRoot, entry.Name())
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read python source %s: %v", path, err)
		}
		builder.WriteString("\n# ")
		builder.WriteString(entry.Name())
		builder.WriteByte('\n')
		builder.Write(body)
		builder.WriteByte('\n')
	}
	return builder.String()
}

func seedFisher1936Experiment(t *testing.T, ctx context.Context, store *research.Store) fisherFixture {
	t.Helper()

	researchItemID := testdb.SeedResearchItem(t, ctx, store)
	sourceTitle := "R. A. Fisher (1936) - The Use of Multiple Measurements in Taxonomic Problems"
	canonicalURL := fisher1936CanonicalURL
	proposalSummary := "Reproduce the core Fisher 1936 iris discriminant result in a compact local Python workspace using the canonical iris measurements, deterministic leave-one-out evaluation, and explicit rerun/validation scripts."
	hypothesis := "A faithful Fisher-style linear discriminant on the iris measurements should exceed 0.95 leave-one-out accuracy, perfectly separate setosa, and produce a stable 3x3 confusion matrix without any random split."

	thread, _, err := store.EnsureThreadForResearchItem(ctx, research.EnsureThreadForResearchItemParams{
		ResearchItemID: researchItemID,
		Slug:           "engineer2-e2e-fisher1936-" + uuid.NewString()[:8],
		Title:          "Engineer2 E2E Fisher 1936 Thread",
		Goal:           "Validate the Engineer v2 loop against a compact but proper paper reproduction.",
		Priority:       90,
		Domain:         "ai_ml",
		OwnerKind:      "architect",
		OwnerRef:       "engineer2-e2e",
		MetadataJSON:   json.RawMessage(`{"paper":"fisher1936","evaluation_protocol":"leave_one_out"}`),
	})
	if err != nil {
		t.Fatalf("ensure thread: %v", err)
	}

	proposal, _, err := store.CreateProposal(ctx, research.CreateProposalParams{
		ThreadID:             thread.ID,
		SourceResearchItemID: researchItemID,
		Title:                "Reproduce Fisher 1936 linear discriminant analysis on Iris",
		Summary:              proposalSummary,
		Hypothesis:           hypothesis,
		ExecutionPlanJSON:    json.RawMessage(`{"phases":[{"name":"environment","goal":"install exact runtime dependencies"},{"name":"implementation","goal":"write deterministic reproduction and validation scripts"},{"name":"evaluation","goal":"run leave-one-out classification and write reproducible artifacts"}]}`),
		BaselinesJSON:        json.RawMessage(`[]`),
		EvaluationPlanJSON:   json.RawMessage(`{"primary_axes":["paper_faithfulness","accuracy","reproducibility"],"deliverables":["run_reproduction.py","validate_reproduction.py","outputs/metrics.json","outputs/report.md"],"success_criteria":["loo_accuracy >= 0.95","evaluation protocol is leave-one-out","report includes exact rerun and validation commands"]}`),
		ComputeEstimateJSON:  json.RawMessage(`{"tier":"small","provider_hint":"local_python"}`),
		RiskAssessmentJSON:   json.RawMessage(`{"risks":["agent chooses the wrong model family","agent uses a random train/test split","report omits rerun or validation commands"]}`),
		Status:               "draft",
		CreatedBy:            "engineer2-e2e",
	})
	if err != nil {
		t.Fatalf("create proposal: %v", err)
	}

	successCriteria := json.RawMessage(`{
  "human_readable": [
    "Reproduce Fisher's 1936 iris discriminant analysis with a compact local Python implementation.",
    "Create run_reproduction.py and validate_reproduction.py in the workspace root.",
    "Persist outputs/metrics.json with paper_title, canonical_url, evaluation_protocol, loo_accuracy, confusion_matrix, class_labels, model_summary, and notes.",
    "Persist outputs/report.md with the paper citation, exact rerun command, exact validation command, reproduction scope, loo_accuracy, and interpretation.",
    "Use deterministic leave-one-out evaluation rather than a random split and achieve loo_accuracy >= 0.95."
  ],
  "criteria": [
    {
      "name": "loo_accuracy",
      "threshold": 0.95,
      "direction": "gte",
      "unit": "fraction",
      "baseline": 0.33,
      "negative_result_is_valid": false,
      "notes": "Evaluate with leave-one-out cross-validation across all 150 iris examples."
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
		Name:           "Fisher 1936 Iris discriminant reproduction",
		Objective:      "Produce a compact, inspectable, rerunnable reproduction of Fisher's classical iris discriminant result.",
		TemplateName:   "engineer2-e2e-paper-repro",
		SpecJSON:       json.RawMessage(`{"paper":"fisher1936","evaluation_protocol":"leave_one_out"}`),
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
		Seed:            0,
		RunConfigJSON:   json.RawMessage(`{"paper":"fisher1936","evaluation_protocol":"leave_one_out","dataset":"sklearn.datasets.load_iris"}`),
		WorkspaceURI:    "file:///tmp/autolab-engineer2-e2e",
	})
	if err != nil {
		t.Fatalf("create experiment run: %v", err)
	}

	researchRoot := e2eResearchRoot(t)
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
Paper:
- R. A. Fisher (1936), "The Use of Multiple Measurements in Taxonomic Problems"
- DOI: 10.1111/j.1469-1809.1936.tb02137.x

Reproduction target for this harness:
- use the canonical iris measurements available from sklearn.datasets.load_iris()
- reproduce the core linear discriminant analysis framing from Fisher's paper
- keep the implementation compact and readable
- evaluate deterministically with leave-one-out cross-validation across all 150 samples
- report overall loo_accuracy and the full 3x3 confusion matrix
- highlight that setosa should separate cleanly while versicolor and virginica remain the harder pair

Required deliverables:
- run_reproduction.py
- validate_reproduction.py
- outputs/metrics.json
- outputs/report.md

Validation expectations:
- no random train/test split
- exact rerun command and validation command must be present in the report
- validation script should recompute the key metrics from raw data and compare them against outputs/metrics.json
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

func e2eResearchRoot(t *testing.T) string {
	t.Helper()

	if raw := strings.TrimSpace(os.Getenv(engineerE2EResearchRootEnv)); raw != "" {
		abs, err := filepath.Abs(raw)
		if err != nil {
			t.Fatalf("abs research root %q: %v", raw, err)
		}
		if err := os.MkdirAll(abs, 0o755); err != nil {
			t.Fatalf("create research root %q: %v", abs, err)
		}
		t.Logf("using persistent research root: %s", abs)
		return abs
	}
	if os.Getenv(engineerE2EPreserveWorkspaceEnv) != "" {
		root, err := os.MkdirTemp("", "autolab-engineer2-e2e-*")
		if err != nil {
			t.Fatalf("create preserved research root: %v", err)
		}
		t.Logf("preserving research root: %s", root)
		return root
	}
	return t.TempDir()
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

func fisher1936InitialPrompt() string {
	return strings.TrimSpace(`
You are running a compact paper-reproduction harness for a real classical result.

Read AGENTS.md and the files under context/ before changing anything. You may call:
- autolab_fetch_proposal_context
- autolab_get_critic_feedback
- autolab_declare_ready_for_review

Your task in this first and only iteration:
1. Reproduce the core Fisher 1936 iris discriminant result in a compact local Python project.
2. Use sklearn.datasets.load_iris() as the dataset source.
3. Use sklearn.discriminant_analysis.LinearDiscriminantAnalysis or an equivalent explicit Fisher linear discriminant implementation.
4. Evaluate deterministically with leave-one-out cross-validation across all 150 examples. Do not use a random train/test split.
5. Create run_reproduction.py in the workspace root. Running .venv/bin/python run_reproduction.py must regenerate the outputs from scratch.
6. Create validate_reproduction.py in the workspace root. Running .venv/bin/python validate_reproduction.py must recompute the key metrics from raw data and fail non-zero if outputs/metrics.json is inconsistent.
7. Write outputs/metrics.json with at least:
   - paper_title
   - canonical_url
   - evaluation_protocol
   - loo_accuracy
   - confusion_matrix
   - class_labels
   - model_summary
   - notes
8. Write outputs/report.md with:
   - the full paper title
   - the canonical URL
   - the exact rerun command
   - the exact validation command
   - a short reproduction scope and any deviations
   - the loo_accuracy
   - a short interpretation of the confusion matrix
9. Keep the code compact and readable. Do not browse the web. Work only from local context and locally installable Python packages.
10. When everything is ready, call autolab_declare_ready_for_review with a concise summary.

Do not stop after planning. Complete the reproduction in this first iteration.
`)
}
