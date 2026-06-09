package engineer2

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/mcpserver"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

type Store interface {
	GetEngineerSession(ctx context.Context, sessionID string) (research.EngineerSession, bool, error)
	GetEngineerSessionByExperiment(ctx context.Context, experimentID string) (research.EngineerSession, bool, error)
	GetEngineerSessionContext(ctx context.Context, sessionID string) (research.EngineerSessionContext, bool, error)
	GetLatestCriticReviewForSession(ctx context.Context, sessionID string) (research.SessionCriticReview, bool, error)
	CreateEngineerSession(ctx context.Context, params research.CreateEngineerSessionParams) (research.EngineerSession, error)
	SetEngineerSessionOpenCodeSessionID(ctx context.Context, sessionID, opencodeSessionID string) error
	IncrementEngineerSessionIterationCount(ctx context.Context, sessionID string) (int, error)
	UpdateEngineerSessionDiskPeak(ctx context.Context, sessionID string, diskBytesPeak int64) error
	TerminateEngineerSession(ctx context.Context, params research.TerminateEngineerSessionParams) error
	CreateWorkflowRun(ctx context.Context, params research.CreateWorkflowRunParams) (research.WorkflowRun, error)
	StartWorkflowRun(ctx context.Context, id string) error
	CompleteWorkflowRun(ctx context.Context, params research.CompleteWorkflowRunParams) error
	CreateEngineerIteration(ctx context.Context, params research.CreateEngineerIterationParams) (research.EngineerIteration, error)
	ListEngineerIterationsBySession(ctx context.Context, sessionID string) ([]research.EngineerIteration, error)
	MarkEngineerIterationReady(ctx context.Context, params research.MarkEngineerIterationReadyParams) error
	TerminateEngineerIteration(ctx context.Context, iterationID string, endedAt *time.Time) error
	EnsurePromptVersion(ctx context.Context, params research.EnsurePromptVersionParams) (research.PromptVersion, error)
	SetExperimentWorkspace(ctx context.Context, experimentID, workspacePath, workspaceGitRoot string) error
	SetExperimentRunGitMetadata(ctx context.Context, runID, gitSHA string, iteration int) error
	ApplyExperimentRunSync(ctx context.Context, params research.ApplyExperimentRunSyncParams) error
}

type AuditRecorder interface {
	CreateAuditEvent(ctx context.Context, params research.CreateAuditEventParams) (research.AuditEvent, error)
}

type WorkspaceManager interface {
	Materialize(ctx context.Context, req workspace.MaterializeRequest) (workspace.MaterializedWorkspace, error)
	HasChanges(ctx context.Context, dir string) (bool, error)
	CommitAndTag(ctx context.Context, dir, msg, tag string) (string, error)
	Tag(ctx context.Context, dir, tag string) (string, error)
	HeadSHA(ctx context.Context, dir string) (string, error)
}

type OpenCodeClient interface {
	CreateSession(ctx context.Context, in opencode.CreateSessionInput) (opencode.Session, error)
	Prompt(ctx context.Context, sessionID string, in opencode.PromptInput) error
	Abort(ctx context.Context, sessionID, directory string) error
}

type SignalRegistry interface {
	Register(sessionID string) <-chan mcpserver.Signal
	Release(sessionID string)
}

type Dependencies struct {
	Logger    *slog.Logger
	Store     Store
	Audit     AuditRecorder
	Workspace WorkspaceManager
	Client    OpenCodeClient
	Signals   SignalRegistry
}

type StartInput struct {
	ExperimentID           string
	ProposalID             string
	ThreadID               string
	ExperimentRunID        string
	InitialMode            string
	Budget                 Budget
	AgentsFile             []byte
	OpenCodeConfig         []byte
	ScratchpadFile         []byte
	RequirementsFile       []byte
	InitialContextManifest []byte
	InitialCommitMessage   string
	InitialPrompt          string
	PlanModel              opencode.ModelRef
	BuildModel             opencode.ModelRef
	OpenCodeTitle          string
	OpenCodeVersion        string
}

type ResumeInput struct {
	Feedback string
	Mode     string
	Model    *opencode.ModelRef
}

type ReadySnapshot struct {
	SessionID       string `json:"session_id"`
	IterationID     string `json:"iteration_id"`
	IterationNumber int    `json:"iteration_number"`
	GitSHA          string `json:"git_sha"`
	GitTag          string `json:"git_tag"`
	Summary         string `json:"summary"`
}

