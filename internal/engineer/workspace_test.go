package engineer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

func TestMaterializeWorkspaceCopiesTemplateAndWritesManifest(t *testing.T) {
	tempDir := t.TempDir()

	workspace, err := materializeWorkspace(
		context.Background(),
		ServiceConfig{
			WorkspacesDir:         tempDir,
			DefaultModalBaseImage: "python:3.11-slim",
			DefaultNetworkPolicy:  NetworkPolicyRestricted,
		},
		research.Experiment{ID: "exp-1"},
		research.ExperimentRun{ID: "run-1"},
		research.EngineerDispatchCandidate{ProposalID: "proposal-1", ThreadID: "thread-1"},
		RunSpecValidationResult{
			Original: RunSpec{
				TemplateName:  "paper_reproduction_v1",
				ExecutionMode: ExecutionModeLocalPython,
				BaseImage:     "python:3.11-slim",
				Command:       []string{"python", "template/main.py"},
				CPU:           2,
				MemoryMiB:     4096,
				Timeout:       "20m",
				BudgetCents:   1500,
				NetworkPolicy: NetworkPolicyRestricted,
			},
			Resolved: RunSpec{
				TemplateName:  "paper_reproduction_v1",
				ExecutionMode: ExecutionModeLocalPython,
				BaseImage:     "python:3.11-slim",
				Command:       []string{"python", "template/main.py"},
				CPU:           2,
				MemoryMiB:     4096,
				Timeout:       "20m",
				BudgetCents:   1500,
				NetworkPolicy: NetworkPolicyRestricted,
			},
		},
		map[string]any{"proposal_id": "proposal-1"},
	)
	if err != nil {
		t.Fatalf("materializeWorkspace returned error: %v", err)
	}

	if _, err := os.Stat(filepath.Join(workspace.Path, "template", "main.py")); err != nil {
		t.Fatalf("expected template main.py in workspace: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workspace.Path, "inputs", "spec.json")); err != nil {
		t.Fatalf("expected spec.json in workspace: %v", err)
	}
	if _, err := os.Stat(workspace.ManifestPath); err != nil {
		t.Fatalf("expected manifest in workspace: %v", err)
	}
	if filepath.Dir(filepath.Dir(workspace.Path)) != tempDir {
		t.Fatalf("expected workspace under %s, got %s", tempDir, workspace.Path)
	}

	var manifest WorkspaceManifest
	if err := json.Unmarshal(workspace.ManifestJSON, &manifest); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	if manifest.RunID != "run-1" {
		t.Fatalf("expected run id in manifest, got %s", manifest.RunID)
	}
}
