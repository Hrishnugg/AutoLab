package engineer2

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

type DispatcherStore interface {
	Store
	SetEngineerSessionMCPTokenHash(ctx context.Context, sessionID, tokenSHA256 string) error
	GetWorkspaceSeedContext(ctx context.Context, proposalID string) (research.WorkspaceSeedContext, bool, error)
	ListEngineerDispatchCandidates(ctx context.Context, limit int) ([]research.EngineerDispatchCandidate, error)
	EnsureExperiment(ctx context.Context, params research.EnsureExperimentParams) (research.Experiment, bool, error)
	CreateExperimentRun(ctx context.Context, params research.CreateExperimentRunParams) (research.ExperimentRun, error)
	UpdateExperimentRunLaunch(ctx context.Context, params research.UpdateExperimentRunLaunchParams) error
}

type SessionSupervisor interface {
	Run(ctx context.Context, session *Session) error
}

type DispatcherConfig struct {
	ResearchRoot                 string
	MCPBaseURL                   string
	OpenCodeVersion              string
	EngineerPlanProvider         string
	EngineerPlanModel            string
	EngineerBuildProvider        string
	EngineerBuildModel           string
	EngineerIterationCap         int
	EngineerTurnsPerIteration    int
	EngineerTokensPerIteration   int
	EngineerDollarsPerExperiment int64
	EngineerSessionTimeout       time.Duration
	EngineerDiskHardQuotaMB      int64
	EngineerTotalTurnsCap        int
	EngineerTotalCostCents       int64
	InitialMode                  string
	InitialPrompt                string
	EnsureVenv                   bool
	UVBinary                     string
}

type DispatcherDependencies struct {
	Logger         *slog.Logger
	Store          DispatcherStore
	Audit          AuditRecorder
	Workspace      WorkspaceManager
	ArtifactReader workspace.ArtifactReader
	RepoCloner     workspace.RepoCloner
	Client         OpenCodeClient
	Signals        SignalRegistry
	Supervisor     SessionSupervisor
	Config         DispatcherConfig
}

type Dispatcher struct {
	logger    *slog.Logger
	deps      DispatcherDependencies
	inFlight  map[string]*dispatchedSession
	inFlightM sync.Mutex
}

type dispatchedSession struct {
	cancel  context.CancelFunc
	done    chan struct{}
	session *Session
}

func NewDispatcher(deps DispatcherDependencies) *Dispatcher {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	if deps.Config.InitialMode == "" {
		deps.Config.InitialMode = "build"
	}
	return &Dispatcher{
		logger:   logger,
		deps:     deps,
		inFlight: make(map[string]*dispatchedSession),
	}
}

func (d *Dispatcher) Dispatch(ctx context.Context, req engineer.DispatchRequest) (engineer.DispatchResult, error) {
	if d == nil {
		return engineer.DispatchResult{}, fmt.Errorf("engineer2 dispatcher is nil")
	}
	if err := d.validate(); err != nil {
		return engineer.DispatchResult{}, err
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 1
	}

	candidates, err := d.deps.Store.ListEngineerDispatchCandidates(ctx, limit)
	if err != nil {
		return engineer.DispatchResult{}, err
	}
	result := engineer.DispatchResult{
		Processed:     len(candidates),
		ExperimentIDs: make([]string, 0, len(candidates)),
		RunIDs:        make([]string, 0, len(candidates)),
	}
	for _, candidate := range candidates {
		experiment, run, ok, err := d.dispatchCandidate(ctx, candidate)
		if err != nil {
			return engineer.DispatchResult{}, err
		}
		if !ok {
			result.ExistingExperiments++
			continue
		}
		result.Dispatched++
		result.ExperimentIDs = append(result.ExperimentIDs, experiment.ID)
		result.RunIDs = append(result.RunIDs, run.ID)
	}
	return result, nil
}