type Session struct {
	ID                string
	ExperimentID      string
	ProposalID        string
	ThreadID          string
	ExperimentRunID   string
	Workspace         workspace.MaterializedWorkspace
	OpenCodeSessionID string
	Budget            Budget

	logger               *slog.Logger
	store                Store
	audit                AuditRecorder
	workspace            WorkspaceManager
	client               OpenCodeClient
	signals              SignalRegistry
	signalCh             <-chan mcpserver.Signal
	sessionWorkflowRunID string
	planPromptVersionID  *string
	buildPromptVersionID *string
	planModel            *opencode.ModelRef
	buildModel           *opencode.ModelRef
	pendingPrompt        string
	pendingMode          string
	pendingModel         *opencode.ModelRef
	postRunCh            chan PostRunInput

	mu              sync.Mutex
	closed          bool
	awaitingFullRun bool
	state           BudgetState
}

func Start(ctx context.Context, deps Dependencies, in StartInput) (*Session, error) {
	if err := validateDependencies(deps); err != nil {
		return nil, err
	}
	if err := validateStartInput(in); err != nil {
		return nil, err
	}

	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	planPV, err := deps.Store.EnsurePromptVersion(ctx, opencode.PromptVersionParams("plan"))
	if err != nil {
		return nil, fmt.Errorf("ensure engineer plan prompt version: %w", err)
	}
	buildPV, err := deps.Store.EnsurePromptVersion(ctx, opencode.PromptVersionParams("build"))
	if err != nil {
		return nil, fmt.Errorf("ensure engineer build prompt version: %w", err)
	}

	sessionRow, err := ensureEngineerSession(ctx, deps.Store, in.ExperimentID, in.OpenCodeVersion)
	if err != nil {
		return nil, err
	}

	sessionRun, err := deps.Store.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind:     "engineer_session",
		TargetKind:       "experiment",
		TargetID:         stringPtr(in.ExperimentID),
		InputPayloadJSON: mustJSON(map[string]any{"experiment_id": in.ExperimentID, "proposal_id": in.ProposalID, "thread_id": in.ThreadID}),
	})
	if err != nil {
		return nil, fmt.Errorf("create engineer session workflow run: %w", err)
	}
	if err := deps.Store.StartWorkflowRun(ctx, sessionRun.ID); err != nil {
		return nil, fmt.Errorf("start engineer session workflow run: %w", err)
	}

	ws, err := deps.Workspace.Materialize(ctx, workspace.MaterializeRequest{
		ProposalID:             strings.TrimSpace(in.ProposalID),
		ThreadID:               strings.TrimSpace(in.ThreadID),
		ExperimentID:           strings.TrimSpace(in.ExperimentID),
		AgentsFile:             append([]byte(nil), in.AgentsFile...),
		OpenCodeConfig:         append([]byte(nil), in.OpenCodeConfig...),
		ScratchpadFile:         append([]byte(nil), in.ScratchpadFile...),
		RequirementsFile:       append([]byte(nil), in.RequirementsFile...),
		InitialContextManifest: append([]byte(nil), in.InitialContextManifest...),
		InitialCommitMessage:   strings.TrimSpace(in.InitialCommitMessage),
	})
	if err != nil {
		_ = deps.Store.CompleteWorkflowRun(context.Background(), research.CompleteWorkflowRunParams{
			ID:           sessionRun.ID,
			Status:       "failed",
			Error:        err.Error(),
			FailureStage: "workspace_materialize",
		})
		_ = deps.Store.TerminateEngineerSession(context.Background(), research.TerminateEngineerSessionParams{
			ID:             sessionRow.ID,
			Status:         "killed",
			TerminalReason: "workspace_materialize_failed",
		})
		return nil, fmt.Errorf("materialize workspace: %w", err)
	}
	if err := deps.Store.SetExperimentWorkspace(ctx, in.ExperimentID, ws.Layout.Root, ws.GitRoot); err != nil && logger != nil {
		logger.Warn("set experiment workspace", "experiment_id", in.ExperimentID, "error", err)
	}

	openCodeSession, err := deps.Client.CreateSession(ctx, opencode.CreateSessionInput{
		Directory: ws.Layout.Root,
		Title:     openCodeTitle(in),
	})
	if err != nil {
		_ = deps.Store.CompleteWorkflowRun(context.Background(), research.CompleteWorkflowRunParams{
			ID:           sessionRun.ID,
			Status:       "failed",
			Error:        err.Error(),
			FailureStage: "opencode_create_session",
		})
		_ = deps.Store.TerminateEngineerSession(context.Background(), research.TerminateEngineerSessionParams{
			ID:             sessionRow.ID,
			Status:         "killed",
			TerminalReason: "opencode_create_session_failed",
		})
		return nil, fmt.Errorf("create opencode session: %w", err)
	}
	if err := deps.Store.SetEngineerSessionOpenCodeSessionID(ctx, sessionRow.ID, openCodeSession.ID); err != nil {
		return nil, fmt.Errorf("persist engineer opencode session id: %w", err)
	}

	session := &Session{
		ID:                   sessionRow.ID,
		ExperimentID:         strings.TrimSpace(in.ExperimentID),
		ProposalID:           strings.TrimSpace(in.ProposalID),
		ThreadID:             strings.TrimSpace(in.ThreadID),
		ExperimentRunID:      strings.TrimSpace(in.ExperimentRunID),
		Workspace:            ws,
		OpenCodeSessionID:    openCodeSession.ID,
		Budget:               in.Budget,
		logger:               logger.With("engineer_session_id", sessionRow.ID, "experiment_id", in.ExperimentID),
		store:                deps.Store,
		audit:                deps.Audit,
		workspace:            deps.Workspace,
		client:               deps.Client,
		signals:              deps.Signals,
		sessionWorkflowRunID: sessionRun.ID,
		planPromptVersionID:  stringPtr(planPV.ID),
		buildPromptVersionID: stringPtr(buildPV.ID),
		planModel:            cloneModel(in.PlanModel),
		buildModel:           cloneModel(in.BuildModel),
		state: BudgetState{
			StartedAt: sessionRow.StartedAt.UTC(),
		},
	}
	if deps.Signals != nil {
		session.signalCh = deps.Signals.Register(sessionRow.ID)
	}

	session.recordAudit(ctx, "engineer_session_started", map[string]any{
		"engineer_session_id": session.ID,
		"workspace_path":      ws.Layout.Root,
		"workspace_git_root":  ws.GitRoot,
		"opencode_session_id": openCodeSession.ID,
	})

	initialMode := strings.TrimSpace(in.InitialMode)
	if initialMode == "" {
		initialMode = "plan"
	}
	initialMode = normalizeMode(initialMode)
	if _, _, err := session.createIteration(ctx, initialMode); err != nil {
		_ = session.Kill(context.Background(), "killed:iteration_start_failed")
		return nil, err
	}
	session.setPendingPrompt(initialMode, session.modelForMode(initialMode), strings.TrimSpace(in.InitialPrompt))

	return session, nil
}

