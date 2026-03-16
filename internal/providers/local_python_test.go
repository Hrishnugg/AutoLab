package providers

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalPythonProviderSuccessfulRun(t *testing.T) {
	workspace := t.TempDir()
	writeWorkspaceFiles(t, workspace, "import json\nfrom pathlib import Path\nworkspace=Path.cwd(); (workspace/'outputs').mkdir(exist_ok=True); (workspace/'logs').mkdir(exist_ok=True); (workspace/'outputs'/'run_summary.json').write_text('{\"summary\":\"ok\"}'); (workspace/'outputs'/'metrics.json').write_text('{\"score\":0.9}'); (workspace/'outputs'/'artifacts_manifest.json').write_text('{\"files\":[]}'); print('done')\n")

	provider := NewLocalPythonProvider("python3", time.Minute)
	run, err := provider.LaunchRun(context.Background(), MaterializedRunSpec{
		RunID:         "run-success",
		WorkspacePath: workspace,
		Command:       []string{"python", "template/main.py"},
		Timeout:       time.Minute,
		BudgetCents:   1500,
	})
	if err != nil {
		t.Fatalf("LaunchRun returned error: %v", err)
	}

	status := waitForRunStatus(t, provider, run.ProviderRunID)
	if status.Status != "succeeded" {
		t.Fatalf("expected succeeded, got %s", status.Status)
	}
	if _, err := os.Stat(filepath.Join(workspace, "outputs", "metrics.json")); err != nil {
		t.Fatalf("expected metrics output: %v", err)
	}
}

func TestLocalPythonProviderFailedRun(t *testing.T) {
	workspace := t.TempDir()
	writeWorkspaceFiles(t, workspace, "raise SystemExit('boom')\n")

	provider := NewLocalPythonProvider("python3", time.Minute)
	run, err := provider.LaunchRun(context.Background(), MaterializedRunSpec{
		RunID:         "run-fail",
		WorkspacePath: workspace,
		Command:       []string{"python", "template/main.py"},
		Timeout:       time.Minute,
		BudgetCents:   1500,
	})
	if err != nil {
		t.Fatalf("LaunchRun returned error: %v", err)
	}

	status := waitForRunStatus(t, provider, run.ProviderRunID)
	if status.Status != "failed" {
		t.Fatalf("expected failed, got %s", status.Status)
	}
	if status.FailureSummary == "" {
		t.Fatal("expected failure summary")
	}
}

func TestLocalPythonProviderCancelRun(t *testing.T) {
	workspace := t.TempDir()
	writeWorkspaceFiles(t, workspace, "import time\ntime.sleep(30)\n")

	provider := NewLocalPythonProvider("python3", time.Minute)
	run, err := provider.LaunchRun(context.Background(), MaterializedRunSpec{
		RunID:         "run-cancel",
		WorkspacePath: workspace,
		Command:       []string{"python", "template/main.py"},
		Timeout:       time.Minute,
		BudgetCents:   1500,
	})
	if err != nil {
		t.Fatalf("LaunchRun returned error: %v", err)
	}

	time.Sleep(300 * time.Millisecond)
	if err := provider.CancelRun(context.Background(), run.ProviderRunID); err != nil {
		t.Fatalf("CancelRun returned error: %v", err)
	}

	status := waitForRunStatus(t, provider, run.ProviderRunID)
	if status.Status != "cancelled" {
		t.Fatalf("expected cancelled, got %s", status.Status)
	}
}

func TestLocalPythonProviderPauseUnsupported(t *testing.T) {
	provider := NewLocalPythonProvider("python3", time.Minute)
	if err := provider.PauseRun(context.Background(), "run"); err != ErrPauseUnsupported {
		t.Fatalf("expected ErrPauseUnsupported, got %v", err)
	}
}

func waitForRunStatus(t *testing.T, provider *LocalPythonProvider, providerRunID string) ProviderRunStatus {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		status, err := provider.GetRun(context.Background(), providerRunID)
		if err != nil {
			t.Fatalf("GetRun returned error: %v", err)
		}
		if status.Status != "running" {
			return status
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("timed out waiting for local python run")
	return ProviderRunStatus{}
}

func writeWorkspaceFiles(t *testing.T, workspace, script string) {
	t.Helper()
	for _, dir := range []string{
		filepath.Join(workspace, "template"),
		filepath.Join(workspace, "inputs"),
		filepath.Join(workspace, "outputs"),
		filepath.Join(workspace, "logs"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(workspace, "template", "requirements.txt"), []byte(""), 0o644); err != nil {
		t.Fatalf("write requirements: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "template", "main.py"), []byte(script), 0o644); err != nil {
		t.Fatalf("write main.py: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "inputs", "spec.json"), []byte("{}"), 0o644); err != nil {
		t.Fatalf("write spec.json: %v", err)
	}
}
