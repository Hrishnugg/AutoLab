package providers

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeModalClient struct {
	lastLaunch ModalLaunchRequest
	getRun     ModalRunResponse
}

func (f *fakeModalClient) LaunchRun(_ context.Context, request ModalLaunchRequest) (ModalLaunchResponse, error) {
	f.lastLaunch = request
	return ModalLaunchResponse{
		ProviderRunID: "modal-run-1",
		Status:        "queued",
		Metadata:      map[string]any{"queued": true},
	}, nil
}

func (f *fakeModalClient) GetRun(_ context.Context, providerRunID string) (ModalRunResponse, error) {
	if f.getRun.ProviderRunID != "" {
		return f.getRun, nil
	}
	now := time.Now().UTC()
	return ModalRunResponse{
		ProviderRunID: providerRunID,
		Status:        "running",
		StartedAt:     &now,
	}, nil
}

func (f *fakeModalClient) CancelRun(_ context.Context, _ string) error {
	return nil
}

func TestModalProviderShapesLaunchRequest(t *testing.T) {
	client := &fakeModalClient{}
	provider := NewModalProviderWithClient(client)

	run, err := provider.LaunchRun(context.Background(), MaterializedRunSpec{
		RunID:         "run-1",
		ExperimentID:  "exp-1",
		ProposalID:    "proposal-1",
		ThreadID:      "thread-1",
		TemplateName:  "paper_reproduction_v1",
		WorkspacePath: "/tmp/workspace",
		Command:       []string{"python", "template/main.py"},
		Environment:   map[string]string{"A": "B"},
		Timeout:       15 * time.Minute,
		BudgetCents:   2500,
		Spec:          map[string]any{"proposal_id": "proposal-1"},
	})
	if err != nil {
		t.Fatalf("LaunchRun returned error: %v", err)
	}

	if run.ProviderRunID != "modal-run-1" {
		t.Fatalf("expected modal provider run id, got %s", run.ProviderRunID)
	}
	if client.lastLaunch.RunID != "run-1" {
		t.Fatalf("expected run id in launch request, got %s", client.lastLaunch.RunID)
	}
	if client.lastLaunch.TimeoutSec != 900 {
		t.Fatalf("expected timeout seconds 900, got %d", client.lastLaunch.TimeoutSec)
	}
	if client.lastLaunch.WorkspacePath != "/tmp/workspace" {
		t.Fatalf("expected workspace path in launch request, got %s", client.lastLaunch.WorkspacePath)
	}
}

func TestModalProviderNormalizesEquivalentGPUClasses(t *testing.T) {
	client := &fakeModalClient{}
	provider := NewModalProviderWithClient(client)

	_, err := provider.LaunchRun(context.Background(), MaterializedRunSpec{
		RunID:         "run-1",
		ExperimentID:  "exp-1",
		ProposalID:    "proposal-1",
		ThreadID:      "thread-1",
		TemplateName:  "paper_reproduction_v1",
		WorkspacePath: "/tmp/workspace",
		Command:       []string{"python", "template/main.py"},
		GPU:           "A100_or_equivalent",
		Timeout:       15 * time.Minute,
		BudgetCents:   2500,
	})
	if err != nil {
		t.Fatalf("LaunchRun returned error: %v", err)
	}

	if client.lastLaunch.GPU != "A100" {
		t.Fatalf("expected modal GPU mapping to A100, got %q", client.lastLaunch.GPU)
	}
}

func TestModalProviderSurfacesRunStateAndCostProvenance(t *testing.T) {
	now := time.Now().UTC()
	client := &fakeModalClient{}
	client.getRun = ModalRunResponse{
		ProviderRunID:     "modal-run-1",
		Status:            "succeeded",
		CostCents:         17,
		CostSource:        "modal_resource_estimate",
		CostObservedAt:    &now,
		ProviderState:     "succeeded",
		ProviderObserved:  &now,
		ProviderLastError: "",
	}
	provider := NewModalProviderWithClient(client)

	status, err := provider.GetRun(context.Background(), "modal-run-1")
	if err != nil {
		t.Fatalf("GetRun returned error: %v", err)
	}
	if status.CostSource != "modal_resource_estimate" || status.CostCents != 17 || status.ProviderState != "succeeded" {
		t.Fatalf("expected cost/provider provenance, got %+v", status)
	}
	if status.CostObservedAt == nil || status.ProviderObserved == nil {
		t.Fatalf("expected observed timestamps, got %+v", status)
	}
}

func TestModalSandboxNameAndTagsAreDeterministic(t *testing.T) {
	request := ModalLaunchRequest{
		RunID:        "RUN_123 With Spaces",
		ExperimentID: "experiment-1",
		ThreadID:     "thread-1",
	}
	name := modalSandboxName(request.RunID)
	if name != "autolab-run-123-with-spaces" {
		t.Fatalf("unexpected sandbox name %q", name)
	}
	tags := modalRunTags(request, name)
	if tags["autolab_run_id"] != request.RunID || tags["autolab_experiment_id"] != request.ExperimentID || tags["autolab_thread_id"] != request.ThreadID {
		t.Fatalf("unexpected tags: %+v", tags)
	}
}

func TestCreateWorkspaceBundleExcludesTransientDirectories(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "template", "main.py"), "print('ok')\n")
	mustWriteFile(t, filepath.Join(root, ".venv", "bin", "python"), "binary")
	mustWriteFile(t, filepath.Join(root, "outputs", "metrics.json"), "{}")
	mustWriteFile(t, filepath.Join(root, "logs", "stdout.log"), "old log")

	payload, stats, err := createWorkspaceBundle(root)
	if err != nil {
		t.Fatalf("createWorkspaceBundle returned error: %v", err)
	}
	if len(payload) == 0 || stats.FileCount != 1 || stats.SizeBytes == 0 || stats.SHA256 == "" {
		t.Fatalf("unexpected bundle stats: len=%d stats=%+v", len(payload), stats)
	}
	if strings.Contains(string(payload), ".venv") || strings.Contains(string(payload), "outputs/metrics.json") || strings.Contains(string(payload), "logs/stdout.log") {
		t.Fatalf("bundle included transient paths")
	}
}

func TestShellRunScriptQuotesCommandAndWritesMarkers(t *testing.T) {
	scriptCommand := shellQuoteArgs(replacePythonBinary([]string{"python", "template/main.py", "arg with space", "quote'value"}))
	if !strings.Contains(scriptCommand, "'/workspace/.venv/bin/python'") || !strings.Contains(scriptCommand, "'arg with space'") || !strings.Contains(scriptCommand, "'quote'\"'\"'value'") {
		t.Fatalf("unexpected shell command quoting: %s", scriptCommand)
	}
}

func TestEstimateModalCostUsesElapsedResourceTime(t *testing.T) {
	startedAt := time.Date(2026, 6, 8, 12, 0, 0, 0, time.UTC)
	observedAt := startedAt.Add(time.Hour)
	run := &modalRun{
		request: ModalLaunchRequest{
			CPU:       2,
			MemoryMiB: 4096,
		},
		startedAt: &startedAt,
	}
	if got := estimateModalCostCents(run, observedAt); got <= 0 {
		t.Fatalf("expected positive estimated cost, got %d", got)
	}
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