func (s *Session) CurrentIteration(ctx context.Context) (research.EngineerIteration, error) {
	if s == nil {
		return research.EngineerIteration{}, fmt.Errorf("engineer session is nil")
	}
	rows, err := s.store.ListEngineerIterationsBySession(ctx, s.ID)
	if err != nil {
		return research.EngineerIteration{}, err
	}
	if len(rows) == 0 {
		return research.EngineerIteration{}, fmt.Errorf("no engineer iteration for session %s", s.ID)
	}
	return rows[len(rows)-1], nil
}

func (s *Session) SnapshotReady(ctx context.Context, summary string) (ReadySnapshot, error) {
	if s == nil {
		return ReadySnapshot{}, fmt.Errorf("engineer session is nil")
	}
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return ReadySnapshot{}, fmt.Errorf("ready summary is required")
	}

	iteration, err := s.CurrentIteration(ctx)
	if err != nil {
		return ReadySnapshot{}, err
	}
	if iteration.Status != "authoring" {
		return ReadySnapshot{}, fmt.Errorf("iteration %s is not authoring", iteration.ID)
	}

	tag := fmt.Sprintf("iter-%d-ready", iteration.IterationNumber)
	commitMessage := fmt.Sprintf("iteration %d ready for review: %s", iteration.IterationNumber, truncate(summary, 72))

	dirty, err := s.workspace.HasChanges(ctx, s.Workspace.Layout.Root)
	if err != nil {
		return ReadySnapshot{}, fmt.Errorf("check workspace changes: %w", err)
	}

	var sha string
	if dirty {
		sha, err = s.workspace.CommitAndTag(ctx, s.Workspace.Layout.Root, commitMessage, tag)
	} else {
		sha, err = s.workspace.Tag(ctx, s.Workspace.Layout.Root, tag)
	}
	if err != nil {
		return ReadySnapshot{}, fmt.Errorf("snapshot workspace: %w", err)
	}

	if err := s.store.MarkEngineerIterationReady(ctx, research.MarkEngineerIterationReadyParams{
		ID:          iteration.ID,
		ReadyGitSHA: sha,
		ReadyGitTag: tag,
		Scratchpad:  summary,
	}); err != nil {
		return ReadySnapshot{}, fmt.Errorf("mark engineer iteration ready: %w", err)
	}
	if s.ExperimentRunID != "" {
		if err := s.store.SetExperimentRunGitMetadata(ctx, s.ExperimentRunID, sha, iteration.IterationNumber); err != nil {
			return ReadySnapshot{}, fmt.Errorf("set experiment run git metadata: %w", err)
		}
	}
	if iteration.WorkflowRunID != nil && strings.TrimSpace(*iteration.WorkflowRunID) != "" {
		if err := s.store.CompleteWorkflowRun(ctx, research.CompleteWorkflowRunParams{
			ID:                strings.TrimSpace(*iteration.WorkflowRunID),
			Status:            "succeeded",
			OutputPayloadJSON: mustJSON(map[string]any{"summary": summary, "git_sha": sha, "git_tag": tag}),
		}); err != nil {
			return ReadySnapshot{}, fmt.Errorf("complete engineer iteration workflow run: %w", err)
		}
	}

	s.recordAudit(ctx, "engineer_ready_for_review", map[string]any{
		"engineer_session_id": s.ID,
		"iteration_id":        iteration.ID,
		"iteration_number":    iteration.IterationNumber,
		"summary":             summary,
		"git_sha":             sha,
		"git_tag":             tag,
	})

	return ReadySnapshot{
		SessionID:       s.ID,
		IterationID:     iteration.ID,
		IterationNumber: iteration.IterationNumber,
		GitSHA:          sha,
		GitTag:          tag,
		Summary:         summary,
	}, nil
}