func (d *Dispatcher) Stop(ctx context.Context) error {
	if d == nil {
		return nil
	}
	d.inFlightM.Lock()
	sessions := make([]*dispatchedSession, 0, len(d.inFlight))
	for _, item := range d.inFlight {
		sessions = append(sessions, item)
		item.cancel()
	}
	d.inFlightM.Unlock()

	for _, item := range sessions {
		select {
		case <-item.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (d *Dispatcher) validate() error {
	switch {
	case d.deps.Store == nil:
		return fmt.Errorf("engineer2 dispatcher requires a store")
	case d.deps.Workspace == nil:
		return fmt.Errorf("engineer2 dispatcher requires a workspace manager")
	case d.deps.Client == nil:
		return fmt.Errorf("engineer2 dispatcher requires an opencode client")
	case d.deps.Signals == nil:
		return fmt.Errorf("engineer2 dispatcher requires a signal bus")
	case d.deps.Supervisor == nil:
		return fmt.Errorf("engineer2 dispatcher requires a supervisor")
	case strings.TrimSpace(d.deps.Config.ResearchRoot) == "":
		return fmt.Errorf("engineer2 dispatcher requires a research root")
	case strings.TrimSpace(d.deps.Config.MCPBaseURL) == "":
		return fmt.Errorf("engineer2 dispatcher requires an MCP base URL")
	default:
		return nil
	}
}

func (d *Dispatcher) dispatchCandidate(ctx context.Context, candidate research.EngineerDispatchCandidate) (research.Experiment, research.ExperimentRun, bool, error) {
	experiment, _, err := d.deps.Store.EnsureExperiment(ctx, research.EnsureExperimentParams{
		ProposalID:         candidate.ProposalID,
		ThreadID:           candidate.ThreadID,
		BacklogItemID:      candidate.BacklogItemID,
		ParentExperimentID: candidate.SourceExperimentID,
		ExperimentKind:     experimentKindForCandidate(candidate.BacklogKind),
		Name:               "Experiment: " + firstNonEmpty(candidate.BacklogTitle, candidate.ProposalTitle),
		Objective:          firstNonEmpty(candidate.BacklogObjective, candidate.Hypothesis),
		TemplateName:       "engineer2_reviewed_workspace",
		SpecJSON:           mustJSON(dispatchExperimentSpec(candidate, d.deps.Config)),
		Status:             "running",
		BudgetCents:        defaultInt64(d.deps.Config.EngineerTotalCostCents, d.deps.Config.EngineerDollarsPerExperiment, 2500),
	})
	if err != nil {
		return research.Experiment{}, research.ExperimentRun{}, false, err
	}
	if !d.reserveExperiment(experiment.ID) {
		return experiment, research.ExperimentRun{}, false, nil
	}

	releaseReservation := true
	defer func() {
		if releaseReservation {
			d.releaseExperiment(experiment.ID)
		}
	}()

	sessionRow, err := d.prepareSession(ctx, experiment.ID)
	if err != nil {
		return research.Experiment{}, research.ExperimentRun{}, false, err
	}
	if sessionRow.IterationCount > 0 || (sessionRow.OpencodeSessionID != nil && strings.TrimSpace(*sessionRow.OpencodeSessionID) != "") {
		return experiment, research.ExperimentRun{}, false, nil
	}

	token, err := generateMCPBearerToken(sessionRow.ID)
	if err != nil {
		return research.Experiment{}, research.ExperimentRun{}, false, err
	}
	if err := d.deps.Store.SetEngineerSessionMCPTokenHash(ctx, sessionRow.ID, research.HashEngineerMCPToken(token)); err != nil {
		return research.Experiment{}, research.ExperimentRun{}, false, err
	}
	agentsFile, openCodeConfig, scratchpad, contextManifest, err := d.buildWorkspaceSeedFiles(ctx, candidate, experiment, token)
	if err != nil {
		return research.Experiment{}, research.ExperimentRun{}, false, err
	}

	run, err := d.deps.Store.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:    experiment.ID,
		ProviderName:    "engineer2",
		RunStatus:       "running",
		CodeRef:         "",
		DatasetRefsJSON: json.RawMessage(`["engineer2-authoring"]`),
		EnvironmentRef:  "engineer2",
		Seed:            42,
		RunConfigJSON: mustJSON(map[string]any{
			"phase":               "engineer2_authoring",
			"engineer_session_id": sessionRow.ID,
			"proposal_id":         candidate.ProposalID,
			"thread_id":           candidate.ThreadID,
		}),
		WorkspaceURI: "",
		ProviderMetadataJSON: mustJSON(map[string]any{
			"phase":               "engineer2_authoring",
			"engineer_session_id": sessionRow.ID,
		}),
	})
	if err != nil {
		return research.Experiment{}, research.ExperimentRun{}, false, err
	}

	session, err := Start(ctx, Dependencies{
		Logger:    d.logger,
		Store:     d.deps.Store,
		Audit:     d.deps.Audit,
		Workspace: d.deps.Workspace,
		Client:    d.deps.Client,
		Signals:   d.deps.Signals,
	}, StartInput{
		ExperimentID:           experiment.ID,
		ProposalID:             candidate.ProposalID,
		ThreadID:               candidate.ThreadID,
		ExperimentRunID:        run.ID,
		InitialMode:            defaultString(d.deps.Config.InitialMode, "build"),
		Budget:                 d.buildBudget(),
		AgentsFile:             agentsFile,
		OpenCodeConfig:         openCodeConfig,
		ScratchpadFile:         scratchpad,
		InitialContextManifest: contextManifest,
		InitialCommitMessage:   "initial engineer workspace",
		InitialPrompt:          d.initialPrompt(candidate),
		PlanModel:              opencode.ModelRef{ProviderID: d.deps.Config.EngineerPlanProvider, ModelID: d.deps.Config.EngineerPlanModel},
		BuildModel:             opencode.ModelRef{ProviderID: d.deps.Config.EngineerBuildProvider, ModelID: d.deps.Config.EngineerBuildModel},
		OpenCodeTitle:          firstNonEmpty(candidate.BacklogTitle, candidate.ProposalTitle),
		OpenCodeVersion:        defaultString(d.deps.Config.OpenCodeVersion, "unknown"),
	})
	if err != nil {
		d.markRunFailed(context.Background(), experiment.ID, run.ID, "start engineer2 session: "+err.Error())
		return research.Experiment{}, research.ExperimentRun{}, false, err
	}

	if err := d.deps.Store.UpdateExperimentRunLaunch(ctx, research.UpdateExperimentRunLaunchParams{
		ExperimentID:    experiment.ID,
		RunID:           run.ID,
		Status:          "running",
		CodeRef:         session.Workspace.InitialCommitSHA,
		DatasetRefsJSON: json.RawMessage(`["engineer2-authoring"]`),
		EnvironmentRef:  "engineer2",
		Seed:            42,
		RunConfigJSON: mustJSON(map[string]any{
			"phase":               "engineer2_authoring",
			"engineer_session_id": session.ID,
			"opencode_session_id": session.OpenCodeSessionID,
			"workspace_root":      session.Workspace.Layout.Root,
			"git_root":            session.Workspace.GitRoot,
		}),
		WorkspaceURI: storage.FileURIFromPath(session.Workspace.Layout.Root),
		ProviderMetadataJSON: mustJSON(map[string]any{
			"phase":               "engineer2_authoring",
			"engineer_session_id": session.ID,
			"opencode_session_id": session.OpenCodeSessionID,
		}),
	}); err != nil {
		_ = session.Kill(context.Background(), "killed:authoring_anchor_update_failed")
		return research.Experiment{}, research.ExperimentRun{}, false, err
	}

	run.WorkspaceURI = storage.FileURIFromPath(session.Workspace.Layout.Root)
	run.Status = "running"
	run.ProviderName = "engineer2"
	d.runSupervisedSession(ctx, experiment.ID, session)
	releaseReservation = false
	return experiment, run, true, nil
}

func (d *Dispatcher) reserveExperiment(experimentID string) bool {
	d.inFlightM.Lock()
	defer d.inFlightM.Unlock()
	if _, ok := d.inFlight[experimentID]; ok {
		return false
	}
	d.inFlight[experimentID] = &dispatchedSession{cancel: func() {}, done: make(chan struct{})}
	return true
}

func (d *Dispatcher) releaseExperiment(experimentID string) {
	d.inFlightM.Lock()
	delete(d.inFlight, experimentID)
	d.inFlightM.Unlock()
}

func (d *Dispatcher) runSupervisedSession(ctx context.Context, experimentID string, session *Session) {
	runCtx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	session.attachPostRunChannel(4)

	d.inFlightM.Lock()
	d.inFlight[experimentID] = &dispatchedSession{cancel: cancel, done: done, session: session}
	d.inFlightM.Unlock()

	go func() {
		defer close(done)
		defer d.releaseExperiment(experimentID)
		if err := d.deps.Supervisor.Run(runCtx, session); err != nil && d.logger != nil {
			d.logger.Error("engineer2 supervised session failed", "experiment_id", experimentID, "engineer_session_id", session.ID, "error", err)
		}
	}()
	_ = ctx
}

func (d *Dispatcher) prepareSession(ctx context.Context, experimentID string) (research.EngineerSession, error) {
	current, ok, err := d.deps.Store.GetEngineerSessionByExperiment(ctx, experimentID)
	if err != nil {
		return research.EngineerSession{}, err
	}
	if ok {
		return current, nil
	}
	return d.deps.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experimentID,
		OpencodeVersion: defaultString(d.deps.Config.OpenCodeVersion, "unknown"),
		Status:          "running",
		MetadataJSON:    json.RawMessage(`{"created_by":"engineer2_dispatcher"}`),
	})
}

