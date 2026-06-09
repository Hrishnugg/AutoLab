package engineer2

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/mcpserver"
	"github.com/Hrishnugg/AutoLab/internal/opencode"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

type promptCall struct {
	SessionID string
	Input     opencode.PromptInput
}

type abortCall struct {
	SessionID string
	Directory string
}

type fakeClient struct {
	createSession opencode.Session
	createErr     error
	promptErr     error
	abortErr      error

	created []opencode.CreateSessionInput
	prompts []promptCall
	aborts  []abortCall
}

func (f *fakeClient) CreateSession(ctx context.Context, in opencode.CreateSessionInput) (opencode.Session, error) {
	f.created = append(f.created, in)
	if f.createErr != nil {
		return opencode.Session{}, f.createErr
	}
	if strings.TrimSpace(f.createSession.ID) == "" {
		f.createSession = opencode.Session{
			ID:        "oc-session-1",
			Directory: in.Directory,
			Title:     in.Title,
			Version:   "v1.4.11",
		}
	}
	return f.createSession, nil
}

func (f *fakeClient) Prompt(ctx context.Context, sessionID string, in opencode.PromptInput) error {
	f.prompts = append(f.prompts, promptCall{SessionID: sessionID, Input: in})
	return f.promptErr
}

func (f *fakeClient) Abort(ctx context.Context, sessionID, directory string) error {
	f.aborts = append(f.aborts, abortCall{SessionID: sessionID, Directory: directory})
	return f.abortErr
}

func TestCheckBudget(t *testing.T) {
	startedAt := time.Now().Add(-2 * time.Hour)
	cases := []struct {
		name   string
		budget Budget
		state  BudgetState
		want   string
		status string
	}{
		{
			name:   "iteration cap",
			budget: Budget{IterationCap: 1},
			state:  BudgetState{IterationCount: 2},
			want:   "iteration_cap",
			status: "budget_exceeded",
		},
		{
			name:   "total turns",
			budget: Budget{TotalTurnsCap: 3},
			state:  BudgetState{TotalTurns: 4},
			want:   "total_turns",
			status: "budget_exceeded",
		},
		{
			name:   "iteration turns",
			budget: Budget{TurnsPerIteration: 5},
			state:  BudgetState{IterationTurns: 6},
			want:   "iteration_turns",
			status: "budget_exceeded",
		},
		{
			name:   "iteration tokens",
			budget: Budget{TokensPerIteration: 1000},
			state:  BudgetState{IterationTokens: 1001},
			want:   "iteration_tokens",
			status: "budget_exceeded",
		},
		{
			name:   "total cost",
			budget: Budget{TotalCostCents: 50},
			state:  BudgetState{TotalCostCents: 60},
			want:   "total_cost_cents",
			status: "budget_exceeded",
		},
		{
			name:   "wall clock",
			budget: Budget{WallClock: time.Hour},
			state:  BudgetState{StartedAt: startedAt, Elapsed: 2 * time.Hour},
			want:   "wall_clock",
			status: "timeout",
		},
		{
			name:   "disk hard quota",
			budget: Budget{DiskHardBytes: 1024},
			state:  BudgetState{DiskBytes: 2048},
			want:   "disk_hard_quota",
			status: "budget_exceeded",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			breach := Check(tc.budget, tc.state)
			if breach == nil {
				t.Fatal("expected budget breach")
			}
			if breach.Reason != tc.want || breach.TerminalStatus != tc.status {
				t.Fatalf("unexpected budget breach: %+v", breach)
			}
		})
	}
}