func (s *Session) Resume(ctx context.Context, in ResumeInput) (research.EngineerIteration, error) {
	if s == nil {
		return research.EngineerIteration{}, fmt.Errorf("engineer session is nil")
	}

	feedback := strings.TrimSpace(in.Feedback)
	if feedback == "" {
		return research.EngineerIteration{}, fmt.Errorf("resume feedback is required")
	}

	prev, err := s.CurrentIteration(ctx)
	if err != nil {
		return research.EngineerIteration{}, err
	}
	mode := normalizeMode(in.Mode)
	prompt := buildResumePrompt(prev, feedback)
	model := in.Model
	if model == nil {
		model = s.modelForMode(mode)
	}
	return s.startIteration(ctx, mode, model, prompt)
}

func (s *Session) Kill(ctx context.Context, reason string) error {
	if s == nil {
		return nil
	}

	reason = strings.TrimSpace(reason)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()

	sessionStatus := engineerSessionStatus(reason)
	workflowStatus := workflowRunStatusForSession(sessionStatus)
	failureClass, failureStage, retryable, recommendedAction := engineerSessionFailureMetadata(reason, sessionStatus)
	var firstErr error

	if s.client != nil && s.OpenCodeSessionID != "" && shouldAbortOpenCodeSession(reason) {
		if err := s.client.Abort(ctx, s.OpenCodeSessionID, s.Workspace.Layout.Root); err != nil {
			firstErr = err
		}
	}
	if s.signals != nil {
		s.signals.Release(s.ID)
	}

	if iteration, err := s.CurrentIteration(ctx); err == nil {
		if iteration.Status == "authoring" {
			if termErr := s.store.TerminateEngineerIteration(ctx, iteration.ID, nil); termErr != nil && firstErr == nil {
				firstErr = termErr
			}
			if iteration.WorkflowRunID != nil && strings.TrimSpace(*iteration.WorkflowRunID) != "" {
				if completeErr := s.store.CompleteWorkflowRun(ctx, research.CompleteWorkflowRunParams{
					ID:                        strings.TrimSpace(*iteration.WorkflowRunID),
					Status:                    workflowStatus,
					Error:                     reason,
					FailureClass:              failureClass,
					FailureStage:              failureStage,
					Retryable:                 retryable,
					RecommendedOperatorAction: recommendedAction,
				}); completeErr != nil && firstErr == nil {
					firstErr = completeErr
				}
			}
		}
	} else if firstErr == nil {
		firstErr = err
	}

	if s.sessionWorkflowRunID != "" {
		if err := s.store.CompleteWorkflowRun(ctx, research.CompleteWorkflowRunParams{
			ID:                        s.sessionWorkflowRunID,
			Status:                    workflowStatus,
			Error:                     reason,
			FailureClass:              failureClass,
			FailureStage:              failureStage,
			Retryable:                 retryable,
			RecommendedOperatorAction: recommendedAction,
		}); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if err := s.store.TerminateEngineerSession(ctx, research.TerminateEngineerSessionParams{
		ID:             s.ID,
		Status:         sessionStatus,
		TerminalReason: reason,
	}); err != nil && firstErr == nil {
		firstErr = err
	}
	if s.ExperimentRunID != "" {
		if err := s.store.ApplyExperimentRunSync(ctx, engineerAuthoringRunSyncParams(s.ExperimentID, s.ExperimentRunID, reason, sessionStatus)); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	s.recordAudit(ctx, "engineer_session_terminated", map[string]any{
		"engineer_session_id": s.ID,
		"status":              sessionStatus,
		"reason":              reason,
	})

	return firstErr
}

func engineerAuthoringRunSyncParams(experimentID, runID, reason, sessionStatus string) research.ApplyExperimentRunSyncParams {
	now := time.Now().UTC()
	status := "failed"
	if sessionStatus == "completed" {
		status = "succeeded"
	} else if sessionStatus == "timeout" {
		status = "timed_out"
	}
	failureSummary := strings.TrimSpace(reason)
	failureClass := ""
	failureStage := ""
	retryable := false
	recommendedAction := ""
	if status == "succeeded" {
		failureSummary = ""
	} else {
		failureClass, failureStage, retryable, recommendedAction = engineerSessionFailureMetadata(reason, sessionStatus)
	}
	metadata, _ := json.Marshal(map[string]any{
		"engineer_session_terminal_reason": strings.TrimSpace(reason),
		"engineer_session_status":          strings.TrimSpace(sessionStatus),
		"authoring_run":                    true,
	})
	return research.ApplyExperimentRunSyncParams{
		ExperimentID:              strings.TrimSpace(experimentID),
		RunID:                     strings.TrimSpace(runID),
		Status:                    status,
		MetricsJSON:               json.RawMessage(`{}`),
		FailureSummary:            failureSummary,
		FailureClass:              failureClass,
		FailureStage:              failureStage,
		Retryable:                 retryable,
		RecommendedOperatorAction: recommendedAction,
		ProviderMetadataJSON:      metadata,
		FinishedAt:                &now,
	}
}

func engineerSessionFailureMetadata(reason, sessionStatus string) (string, string, bool, string) {
	sessionStatus = strings.ToLower(strings.TrimSpace(sessionStatus))
	if sessionStatus == "completed" {
		return "", "", false, ""
	}
	reason = strings.ToLower(strings.TrimSpace(reason))

	switch {
	case strings.HasPrefix(reason, "budget_iteration_cap"):
		return "engineer_iteration_cap", "engineer_authoring", true, "review_iterations"
	case strings.HasPrefix(reason, "budget_total_turns"), strings.HasPrefix(reason, "budget_total_cost_cents"),
		strings.HasPrefix(reason, "budget_iteration_turns"), strings.HasPrefix(reason, "budget_iteration_tokens"):
		return "engineer_budget_exceeded", "engineer_authoring", false, "raise_budget_or_review"
	case strings.HasPrefix(reason, "budget_disk_hard_quota"):
		return "engineer_disk_exhausted", "engineer_authoring", true, "clear_workspaces_or_raise_quota"
	case strings.HasPrefix(reason, "timeout:wall_clock"), strings.HasPrefix(reason, "timeout"):
		return "engineer_timeout", "engineer_authoring", true, "rerun_or_extend_timeout"
	case strings.HasPrefix(reason, "blocked:critic_block"):
		return "critic_block", "critic", false, "human_review"
	case strings.HasPrefix(reason, "architect_revision:"):
		return "architect_escalation", "critic", false, "architect_revises_proposal"
	case strings.HasPrefix(reason, "killed:operator_request"):
		return "operator_cancelled", "engineer_authoring", true, "rerun_after_review"
	default:
		return "engineer_session", "engineer_authoring", true, "inspect_engineer_session"
	}
}

func (s *Session) Signals() <-chan mcpserver.Signal {
	if s == nil {
		return nil
	}
	return s.signalCh
}

func (s *Session) postRuns() <-chan PostRunInput {
	if s == nil {
		return nil
	}
	return s.postRunCh
}

func (s *Session) attachPostRunChannel(buffer int) {
	if s == nil {
		return
	}
	if buffer <= 0 {
		buffer = 4
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.postRunCh == nil {
		s.postRunCh = make(chan PostRunInput, buffer)
	}
}

func (s *Session) submitPostRun(input PostRunInput) error {
	if s == nil {
		return ErrSessionNotSupervised
	}
	s.mu.Lock()
	ch := s.postRunCh
	closed := s.closed
	s.mu.Unlock()
	if closed || ch == nil {
		return ErrSessionNotSupervised
	}
	select {
	case ch <- input:
		return nil
	default:
		return ErrPostRunBacklogged
	}
}

func (s *Session) setAwaitingFullRun(awaiting bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.awaitingFullRun = awaiting
	s.mu.Unlock()
}

func (s *Session) AwaitingFullRun() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.awaitingFullRun
}

func shouldAbortOpenCodeSession(reason string) bool {
	reason = strings.TrimSpace(reason)
	return !strings.HasPrefix(reason, "completed:")
}

func (s *Session) IterationRef(ctx context.Context) (opencode.IterationRef, error) {
	iteration, err := s.CurrentIteration(ctx)
	if err != nil {
		return opencode.IterationRef{}, err
	}
	if iteration.WorkflowRunID == nil || strings.TrimSpace(*iteration.WorkflowRunID) == "" {
		return opencode.IterationRef{}, fmt.Errorf("current iteration is missing workflow run id")
	}

	return opencode.IterationRef{
		SessionID:         s.ID,
		IterationID:       iteration.ID,
		WorkflowRunID:     stringPtr(strings.TrimSpace(*iteration.WorkflowRunID)),
		PromptVersionID:   s.promptVersionIDForMode(iteration.Mode),
		OpencodeSessionID: s.OpenCodeSessionID,
	}, nil
}

func (s *Session) ObserveTurn(tokensIn, tokensOut, costCents int64) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.state.TotalCostCents += costCents
	s.state.TotalTurns++
	s.mu.Unlock()
}

func (s *Session) ObserveDiskBytes(ctx context.Context, diskBytes int64) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if diskBytes > s.state.DiskBytes {
		s.state.DiskBytes = diskBytes
	}
	currentPeak := s.state.DiskBytes
	s.mu.Unlock()

	if s.store != nil {
		return s.store.UpdateEngineerSessionDiskPeak(ctx, s.ID, currentPeak)
	}
	return nil
}