func (d *Dispatcher) buildWorkspaceSeedFiles(ctx context.Context, candidate research.EngineerDispatchCandidate, experiment research.Experiment, bearerToken string) ([]byte, []byte, []byte, []byte, error) {
	layout, err := workspace.LayoutForExperiment(d.deps.Config.ResearchRoot, candidate.ThreadID, experiment.ID)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	seed, _, err := d.deps.Store.GetWorkspaceSeedContext(ctx, candidate.ProposalID)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	agentsFile, err := workspace.GenerateAgentsFile(workspace.AgentsFileInput{
		ExperimentID:              experiment.ID,
		ThreadID:                  candidate.ThreadID,
		ProposalTitle:             candidate.ProposalTitle,
		ProposalSummary:           candidate.ProposalSummary,
		Hypothesis:                candidate.Hypothesis,
		SourceTitle:               seed.SourceTitle,
		CanonicalURL:              seed.CanonicalURL,
		SuccessCriteriaJSON:       seed.SuccessCriteriaJSON,
		ExecutionProvider:         selectExecutionProvider(candidate),
		WorkspaceRoot:             layout.Root,
		IterationCap:              d.deps.Config.EngineerIterationCap,
		TurnsPerIteration:         d.deps.Config.EngineerTurnsPerIteration,
		ParentExperimentID:        deref(candidate.SourceExperimentID),
		DollarsPerExperimentCents: defaultInt64(d.deps.Config.EngineerDollarsPerExperiment, d.deps.Config.EngineerTotalCostCents, 2500),
		DiskHardQuotaMB:           defaultInt64(d.deps.Config.EngineerDiskHardQuotaMB, 20480),
		ReferencedFiles:           []string{"context/source.json", "context/context_manifest.json", "outputs/"},
	})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	openCodeConfig, err := workspace.GenerateOpenCodeConfig(workspace.OpenCodeConfigInput{
		MCPBaseURL:       d.deps.Config.MCPBaseURL,
		MCPAuthToken:     bearerToken,
		PlanProvider:     d.deps.Config.EngineerPlanProvider,
		PlanModel:        d.deps.Config.EngineerPlanModel,
		BuildProvider:    d.deps.Config.EngineerBuildProvider,
		BuildModel:       d.deps.Config.EngineerBuildModel,
		DenyExternalDir:  true,
		DenyNetworkTools: false,
	})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	contextManifest, err := json.MarshalIndent(map[string]any{
		"proposal_id":   candidate.ProposalID,
		"thread_id":     candidate.ThreadID,
		"experiment_id": experiment.ID,
		"files":         []string{},
		"reference_repo": map[string]any{
			"status": "not_requested",
		},
	}, "", "  ")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return agentsFile, openCodeConfig, []byte("# Scratchpad\n\n"), contextManifest, nil
}