func TestEngineerSessionFailureMetadata(t *testing.T) {
	tests := []struct {
		name          string
		reason        string
		status        string
		wantClass     string
		wantStage     string
		wantRetryable bool
		wantAction    string
	}{
		{"completed", "completed:launch_full_handoff", "completed", "", "", false, ""},
		{"iteration cap", "budget_iteration_cap", "budget_exceeded", "engineer_iteration_cap", "engineer_authoring", true, "review_iterations"},
		{"turn budget", "budget_total_turns", "budget_exceeded", "engineer_budget_exceeded", "engineer_authoring", false, "raise_budget_or_review"},
		{"iteration turn budget", "budget_iteration_turns", "budget_exceeded", "engineer_budget_exceeded", "engineer_authoring", false, "raise_budget_or_review"},
		{"iteration token budget", "budget_iteration_tokens", "budget_exceeded", "engineer_budget_exceeded", "engineer_authoring", false, "raise_budget_or_review"},
		{"cost budget", "budget_total_cost_cents", "budget_exceeded", "engineer_budget_exceeded", "engineer_authoring", false, "raise_budget_or_review"},
		{"disk quota", "budget_disk_hard_quota", "budget_exceeded", "engineer_disk_exhausted", "engineer_authoring", true, "clear_workspaces_or_raise_quota"},
		{"timeout", "timeout:wall_clock", "timeout", "engineer_timeout", "engineer_authoring", true, "rerun_or_extend_timeout"},
		{"critic block", "blocked:critic_block", "blocked", "critic_block", "critic", false, "human_review"},
		{"architect escalation", "architect_revision:critic_escalated", "blocked", "architect_escalation", "critic", false, "architect_revises_proposal"},
		{"operator killed", "killed:operator_request", "killed", "operator_cancelled", "engineer_authoring", true, "rerun_after_review"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotClass, gotStage, gotRetryable, gotAction := engineerSessionFailureMetadata(tt.reason, tt.status)
			if gotClass != tt.wantClass || gotStage != tt.wantStage || gotRetryable != tt.wantRetryable || gotAction != tt.wantAction {
				t.Fatalf("unexpected metadata: class=%q stage=%q retryable=%v action=%q", gotClass, gotStage, gotRetryable, gotAction)
			}
		})
	}
}