func (s *Session) BudgetSnapshot() BudgetState {
	if s == nil {
		return BudgetState{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := s.state
	if !snap.StartedAt.IsZero() {
		snap.Elapsed = time.Since(snap.StartedAt)
	}
	return snap
}

func (s *Session) RefreshUsageState(ctx context.Context) error {
	if s == nil {
		return nil
	}

	row, ok, err := s.store.GetEngineerSession(ctx, s.ID)
	if err != nil {
		return fmt.Errorf("get engineer session usage: %w", err)
	}
	if !ok {
		return fmt.Errorf("engineer session %s not found", s.ID)
	}

	iterations, err := s.store.ListEngineerIterationsBySession(ctx, s.ID)
	if err != nil {
		return fmt.Errorf("list engineer iterations usage: %w", err)
	}

	totalTurns := 0
	for _, iteration := range iterations {
		totalTurns += iteration.TurnCount
	}
	iterTurns, iterTokens := currentIterationUsage(iterations)

	s.mu.Lock()
	s.state.IterationCount = row.IterationCount
	s.state.TotalTurns = totalTurns
	s.state.IterationTurns = iterTurns
	s.state.IterationTokens = iterTokens
	s.state.TotalCostCents = row.TotalCostCents
	if !row.StartedAt.IsZero() {
		s.state.StartedAt = row.StartedAt.UTC()
	}
	if row.DiskBytesPeak > s.state.DiskBytes {
		s.state.DiskBytes = row.DiskBytesPeak
	}
	s.mu.Unlock()

	return nil
}

func (s *Session) DispatchPendingPrompt(ctx context.Context) error {
	if s == nil {
		return nil
	}

	s.mu.Lock()
	mode := s.pendingMode
	model := cloneModelPtr(s.pendingModel)
	prompt := strings.TrimSpace(s.pendingPrompt)
	s.pendingMode = ""
	s.pendingModel = nil
	s.pendingPrompt = ""
	s.mu.Unlock()

	if prompt == "" {
		return nil
	}

	iteration, err := s.CurrentIteration(ctx)
	if err != nil {
		return err
	}
	runID := ""
	if iteration.WorkflowRunID != nil {
		runID = strings.TrimSpace(*iteration.WorkflowRunID)
	}
	return s.promptIteration(ctx, iteration, runID, mode, model, prompt)
}

func (s *Session) IsClosed() bool {
	if s == nil {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *Session) createIteration(ctx context.Context, mode string) (research.EngineerIteration, string, error) {
	mode = normalizeMode(mode)

	s.mu.Lock()
	nextIteration := s.state.IterationCount + 1
	s.mu.Unlock()

	run, err := s.store.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind:     "engineer_iteration",
		TargetKind:       "experiment",
		TargetID:         stringPtr(s.ExperimentID),
		InputPayloadJSON: mustJSON(map[string]any{"experiment_id": s.ExperimentID, "engineer_session_id": s.ID, "iteration_number": nextIteration, "mode": mode}),
	})
	if err != nil {
		return research.EngineerIteration{}, "", fmt.Errorf("create engineer iteration workflow run: %w", err)
	}
	if err := s.store.StartWorkflowRun(ctx, run.ID); err != nil {
		return research.EngineerIteration{}, "", fmt.Errorf("start engineer iteration workflow run: %w", err)
	}

	iteration, err := s.store.CreateEngineerIteration(ctx, research.CreateEngineerIterationParams{
		SessionID:       s.ID,
		WorkflowRunID:   stringPtr(run.ID),
		IterationNumber: nextIteration,
		Mode:            mode,
	})
	if err != nil {
		_ = s.store.CompleteWorkflowRun(context.Background(), research.CompleteWorkflowRunParams{
			ID:           run.ID,
			Status:       "failed",
			Error:        err.Error(),
			FailureStage: "engineer_iteration_create",
		})
		return research.EngineerIteration{}, "", fmt.Errorf("create engineer iteration row: %w", err)
	}

	count, err := s.store.IncrementEngineerSessionIterationCount(ctx, s.ID)
	if err != nil {
		return research.EngineerIteration{}, "", fmt.Errorf("increment engineer session iteration count: %w", err)
	}

	s.mu.Lock()
	s.state.IterationCount = count
	s.mu.Unlock()

	s.recordAudit(ctx, "engineer_iteration_started", map[string]any{
		"engineer_session_id": s.ID,
		"iteration_id":        iteration.ID,
		"iteration_number":    iteration.IterationNumber,
		"mode":                mode,
		"workflow_run_id":     run.ID,
	})

	return iteration, run.ID, nil
}

func (s *Session) promptIteration(ctx context.Context, iteration research.EngineerIteration, workflowRunID, mode string, model *opencode.ModelRef, prompt string) error {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return fmt.Errorf("iteration prompt is required")
	}

	if err := s.client.Prompt(ctx, s.OpenCodeSessionID, opencode.PromptInput{
		Directory: s.Workspace.Layout.Root,
		Agent:     mode,
		Model:     model,
		Text:      prompt,
	}); err != nil {
		_ = s.store.TerminateEngineerIteration(context.Background(), iteration.ID, nil)
		if workflowRunID != "" {
			_ = s.store.CompleteWorkflowRun(context.Background(), research.CompleteWorkflowRunParams{
				ID:           workflowRunID,
				Status:       "failed",
				Error:        err.Error(),
				FailureStage: "opencode_prompt",
			})
		}
		return fmt.Errorf("prompt opencode session: %w", err)
	}

	return nil
}