func (d *Dispatcher) buildBudget() Budget {
	return Budget{
		IterationCap:       d.deps.Config.EngineerIterationCap,
		TotalTurnsCap:      d.deps.Config.EngineerTotalTurnsCap,
		TurnsPerIteration:  d.deps.Config.EngineerTurnsPerIteration,
		TokensPerIteration: int64(d.deps.Config.EngineerTokensPerIteration),
		TotalCostCents:     d.deps.Config.EngineerTotalCostCents,
		WallClock:          d.deps.Config.EngineerSessionTimeout,
		DiskHardBytes:      d.deps.Config.EngineerDiskHardQuotaMB * 1024 * 1024,
	}
}

func (d *Dispatcher) initialPrompt(candidate research.EngineerDispatchCandidate) string {
	if prompt := strings.TrimSpace(d.deps.Config.InitialPrompt); prompt != "" {
		return prompt
	}
	var b strings.Builder
	b.WriteString("Implement the approved research proposal in this workspace.\n\n")
	b.WriteString("Proposal: ")
	b.WriteString(strings.TrimSpace(candidate.ProposalTitle))
	b.WriteString("\n\nHypothesis:\n")
	b.WriteString(strings.TrimSpace(candidate.Hypothesis))
	b.WriteString("\n\nWrite runnable code, collect metrics, and place durable outputs under outputs/. When the workspace is ready, call autolab_declare_ready_for_review with a concise summary.")
	return strings.TrimSpace(b.String())
}

