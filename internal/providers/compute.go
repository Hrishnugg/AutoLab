package providers

import (
	"context"
	"fmt"
	"time"
)

type ComputeProvider interface {
	Name() string
	LaunchRun(context.Context, RunSpec) (ProviderRun, error)
	GetRun(context.Context, string) (ProviderRunStatus, error)
	CancelRun(context.Context, string) error
}

type RunSpec struct {
	ExperimentID string
	ProposalID   string
	ThreadID     string
	TemplateName string
	BudgetCents  int64
	Spec         map[string]any
}

type ProviderRun struct {
	ProviderRunID string
	Status        string
}

type ProviderRunStatus struct {
	ProviderRunID string
	Status        string
	Metrics       map[string]any
	CostCents     int64
	StartedAt     *time.Time
	FinishedAt    *time.Time
	LogPayload    map[string]any
	Summary       string
}

type Registry struct {
	byName map[string]ComputeProvider
}

func NewRegistry(providers ...ComputeProvider) *Registry {
	byName := make(map[string]ComputeProvider, len(providers))
	for _, provider := range providers {
		if provider == nil {
			continue
		}
		byName[provider.Name()] = provider
	}
	return &Registry{byName: byName}
}

func (r *Registry) Get(name string) (ComputeProvider, error) {
	if r == nil {
		return nil, fmt.Errorf("provider registry not configured")
	}

	provider, ok := r.byName[name]
	if !ok {
		return nil, fmt.Errorf("compute provider %q not configured", name)
	}

	return provider, nil
}