func (s *Session) startIteration(ctx context.Context, mode string, model *opencode.ModelRef, prompt string) (research.EngineerIteration, error) {
	iteration, workflowRunID, err := s.createIteration(ctx, mode)
	if err != nil {
		return research.EngineerIteration{}, err
	}
	if err := s.promptIteration(ctx, iteration, workflowRunID, mode, model, prompt); err != nil {
		return research.EngineerIteration{}, err
	}
	return iteration, nil
}

func (s *Session) modelForMode(mode string) *opencode.ModelRef {
	mode = normalizeMode(mode)
	if mode == "plan" {
		return cloneModelPtr(s.planModel)
	}
	return cloneModelPtr(s.buildModel)
}

func (s *Session) promptVersionIDForMode(mode string) *string {
	mode = normalizeMode(mode)
	if mode == "plan" {
		return stringPtr(valueOrEmpty(s.planPromptVersionID))
	}
	return stringPtr(valueOrEmpty(s.buildPromptVersionID))
}

func (s *Session) recordAudit(ctx context.Context, eventType string, payload map[string]any) {
	if s == nil || s.audit == nil {
		return
	}
	_, _ = s.audit.CreateAuditEvent(ctx, research.CreateAuditEventParams{
		ActorKind:   "workflow",
		ActorRef:    "engineer",
		EventType:   strings.TrimSpace(eventType),
		TargetKind:  "experiment",
		TargetID:    stringPtr(s.ExperimentID),
		PayloadJSON: mustJSON(payload),
	})
}

