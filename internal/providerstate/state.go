package providerstate

import (
	"context"
	"errors"
	"time"
)

var ErrRunNotFound = errors.New("provider run state not found")

type RunState struct {
	ExperimentID              string
	RunID                     string
	ProviderName              string
	ProviderRunID             string
	Status                    string
	WorkspaceURI              string
	StartedAt                 *time.Time
	FinishedAt                *time.Time
	CostCents                 int64
	CostSource                string
	CostObservedAt            *time.Time
	ProviderObservedState     string
	ProviderObservedAt        *time.Time
	ProviderExitCode          *int
	ProviderReconcileAttempts int
	ProviderLastError         string
	ProviderMetadata          map[string]any
}

type RunStateUpdate struct {
	ProviderName              string
	ProviderRunID             string
	ProviderObservedState     string
	ProviderObservedAt        *time.Time
	ProviderExitCode          *int
	ProviderReconcileAttempts *int
	ProviderLastError         string
	CostCents                 *int64
	CostSource                string
	CostObservedAt            *time.Time
	ProviderMetadata          map[string]any
}

type Store interface {
	GetProviderRunState(context.Context, string, string) (RunState, error)
	RecordProviderRunState(context.Context, RunStateUpdate) error
}
