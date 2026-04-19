package workspace

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMaterializeCreatesDirsAndGit(t *testing.T) {
	git := lookupBinaryOrSkip(t, "git")
	root := t.TempDir()

	agents, err := GenerateAgentsFile(AgentsFileInput{
		ExperimentID:      "exp-1",
		ThreadID:          "thread-1",
		ProposalTitle:     "Seed proposal",
		ExecutionProvider: "local_python",
		WorkspaceRoot:     filepath.Join(root, "thread-1", "exp-1"),
	})
	if err != nil {
		t.Fatalf("GenerateAgentsFile returned error: %v", err)
	}
	openCodeConfig, err := GenerateOpenCodeConfig(OpenCodeConfigInput{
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

	scaffolder := NewScaffolder(slog.Default(), ScaffolderConfig{
		ResearchRoot: root,
		GitBinary:    git,
	})

	ctx := context.Background()
	ws, err := scaffolder.Materialize(ctx, MaterializeRequest{
		ThreadID:       "thread-1",
		ExperimentID:   "exp-1",
		AgentsFile:     agents,
		OpenCodeConfig: openCodeConfig,
	})
	if err != nil {
		t.Fatalf("Materialize returned error: %v", err)
	}

	if ws.Layout.Root != filepath.Join(root, "thread-1", "exp-1") {
		t.Fatalf("unexpected workspace root: %q", ws.Layout.Root)
	}
	if ws.GitRoot != ws.Layout.Root {
		t.Fatalf("unexpected git root: %q", ws.GitRoot)
	}
	if strings.TrimSpace(ws.InitialCommitSHA) == "" {
		t.Fatalf("expected initial commit sha, got %+v", ws)
	}
	if _, err := os.Stat(filepath.Join(ws.Layout.Root, ".git", "HEAD")); err != nil {
		t.Fatalf("expected .git/HEAD: %v", err)
	}
	for _, dir := range []string{ws.Layout.Outputs, ws.Layout.Logs, ws.Layout.Context} {
		if stat, err := os.Stat(dir); err != nil || !stat.IsDir() {
			t.Fatalf("expected directory %q: stat=%v err=%v", dir, stat, err)
		}
	}

	agentsOnDisk, err := os.ReadFile(ws.Layout.AgentsFile)
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	if string(agentsOnDisk) != string(agents) {
		t.Fatalf("AGENTS.md mismatch:\nwant:\n%s\ngot:\n%s", string(agents), string(agentsOnDisk))
	}

	branch := gitOutput(t, git, ws.Layout.Root, "branch", "--show-current")
	if branch != "main" {
		t.Fatalf("expected branch main, got %q", branch)
	}
}

func TestCommitAndTagCreatesTag(t *testing.T) {
	git := lookupBinaryOrSkip(t, "git")
	root := t.TempDir()
	scaffolder := NewScaffolder(slog.Default(), ScaffolderConfig{
		ResearchRoot: root,
		GitBinary:    git,
	})

	ws, err := scaffolder.Materialize(context.Background(), MaterializeRequest{
		ThreadID:       "thread-2",
		ExperimentID:   "exp-2",
		AgentsFile:     []byte("# AGENTS\n"),
		OpenCodeConfig: []byte(`{"$schema":"https://opencode.ai/config.json"}`),
	})
	if err != nil {
		t.Fatalf("Materialize returned error: %v", err)
	}

	target := filepath.Join(ws.Layout.Root, "main.py")
	if err := os.WriteFile(target, []byte("print('hi')\n"), 0o644); err != nil {
		t.Fatalf("write main.py: %v", err)
	}

	sha, err := scaffolder.CommitAndTag(context.Background(), ws.Layout.Root, "iter-1-ready", "iter-1-ready")
	if err != nil {
		t.Fatalf("CommitAndTag returned error: %v", err)
	}
	if strings.TrimSpace(sha) == "" || len(sha) < 7 {
		t.Fatalf("unexpected sha %q", sha)
	}

	tag := gitOutput(t, git, ws.Layout.Root, "tag", "--list", "iter-1-ready")
	if tag != "iter-1-ready" {
		t.Fatalf("expected iter-1-ready tag, got %q", tag)
	}
}

func TestEnsureVenvCreatesVenv(t *testing.T) {
	uv := lookupBinaryOrSkip(t, "uv")
	root := t.TempDir()
	layout, err := LayoutForExperiment(root, "thread-venv", "exp-venv")
	if err != nil {
		t.Fatalf("LayoutForExperiment returned error: %v", err)
	}
	if err := os.MkdirAll(layout.Root, 0o755); err != nil {
		t.Fatalf("mkdir layout root: %v", err)
	}
	if err := os.WriteFile(layout.RequirementsFile, []byte("packaging\n"), 0o644); err != nil {
		t.Fatalf("write requirements.txt: %v", err)
	}

	if err := EnsureVenv(context.Background(), layout, VenvRequest{UVBinary: uv}); err != nil {
		t.Fatalf("EnsureVenv returned error: %v", err)
	}

	if _, err := os.Stat(filepath.Join(layout.Venv, "bin", "python")); err != nil {
		if _, err2 := os.Stat(filepath.Join(layout.Venv, "Scripts", "python.exe")); err2 != nil {
			t.Fatalf("expected python in venv, got %v / %v", err, err2)
		}
	}
}

func lookupBinaryOrSkip(t *testing.T, name string) string {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s binary not installed", name)
	}
	return path
}

func gitOutput(t *testing.T, gitBinary, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gitBinary, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}