func ensureEngineerSession(ctx context.Context, store Store, experimentID, opencodeVersion string) (research.EngineerSession, error) {
	experimentID = strings.TrimSpace(experimentID)
	current, ok, err := store.GetEngineerSessionByExperiment(ctx, experimentID)
	if err != nil {
		return research.EngineerSession{}, fmt.Errorf("lookup engineer session by experiment: %w", err)
	}
	if ok {
		if current.IterationCount > 0 || (current.OpencodeSessionID != nil && strings.TrimSpace(*current.OpencodeSessionID) != "") {
			return research.EngineerSession{}, fmt.Errorf("engineer session already initialized for experiment %s", experimentID)
		}
		return current, nil
	}

	row, err := store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experimentID,
		OpencodeVersion: strings.TrimSpace(opencodeVersion),
		Status:          "running",
	})
	if err != nil {
		return research.EngineerSession{}, fmt.Errorf("create engineer session: %w", err)
	}
	return row, nil
}

func validateDependencies(deps Dependencies) error {
	switch {
	case deps.Store == nil:
		return fmt.Errorf("engineer2: missing store dependency")
	case deps.Audit == nil:
		return fmt.Errorf("engineer2: missing audit dependency")
	case deps.Workspace == nil:
		return fmt.Errorf("engineer2: missing workspace dependency")
	case deps.Client == nil:
		return fmt.Errorf("engineer2: missing opencode client dependency")
	case deps.Signals == nil:
		return fmt.Errorf("engineer2: missing signal registry dependency")
	default:
		return nil
	}
}