func TestSessionStartSnapshotResumeKill(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	run, err := db.Store.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:    experiment.ID,
		ProviderName:    "local_python",
		ProviderRunID:   "engineer2-run-1",
		RunStatus:       "queued",
		CodeRef:         "refs/heads/main",
		DatasetRefsJSON: []byte(`[]`),
		EnvironmentRef:  "local",
		Seed:            1,
		RunConfigJSON:   []byte(`{"seed":"engineer2"}`),
		WorkspaceURI:    "file:///tmp/autolab",
	})
	if err != nil {
		t.Fatalf("create experiment run: %v", err)
	}

	scaffolder := testScaffolder(t)
	client := &fakeClient{
		createSession: opencode.Session{
			ID:      "oc-session-1",
			Version: "v1.4.11",
		},
	}
	signals := mcpserver.NewSignalBus(4)
	session, err := Start(ctx, Dependencies{
		Logger:    slog.Default(),
		Store:     db.Store,
		Audit:     db.Store,
		Workspace: scaffolder,
		Client:    client,
		Signals:   signals,
	}, StartInput{
		ExperimentID:           experiment.ID,
		ProposalID:             experiment.ProposalID,
		ThreadID:               experiment.ThreadID,
		ExperimentRunID:        run.ID,
		Budget:                 Budget{IterationCap: 4, TotalTurnsCap: 10, TotalCostCents: 500, WallClock: time.Hour},
		AgentsFile:             []byte("# AGENTS\n\nUse MCP tools."),
		OpenCodeConfig:         []byte(`{"mcp_mount_path":"/api/v1/mcp/engineer"}`),
		ScratchpadFile:         []byte("# Scratchpad\n"),
		InitialContextManifest: []byte(`{"files":[]}`),
		InitialCommitMessage:   "initial workspace",
		InitialPrompt:          "Plan the change, then code it.",
		PlanModel:              opencode.ModelRef{ProviderID: "anthropic", ModelID: "claude-haiku"},
		BuildModel:             opencode.ModelRef{ProviderID: "anthropic", ModelID: "claude-sonnet"},
		OpenCodeVersion:        "v1.4.11",
	})
	if err != nil {
		t.Fatalf("Start returned error: %v", err)
	}

	if session.ID == "" || session.OpenCodeSessionID != "oc-session-1" {
		t.Fatalf("unexpected session: %+v", session)
	}
	if len(client.created) != 1 || client.created[0].Directory != session.Workspace.Layout.Root {
		t.Fatalf("unexpected create session calls: %+v", client.created)
	}
	if len(client.prompts) != 0 {
		t.Fatalf("expected initial prompt to be deferred until dispatch, got %+v", client.prompts)
	}
	if err := session.DispatchPendingPrompt(ctx); err != nil {
		t.Fatalf("DispatchPendingPrompt returned error: %v", err)
	}
	if len(client.prompts) != 1 || client.prompts[0].Input.Agent != "plan" {
		t.Fatalf("unexpected initial prompt calls: %+v", client.prompts)
	}

	if err := os.WriteFile(filepath.Join(session.Workspace.Layout.Outputs, "result.txt"), []byte("ready"), 0o644); err != nil {
		t.Fatalf("write dirty output: %v", err)
	}

	if err := session.ObserveDiskBytes(ctx, 4096); err != nil {
		t.Fatalf("ObserveDiskBytes returned error: %v", err)
	}
	session.ObserveTurn(10, 20, 30)

	snap, err := session.SnapshotReady(ctx, "implementation done")
	if err != nil {
		t.Fatalf("SnapshotReady returned error: %v", err)
	}
	if snap.GitSHA == "" || snap.GitTag != "iter-1-ready" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	iterations, err := db.Store.ListEngineerIterationsBySession(ctx, session.ID)
	if err != nil {
		t.Fatalf("list engineer iterations: %v", err)
	}
	if len(iterations) != 1 || iterations[0].Status != "ready_for_review" {
		t.Fatalf("unexpected iterations after snapshot: %+v", iterations)
	}
	if iterations[0].Scratchpad != "implementation done" {
		t.Fatalf("expected ready summary scratchpad, got %+v", iterations[0])
	}

	detail, err := db.Store.GetExperimentDetail(ctx, experiment.ID)
	if err != nil {
		t.Fatalf("get experiment detail: %v", err)
	}
	if len(detail.Runs) != 1 || detail.Runs[0].GitSHA == nil || *detail.Runs[0].GitSHA != snap.GitSHA || detail.Runs[0].Iteration == nil || *detail.Runs[0].Iteration != 1 {
		t.Fatalf("unexpected experiment run git metadata: %+v", detail.Runs)
	}

	if _, err := session.Resume(ctx, ResumeInput{Feedback: "Fix the missing test coverage."}); err != nil {
		t.Fatalf("Resume returned error: %v", err)
	}
	if len(client.prompts) != 2 || client.prompts[1].Input.Agent != "build" {
		t.Fatalf("unexpected resume prompt calls: %+v", client.prompts)
	}
	if !strings.Contains(client.prompts[1].Input.Text, "Fix the missing test coverage.") {
		t.Fatalf("resume prompt missing feedback: %q", client.prompts[1].Input.Text)
	}

	ref, err := session.IterationRef(ctx)
	if err != nil {
		t.Fatalf("IterationRef returned error: %v", err)
	}
	if ref.WorkflowRunID == nil || ref.PromptVersionID == nil || *ref.PromptVersionID == "" {
		t.Fatalf("unexpected iteration ref: %+v", ref)
	}

	if err := session.Kill(ctx, "killed:operator_request"); err != nil {
		t.Fatalf("Kill returned error: %v", err)
	}
	if len(client.aborts) != 1 || client.aborts[0].SessionID != "oc-session-1" {
		t.Fatalf("unexpected abort calls: %+v", client.aborts)
	}
	if err := signals.Publish(mcpserver.Signal{Type: mcpserver.SignalBlocked, SessionID: session.ID, Reason: "after kill"}); err == nil {
		t.Fatal("expected signal publish after kill to fail")
	}

	gotSession, ok, err := db.Store.GetEngineerSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("get engineer session: %v", err)
	}
	if !ok || gotSession.Status != "killed" || gotSession.DiskBytesPeak != 4096 {
		t.Fatalf("unexpected terminated session: %+v ok=%v", gotSession, ok)
	}

	iterations, err = db.Store.ListEngineerIterationsBySession(ctx, session.ID)
	if err != nil {
		t.Fatalf("list engineer iterations after kill: %v", err)
	}
	if len(iterations) != 2 || iterations[1].Status != "terminal" {
		t.Fatalf("unexpected iterations after kill: %+v", iterations)
	}

	sessionRun, ok, err := db.Store.GetWorkflowRun(ctx, session.sessionWorkflowRunID)
	if err != nil {
		t.Fatalf("get session workflow run: %v", err)
	}
	if !ok || sessionRun.Status != "cancelled" {
		t.Fatalf("unexpected session workflow run: %+v ok=%v", sessionRun, ok)
	}

	events, _, err := db.Store.ListAuditEvents(ctx, research.ListAuditEventsParams{
		TargetKind: "experiment",
		TargetID:   experiment.ID,
		Limit:      20,
	})
	if err != nil {
		t.Fatalf("list audit events: %v", err)
	}
	seen := make(map[string]bool)
	for _, event := range events {
		seen[event.EventType] = true
	}
	for _, eventType := range []string{
		"engineer_session_started",
		"engineer_iteration_started",
		"engineer_ready_for_review",
		"engineer_session_terminated",
	} {
		if !seen[eventType] {
			t.Fatalf("expected audit event %q, got %+v", eventType, events)
		}
	}
}

