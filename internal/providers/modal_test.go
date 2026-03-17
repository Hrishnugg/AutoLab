package providers

import (
	"context"
	"testing"
	"time"
)

type fakeModalClient struct {
	lastLaunch ModalLaunchRequest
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
