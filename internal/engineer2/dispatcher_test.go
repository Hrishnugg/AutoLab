package engineer2

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/engineer"
	"github.com/Hrishnugg/AutoLab/internal/mcpserver"
	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
	"github.com/Hrishnugg/AutoLab/internal/workspace"
)

type fakeDispatcherSupervisor struct {
	sessions chan *Session
}

func (s *fakeDispatcherSupervisor) Run(ctx context.Context, session *Session) error {
	s.sessions <- session
	<-ctx.Done()
	return nil
}

func TestDispatcherStartsEngineerSessionWithLiteralMCPToken(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	proposal := testdb.SeedProposal(t, ctx, db.Store)
	if _, err := db.Pool.Exec(ctx, `
		UPDATE proposals
		SET status = 'approved',
			success_criteria_json = '{"human_readable":["produce metrics"],"criteria":[]}'::jsonb,
			compute_estimate = '{"tier":"small","execution_mode":"local_python","cpu":2,"memory_mib":4096,"budget_cents":1000}'::jsonb
		WHERE id = $1::uuid
	`, proposal.ID); err != nil {
		t.Fatalf("approve proposal: %v", err)
	}

	git, err := exec.LookPath("git")
	if err != nil {
		t.Skipf("git unavailable: %v", err)
	}
	researchRoot := t.TempDir()
	scaffolder := workspace.NewScaffolder(slog.Default(), workspace.ScaffolderConfig{
		ResearchRoot: researchRoot,
		GitBinary:    git,
	})
	workspaceManager := NewHydratingWorkspaceManager(scaffolder, db.Store, nil, fakeNoopCloner{}, HydratingWorkspaceManagerConfig{})
	client := &fakeClient{}
	signals := mcpserver.NewSignalBus(4)
	supervisor := &fakeDispatcherSupervisor{sessions: make(chan *Session, 1)}
	dispatcher := NewDispatcher(DispatcherDependencies{
		Logger:     slog.Default(),
		Store:      db.Store,
		Audit:      db.Store,
		Workspace:  workspaceManager,
		Client:     client,
		Signals:    signals,
		Supervisor: supervisor,
		Config: DispatcherConfig{
			ResearchRoot:                 researchRoot,
			MCPBaseURL:                   "http://127.0.0.1:8080/api/v1/mcp/engineer",
			OpenCodeVersion:              "v1.4.11",
			EngineerPlanProvider:         "anthropic",
			EngineerPlanModel:            "claude-haiku",
			EngineerBuildProvider:        "anthropic",
			EngineerBuildModel:           "claude-sonnet",
			EngineerIterationCap:         2,
			EngineerTurnsPerIteration:    5,
			EngineerDollarsPerExperiment: 1000,
			EngineerSessionTimeout:       time.Hour,
			EngineerDiskHardQuotaMB:      128,
		},
	})

	result, err := dispatcher.Dispatch(ctx, engineer.DispatchRequest{Limit: 1})
	if err != nil {
		t.Fatalf("Dispatch returned error: %v", err)
	}
	if result.Dispatched != 1 || len(result.ExperimentIDs) != 1 || len(result.RunIDs) != 1 {
		t.Fatalf("unexpected dispatch result: %+v", result)
	}

	var session *Session
	select {
	case session = <-supervisor.sessions:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for supervised session")
	}
	if session.ID == "" || session.ExperimentRunID != result.RunIDs[0] {
		t.Fatalf("unexpected started session: %+v", session)
	}
	if len(client.created) != 1 || len(client.prompts) != 0 {
		t.Fatalf("unexpected opencode client calls: created=%+v prompts=%+v", client.created, client.prompts)
	}

	opencodeBody := readTestFile(t, session.Workspace.Layout.OpenCodeFile)
	if !strings.Contains(opencodeBody, "Bearer session:"+session.ID+":") {
		t.Fatalf("opencode config missing literal session bearer token:\n%s", opencodeBody)
	}
	if !strings.Contains(readTestFile(t, session.Workspace.Layout.AgentsFile), "produce metrics") {
		t.Fatalf("AGENTS.md missing success criteria")
	}
	if !strings.Contains(readTestFile(t, session.Workspace.Layout.SourceFile), proposal.ID) {
		t.Fatalf("source.json missing proposal id")
	}

	tokenStart := strings.Index(opencodeBody, "session:"+session.ID+":")
	if tokenStart < 0 {
		t.Fatalf("could not locate literal session token in opencode config:\n%s", opencodeBody)
	}
	tokenLen := strings.IndexAny(opencodeBody[tokenStart:], `"`)
	if tokenLen <= 0 {
		t.Fatalf("could not extract literal session token from opencode config:\n%s", opencodeBody)
	}
	literalToken := opencodeBody[tokenStart : tokenStart+tokenLen]
	var storedHash string
	if err := db.Pool.QueryRow(ctx, `SELECT mcp_token_sha256 FROM engineer_sessions WHERE id = $1::uuid`, session.ID).Scan(&storedHash); err != nil {
		t.Fatalf("read session mcp token hash: %v", err)
	}
	if storedHash == "" || storedHash != research.HashEngineerMCPToken(literalToken) {
		t.Fatalf("stored mcp token hash %q does not match the token in opencode.json", storedHash)
	}

	detail, err := db.Store.GetExperimentDetail(ctx, result.ExperimentIDs[0])
	if err != nil {
		t.Fatalf("get experiment detail: %v", err)
	}
	if len(detail.Runs) != 1 || detail.Runs[0].ProviderName != "engineer2" || detail.Runs[0].Status != "running" {
		t.Fatalf("unexpected authoring run: %+v", detail.Runs)
	}
	if err := dispatcher.Stop(ctx); err != nil {
		t.Fatalf("Stop returned error: %v", err)
	}
}

type fakeNoopCloner struct{}

func (fakeNoopCloner) Clone(context.Context, string, string) error { return nil }

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(body)
}