func TestSessionKillPersistsFailureMetadata(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	run, err := db.Store.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:    experiment.ID,
		ProviderName:    "engineer2",
		ProviderRunID:   "engineer2-run-budget",
		RunStatus:       "queued",
		CodeRef:         "refs/heads/main",
		DatasetRefsJSON: []byte(`[]`),
		EnvironmentRef:  "local",
		Seed:            1,
		RunConfigJSON:   []byte(`{"seed":"engineer2"}`),
		WorkspaceURI:    "file:///tmp/autolab",
	})
	if err != nil {
		t.Fatalf("create experiment run: %v", err)
	}

	client := &fakeClient{createSession: opencode.Session{ID: "oc-session-budget", Version: "v1.4.11"}}
	session, err := Start(ctx, Dependencies{
		Logger:    slog.Default(),
		Store:     db.Store,
		Audit:     db.Store,
		Workspace: testScaffolder(t),
		Client:    client,
		Signals:   mcpserver.NewSignalBus(2),
	}, StartInput{
		ExperimentID:           experiment.ID,
		ProposalID:             experiment.ProposalID,
		ThreadID:               experiment.ThreadID,
		ExperimentRunID:        run.ID,
		Budget:                 Budget{IterationCap: 1},
		AgentsFile:             []byte("# AGENTS\n"),
		OpenCodeConfig:         []byte(`{"mcp_mount_path":"/api/v1/mcp/engineer"}`),
		InitialContextManifest: []byte(`{"files":[]}`),
		InitialPrompt:          "do the work",
		PlanModel:              opencode.ModelRef{ProviderID: "anthropic", ModelID: "claude-haiku"},
		BuildModel:             opencode.ModelRef{ProviderID: "anthropic", ModelID: "claude-sonnet"},
		OpenCodeVersion:        "v1.4.11",
	})
	if err != nil {
		t.Fatalf("Start returned error: %v", err)
	}

	if err := session.Kill(ctx, "budget_total_cost_cents"); err != nil {
		t.Fatalf("Kill returned error: %v", err)
	}

	sessionRun, ok, err := db.Store.GetWorkflowRun(ctx, session.sessionWorkflowRunID)
	if err != nil {
		t.Fatalf("get session workflow run: %v", err)
	}
	if !ok || sessionRun.FailureClass != "engineer_budget_exceeded" || sessionRun.FailureStage != "engineer_authoring" || sessionRun.Retryable || sessionRun.RecommendedOperatorAction != "raise_budget_or_review" {
		t.Fatalf("unexpected session workflow failure metadata: %+v ok=%v", sessionRun, ok)
	}

	iterations, err := db.Store.ListEngineerIterationsBySession(ctx, session.ID)
	if err != nil {
		t.Fatalf("list iterations: %v", err)
	}
	if len(iterations) != 1 || iterations[0].WorkflowRunID == nil {
		t.Fatalf("unexpected iterations: %+v", iterations)
	}
	iterationRun, ok, err := db.Store.GetWorkflowRun(ctx, *iterations[0].WorkflowRunID)
	if err != nil {
		t.Fatalf("get iteration workflow run: %v", err)
	}
	if !ok || iterationRun.FailureClass != "engineer_budget_exceeded" || iterationRun.RecommendedOperatorAction != "raise_budget_or_review" {
		t.Fatalf("unexpected iteration workflow failure metadata: %+v ok=%v", iterationRun, ok)
	}

	detail, err := db.Store.GetExperimentDetail(ctx, experiment.ID)
	if err != nil {
		t.Fatalf("get experiment detail: %v", err)
	}
	if len(detail.Runs) != 1 || detail.Runs[0].FailureClass != "engineer_budget_exceeded" || detail.Runs[0].FailureStage != "engineer_authoring" || detail.Runs[0].Retryable || detail.Runs[0].RecommendedOperatorAction != "raise_budget_or_review" {
		t.Fatalf("unexpected authoring run failure metadata: %+v", detail.Runs)
	}
}

