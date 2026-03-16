package providers

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"time"
)

type MockProvider struct{}

func NewMockProvider() *MockProvider {
	return &MockProvider{}
}

func (p *MockProvider) Name() string {
	return "mock"
}

func (p *MockProvider) Capabilities() ProviderCapabilities {
	return ProviderCapabilities{
		SupportsLocalWorkspaces: true,
		SupportsRemoteExecution: true,
	}
}

func (p *MockProvider) LaunchRun(_ context.Context, spec MaterializedRunSpec) (ProviderRun, error) {
	hash := sha1.Sum([]byte(spec.RunID + ":" + spec.ExperimentID + ":" + spec.ProposalID + ":" + spec.TemplateName))
	return ProviderRun{
		ProviderRunID: "mock-" + hex.EncodeToString(hash[:6]),
		Status:        "running",
		Metadata: map[string]any{
			"provider":       p.Name(),
			"workspace_path": spec.WorkspacePath,
		},
	}, nil
}

func (p *MockProvider) GetRun(_ context.Context, providerRunID string) (ProviderRunStatus, error) {
	if providerRunID == "" {
		return ProviderRunStatus{}, fmt.Errorf("missing provider run id")
	}

	now := time.Now().UTC()
	startedAt := now.Add(-5 * time.Minute)
	finishedAt := now
	seed := deterministicSeed(providerRunID)
	score := 0.62 + float64(seed%17)/100.0
	costCents := int64(350 + seed%175)

	return ProviderRunStatus{
		ProviderRunID: providerRunID,
		Status:        "succeeded",
		Metrics: map[string]any{
			"primary_metric":   round3(score),
			"validation_loss":  round3(1.0 - score/2.0),
			"reproduction_gap": round3(0.08 + float64(seed%9)/100.0),
		},
		CostCents:  costCents,
		StartedAt:  &startedAt,
		FinishedAt: &finishedAt,
		LogPayload: map[string]any{
			"provider":        p.Name(),
			"provider_run_id": providerRunID,
			"status":          "succeeded",
			"notes":           "Mock provider completed the run successfully.",
		},
		Summary: "Mock provider completed the experiment successfully with synthetic metrics.",
		ProviderMetadata: map[string]any{
			"provider": p.Name(),
		},
	}, nil
}

func (p *MockProvider) CancelRun(_ context.Context, _ string) error {
	return nil
}

func (p *MockProvider) PauseRun(_ context.Context, _ string) error {
	return ErrPauseUnsupported
}

func deterministicSeed(value string) int {
	total := 0
	for _, r := range value {
		total += int(r)
	}
	return total
}

func round3(value float64) float64 {
	return float64(int(value*1000+0.5)) / 1000
}