func (d *Dispatcher) markRunFailed(ctx context.Context, experimentID, runID, summary string) {
	now := time.Now().UTC()
	_ = d.deps.Store.ApplyExperimentRunSync(ctx, research.ApplyExperimentRunSyncParams{
		ExperimentID:              experimentID,
		RunID:                     runID,
		Status:                    "failed",
		MetricsJSON:               json.RawMessage(`{}`),
		FailureSummary:            summary,
		FailureClass:              "engineer2_dispatch",
		FailureStage:              "session_start",
		Retryable:                 true,
		RecommendedOperatorAction: "inspect_engineer_session",
		ProviderMetadataJSON:      mustJSON(map[string]any{"phase": "engineer2_authoring", "error": summary}),
		FinishedAt:                &now,
	})
}

type HydratingWorkspaceManagerConfig struct {
	EnsureVenv bool
	UVBinary   string
}

type HydratingWorkspaceManager struct {
	Base      WorkspaceManager
	SeedStore interface {
		GetWorkspaceSeedContext(ctx context.Context, proposalID string) (research.WorkspaceSeedContext, bool, error)
	}
	ArtifactReader workspace.ArtifactReader
	RepoCloner     workspace.RepoCloner
	Config         HydratingWorkspaceManagerConfig
}

func NewHydratingWorkspaceManager(base WorkspaceManager, store interface {
	GetWorkspaceSeedContext(ctx context.Context, proposalID string) (research.WorkspaceSeedContext, bool, error)
}, artifactReader workspace.ArtifactReader, repoCloner workspace.RepoCloner, cfg HydratingWorkspaceManagerConfig) *HydratingWorkspaceManager {
	return &HydratingWorkspaceManager{
		Base:           base,
		SeedStore:      store,
		ArtifactReader: artifactReader,
		RepoCloner:     repoCloner,
		Config:         cfg,
	}
}

func (m *HydratingWorkspaceManager) Materialize(ctx context.Context, req workspace.MaterializeRequest) (workspace.MaterializedWorkspace, error) {
	if m == nil || m.Base == nil {
		return workspace.MaterializedWorkspace{}, fmt.Errorf("hydrating workspace manager requires a base manager")
	}
	materialized, err := m.Base.Materialize(ctx, req)
	if err != nil {
		return workspace.MaterializedWorkspace{}, err
	}
	if m.SeedStore != nil && strings.TrimSpace(req.ProposalID) != "" {
		seed, ok, err := m.SeedStore.GetWorkspaceSeedContext(ctx, req.ProposalID)
		if err != nil {
			return workspace.MaterializedWorkspace{}, err
		}
		if ok {
			if _, err := workspace.HydrateContext(ctx, materialized.Layout, workspace.ContextHydrationRequest{
				SeedContext:    workspaceSeedFromResearch(seed, req.ExperimentID),
				ArtifactReader: m.ArtifactReader,
				RepoCloner:     m.RepoCloner,
			}); err != nil {
				return workspace.MaterializedWorkspace{}, err
			}
			if dirty, err := m.Base.HasChanges(ctx, materialized.Layout.Root); err != nil {
				return workspace.MaterializedWorkspace{}, err
			} else if dirty {
				sha, err := m.Base.CommitAndTag(ctx, materialized.Layout.Root, "hydrate workspace context", "")
				if err != nil {
					return workspace.MaterializedWorkspace{}, err
				}
				materialized.InitialCommitSHA = sha
			}
		}
	}
	if m.Config.EnsureVenv {
		if err := excludeVenvFromGit(materialized.Layout.Root); err != nil {
			return workspace.MaterializedWorkspace{}, err
		}
		if err := workspace.EnsureVenv(ctx, materialized.Layout, workspace.VenvRequest{UVBinary: m.Config.UVBinary}); err != nil {
			return workspace.MaterializedWorkspace{}, err
		}
	}
	return materialized, nil
}

func excludeVenvFromGit(root string) error {
	excludePath := filepath.Join(strings.TrimSpace(root), ".git", "info", "exclude")
	body, err := os.ReadFile(excludePath)
	if err != nil {
		return fmt.Errorf("read git exclude file: %w", err)
	}
	if strings.Contains(string(body), "\n.venv/\n") || strings.HasSuffix(string(body), "\n.venv/") {
		return nil
	}
	if len(body) > 0 && body[len(body)-1] != '\n' {
		body = append(body, '\n')
	}
	body = append(body, []byte(".venv/\n")...)
	if err := os.WriteFile(excludePath, body, 0o644); err != nil {
		return fmt.Errorf("write git exclude file: %w", err)
	}
	return nil
}