func TestSessionKillCompletedDoesNotAbortOpenCode(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	run, err := db.Store.CreateExperimentRun(ctx, research.CreateExperimentRunParams{
		ExperimentID:    experiment.ID,
		ProviderName:    "local_python",
		ProviderRunID:   "engineer2-run-complete",
		RunStatus:       "queued",
		CodeRef:         "refs/heads/main",
		DatasetRefsJSON: []byte(`[]`),
		EnvironmentRef:  "local",
		Seed:            1,
		RunConfigJSON:   []byte(`{"seed":"engineer2"}`),
		WorkspaceURI:    "file:///tmp/autolab",
	})
	if err != nil {
		t.Fatalf("create experiment run: %v", err)
	}

	scaffolder := testScaffolder(t)
	client := &fakeClient{createSession: opencode.Session{ID: "oc-session-complete", Version: "v1.4.11"}}
	session, err := Start(ctx, Dependencies{
		Logger:    slog.Default(),
		Store:     db.Store,
		Audit:     db.Store,
		Workspace: scaffolder,
		Client:    client,
		Signals:   mcpserver.NewSignalBus(2),
	}, StartInput{
		ExperimentID:           experiment.ID,
		ProposalID:             experiment.ProposalID,
		ThreadID:               experiment.ThreadID,
		ExperimentRunID:        run.ID,
		Budget:                 Budget{IterationCap: 1},
		AgentsFile:             []byte("# AGENTS\n"),
		OpenCodeConfig:         []byte(`{"mcp_mount_path":"/api/v1/mcp/engineer"}`),
		InitialContextManifest: []byte(`{"files":[]}`),
		InitialPrompt:          "do the work",
		PlanModel:              opencode.ModelRef{ProviderID: "anthropic", ModelID: "claude-haiku"},
		BuildModel:             opencode.ModelRef{ProviderID: "anthropic", ModelID: "claude-sonnet"},
		OpenCodeVersion:        "v1.4.11",
	})
	if err != nil {
		t.Fatalf("Start returned error: %v", err)
	}

	if err := session.Kill(ctx, "completed:launch_full_handoff"); err != nil {
		t.Fatalf("Kill returned error: %v", err)
	}
	if len(client.aborts) != 0 {
		t.Fatalf("expected no abort calls for completed session, got %+v", client.aborts)
	}
}

func TestSessionSnapshotReadyOnCleanWorkspaceUsesHead(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)

	scaffolder := testScaffolder(t)
	client := &fakeClient{createSession: opencode.Session{ID: "oc-session-clean", Version: "v1.4.11"}}
	session, err := Start(ctx, Dependencies{
		Logger:    slog.Default(),
		Store:     db.Store,
		Audit:     db.Store,
		Workspace: scaffolder,
		Client:    client,
		Signals:   mcpserver.NewSignalBus(2),
	}, StartInput{
		ExperimentID:           experiment.ID,
		ProposalID:             experiment.ProposalID,
		ThreadID:               experiment.ThreadID,
		AgentsFile:             []byte("# AGENTS\n"),
		OpenCodeConfig:         []byte(`{"mcp_mount_path":"/api/v1/mcp/engineer"}`),
		InitialContextManifest: []byte(`{"files":[]}`),
		InitialPrompt:          "Plan it.",
		PlanModel:              opencode.ModelRef{ProviderID: "anthropic", ModelID: "claude-haiku"},
		BuildModel:             opencode.ModelRef{ProviderID: "anthropic", ModelID: "claude-sonnet"},
		OpenCodeVersion:        "v1.4.11",
	})
	if err != nil {
		t.Fatalf("Start returned error: %v", err)
	}

	headBefore, err := scaffolder.HeadSHA(ctx, session.Workspace.Layout.Root)
	if err != nil {
		t.Fatalf("HeadSHA before snapshot: %v", err)
	}
	snap, err := session.SnapshotReady(ctx, "clean workspace")
	if err != nil {
		t.Fatalf("SnapshotReady returned error: %v", err)
	}
	if snap.GitSHA != headBefore {
		t.Fatalf("expected clean snapshot to tag current HEAD, got head=%q snapshot=%q", headBefore, snap.GitSHA)
	}
}

func testScaffolder(t *testing.T) *workspace.Scaffolder {
	t.Helper()

	git, err := exec.LookPath("git")
	if err != nil {
		t.Skipf("git unavailable: %v", err)
	}

	return workspace.NewScaffolder(slog.Default(), workspace.ScaffolderConfig{
		ResearchRoot: t.TempDir(),
		GitBinary:    git,
	})
}