func validateStartInput(in StartInput) error {
	switch {
	case strings.TrimSpace(in.ExperimentID) == "":
		return fmt.Errorf("engineer2: experiment_id is required")
	case strings.TrimSpace(in.ProposalID) == "":
		return fmt.Errorf("engineer2: proposal_id is required")
	case strings.TrimSpace(in.ThreadID) == "":
		return fmt.Errorf("engineer2: thread_id is required")
	case len(in.AgentsFile) == 0:
		return fmt.Errorf("engineer2: agents file is required")
	case len(in.OpenCodeConfig) == 0:
		return fmt.Errorf("engineer2: opencode config is required")
	case strings.TrimSpace(in.InitialPrompt) == "":
		return fmt.Errorf("engineer2: initial prompt is required")
	default:
		return nil
	}
}

func openCodeTitle(in StartInput) string {
	title := strings.TrimSpace(in.OpenCodeTitle)
	if title != "" {
		return title
	}
	if in.ExperimentID == "" {
		return "autolab-engineer"
	}
	return "exp-" + strings.TrimSpace(in.ExperimentID)
}

func normalizeMode(mode string) string {
	switch strings.TrimSpace(mode) {
	case "plan":
		return "plan"
	default:
		return "build"
	}
}

func (s *Session) setPendingPrompt(mode string, model *opencode.ModelRef, prompt string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pendingMode = normalizeMode(mode)
	s.pendingModel = cloneModelPtr(model)
	s.pendingPrompt = strings.TrimSpace(prompt)
}

func buildResumePrompt(prev research.EngineerIteration, feedback string) string {
	var b strings.Builder
	b.WriteString("## Critic feedback\n\n")
	b.WriteString(strings.TrimSpace(feedback))
	if scratchpad := strings.TrimSpace(prev.Scratchpad); scratchpad != "" {
		b.WriteString("\n\n## Prior iteration summary\n\n")
		b.WriteString(scratchpad)
	}
	b.WriteString("\n\n## Your task\n\nAddress the Critic feedback, update the workspace, rerun targeted validation, then call `autolab_declare_ready_for_review` with a fresh summary.")
	return b.String()
}

func engineerSessionStatus(reason string) string {
	reason = strings.ToLower(strings.TrimSpace(reason))
	switch {
	case strings.HasPrefix(reason, "timeout"):
		return "timeout"
	case strings.HasPrefix(reason, "budget_"):
		return "budget_exceeded"
	case strings.HasPrefix(reason, "blocked"), strings.HasPrefix(reason, "architect_revision"):
		return "blocked"
	case strings.HasPrefix(reason, "killed"):
		return "killed"
	default:
		return "completed"
	}
}

func workflowRunStatusForSession(sessionStatus string) string {
	switch sessionStatus {
	case "completed":
		return "succeeded"
	case "killed":
		return "cancelled"
	default:
		return "failed"
	}
}

func truncate(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "..."
}

func mustJSON(payload map[string]any) json.RawMessage {
	if payload == nil {
		payload = map[string]any{}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return body
}

func stringPtr(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func cloneModel(value opencode.ModelRef) *opencode.ModelRef {
	if strings.TrimSpace(value.ProviderID) == "" && strings.TrimSpace(value.ModelID) == "" {
		return nil
	}
	clone := value
	return &clone
}

func cloneModelPtr(value *opencode.ModelRef) *opencode.ModelRef {
	if value == nil {
		return nil
	}
	clone := *value
	return &clone
}

var (
	_ Store            = (*research.Store)(nil)
	_ AuditRecorder    = (*research.Store)(nil)
	_ WorkspaceManager = (*workspace.Scaffolder)(nil)
	_ OpenCodeClient   = (*opencode.Client)(nil)
	_ SignalRegistry   = (*mcpserver.SignalBus)(nil)
)