func (m *HydratingWorkspaceManager) HasChanges(ctx context.Context, dir string) (bool, error) {
	return m.Base.HasChanges(ctx, dir)
}

func (m *HydratingWorkspaceManager) CommitAndTag(ctx context.Context, dir, msg, tag string) (string, error) {
	return m.Base.CommitAndTag(ctx, dir, msg, tag)
}

func (m *HydratingWorkspaceManager) Tag(ctx context.Context, dir, tag string) (string, error) {
	return m.Base.Tag(ctx, dir, tag)
}

func (m *HydratingWorkspaceManager) HeadSHA(ctx context.Context, dir string) (string, error) {
	return m.Base.HeadSHA(ctx, dir)
}

func workspaceSeedFromResearch(seed research.WorkspaceSeedContext, fallbackExperimentID string) workspace.SeedContext {
	experimentID := strings.TrimSpace(seed.ExperimentID)
	if experimentID == "" {
		experimentID = strings.TrimSpace(fallbackExperimentID)
	}
	return workspace.SeedContext{
		ProposalID:           seed.ProposalID,
		ThreadID:             seed.ThreadID,
		ExperimentID:         experimentID,
		ProposalTitle:        seed.ProposalTitle,
		ProposalSummary:      seed.ProposalSummary,
		Hypothesis:           seed.Hypothesis,
		SourceResearchItemID: seed.SourceResearchItemID,
		SourceTitle:          seed.SourceTitle,
		CanonicalURL:         seed.CanonicalURL,
		SuccessCriteriaJSON:  seed.SuccessCriteriaJSON,
		SourceMetadataJSON:   seed.SourceMetadataJSON,
		ObservationMetadata:  seed.ObservationMetadata,
		SourcePDFStorageURI:  seed.SourcePDFStorageURI,
		FullText:             seed.FullText,
	}
}

func dispatchExperimentSpec(candidate research.EngineerDispatchCandidate, cfg DispatcherConfig) map[string]any {
	return map[string]any{
		"proposal_id":       candidate.ProposalID,
		"thread_id":         candidate.ThreadID,
		"backlog_item_id":   deref(candidate.BacklogItemID),
		"backlog_kind":      candidate.BacklogKind,
		"backlog_title":     candidate.BacklogTitle,
		"backlog_objective": candidate.BacklogObjective,
		"title":             firstNonEmpty(candidate.BacklogTitle, candidate.ProposalTitle),
		"summary":           candidate.ProposalSummary,
		"hypothesis":        candidate.Hypothesis,
		"execution_plan":    rawJSONToAny(candidate.ExecutionPlanJSON),
		"evaluation_plan":   rawJSONToAny(candidate.EvaluationPlanJSON),
		"compute_estimate":  rawJSONToAny(candidate.ComputeEstimateJSON),
		"risk_assessment":   rawJSONToAny(candidate.RiskAssessmentJSON),
		"approved_by":       candidate.ApprovedBy,
		"budget_cents":      defaultInt64(cfg.EngineerTotalCostCents, cfg.EngineerDollarsPerExperiment, 2500),
		"source":            "engineer2_dispatcher",
	}
}

func generateMCPBearerToken(sessionID string) (string, error) {
	var random [24]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return "session:" + strings.TrimSpace(sessionID) + ":" + hex.EncodeToString(random[:]), nil
}

func selectExecutionProvider(candidate research.EngineerDispatchCandidate) string {
	var parsed struct {
		ExecutionMode string `json:"execution_mode"`
		ProviderHint  string `json:"provider_hint"`
	}
	_ = json.Unmarshal(candidate.ComputeEstimateJSON, &parsed)
	return firstNonEmpty(parsed.ExecutionMode, parsed.ProviderHint, "local_python")
}

func rawJSONToAny(data json.RawMessage) any {
	if len(data) == 0 {
		return map[string]any{}
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return string(data)
	}
	return value
}

func experimentKindForCandidate(kind string) string {
	switch strings.TrimSpace(kind) {
	case "ablation", "follow_up", "rerun":
		return strings.TrimSpace(kind)
	default:
		return "primary"
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}

func defaultInt64(values ...int64) int64 {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
